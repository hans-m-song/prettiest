// Package jsonstream formats JSON objects without retaining the entire syntax
// tree or layout document. It shares the ordinary JSON parser and printer for
// the parts of each object that fit in a bounded fragment.
package jsonstream

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"

	"prettiest/internal/doc"
	"prettiest/internal/format"
	"prettiest/internal/jsonfmt"
	"prettiest/internal/languages"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
	"prettiest/internal/work"
)

const (
	MaxInputBytes  = 256 << 20
	MaxOutputBytes = format.MaxOutputBytes

	maxFragmentBytes  = 256 << 10
	maxFragmentOutput = 4 << 20
	maxLargeDepth     = 8
	fragmentWindow    = 64 << 10
)

var ErrUnsupported = errors.New("unsupported JSON stream shape")

type SyntaxError struct {
	Offset  int64
	Message string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("JSON syntax at byte %d: %s", e.Offset, e.Message)
}

// Format processes a stable source snapshot. The destination must be staged:
// a later fragment, input read or final flush can fail after a partial write.
// Only a successful return establishes that the output can be published.
func Format(ctx context.Context, source io.ReaderAt, size int64, dst io.Writer) (changed bool, err error) {
	if err := checkInput(ctx, size); err != nil {
		return false, err
	}
	f := formatter{
		ctx:    ctx,
		source: source,
		size:   size,
		orig:   bufio.NewReader(io.NewSectionReader(source, 0, size)),
		output: bufio.NewWriterSize(dst, 32<<10),
	}
	if size >= parallelInputBytes && runtime.GOMAXPROCS(0) >= memberWorkers {
		if err := f.prepareParser(); err != nil {
			return false, err
		}
		f.members = newMemberPool(ctx, source, size, f.prepared)
		defer f.members.stop()
	}
	if err := f.object(0, size, 0); err != nil {
		return false, err
	}
	if err := f.emit("\n"); err != nil {
		return false, err
	}
	if err := f.output.Flush(); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return f.changed || f.written != size, nil
}

// Validate checks the same supported object shapes as Format without building
// layout documents. It returns syntax errors at absolute source offsets.
func Validate(ctx context.Context, source io.ReaderAt, size int64) error {
	if err := checkInput(ctx, size); err != nil {
		return err
	}
	f := formatter{ctx: ctx, source: source, size: size}
	if err := f.object(0, size, 0); err != nil {
		return err
	}
	return ctx.Err()
}

