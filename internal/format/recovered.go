package format

import (
	"context"

	"github.com/odvcencio/gotreesitter"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

// Keep malformed source intact and locate the first concrete recovery node.
func recoveredSource(ctx context.Context, source string, root *gotreesitter.Node, language *gotreesitter.Language, name string) (*Result, error) {
	at := root
	code, message := "syntax-error", name+" parser recovery was incomplete"
	stack := []*gotreesitter.Node{root}
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == nil {
			continue
		}
		if n.IsMissing() || n.IsError() {
			at = n
			message = "unrecognized " + name + " syntax"
			if n.IsMissing() {
				code, message = "missing-syntax", "missing "+n.Type(language)
			}
			break
		}
		for i := n.ChildCount() - 1; i >= 0; i-- {
			stack = append(stack, n.Child(i))
		}
	}
	start, end := at.StartPoint(), at.EndPoint()
	return &Result{Text: source, Diagnostics: []parse.Diagnostic{{
		Code: code, Message: message, StartByte: int(at.StartByte()), EndByte: int(at.EndByte()),
		StartPoint: syntax.Point{Row: int(start.Row), Column: int(start.Column)},
		EndPoint:   syntax.Point{Row: int(end.Row), Column: int(end.Column)},
	}}}, nil
}
