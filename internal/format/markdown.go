package format

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

type markdownEdit struct {
	start int
	end   int
	text  string
}

type markdownFence struct {
	marker         byte
	length         int
	indent         int
	openStart      int
	openEnd        int
	openLineEnd    int
	closeLineStart int
	closeStart     int
	closeEnd       int
	closeLineEnd   int
}

func formatMarkdown(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting Markdown source requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("formatting Markdown source exceeds the 64 MiB source limit")
	}

	sourceBytes := []byte(source)
	frontMatterEnd, unclosedFrontMatter := markdownFrontMatter(sourceBytes)
	if unclosedFrontMatter {
		return &Result{Text: source}, nil
	}

	parser := goldmark.New(goldmark.WithExtensions(extension.GFM))
	root := parser.Parser().Parse(text.NewReader(sourceBytes))
	if root == nil {
		return nil, fmt.Errorf("markdown parser returned no document")
	}

	edits := make([]markdownEdit, 0)
	for block, visited := root.FirstChild(), 0; block != nil; block, visited = block.NextSibling(), visited+1 {
		if visited&127 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		switch node := block.(type) {
		case *ast.Heading:
			if node.Lines().Len() == 0 {
				continue
			}
			lineStart, lineContentEnd, _ := markdownLineBounds(sourceBytes, node.Lines().At(0).Start)
			if lineStart < frontMatterEnd {
				continue
			}
			replacement, ok := markdownFormatATXHeading(sourceBytes[lineStart:lineContentEnd], node.Level)
			if ok && !bytes.Equal(replacement, sourceBytes[lineStart:lineContentEnd]) {
				edits = append(edits, markdownEdit{start: lineStart, end: lineContentEnd, text: string(replacement)})
			}
		case *ast.FencedCodeBlock:
			if node.Info == nil || !bytes.Equal(node.Language(sourceBytes), []byte("json")) {
				continue
			}
			fence, ok := markdownFindJSONFence(sourceBytes, node.Info.Segment.Start)
			if !ok || fence.openStart < frontMatterEnd {
				continue
			}
			childSource := markdownDeindent(sourceBytes[fence.openLineEnd:fence.closeLineStart], fence.indent)
			if len(childSource) == 0 || len(childSource) > MaxSourceBytes {
				continue
			}
			childResult, err := Format(ctx, "json", string(childSource))
			if err != nil {
				return nil, err
			}
			if len(childResult.Diagnostics) != 0 {
				continue
			}
			newline := markdownLineEnding(sourceBytes, fence.openLineEnd)
			formattedBody := markdownIndentJSON(childResult.Text, fence.indent, newline)
			if !bytes.Equal(formattedBody, sourceBytes[fence.openLineEnd:fence.closeLineStart]) {
				edits = append(edits, markdownEdit{start: fence.openLineEnd, end: fence.closeLineStart, text: string(formattedBody)})
			}
			if required := markdownSafeFenceLength(formattedBody, fence.marker, fence.length); required > fence.length {
				edits = append(edits,
					markdownEdit{start: fence.openStart, end: fence.openEnd, text: strings.Repeat(string(fence.marker), required)},
					markdownEdit{start: fence.closeStart, end: fence.closeEnd, text: strings.Repeat(string(fence.marker), required)},
				)
			}
		}
	}

	if len(edits) == 0 {
		return &Result{Text: source}, nil
	}
	sort.Slice(edits, func(left, right int) bool { return edits[left].start < edits[right].start })
	writer := &formatOutputWriter{ctx: ctx}
	cursor := 0
	for _, edit := range edits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if edit.start < cursor || edit.end < edit.start || edit.end > len(sourceBytes) {
			return nil, fmt.Errorf("markdown formatter produced overlapping source edits")
		}
		if _, err := writer.Write(sourceBytes[cursor:edit.start]); err != nil {
			return nil, err
		}
		if _, err := writer.Write([]byte(edit.text)); err != nil {
			return nil, err
		}
		cursor = edit.end
	}
	if _, err := writer.Write(sourceBytes[cursor:]); err != nil {
		return nil, err
	}
	formatted := writer.buffer.String()
	return &Result{Text: formatted, Changed: formatted != source}, nil
}

