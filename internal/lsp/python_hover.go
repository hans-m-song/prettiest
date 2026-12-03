package lsp

import (
	"strings"
	"unicode/utf8"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/python"
)

// Describe the declaration selected by the lexical index, including a literal
// function/class docstring. Display source spelling without evaluating Python.
func (r *navigationWork) pythonHover(bindings *documentBindings) (any, error) {
	origin, target, ok := bindings.lookup(r.offset)
	if !ok {
		return nil, nil
	}
	src := r.snapshot.Text()
	grammar := python.Language()
	tree, err := documentSyntaxTree(r.ctx, src, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	id := tree.RootNode().NamedDescendantForByteRange(uint32(target.Start), uint32(target.End))
	if id == nil || id.Parent() == nil {
		return nil, nil
	}
	parent := id.Parent()
	preview := src[target.Start:target.End]
	switch parent.Type(grammar) {
	case "function_definition", "class_definition":
		name := parent.ChildByFieldName("name", grammar)
		if name == nil || int(name.StartByte()) != target.Start {
			break
		}
		for i := 0; i < parent.ChildCount(); i++ {
			child := parent.Child(i)
			if child.Type(grammar) == ":" {
				preview = src[parent.StartByte():child.EndByte()]
				break
			}
		}
		if doc := pythonDocstring(src, parent.ChildByFieldName("body", grammar), grammar); doc != "" {
			preview = boundedPythonPreview(preview) + "\n\n" + boundedPythonPreview(doc)
		}
	case "typed_parameter", "typed_default_parameter", "default_parameter", "assignment":
		preview = src[parent.StartByte():parent.EndByte()]
	}
	span, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return map[string]any{"contents": completionMarkup{Kind: "plaintext", Value: boundedPythonPreview(preview)}, "range": span}, nil
}

func boundedPythonPreview(s string) string {
	if len(s) <= 4096 {
		return s
	}
	n := 4096
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func pythonDocstring(src string, body *ts.Node, grammar *ts.Language) string {
	if body == nil {
		return ""
	}
	for i := 0; i < body.NamedChildCount(); i++ {
		stmt := body.NamedChild(i)
		if stmt.Type(grammar) == "comment" {
			continue
		}
		str := stmt
		if stmt.Type(grammar) == "expression_statement" && stmt.NamedChildCount() == 1 {
			str = stmt.NamedChild(0)
		}
		if str.Type(grammar) != "string" || str.HasErrorOrMissing() {
			return ""
		}
		raw := src[str.StartByte():str.EndByte()]
		if len(raw) > 0 && strings.ContainsRune("rRuU", rune(raw[0])) {
			raw = raw[1:]
		}
		for _, quote := range []string{"\"\"\"", "'''", "\"", "'"} {
			if len(raw) >= 2*len(quote) && strings.HasPrefix(raw, quote) && strings.HasSuffix(raw, quote) {
				return strings.TrimSpace(raw[len(quote) : len(raw)-len(quote)])
			}
		}
		return ""
	}
	return ""
}
