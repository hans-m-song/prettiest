package lsp

import (
	"context"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/javascript"
	"github.com/odvcencio/gotreesitter/grammars/typescript"
)

// scriptOutline extracts named declarations from the open syntax tree. Expressions
// have no standalone outline entry, but can contain named local declarations.
func scriptOutline(ctx context.Context, source, id string) ([]outlineSymbol, error) {
	grammar := javascript.Language()
	if id == "typescript" {
		grammar = typescript.Language()
	}
	return syntaxOutline(ctx, source, grammar, scriptDeclaration)
}

func scriptDeclaration(node *ts.Node, grammar *ts.Language) (*ts.Node, int) {
	kind := scriptSymbolKind(node, grammar)
	if kind == 0 {
		return nil, 0
	}
	name := node.ChildByFieldName("name", grammar)
	if name == nil && node.Type(grammar) == "field_definition" {
		name = node.ChildByFieldName("property", grammar)
	}
	if name != nil && (name.Type(grammar) == "object_pattern" || name.Type(grammar) == "array_pattern") {
		return nil, pruneOutlineBranch
	}
	if name != nil && kind == symbolMethod && node.ChildCount() > 0 && (node.Child(0).Type(grammar) == "get" || node.Child(0).Type(grammar) == "set") {
		kind = 7
	}
	return name, kind
}

func scriptSymbolKind(node *ts.Node, grammar *ts.Language) int {
	switch node.Type(grammar) {
	case "function_declaration", "generator_function_declaration", "function_signature":
		return symbolFunction
	case "class_declaration", "abstract_class_declaration":
		return symbolClass
	case "interface_declaration":
		return symbolInterface
	case "type_alias_declaration":
		return symbolVariable // VS Code maps TypeScript type aliases to Variable.
	case "enum_declaration":
		return 10
	case "internal_module":
		return 2
	case "method_definition", "method_signature", "abstract_method_signature":
		return symbolMethod
	case "public_field_definition", "field_definition", "property_signature":
		return 7
	case "variable_declarator":
		return symbolVariable
	}
	return 0
}