func markdownFrontMatter(source []byte) (int, bool) {
	if len(source) == 0 {
		return 0, false
	}
	firstStart, firstEnd, firstLineEnd := markdownLineBounds(source, 0)
	openingLine := source[firstStart:firstEnd]
	if bytes.HasPrefix(openingLine, []byte{0xef, 0xbb, 0xbf}) {
		openingLine = openingLine[3:]
	}
	opening := bytes.TrimRight(openingLine, " \t")
	closing := []byte(nil)
	switch string(opening) {
	case "---":
		closing = []byte("---")
	case "+++":
		closing = []byte("+++")
	default:
		return 0, false
	}
	for lineStart := firstLineEnd; lineStart < len(source); {
		_, lineEnd, nextLine := markdownLineBounds(source, lineStart)
		line := bytes.TrimRight(source[lineStart:lineEnd], " \t")
		if bytes.Equal(line, closing) || bytes.Equal(opening, []byte("---")) && bytes.Equal(line, []byte("...")) {
			return nextLine, false
		}
		if nextLine <= lineStart {
			break
		}
		lineStart = nextLine
	}
	return len(source), true
}

func markdownFormatATXHeading(line []byte, level int) ([]byte, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) {
		return nil, false
	}
	hashEnd := indent
	for hashEnd < len(line) && line[hashEnd] == '#' {
		hashEnd++
	}
	if hashEnd-indent != level || level < 1 || level > 6 {
		return nil, false
	}
	if hashEnd < len(line) && line[hashEnd] != ' ' && line[hashEnd] != '\t' {
		return nil, false
	}

	titleStart := hashEnd
	for titleStart < len(line) && (line[titleStart] == ' ' || line[titleStart] == '\t') {
		titleStart++
	}
	if titleStart == len(line) {
		return line[:hashEnd], true
	}

	contentEnd := len(line)
	for contentEnd > titleStart && (line[contentEnd-1] == ' ' || line[contentEnd-1] == '\t') {
		contentEnd--
	}
	closingStart := contentEnd
	for closingStart > titleStart && line[closingStart-1] == '#' {
		closingStart--
	}
	if closingStart < contentEnd && closingStart > titleStart && (line[closingStart-1] == ' ' || line[closingStart-1] == '\t') {
		closingSpace := closingStart - 1
		for closingSpace > titleStart && (line[closingSpace-1] == ' ' || line[closingSpace-1] == '\t') {
			closingSpace--
		}
		contentEnd = closingSpace
	}

	result := make([]byte, 0, len(line))
	result = append(result, line[:hashEnd]...)
	result = append(result, ' ')
	result = append(result, line[titleStart:contentEnd]...)
	if closingStart < len(line) && contentEnd < closingStart {
		result = append(result, ' ')
		result = append(result, line[closingStart:len(bytes.TrimRight(line, " \t"))]...)
	}
	return result, true
}

func markdownFindJSONFence(source []byte, infoOffset int) (markdownFence, bool) {
	openLineStart, openLineEnd, openNext := markdownLineBounds(source, infoOffset)
	if openNext == openLineEnd || openNext >= len(source) {
		return markdownFence{}, false
	}
	line := source[openLineStart:openLineEnd]
	indent, markerStart, marker, length, ok := markdownFenceOpening(line)
	if !ok {
		return markdownFence{}, false
	}
	for lineStart := openNext; lineStart < len(source); {
		currentLineStart, lineEnd, nextLine := markdownLineBounds(source, lineStart)
		line := source[currentLineStart:lineEnd]
		closeMarkerStart, closeMarkerEnd, matches := markdownFenceClosing(line, marker, length)
		if matches {
			return markdownFence{
				marker: marker, length: length, indent: indent,
				openStart: openLineStart + markerStart, openEnd: openLineStart + markerStart + length,
				openLineEnd:    openNext,
				closeLineStart: currentLineStart,
				closeStart:     currentLineStart + closeMarkerStart, closeEnd: currentLineStart + closeMarkerEnd, closeLineEnd: nextLine,
			}, true
		}
		if nextLine <= currentLineStart {
			break
		}
		lineStart = nextLine
	}
	return markdownFence{}, false
}

