package textdoc

import (
	"context"
	"fmt"
	"sort"
	"unicode/utf8"
)

const (
	maxSourceBytes = 64 << 20
	maxLineCount   = 1_000_000
	scanChunkBytes = 16 << 10
)

type lineIndex []int

func buildLineIndex(ctx context.Context, source string, meter *workMeter) (lineIndex, error) {
	if err := charge(ctx, meter, 0); err != nil {
		return nil, err
	}

	lines := lineIndex{0}
	scanned := 0
	for offset := 0; offset < len(source); {
		if offset-scanned >= scanChunkBytes {
			if err := charge(ctx, meter, offset-scanned); err != nil {
				return nil, err
			}
			scanned = offset
		}

		switch source[offset] {
		case '\r':
			offset++
			if offset < len(source) && source[offset] == '\n' {
				offset++
			}
			if err := appendLineStart(&lines, offset); err != nil {
				return nil, indexError(ctx, meter, offset-scanned, err)
			}
		case '\n':
			offset++
			if err := appendLineStart(&lines, offset); err != nil {
				return nil, indexError(ctx, meter, offset-scanned, err)
			}
		default:
			_, size := utf8.DecodeRuneInString(source[offset:])
			if size == 1 && source[offset] >= utf8.RuneSelf {
				return nil, indexError(ctx, meter, offset-scanned+1, fmt.Errorf("document text must be valid UTF-8"))
			}
			offset += size
		}
	}
	if err := charge(ctx, meter, len(source)-scanned); err != nil {
		return nil, err
	}
	return lines, nil
}

func indexError(ctx context.Context, meter *workMeter, scanned int, cause error) error {
	if err := charge(ctx, meter, scanned); err != nil {
		return err
	}
	return cause
}

func appendLineStart(lines *lineIndex, offset int) error {
	if len(*lines) >= maxLineCount {
		return fmt.Errorf("document exceeds the %d-line index limit", maxLineCount)
	}
	*lines = append(*lines, offset)
	return nil
}

func lineBounds(source string, lines lineIndex, line int) (start, contentEnd, end int, err error) {
	if line < 0 || line >= len(lines) {
		return 0, 0, 0, fmt.Errorf("line %d is outside the document", line)
	}
	start = lines[line]
	end = len(source)
	if line+1 < len(lines) {
		end = lines[line+1]
	}
	contentEnd = end
	if end > start {
		switch source[end-1] {
		case '\n':
			contentEnd--
			if contentEnd > start && source[contentEnd-1] == '\r' {
				contentEnd--
			}
		case '\r':
			contentEnd--
		}
	}
	return start, contentEnd, end, nil
}

func byteOffsetForPosition(ctx context.Context, source string, lines lineIndex, position Position, meter *workMeter) (int, error) {
	if err := charge(ctx, meter, 0); err != nil {
		return 0, err
	}
	if position.Line < 0 || position.Character < 0 {
		return 0, fmt.Errorf("line and character must not be negative")
	}
	if position.Line > maxLSPUInteger || position.Character > maxLSPUInteger {
		return 0, fmt.Errorf("line and character must fit the LSP uinteger range")
	}
	if position.Line >= len(lines) {
		return 0, fmt.Errorf("line %d is outside the document", position.Line)
	}
	start, contentEnd, _, err := lineBounds(source, lines, position.Line)
	if err != nil {
		return 0, err
	}
	return byteOffsetForCharacter(ctx, source, start, contentEnd, position.Character, meter)
}

func byteOffsetForCharacter(ctx context.Context, source string, start, end, character int, meter *workMeter) (int, error) {
	if character == 0 {
		return start, charge(ctx, meter, 0)
	}

	units := 0
	offset := start
	chargedThrough := start
	flush := func() error {
		err := charge(ctx, meter, offset-chargedThrough)
		chargedThrough = offset
		return err
	}
	for offset < end {
		if offset-chargedThrough >= scanChunkBytes {
			if err := flush(); err != nil {
				return 0, err
			}
		}
		if units == character {
			if err := flush(); err != nil {
				return 0, err
			}
			return offset, nil
		}
		r, size := utf8.DecodeRuneInString(source[offset:end])
		if r == utf8.RuneError && size == 1 {
			if err := flush(); err != nil {
				return 0, err
			}
			return 0, fmt.Errorf("document text must be valid UTF-8")
		}
		width := 1
		if r > 0xffff {
			width = 2
		}
		if character < units+width {
			if err := flush(); err != nil {
				return 0, err
			}
			return 0, fmt.Errorf("character position splits a UTF-16 surrogate pair")
		}
		units += width
		offset += size
	}
	if err := flush(); err != nil {
		return 0, err
	}
	return end, nil
}

func positionForByteOffset(ctx context.Context, source string, lines lineIndex, byteOffset int, meter *workMeter) (Position, error) {
	if err := charge(ctx, meter, 0); err != nil {
		return Position{}, err
	}
	if byteOffset < 0 || byteOffset > len(source) {
		return Position{}, fmt.Errorf("byte offset %d is outside the document", byteOffset)
	}
	if byteOffset < len(source) && source[byteOffset]&0xc0 == 0x80 {
		return Position{}, fmt.Errorf("byte offset %d splits a UTF-8 code point", byteOffset)
	}

	line, start, contentEnd, err := lineForByteOffset(source, lines, byteOffset)
	if err != nil {
		return Position{}, err
	}
	if byteOffset > contentEnd {
		byteOffset = contentEnd
	}
	character, err := utf16Length(ctx, source, start, byteOffset, meter)
	if err != nil {
		return Position{}, err
	}
	return Position{Line: line, Character: character}, nil
}

func positionScanBytes(source string, lines lineIndex, byteOffset int) (int, error) {
	if byteOffset < 0 || byteOffset > len(source) {
		return 0, fmt.Errorf("byte offset %d is outside the document", byteOffset)
	}
	if byteOffset < len(source) && source[byteOffset]&0xc0 == 0x80 {
		return 0, fmt.Errorf("byte offset %d splits a UTF-8 code point", byteOffset)
	}
	_, start, contentEnd, err := lineForByteOffset(source, lines, byteOffset)
	if err != nil {
		return 0, err
	}
	if byteOffset > contentEnd {
		byteOffset = contentEnd
	}
	return byteOffset - start, nil
}

func lineForByteOffset(source string, lines lineIndex, byteOffset int) (line, start, contentEnd int, err error) {
	line = sort.Search(len(lines), func(i int) bool { return lines[i] > byteOffset }) - 1
	if line < 0 {
		line = 0
	}
	start, contentEnd, _, err = lineBounds(source, lines, line)
	return line, start, contentEnd, err
}

func utf16Length(ctx context.Context, source string, start, end int, meter *workMeter) (int, error) {
	units := 0
	offset := start
	chargedThrough := start
	for offset < end {
		if offset-chargedThrough >= scanChunkBytes {
			if err := charge(ctx, meter, offset-chargedThrough); err != nil {
				return 0, err
			}
			chargedThrough = offset
		}
		r, size := utf8.DecodeRuneInString(source[offset:end])
		if r == utf8.RuneError && size == 1 {
			return 0, fmt.Errorf("document text must be valid UTF-8")
		}
		if r > 0xffff {
			units += 2
		} else {
			units++
		}
		offset += size
	}
	if err := charge(ctx, meter, end-chargedThrough); err != nil {
		return 0, err
	}
	return units, nil
}
