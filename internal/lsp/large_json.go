package lsp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"prettiest/internal/files"
	formatting "prettiest/internal/format"
	"prettiest/internal/format/jsonstream"
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/parse"
)

const (
	largeJSONThreshold = 1 << 20
	// JSON string escaping can expand each replacement byte to six wire bytes.
	maxLargeJSONEditBytes = 20 << 20
	jsonSuffixBlockBytes  = 32 << 10
)

var errLargeJSONEditLimit = errors.New("formatted JSON change exceeds the LSP response size limit")

type jsonEditWriter struct {
	source  string
	matched int
	staged  int64
	file    *os.File
	err     error
	changed bool
}

func (writer *jsonEditWriter) Write(value []byte) (int, error) {
	if writer.err != nil {
		return len(value), nil
	}
	if writer.changed {
		writer.stage(value)
		return len(value), nil
	}
	compare := min(len(value), len(writer.source)-writer.matched)
	common := 0
	for common < compare && value[common] == writer.source[writer.matched+common] {
		common++
	}
	writer.matched += common
	if common < compare || common < len(value) {
		writer.changed = true
		if err := writer.startStage(); err != nil {
			writer.err = fmt.Errorf("stage large JSON output: %w", err)
			return len(value), nil
		}
		writer.stage(value[common:])
	}
	return len(value), nil
}

func (writer *jsonEditWriter) startStage() error {
	file, err := files.NewScratchFile("prettiest-lsp-json-*")
	if err != nil {
		return err
	}
	writer.file = file
	return nil
}

func (writer *jsonEditWriter) stage(value []byte) {
	if len(value) == 0 || writer.err != nil {
		return
	}
	written, err := writer.file.Write(value)
	writer.staged += int64(written)
	if err != nil {
		writer.err = fmt.Errorf("stage large JSON output: %w", err)
	} else if written != len(value) {
		writer.err = fmt.Errorf("stage large JSON output: %w", io.ErrShortWrite)
	}
}

func (writer *jsonEditWriter) cleanup() {
	if writer.file == nil {
		return
	}
	_ = writer.file.Close()
	writer.file = nil
}

// edit builds one compact edit after the stream formatter has validated EOF.
func (writer *jsonEditWriter) edit(ctx context.Context, document *textdoc.Document) ([]textEdit, error) {
	source := writer.source
	outputLength := int64(writer.matched) + writer.staged
	suffix := int64(0)
	if writer.changed {
		var err error
		suffix, err = writer.commonSuffix(ctx)
		if err != nil {
			return nil, err
		}
	}
	sourceEnd := len(source) - int(suffix)
	outputEnd := outputLength - suffix
	for suffix > 0 {
		sourceSplit, err := splitTextBoundary(source, sourceEnd)
		if err != nil {
			return nil, err
		}
		outputSplit, err := writer.outputSplit(outputEnd, outputLength)
		if err != nil {
			return nil, err
		}
		if !sourceSplit && !outputSplit {
			break
		}
		suffix--
		sourceEnd++
		outputEnd++
	}
	start := commonPrefixBoundary(source, writer.matched)
	outputSuffix := outputEnd - int64(writer.matched)
	if outputSuffix < 0 {
		return nil, fmt.Errorf("large JSON edit ends before its staged output")
	}
	prefixBytes := writer.matched - start
	if outputSuffix > int64(maxLargeJSONEditBytes-prefixBytes) {
		return nil, errLargeJSONEditLimit
	}
	textSize := prefixBytes + int(outputSuffix)
	var replacement strings.Builder
	replacement.Grow(textSize)
	_, _ = replacement.WriteString(source[start:writer.matched])
	if err := writer.writeReplacement(ctx, &replacement, outputSuffix); err != nil {
		return nil, err
	}
	startPosition, err := document.Position(ctx, start)
	if err != nil {
		return nil, err
	}
	endPosition, err := document.Position(ctx, sourceEnd)
	if err != nil {
		return nil, err
	}
	return []textEdit{{
		Range:   textdoc.Range{Start: startPosition, End: endPosition},
		NewText: replacement.String(),
	}}, nil
}

func (writer *jsonEditWriter) commonSuffix(ctx context.Context) (int64, error) {
	remainingSource := int64(len(writer.source) - writer.matched)
	if remainingSource < 0 {
		remainingSource = 0
	}
	maximum := min(writer.staged, remainingSource)
	if maximum == 0 {
		return 0, nil
	}
	var output [jsonSuffixBlockBytes]byte
	var matched int64
	for matched < maximum {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		count := min(int64(len(output)), maximum-matched)
		outputOffset := writer.staged - matched - count
		sourceOffset := int64(len(writer.source)) - matched - count
		if err := readTempFullAt(writer.file, output[:int(count)], outputOffset); err != nil {
			return 0, err
		}
		common := int(count)
		for common > 0 && output[common-1] == writer.source[int(sourceOffset)+common-1] {
			common--
		}
		matched += int64(int(count) - common)
		if common > 0 {
			return matched, nil
		}
	}
	return matched, nil
}

func (writer *jsonEditWriter) outputSplit(offset, outputLength int64) (bool, error) {
	if offset <= 0 || offset >= outputLength {
		return false, nil
	}
	current, err := writer.outputByte(offset)
	if err != nil {
		return false, err
	}
	previous, err := writer.outputByte(offset - 1)
	if err != nil {
		return false, err
	}
	return isUTF8Continuation(current) || previous == '\r' && current == '\n', nil
}

