package textdoc

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

const maxApplyWorkBytes = 256 << 20
const maxLanguageIDBytes = 128

// Document is an immutable snapshot of one open LSP document.
type Document struct {
	uri        string
	languageID string
	text       string
	version    int
	lines      lineIndex
}

type workMeter struct {
	ctx  context.Context
	used int
}

func (meter *workMeter) Use(count int) error {
	if err := meter.ctx.Err(); err != nil {
		return err
	}
	if count < 0 {
		return fmt.Errorf("invalid negative document work count")
	}
	if count > maxApplyWorkBytes-meter.used {
		return fmt.Errorf("document change work exceeds %d MiB limit", maxApplyWorkBytes>>20)
	}
	meter.used += count
	return nil
}

func charge(ctx context.Context, meter *workMeter, count int) error {
	if meter != nil {
		return meter.Use(count)
	}
	return ctx.Err()
}

// New validates and indexes a document snapshot.
func New(ctx context.Context, uri, languageID, source string, version int) (*Document, error) {
	if ctx == nil {
		return nil, fmt.Errorf("create document: nil context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validVersion(version) {
		return nil, fmt.Errorf("document version must fit the signed 32-bit LSP range")
	}
	if len(languageID) > maxLanguageIDBytes {
		return nil, fmt.Errorf("language identifier exceeds %d-byte limit", maxLanguageIDBytes)
	}
	if !utf8.ValidString(languageID) {
		return nil, fmt.Errorf("language identifier must be valid UTF-8")
	}
	if _, err := Path(uri); err != nil {
		return nil, err
	}
	if len(source) > maxSourceBytes {
		return nil, fmt.Errorf("document exceeds 64 MiB source limit")
	}
	lines, err := buildLineIndex(ctx, source, nil)
	if err != nil {
		return nil, err
	}
	return &Document{
		uri:        uri,
		languageID: languageID,
		text:       source,
		version:    version,
		lines:      lines,
	}, nil
}

// URI returns the exact URI used to create this snapshot.
func (document *Document) URI() string {
	if document == nil {
		return ""
	}
	return document.uri
}

// LanguageID returns the language identifier supplied by the client.
func (document *Document) LanguageID() string {
	if document == nil {
		return ""
	}
	return document.languageID
}

// Text returns the complete immutable source text.
func (document *Document) Text() string {
	if document == nil {
		return ""
	}
	return document.text
}

// Version returns the client version associated with this snapshot.
func (document *Document) Version() int {
	if document == nil {
		return 0
	}
	return document.version
}

// Apply applies changes in order and returns a new snapshot only if every
// change succeeds. The receiver and any snapshots derived from it are untouched.
func (document *Document) Apply(ctx context.Context, version int, changes []Change) (*Document, error) {
	if document == nil {
		return nil, fmt.Errorf("apply document changes: missing document")
	}
	if ctx == nil {
		return nil, fmt.Errorf("apply document changes: nil context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validVersion(version) {
		return nil, fmt.Errorf("document version must fit the signed 32-bit LSP range")
	}
	if version <= document.version {
		return nil, fmt.Errorf("document version %d must be greater than current version %d", version, document.version)
	}

	meter := &workMeter{ctx: ctx}
	text := document.text
	lines := document.lines
	for index, change := range changes {
		// Charge each entry so batches of empty changes stay bounded too.
		if err := meter.Use(16); err != nil {
			return nil, fmt.Errorf("change %d: %w", index, err)
		}
		if err := validateRangeLength(change.RangeLength); err != nil {
			return nil, fmt.Errorf("change %d: %w", index, err)
		}

		if change.Range == nil {
			if len(change.Text) > maxSourceBytes {
				return nil, fmt.Errorf("change %d: document exceeds 64 MiB source limit", index)
			}
			updatedLines, err := buildLineIndex(ctx, change.Text, meter)
			if err != nil {
				return nil, fmt.Errorf("change %d: %w", index, err)
			}
			text = change.Text
			lines = updatedLines
			continue
		}

		if positionLess(change.Range.End, change.Range.Start) {
			return nil, fmt.Errorf("change %d: range end precedes range start", index)
		}
		start, err := byteOffsetForPosition(ctx, text, lines, change.Range.Start, meter)
		if err != nil {
			return nil, fmt.Errorf("change %d: range start: %w", index, err)
		}
		end, err := byteOffsetForPosition(ctx, text, lines, change.Range.End, meter)
		if err != nil {
			return nil, fmt.Errorf("change %d: range end: %w", index, err)
		}
		if start > end {
			return nil, fmt.Errorf("change %d: range end precedes range start", index)
		}
		if start == end && change.Text == "" {
			continue
		}

		prefixLength := start
		suffixLength := len(text) - end
		retainedLength := prefixLength + suffixLength
		if retainedLength > maxSourceBytes || len(change.Text) > maxSourceBytes-retainedLength {
			return nil, fmt.Errorf("change %d: document exceeds 64 MiB source limit", index)
		}
		newLength := retainedLength + len(change.Text)
		if err := charge(ctx, meter, 0); err != nil {
			return nil, fmt.Errorf("change %d: %w", index, err)
		}
		var builder strings.Builder
		builder.Grow(newLength)
		if err := appendString(ctx, meter, &builder, text[:start]); err != nil {
			return nil, fmt.Errorf("change %d: %w", index, err)
		}
		if err := appendString(ctx, meter, &builder, change.Text); err != nil {
			return nil, fmt.Errorf("change %d: %w", index, err)
		}
		if err := appendString(ctx, meter, &builder, text[end:]); err != nil {
			return nil, fmt.Errorf("change %d: %w", index, err)
		}
		updatedText := builder.String()
		updatedLines, err := buildLineIndex(ctx, updatedText, meter)
		if err != nil {
			return nil, fmt.Errorf("change %d: %w", index, err)
		}
		text = updatedText
		lines = updatedLines
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Document{
		uri:        document.uri,
		languageID: document.languageID,
		text:       text,
		version:    version,
		lines:      lines,
	}, nil
}

// Position converts a UTF-8 byte offset into an LSP UTF-16 position.
func (document *Document) Position(ctx context.Context, byteOffset int) (Position, error) {
	if document == nil {
		return Position{}, fmt.Errorf("convert document offset: missing document")
	}
	if ctx == nil {
		return Position{}, fmt.Errorf("convert document offset: nil context")
	}
	return positionForByteOffset(ctx, document.text, document.lines, byteOffset, nil)
}

// PositionScanBytes reports how many source bytes Position scans for a byte offset.
func (document *Document) PositionScanBytes(byteOffset int) (int, error) {
	if document == nil {
		return 0, fmt.Errorf("measure document offset: missing document")
	}
	return positionScanBytes(document.text, document.lines, byteOffset)
}

// Offset converts an LSP UTF-16 position into a UTF-8 byte offset.
func (document *Document) Offset(ctx context.Context, position Position) (int, error) {
	if document == nil {
		return 0, fmt.Errorf("convert document position: missing document")
	}
	if ctx == nil {
		return 0, fmt.Errorf("convert document position: nil context")
	}
	return byteOffsetForPosition(ctx, document.text, document.lines, position, nil)
}

func validVersion(version int) bool {
	return int64(version) >= -(1<<31) && int64(version) <= 1<<31-1
}

func validateRangeLength(length *int) error {
	if length == nil {
		return nil
	}
	if *length < 0 || *length > maxLSPUInteger {
		return fmt.Errorf("rangeLength must be between 0 and %d", maxLSPUInteger)
	}
	return nil
}

func positionLess(left, right Position) bool {
	return left.Line < right.Line || left.Line == right.Line && left.Character < right.Character
}

func appendString(ctx context.Context, meter *workMeter, builder *strings.Builder, value string) error {
	for start := 0; start < len(value); {
		end := start + scanChunkBytes
		if end > len(value) {
			end = len(value)
		}
		if err := charge(ctx, meter, end-start); err != nil {
			return err
		}
		_, _ = builder.WriteString(value[start:end])
		start = end
	}
	return nil
}