func checkInput(ctx context.Context, size int64) error {
	if ctx == nil {
		return fmt.Errorf("JSON stream requires a context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if size < 0 || size > MaxInputBytes {
		return fmt.Errorf("JSON stream input size must be between 0 and %d bytes", MaxInputBytes)
	}
	return nil
}

type formatter struct {
	prepared    *parse.Prepared
	members     *memberPool
	selection   *rangeSelection
	ctx         context.Context
	source      io.ReaderAt
	size        int64
	orig        *bufio.Reader
	output      *bufio.Writer
	scratch     []byte
	window      []byte
	windowStart int64
	written     int64
	changed     bool
}

func (f *formatter) emit(value string) error {
	if f.output == nil {
		return nil
	}
	if err := f.ctx.Err(); err != nil {
		return err
	}
	if int64(len(value)) > MaxOutputBytes-f.written {
		return fmt.Errorf("JSON stream output exceeds %d bytes", MaxOutputBytes)
	}
	if !f.changed {
		for offset := 0; offset < len(value); {
			length := min(f.orig.Size(), len(value)-offset)
			original, err := f.orig.Peek(length)
			if err != nil && err != io.EOF {
				return err
			}
			if !bytes.Equal(original, []byte(value[offset:offset+length])) {
				f.changed = true
				break
			}
			if _, err := f.orig.Discard(length); err != nil {
				return err
			}
			offset += length
		}
	}
	written, err := f.output.WriteString(value)
	f.written += int64(written)
	return err
}

func (f *formatter) object(start, end int64, depth int) error {
	if depth >= maxLargeDepth {
		return fmt.Errorf("%w: large object nesting exceeds %d at byte %d", ErrUnsupported, maxLargeDepth, start)
	}
	scanner, err := newObjectScanner(f.ctx, f.source, start, end)
	if err != nil {
		return err
	}
	if scanner.done {
		return f.emit("{}")
	}
	if !scanner.openNewline && f.selection == nil {
		// Reuse whole-document layout when a small, compact root may fit on a line.
		if depth == 0 && end-start <= maxFragmentBytes {
			return f.compactRoot(start, end)
		}
		return fmt.Errorf("%w: large object at byte %d needs a newline before its first member", ErrUnsupported, start)
	}
	if err := f.emit("{\n"); err != nil {
		return err
	}
	indent := depth * format.IndentWidth
	memberPrefix := strings.Repeat(" ", indent+format.IndentWidth)
	if f.members != nil {
		err = f.parallelMembers(scanner, depth, memberPrefix)
	} else {
		err = f.serialMembers(scanner, depth, memberPrefix)
	}
	if err != nil {
		return err
	}
	return f.emit(strings.Repeat(" ", indent) + "}")
}

func (f *formatter) serialMembers(scanner *objectScanner, depth int, prefix string) error {
	for {
		current, ok, err := scanner.Next()
		if err != nil || !ok {
			return err
		}
		if err := f.writeMember(current, depth, prefix); err != nil {
			return err
		}
	}
}

func (f *formatter) writeMember(current member, depth int, prefix string) error {
	if err := f.emitMemberPrefix(current, prefix); err != nil {
		return err
	}
	if err := f.printMember(current, depth); err != nil {
		return err
	}
	return f.emit("\n")
}

func (f *formatter) emitMemberPrefix(current member, prefix string) error {
	if current.blankBefore {
		if err := f.emit("\n"); err != nil {
			return err
		}
	}
	return f.emit(prefix)
}

func (f *formatter) compactRoot(start, end int64) error {
	if err := f.read(start, end, "", ""); err != nil {
		return err
	}
	if f.output == nil {
		diagnostics, err := format.ValidateJSONSnapshot(f.ctx, string(f.scratch), nil)
		if err != nil || len(diagnostics) == 0 {
			return err
		}
		return &SyntaxError{Offset: start + int64(diagnostics[0].StartByte), Message: diagnostics[0].Message}
	}
	result, err := format.Format(f.ctx, "json", string(f.scratch))
	if err != nil {
		return err
	}
	if len(result.Diagnostics) > 0 {
		diagnostic := result.Diagnostics[0]
		return &SyntaxError{Offset: start + int64(diagnostic.StartByte), Message: diagnostic.Message}
	}
	// The top-level caller emits the final newline for both layout paths.
	return f.emit(strings.TrimSuffix(result.Text, "\n"))
}

func (f *formatter) printMember(current member, depth int) error {
	if current.end-current.keyStart <= maxFragmentBytes {
		text, err := f.formatMember(current, (depth+1)*format.IndentWidth, f.output != nil)
		if err != nil {
			return err
		}
		return f.emit(text)
	}
	if current.keyEnd-current.keyStart > maxFragmentBytes {
		return fmt.Errorf("%w: member key at byte %d exceeds %d bytes", ErrUnsupported, current.keyStart, maxFragmentBytes)
	}
	if f.selection.within(current.valueStart, current.end) && current.end-current.valueStart <= maxFragmentBytes {
		// The value may be an eligible unit even though the key made the
		// whole member too large to parse as one fragment.
		return ErrUnsupported
	}
	if err := f.read(current.keyStart, current.keyEnd, "{", ":null}"); err != nil {
		return err
	}
	// The scanner frames keys without decoding them. Validate the key before
	// emitting the same source-backed string that the ordinary printer uses.
	if _, _, _, err := f.parseMember(current.keyStart, current.keyEnd); err != nil {
		return err
	}
	if f.output != nil {
		key := string(f.scratch[1 : len(f.scratch)-len(":null}")])
		if err := f.emit(key + ": "); err != nil {
			return err
		}
	}
	if err := f.object(current.valueStart, current.end, depth+1); err != nil {
		if errors.Is(err, ErrUnsupported) {
			return fmt.Errorf("member at byte %d exceeds %d bytes: %w", current.keyStart, maxFragmentBytes, err)
		}
		return err
	}
	if !current.last {
		return f.emit(",")
	}
	return nil
}

func (f *formatter) formatMember(current member, indent int, render bool) (string, error) {
	if err := f.read(current.keyStart, current.end, "{", "}"); err != nil {
		return "", err
	}
	tree, pair, budget, err := f.parseMember(current.keyStart, current.end)
	if err != nil || !render {
		return "", err
	}
	layout, err := jsonfmt.PrintSelection(tree, pair, budget)
	if err != nil {
		return "", err
	}
	// The ordinary printer groups each pair within the already broken object.
	// Its comma stays outside the group and counts toward the width check.
	layout = doc.Group(layout, false)
	if !current.last {
		layout = doc.Concat(layout, doc.Text(","))
	}
	return doc.Render(f.ctx, layout, doc.Options{
		Width: format.LineWidth, Indent: format.IndentWidth, MaxBytes: maxFragmentOutput,
		InitialColumn: indent, InitialIndent: indent,
	}, budget)
}

func (f *formatter) read(start, end int64, prefix, suffix string) error {
	if start < 0 || end < start || end > f.size || end-start > maxFragmentBytes {
		return fmt.Errorf("invalid JSON stream fragment %d:%d", start, end)
	}
	length := int(end - start)
	size := len(prefix) + length + len(suffix)
	if cap(f.scratch) < size {
		f.scratch = make([]byte, size)
	}
	f.scratch = f.scratch[:size]
	copy(f.scratch, prefix)
	if err := f.readFragment(f.scratch[len(prefix):len(prefix)+length], start); err != nil {
		return err
	}
	copy(f.scratch[len(prefix)+length:], suffix)
	return nil
}

// Most members are small and adjacent. Cache a read-ahead window for their
// parse input so the CLI does not need a separate pread for every member.
func (f *formatter) readFragment(target []byte, start int64) error {
	if len(target) == 0 {
		return nil
	}
	if len(target) > fragmentWindow {
		return readFullAt(f.source, target, start)
	}
	offset := start - f.windowStart
	if offset < 0 || offset+int64(len(target)) > int64(len(f.window)) {
		if f.window == nil {
			f.window = make([]byte, fragmentWindow)
		}
		f.window = f.window[:min(fragmentWindow, f.size-start)]
		if err := readFullAt(f.source, f.window, start); err != nil {
			return err
		}
		f.windowStart = start
		offset = 0
	}
	copy(target, f.window[offset:])
	return nil
}

func readFullAt(source io.ReaderAt, target []byte, start int64) error {
	read, err := source.ReadAt(target, start)
	if read == len(target) && (err == nil || err == io.EOF) {
		return nil
	}
	if err == nil {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (f *formatter) prepareParser() error {
	if f.prepared != nil {
		return nil
	}
	language, _ := languages.Lookup("json")
	prepared, err := parse.PrepareLanguage(f.ctx, language)
	if err != nil {
		return err
	}
	f.prepared = prepared
	return nil
}

func (f *formatter) parseMember(start, end int64) (*syntax.Tree, syntax.Node, *work.Budget, error) {
	if err := f.prepareParser(); err != nil {
		return nil, syntax.Node{}, nil, err
	}
	source := string(f.scratch)
	tree, used, err := f.prepared.ParseWithWork(f.ctx, source)
	if err != nil {
		var incomplete *parse.IncompleteError
		if !errors.As(err, &incomplete) {
			return nil, syntax.Node{}, nil, err
		}
		// Recovery supplies diagnostics for malformed fragments. Valid members
		// can use the strict parser without constructing recovery versions.
		language, _ := languages.Lookup("json")
		parsed, err := parse.Recover(f.ctx, language, source)
		if err != nil {
			return nil, syntax.Node{}, nil, err
		}
		if !parsed.Complete || parsed.Tree == nil {
			return nil, syntax.Node{}, nil, fmt.Errorf("JSON stream member parse incomplete")
		}
		if len(parsed.Diagnostics) > 0 {
			return nil, syntax.Node{}, nil, memberError(start, end, parsed.Diagnostics[0])
		}
		tree, used = parsed.Tree, parsed.WorkUsed()
	}
	budget := work.New(f.ctx)
	if err := budget.Use(used); err != nil {
		return nil, syntax.Node{}, nil, err
	}
	diagnostics, limited, err := jsonfmt.ValidateLimited(tree, budget, 1)
	if err != nil {
		return nil, syntax.Node{}, nil, err
	}
	if len(diagnostics) > 0 {
		return nil, syntax.Node{}, nil, memberError(start, end, diagnostics[0])
	}
	root, _ := tree.Node(tree.Root())
	if limited || root.HasError {
		return nil, syntax.Node{}, nil, fmt.Errorf("JSON stream member parse contains unreported errors")
	}
	objectID, hasObject := tree.NamedChildCovering(tree.Root(), 0, len(f.scratch))
	if !hasObject {
		return nil, syntax.Node{}, nil, &SyntaxError{Offset: start, Message: "expected a JSON object"}
	}
	pairID, hasPair := tree.NamedChildCovering(objectID, 1, len(f.scratch)-1)
	pair, _ := tree.Node(pairID)
	if !hasPair || pair.Type != "pair" {
		return nil, syntax.Node{}, nil, &SyntaxError{Offset: start, Message: "expected one JSON object member"}
	}
	if f.selection.within(start, end) {
		f.selection.tree = tree
		f.selection.treeOffset = int(start) - 1 // account for the synthetic opening brace
		f.selection.budget = budget
	}
	return tree, pair, budget, nil
}

func memberError(start, end int64, diagnostic parse.Diagnostic) error {
	offset := min(end, start+int64(max(0, diagnostic.StartByte-1)))
	return &SyntaxError{Offset: offset, Message: diagnostic.Message}
}