func (writer *jsonEditWriter) outputByte(offset int64) (byte, error) {
	if offset < 0 || offset >= int64(writer.matched)+writer.staged {
		return 0, fmt.Errorf("large JSON output offset is outside staged data")
	}
	if offset < int64(writer.matched) {
		return writer.source[int(offset)], nil
	}
	var value [1]byte
	if err := readTempFullAt(writer.file, value[:], offset-int64(writer.matched)); err != nil {
		return 0, err
	}
	return value[0], nil
}

func (writer *jsonEditWriter) writeReplacement(ctx context.Context, destination *strings.Builder, size int64) error {
	if size == 0 {
		return nil
	}
	if writer.file == nil {
		return fmt.Errorf("large JSON replacement is missing its staged output")
	}
	var buffer [jsonSuffixBlockBytes]byte
	for offset := int64(0); offset < size; {
		if err := ctx.Err(); err != nil {
			return err
		}
		count := min(int64(len(buffer)), size-offset)
		if err := readTempFullAt(writer.file, buffer[:int(count)], offset); err != nil {
			return err
		}
		_, _ = destination.Write(buffer[:int(count)])
		offset += count
	}
	return nil
}

func commonPrefixBoundary(source string, offset int) int {
	for offset > 0 && offset < len(source) {
		if isUTF8Continuation(source[offset]) {
			offset--
			continue
		}
		if source[offset-1] == '\r' && source[offset] == '\n' {
			offset--
			continue
		}
		break
	}
	return offset
}

func splitTextBoundary(source string, offset int) (bool, error) {
	if offset < 0 || offset > len(source) {
		return false, fmt.Errorf("large JSON source offset is outside the document")
	}
	if offset == 0 || offset == len(source) {
		return false, nil
	}
	return isUTF8Continuation(source[offset]) || source[offset-1] == '\r' && source[offset] == '\n', nil
}

func isUTF8Continuation(value byte) bool {
	return value&0xc0 == 0x80
}

func readTempFullAt(source io.ReaderAt, target []byte, offset int64) error {
	read, err := source.ReadAt(target, offset)
	if read == len(target) && (err == nil || err == io.EOF) {
		return nil
	}
	if err == nil {
		return io.ErrUnexpectedEOF
	}
	return err
}

func formatLargeJSON(ctx context.Context, document *textdoc.Document, previous *parse.Result, analysisOnly bool) (*formatting.Result, *parse.Result, []textEdit, error) {
	source := document.Text()
	if analysisOnly {
		result, err := validateLargeJSON(ctx, source, previous)
		return result, nil, nil, err
	}
	output := &jsonEditWriter{source: source}
	defer output.cleanup()
	changed, err := jsonstream.Format(ctx, strings.NewReader(source), int64(len(source)), output)
	if err != nil {
		if result, matched, diagnosticErr := jsonSyntaxErrorResult(source, err); matched {
			return result, nil, []textEdit{}, diagnosticErr
		}
		if errors.Is(err, jsonstream.ErrUnsupported) {
			output.cleanup()
			result, parsed, err := formatting.FormatSnapshot(ctx, "json", source, previous)
			return result, parsed, nil, err
		}
		return nil, nil, nil, err
	}
	if output.err != nil {
		return nil, nil, nil, output.err
	}
	if !changed {
		if output.changed || output.matched != len(source) {
			return nil, nil, nil, fmt.Errorf("large JSON output differed while reporting no change")
		}
		return &formatting.Result{}, nil, []textEdit{}, nil
	}
	if !output.changed && output.matched == len(source) {
		return nil, nil, nil, fmt.Errorf("large JSON output changed without differing from its source")
	}
	edits, err := output.edit(ctx, document)
	if err != nil {
		return nil, nil, nil, err
	}
	return &formatting.Result{Changed: true}, nil, edits, nil
}

func validateLargeJSON(ctx context.Context, source string, previous *parse.Result) (*formatting.Result, error) {
	err := jsonstream.Validate(ctx, strings.NewReader(source), int64(len(source)))
	if err == nil {
		return &formatting.Result{}, nil
	}
	if result, matched, diagnosticErr := jsonSyntaxErrorResult(source, err); matched {
		return result, diagnosticErr
	}
	if errors.Is(err, jsonstream.ErrUnsupported) {
		diagnostics, err := formatting.ValidateJSONSnapshot(ctx, source, previous)
		return &formatting.Result{Diagnostics: diagnostics}, err
	}
	return nil, err
}

func jsonSyntaxErrorResult(source string, err error) (*formatting.Result, bool, error) {
	var syntaxErr *jsonstream.SyntaxError
	if !errors.As(err, &syntaxErr) {
		return nil, false, nil
	}
	if syntaxErr.Offset < 0 || syntaxErr.Offset > int64(len(source)) {
		return nil, true, fmt.Errorf("JSON stream syntax error has an invalid byte offset")
	}
	offset := int(syntaxErr.Offset)
	return &formatting.Result{Diagnostics: []parse.Diagnostic{{
		Code:      "syntax-error",
		Message:   syntaxErr.Message,
		StartByte: offset,
		EndByte:   offset,
	}}}, true, nil
}
