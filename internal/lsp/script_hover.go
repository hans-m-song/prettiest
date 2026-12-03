package lsp

import (
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/javascript"
	"github.com/odvcencio/gotreesitter/grammars/typescript"
)

// Build a declaration preview from its header. Attaching JSDoc requires a
// directly preceding comment so documentation cannot leak across declarations.
func (r *navigationWork) scriptHover(bindings *documentBindings) (any, error) {
	origin, target, ok := bindings.lookup(r.offset)
	if !ok {
		return nil, nil
	}
	grammar := javascript.Language()
	if r.snapshot.LanguageID() == "typescript" {
		grammar = typescript.Language()
	}
	src := r.snapshot.Text()
	tree, err := documentSyntaxTree(r.ctx, src, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	name := tree.RootNode().NamedDescendantForByteRange(uint32(target.Start), uint32(target.End))
	if name == nil {
		return nil, nil
	}
	decl := name.Parent()
	if decl == nil {
		return nil, nil
	}
	var header, doc string
	switch decl.Type(grammar) {
	case "function_declaration", "function_expression", "generator_function_declaration", "generator_function", "class_declaration", "abstract_class_declaration", "interface_declaration", "enum_declaration":
		end := decl.EndByte()
		if body := decl.ChildByFieldName("body", grammar); body != nil {
			end = body.StartByte()
		}
		header = strings.TrimSpace(src[decl.StartByte():end])
		doc = scriptDocComment(src, decl, grammar)
	case "variable_declarator":
		header = src[decl.StartByte():decl.EndByte()]
		if parent := decl.Parent(); parent != nil && parent.ChildCount() > 0 {
			kw := parent.Child(0).Type(grammar)
			if kw == "const" || kw == "let" || kw == "var" {
				header = kw + " " + boundedHoverPreview(header)
				if parent.NamedChildCount() == 1 {
					doc = scriptDocComment(src, parent, grammar)
				}
			}
		}
	case "type_alias_declaration":
		header = src[decl.StartByte():decl.EndByte()]
		doc = scriptDocComment(src, decl, grammar)
	case "required_parameter", "optional_parameter", "type_parameter":
		header = src[decl.StartByte():decl.EndByte()]
	default:
		header = src[target.Start:target.End]
	}
	header = boundedHoverPreview(header)
	if doc != "" {
		header += "\n\n" + doc
	}
	where, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return map[string]any{"range": where, "contents": completionMarkup{Kind: "plaintext", Value: header}}, r.ctx.Err()
}

func scriptDocComment(src string, decl *ts.Node, g *ts.Language) string {
	if parent := decl.Parent(); parent != nil && parent.Type(g) == "export_statement" {
		decl = parent
	}
	comment := decl.PrevSibling()
	if comment == nil || comment.Type(g) != "comment" {
		return ""
	}
	raw := src[comment.StartByte():comment.EndByte()]
	if len(raw) < 5 || !strings.HasPrefix(raw, "/**") || !strings.HasSuffix(raw, "*/") {
		return ""
	}
	body := boundedHoverPreview(raw[3 : len(raw)-2])
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "*"))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