func markdownFenceOpening(line []byte) (indent, markerStart int, marker byte, length int, ok bool) {
	for markerStart < len(line) && line[markerStart] == ' ' {
		markerStart++
	}
	indent = markerStart
	if indent > 3 || markerStart >= len(line) || line[markerStart] != '`' && line[markerStart] != '~' {
		return 0, 0, 0, 0, false
	}
	marker = line[markerStart]
	end := markerStart
	for end < len(line) && line[end] == marker {
		end++
	}
	length = end - markerStart
	return indent, markerStart, marker, length, length >= 3
}

func markdownFenceClosing(line []byte, marker byte, minimum int) (int, int, bool) {
	markerStart := 0
	for markerStart < len(line) && line[markerStart] == ' ' {
		markerStart++
	}
	if markerStart > 3 || markerStart >= len(line) || line[markerStart] != marker {
		return 0, 0, false
	}
	markerEnd := markerStart
	for markerEnd < len(line) && line[markerEnd] == marker {
		markerEnd++
	}
	if markerEnd-markerStart < minimum {
		return 0, 0, false
	}
	for _, value := range line[markerEnd:] {
		if value != ' ' && value != '\t' {
			return 0, 0, false
		}
	}
	return markerStart, markerEnd, true
}

func markdownDeindent(source []byte, indent int) []byte {
	result := make([]byte, 0, len(source))
	for lineStart := 0; lineStart < len(source); {
		lineEnd := bytes.IndexByte(source[lineStart:], '\n')
		hasNewline := lineEnd >= 0
		if hasNewline {
			lineEnd += lineStart
		} else {
			lineEnd = len(source)
		}
		contentEnd := lineEnd
		if contentEnd > lineStart && source[contentEnd-1] == '\r' {
			contentEnd--
		}
		contentStart := lineStart
		for contentStart < contentEnd && contentStart-lineStart < indent && source[contentStart] == ' ' {
			contentStart++
		}
		result = append(result, source[contentStart:contentEnd]...)
		if hasNewline {
			result = append(result, '\n')
			lineStart = lineEnd + 1
		} else {
			lineStart = len(source)
		}
	}
	return result
}

func markdownIndentJSON(source string, indent int, newline string) []byte {
	normalized := strings.ReplaceAll(source, "\r\n", "\n")
	normalized = strings.TrimRight(normalized, "\n")
	if normalized == "" {
		return nil
	}
	prefix := strings.Repeat(" ", indent)
	lines := strings.Split(normalized, "\n")
	var result strings.Builder
	for index, line := range lines {
		if index > 0 {
			result.WriteString(newline)
		}
		if line != "" {
			result.WriteString(prefix)
		}
		result.WriteString(line)
	}
	result.WriteString(newline)
	return []byte(result.String())
}

func markdownSafeFenceLength(body []byte, marker byte, current int) int {
	required := current
	for lineStart := 0; lineStart < len(body); {
		lineEnd := bytes.IndexByte(body[lineStart:], '\n')
		if lineEnd >= 0 {
			lineEnd += lineStart
		} else {
			lineEnd = len(body)
		}
		contentEnd := lineEnd
		if contentEnd > lineStart && body[contentEnd-1] == '\r' {
			contentEnd--
		}
		line := body[lineStart:contentEnd]
		if _, markerEnd, closes := markdownFenceClosing(line, marker, current); closes {
			runLength := markerEnd
			for runLength > 0 && line[runLength-1] == marker {
				runLength--
			}
			candidate := markerEnd - runLength + 1
			if candidate > required {
				required = candidate
			}
		}
		if lineEnd == len(body) {
			break
		}
		lineStart = lineEnd + 1
	}
	return required
}

func markdownLineBounds(source []byte, offset int) (start, contentEnd, end int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(source) {
		offset = len(source)
	}
	start = offset
	for start > 0 && source[start-1] != '\n' {
		start--
	}
	contentEnd = offset
	for contentEnd < len(source) && source[contentEnd] != '\n' {
		contentEnd++
	}
	end = contentEnd
	if end < len(source) {
		end++
	}
	if contentEnd > start && source[contentEnd-1] == '\r' {
		contentEnd--
	}
	return start, contentEnd, end
}

func markdownLineEnding(source []byte, offset int) string {
	if offset >= 2 && offset <= len(source) && source[offset-1] == '\n' && source[offset-2] == '\r' {
		return "\r\n"
	}
	return "\n"
}
