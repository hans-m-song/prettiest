package lsp

import (
	"context"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const (
	maxMarkdownOutlineSymbols = 16384
	markdownSymbolString      = 15
	markdownHeadingLineAttr   = "prettiest-source-line"
)

type markdownOutlineHeading struct {
	level    int
	line     int
	endLine  int
	symbol   outlineSymbol
	children []*markdownOutlineHeading
}

type markdownSourceLine struct {
	start      int
	contentEnd int
}

func markdownOutline(ctx context.Context, source string) ([]outlineSymbol, error) {
	if ctx == nil {
		return nil, fmt.Errorf("the Markdown outline requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("the Markdown outline source exceeds 4 MiB")
	}

	sourceBytes := []byte(source)
	markdown := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithBlockParsers(
			util.Prioritized(markdownATXHeadingParser{delegate: parser.NewATXHeadingParser()}, 599),
		)),
	)
	document := markdown.Parser().Parse(text.NewReader(sourceBytes))
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	lines := markdownSourceLines(source)
	headings := make([]*markdownOutlineHeading, 0)
	err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if err := ctx.Err(); err != nil {
			return ast.WalkStop, err
		}
		heading, ok := node.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		line, ok := markdownHeadingLine(heading, lines)
		if !ok {
			return ast.WalkContinue, nil
		}
		if len(headings) >= maxMarkdownOutlineSymbols {
			return ast.WalkStop, fmt.Errorf("the Markdown outline exceeds %d symbols", maxMarkdownOutlineSymbols)
		}
		name := markdownHeadingText(heading, sourceBytes)
		name = strings.TrimSpace(strings.ReplaceAll(name, "\r", ""))
		item := &markdownOutlineHeading{
			level: heading.Level,
			line:  line,
			// This matches VS Code's section ranges: an outline entry ends at
			// the line before the next heading of the same or a higher level.
			endLine: len(lines) - 1,
			symbol:  outlineSymbol{Name: strings.Repeat("#", heading.Level) + " " + name, Kind: markdownSymbolString},
		}
		headings = append(headings, item)
		return ast.WalkSkipChildren, nil
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(headings) == 0 {
		return nil, nil
	}

	// Close the ranges for headings whose sections end at the next heading
	// with the same or a smaller level. The stack keeps this linear in the
	// number of headings, including documents with many sibling sections.
	active := make([]*markdownOutlineHeading, 0, 8)
	for _, heading := range headings {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for len(active) > 0 && heading.level <= active[len(active)-1].level {
			active[len(active)-1].endLine = heading.line - 1
			active = active[:len(active)-1]
		}
		active = append(active, heading)
	}

	roots := make([]*markdownOutlineHeading, 0, 8)
	active = active[:0]
	for _, heading := range headings {
		for len(active) > 0 && heading.level <= active[len(active)-1].level {
			active = active[:len(active)-1]
		}
		if len(active) == 0 {
			roots = append(roots, heading)
		} else {
			parent := active[len(active)-1]
			parent.children = append(parent.children, heading)
		}
		active = append(active, heading)
	}

	result := make([]outlineSymbol, 0, len(roots))
	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result = append(result, markdownOutlineSymbol(root, lines))
	}
	return result, nil
}

func markdownOutlineSymbol(heading *markdownOutlineHeading, lines []markdownSourceLine) outlineSymbol {
	span := outlineSpan{Start: lines[heading.line].start, End: lines[heading.endLine].contentEnd}
	heading.symbol.Range = span
	// VS Code's Markdown language service uses the section range for both
	// DocumentSymbol.range and selectionRange.
	heading.symbol.Selection = span
	if len(heading.children) > 0 {
		heading.symbol.Children = make([]outlineSymbol, 0, len(heading.children))
		for _, child := range heading.children {
			heading.symbol.Children = append(heading.symbol.Children, markdownOutlineSymbol(child, lines))
		}
	}
	return heading.symbol
}

func markdownSourceLines(source string) []markdownSourceLine {
	lines := make([]markdownSourceLine, 0, strings.Count(source, "\n")+1)
	start := 0
	for start < len(source) {
		newline := strings.IndexByte(source[start:], '\n')
		if newline < 0 {
			end := len(source)
			if end > start && source[end-1] == '\r' {
				end--
			}
			lines = append(lines, markdownSourceLine{start: start, contentEnd: end})
			return lines
		}
		end := start + newline
		contentEnd := end
		if contentEnd > start && source[contentEnd-1] == '\r' {
			contentEnd--
		}
		lines = append(lines, markdownSourceLine{start: start, contentEnd: contentEnd})
		start = end + 1
	}
	// Text documents expose a final empty line when the source ends in LF.
	if len(source) == 0 || source[len(source)-1] == '\n' {
		lines = append(lines, markdownSourceLine{start: len(source), contentEnd: len(source)})
	}
	return lines
}

func markdownLineAt(lines []markdownSourceLine, offset int) int {
	index := sort.Search(len(lines), func(i int) bool {
		return lines[i].start > offset
	})
	if index > 0 {
		return index - 1
	}
	return -1
}

func markdownHeadingLine(heading *ast.Heading, lines []markdownSourceLine) (int, bool) {
	if line, ok := heading.AttributeString(markdownHeadingLineAttr); ok {
		index, valid := line.(int)
		if valid && index >= 0 && index < len(lines) {
			return index, true
		}
	}
	if heading.Lines().Len() > 0 {
		line := markdownLineAt(lines, heading.Lines().At(0).Start)
		return line, line >= 0
	}
	return 0, false
}

func markdownHeadingText(heading *ast.Heading, source []byte) string {
	var result strings.Builder
	for child := heading.FirstChild(); child != nil; child = child.NextSibling() {
		appendMarkdownHeadingText(&result, child, source)
	}
	return result.String()
}

func appendMarkdownHeadingText(result *strings.Builder, node ast.Node, source []byte) {
	switch current := node.(type) {
	case *ast.RawHTML:
		return
	case *ast.Text:
		value := current.Value(source)
		if !current.IsRaw() {
			value = util.UnescapePunctuations(value)
			value = []byte(html.UnescapeString(string(value)))
		}
		result.Write(value)
		if current.SoftLineBreak() {
			result.WriteByte('\n')
		}
	case *ast.String:
		result.WriteString(html.UnescapeString(string(current.Value)))
	case *ast.AutoLink:
		result.WriteString(html.UnescapeString(string(current.Label(source))))
	default:
		for child := node.FirstChild(); child != nil; child = child.NextSibling() {
			appendMarkdownHeadingText(result, child, source)
		}
	}
}

// markdownATXHeadingParser delegates the actual grammar to Goldmark while
// retaining the physical source line for headings whose text has no segment.
type markdownATXHeadingParser struct {
	delegate parser.BlockParser
}

func (p markdownATXHeadingParser) Trigger() []byte {
	return p.delegate.Trigger()
}

func (p markdownATXHeadingParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.Position()
	node, state := p.delegate.Open(parent, reader, pc)
	if heading, ok := node.(*ast.Heading); ok {
		heading.SetAttributeString(markdownHeadingLineAttr, line)
	}
	return node, state
}

func (p markdownATXHeadingParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	return p.delegate.Continue(node, reader, pc)
}

func (p markdownATXHeadingParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {
	p.delegate.Close(node, reader, pc)
}

func (p markdownATXHeadingParser) CanInterruptParagraph() bool {
	return p.delegate.CanInterruptParagraph()
}

func (p markdownATXHeadingParser) CanAcceptIndentedLine() bool {
	return p.delegate.CanAcceptIndentedLine()
}
