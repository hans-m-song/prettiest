package lsp

import (
	"context"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/css"
	"github.com/odvcencio/gotreesitter/grammars/swift"
	"github.com/odvcencio/gotreesitter/grammars/yaml"
)

func yamlDeclaration(node *ts.Node, g *ts.Language) (*ts.Node, int) {
	switch node.Type(g) {
	case "block_mapping_pair", "flow_pair":
		key := node.ChildByFieldName("key", g)
		// Collection-valued keys may span the entire mapping and make poor labels.
		if key == nil || key.StartPoint().Row != key.EndPoint().Row {
			return nil, 0
		}
		return key, 20 // Key
	}
	return nil, 0
}

func cssDeclaration(node *ts.Node, g *ts.Language) (*ts.Node, int) {
	switch node.Type(g) {
	case "rule_set":
		return node.NamedChild(0), 5
	case "keyframes_statement":
		for i := 0; i < node.ChildCount(); i++ {
			child := node.Child(i)
			if child.Type(g) == "keyframes_name" {
				return child, 12
			}
		}
	}
	return nil, 0
}

func swiftDeclaration(node *ts.Node, g *ts.Language) (*ts.Node, int) {
	kind := 0
	switch node.Type(g) {
	case "class_declaration":
		kind = symbolClass
		if k := node.ChildByFieldName("declaration_kind", g); k != nil {
			switch k.Type(g) {
			case "struct":
				kind = symbolStruct
			case "enum":
				kind = 10
			case "extension":
				kind = 2
			}
		}
	case "function_declaration", "protocol_function_declaration":
		kind = symbolFunction
		if parent := node.Parent(); parent != nil {
			switch parent.Type(g) {
			case "class_body", "enum_class_body", "protocol_body":
				kind = symbolMethod
			}
		}
	case "typealias_declaration", "associatedtype_declaration":
		kind = 26
	case "protocol_declaration":
		kind = symbolInterface
	case "enum_entry":
		kind = 22
	case "property_declaration", "protocol_property_declaration":
		kind = 7
	default:
		return nil, 0
	}
	return node.ChildByFieldName("name", g), kind
}

func configOutline(ctx context.Context, source, language string) ([]outlineSymbol, error) {
	switch language {
	case "swift":
		return syntaxOutline(ctx, source, swift.Language(), swiftDeclaration)
	case "css":
		return syntaxOutline(ctx, source, css.Language(), cssDeclaration)
	case "toml":
		return tomlOutline(ctx, source)
	default:
		return syntaxOutline(ctx, source, yaml.Language(), yamlDeclaration)
	}
}
