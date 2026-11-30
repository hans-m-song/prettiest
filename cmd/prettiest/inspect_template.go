package main

import (
	"context"
	"fmt"
	"strings"
	tmpl "text/template/parse"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

// The standard parser validates control flow and pipelines without evaluating
// functions. Retain literal/action spans independently of its whitespace trims.
func inspectGoTemplate(ctx context.Context, source string) (inspectionResult, error) {
	if err := ctx.Err(); err != nil {
		return inspectionResult{}, err
	}
	nodes := []syntax.Node{{Type: "template", Named: true, EndByte: len(source)}}
	offset := 0
	point := syntax.Point{}
	for offset < len(source) {
		if err := ctx.Err(); err != nil {
			return inspectionResult{}, err
		}
		if len(nodes) >= 250_000 {
			return inspectionResult{}, fmt.Errorf("template inspection exceeds node limit")
		}
		start := offset
		startPoint := point
		kind := "text"
		if strings.HasPrefix(source[offset:], "{{") {
			kind = "action"
			var comment bool
			offset, comment = templateActionEnd(source, offset)
			if comment {
				kind = "comment"
			}
		} else if next := strings.Index(source[offset:], "{{"); next >= 0 {
			offset += next
		} else {
			offset = len(source)
		}
		for i := start; i < offset; i++ {
			if i&8191 == 0 && ctx.Err() != nil {
				return inspectionResult{}, ctx.Err()
			}
			if source[i] == '\n' {
				point.Row++
				point.Column = 0
			} else {
				point.Column++
			}
		}
		nodes[0].Children = append(nodes[0].Children, syntax.Child{Node: len(nodes)})
		nodes = append(nodes, syntax.Node{Type: kind, Named: true, StartByte: start, EndByte: offset, StartPoint: startPoint, EndPoint: point})
	}
	p := tmpl.New("source")
	p.Mode = tmpl.ParseComments | tmpl.SkipFuncCheck
	_, parseErr := p.Parse(source, "{{", "}}", map[string]*tmpl.Tree{})
	if err := ctx.Err(); err != nil {
		return inspectionResult{}, err
	}
	nodes[0].EndPoint = point
	var diagnostics []parse.Diagnostic
	if parseErr != nil {
		nodes[0].HasError = true
		diagnostics = []parse.Diagnostic{{Code: "template-syntax", Message: parseErr.Error(), EndByte: len(source), EndPoint: point}}
	}
	tree, err := syntax.TakeTree(source, nodes, 0)
	return inspectionResult{tree: tree, diagnostics: diagnostics}, err
}

func templateActionEnd(source string, start int) (int, bool) {
	pos := start + 2
	// The Go template lexer accepts a left trim marker only when the dash
	// precedes whitespace. Comments must immediately follow the delimiter.
	if pos+1 < len(source) && source[pos] == '-' && strings.ContainsRune(" \t\r\n", rune(source[pos+1])) {
		pos += 2
	}
	comment := strings.HasPrefix(source[pos:], "/*")
	if comment {
		close := strings.Index(source[pos+2:], "*/")
		if close < 0 {
			return len(source), true
		}
		pos += close + 4
	}
	var quote byte
	for pos < len(source) {
		c := source[pos]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else if c == '\\' && quote != '`' && pos+1 < len(source) {
				pos++
			}
		} else if c == '"' || c == '\'' || c == '`' {
			quote = c
		} else if strings.HasPrefix(source[pos:], "}}") {
			return pos + 2, comment
		}
		pos++
	}
	return len(source), comment
}
