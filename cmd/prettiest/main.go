package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"unicode/utf8"

	"prettiest/internal/files"
	"prettiest/internal/languages"
	"prettiest/internal/lsp"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

const maxSourceBytes = 64 << 20
const maxOutputBytes = 128 << 20

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(stdout, "Usage:\n  prettiest format [--language json|go] [--stdin-filepath PATH] [--force] [FILE]\n  prettiest format [--language json|go] [--force] FILE_OR_DIR...\n  prettiest format --write [--language json|go] [--force] FILE_OR_DIR...\n  prettiest inspect [--language json] [--json] [FILE]\n  prettiest lsp [--stdio]\n\nFormatting uses built-in defaults and does not change files unless --write is set. Without --write, stdin or one file prints formatted text; multiple files or a directory report paths needing formatting to stderr.\nExit codes: 0 no formatting changes needed or --write succeeded; 1 report-only formatting changes needed; 2 malformed input, usage, or operational failure. Put flags before file operands.")
		return 0
	}
	switch args[0] {
	case "lsp":
		flags := flag.NewFlagSet("lsp", flag.ContinueOnError)
		flags.SetOutput(stderr)
		stdio := flags.Bool("stdio", true, "serve LSP over stdin/stdout")
		if err := flags.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return 0
			}
			return 2
		}
		if flags.NArg() != 0 {
			fmt.Fprintln(stderr, "lsp accepts no file operands")
			return 2
		}
		if !*stdio {
			fmt.Fprintln(stderr, "lsp supports only stdio")
			return 2
		}
		return lsp.Run(ctx, stdin, stdout, stderr)
	case "inspect":
		return runInspect(ctx, args[1:], stdin, stdout, stderr)
	case "format":
		return runFormat(ctx, args[1:], stdin, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q; supported commands: format, inspect, lsp\n", args[0])
		return 2
	}
}

func runInspect(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	languageName := flags.String("language", "", "built-in language; required for stdin")
	asJSON := flags.Bool("json", false, "print a source-backed JSON tree dump")
	var previous []string
	flags.Func("previous", "previous JSON snapshot, oldest first; repeat up to 16 times", func(value string) error {
		if value == "" {
			return fmt.Errorf("previous snapshot path must not be empty")
		}
		if len(previous) == 16 {
			return fmt.Errorf("inspect accepts at most 16 previous snapshots")
		}
		previous = append(previous, value)
		return nil
	})
	incremental := flags.Bool("incremental", false, "capture fresh incremental-parser counters")
	summary := flags.Bool("summary", false, "print a short tree and parser-work summary")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(stderr, "inspect accepts at most one input file")
		return 2
	}
	if *summary && *asJSON {
		fmt.Fprintln(stderr, "choose --summary or --json")
		return 2
	}
	if *languageName == "" && flags.NArg() == 1 {
		*languageName, _ = languages.ResolveFormatting("", flags.Arg(0))
	}
	if *languageName == "" {
		fmt.Fprintln(stderr, "specify --language json for stdin or an unrecognized filename")
		return 2
	}
	language, ok := languages.Lookup(*languageName)
	if !ok {
		fmt.Fprintf(stderr, "unsupported inspection language %q\n", *languageName)
		return 2
	}
	input := stdin
	var file *os.File
	if flags.NArg() == 1 {
		var err error
		file, err = os.Open(flags.Arg(0))
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		defer file.Close()
		input = file
	}
	data, err := readSource(ctx, input)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if len(data) > maxSourceBytes {
		fmt.Fprintln(stderr, "input exceeds 64 MiB source limit")
		return 2
	}
	var result *parse.Result
	if len(previous) != 0 {
		var snapshot *parse.Result
		for _, path := range previous {
			old, readErr := files.Read(ctx, path, maxSourceBytes)
			if readErr != nil {
				fmt.Fprintln(stderr, readErr)
				return 2
			}
			snapshot, err = parse.Reparse(ctx, language, snapshot, old.Source())
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
		}
		result, err = parse.Reparse(ctx, language, snapshot, string(data))
	} else if *incremental {
		result, err = parse.Reparse(ctx, language, nil, string(data))
	} else {
		result, err = parse.Recover(ctx, language, string(data))
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if result == nil || !result.Complete || result.Tree == nil {
		fmt.Fprintln(stderr, "inspection did not produce a complete parse result")
		return 2
	}
	var buf bytes.Buffer
	output := &limitedWriter{ctx: ctx, dst: &buf, remaining: maxOutputBytes}
	if *summary {
		err = printSummary(ctx, output, result)
	} else if *asJSON {
		err = printJSON(ctx, output, result)
	} else {
		err = printTree(ctx, output, result.Tree)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := ctx.Err(); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := copyDump(ctx, stdout, &buf); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, diagnostic := range result.Diagnostics {
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, ctx.Err())
			return 2
		}
		if _, err := fmt.Fprintf(stderr, "%s at row %d, byte column %d (bytes %d:%d): %s\n", diagnostic.Code, diagnostic.StartPoint.Row, diagnostic.StartPoint.Column, diagnostic.StartByte, diagnostic.EndByte, diagnostic.Message); err != nil {
			return 2
		}
	}
	if len(result.Diagnostics) > 0 {
		return 2
	}
	return 0
}

