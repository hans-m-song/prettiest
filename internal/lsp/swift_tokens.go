package lsp

import "github.com/odvcencio/gotreesitter/grammars/swift"

// Look up a target's role in the parsed declaration. This information is
// request-local and is discarded with the syntax tree.
func (r *navigationWork) swiftTokens(bindings *documentBindings) (any, error) {
	g := swift.Language()
	tree, err := documentSyntaxTree(r.ctx, r.snapshot.Text(), g)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	local := *bindings
	for i, row := range bindings.entries {
		if i%256 == 0 {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
		}
		if row.originStart != row.targetStart {
			continue
		}
		n := tree.RootNode().NamedDescendantForByteRange(uint32(row.targetStart), uint32(row.targetEnd))
		kind := tokenVariable
		if n != nil && n.Parent() != nil {
			parent := n.Parent()
			switch parent.Type(g) {
			case "function_declaration", "protocol_function_declaration":
				kind = tokenFunction
			case "parameter", "lambda_parameter":
				kind = tokenParameter
			case "type_parameter":
				kind = 3
			case "protocol_declaration":
				kind = 4
			case "typealias_declaration":
				kind = 2
			case "class_declaration":
				kind = tokenClass
				if k := parent.ChildByFieldName("declaration_kind", g); k != nil {
					switch k.Type(g) {
					case "struct":
						kind = 5
					case "enum":
						kind = 13
					}
				}
			}
		}
		if kind != tokenVariable {
			local.classes = append(local.classes, bindingClass{row.targetStart, uint8(kind)})
		}
	}
	return r.bindingTokens(&local)
}