// As with stdin, a blocked output pipe must not trap the standalone command
// after cancellation. The goroutine owns the buffer until process termination.
func copyDump(ctx context.Context, output io.Writer, dump io.Reader) error {
	ready := make(chan error, 1)
	go func() {
		_, err := io.Copy(output, dump)
		ready <- err
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-ready:
		return err
	}
}

// Stdin can block indefinitely. Let the command finish on cancellation even
// when its reader cannot be interrupted; main then terminates the process.
func readSource(ctx context.Context, input io.Reader) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	ready := make(chan result, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(input, maxSourceBytes+1))
		ready <- result{data: data, err: err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ready:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return r.data, r.err
	}
}

type limitedWriter struct {
	ctx       context.Context
	dst       io.Writer
	remaining int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > w.remaining {
		return 0, fmt.Errorf("tree dump exceeds 128 MiB output limit")
	}
	n, err := w.dst.Write(p)
	w.remaining -= n
	return n, err
}

// Encode one record at a time rather than first marshaling the entire tree.
func printJSON(ctx context.Context, w io.Writer, result *parse.Result) error {
	tree := result.Tree
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if _, err := io.WriteString(w, "{\"source\":"); err != nil {
		return err
	}
	if err := encoder.Encode(tree.Source()); err != nil {
		return err
	}
	// JSON strings replace invalid UTF-8. Keep an exact byte representation for
	// damaged encoding, alongside the readable source field.
	if !utf8.ValidString(tree.Source()) {
		if _, err := io.WriteString(w, ",\"sourceBytesBase64\":"); err != nil {
			return err
		}
		if err := encoder.Encode(base64.StdEncoding.EncodeToString([]byte(tree.Source()))); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, ",\"root\":%d,\"nodes\":[\n", tree.Root()); err != nil {
		return err
	}
	for i := 0; i < tree.Len(); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i > 0 {
			if _, err := io.WriteString(w, ","); err != nil {
				return err
			}
		}
		node, ok := tree.Node(i)
		if !ok {
			return fmt.Errorf("invalid tree node %d", i)
		}
		if err := encoder.Encode(node); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w, "],\"complete\":true,\"diagnostics\":"); err != nil {
		return err
	}
	if err := encoder.Encode(result.Diagnostics); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ",\"recovery\":"); err != nil {
		return err
	}
	if err := encoder.Encode(result.Statistics); err != nil {
		return err
	}
	if result.Reuse != nil {
		if _, err := io.WriteString(w, ",\"reuse\":"); err != nil {
			return err
		}
		if err := encoder.Encode(result.Reuse); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "}\n")
	return err
}

func printSummary(ctx context.Context, w io.Writer, result *parse.Result) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "complete: %t; source: %d bytes; nodes: %d; syntax diagnostics: %d\n", result.Complete, len(result.Tree.Source()), result.Tree.Len(), len(result.Diagnostics)); err != nil {
		return err
	}
	if r := result.Reuse; r != nil {
		_, err := fmt.Fprintf(w, "incremental: reused %d subtrees / %d bytes; cloned %d nodes\nlexer scanned: %d bytes; parser dispatches: %d\nchanged bytes: %d:%d -> %d:%d; fallback: %s\n", r.ReusedSubtrees, r.ReusedBytes, r.ClonedNodes, r.LexedBytes, r.ParserSteps, r.ChangedStartByte, r.OldEndByte, r.ChangedStartByte, r.NewEndByte, r.FallbackReason)
		return err
	}
	return nil
}

func printTree(ctx context.Context, w io.Writer, tree *syntax.Tree) error {
	type entry struct {
		id    int
		depth int
		field string
	}
	stack := []entry{{id: tree.Root()}}
	for len(stack) != 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n, ok := tree.Node(e.id)
		if !ok {
			return fmt.Errorf("invalid tree node %d", e.id)
		}
		label := n.Type
		if !n.Named {
			label = fmt.Sprintf("%q", label)
		}
		if e.field != "" {
			label = e.field + ": " + label
		}
		if n.Extra {
			label += " (extra)"
		}
		if n.Missing {
			label += " (MISSING)"
		}
		if _, err := fmt.Fprintf(w, "%s%s [%d:%d-%d:%d] bytes=%d:%d", strings.Repeat("  ", e.depth), label, n.StartPoint.Row, n.StartPoint.Column, n.EndPoint.Row, n.EndPoint.Column, n.StartByte, n.EndByte); err != nil {
			return err
		}
		if len(n.Children) == 0 {
			if n.StartByte < 0 || n.EndByte < n.StartByte || n.EndByte > len(tree.Source()) {
				return fmt.Errorf("invalid source range")
			}
			if _, err := fmt.Fprintf(w, " %q", tree.Source()[n.StartByte:n.EndByte]); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
		for i := len(n.Children) - 1; i >= 0; i-- {
			child := n.Children[i]
			stack = append(stack, entry{id: child.Node, depth: e.depth + 1, field: child.Field})
		}
	}
	return nil
}
