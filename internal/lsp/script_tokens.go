package lsp

import (
	ts "github.com/odvcencio/gotreesitter"
	"sort"
)

func scriptTokenClass(name *ts.Node, grammar *ts.Language) uint8 {
	parent := name.Parent()
	if parent == nil {
		return tokenVariable
	}
	switch parent.Type(grammar) {
	case "function_declaration", "function_expression", "generator_function", "generator_function_declaration":
		return tokenFunction
	case "class_declaration", "abstract_class_declaration", "class_expression":
		return tokenClass
	case "type_alias_declaration":
		return 2 // type
	case "interface_declaration":
		return 4 // interface
	case "type_parameter":
		return 3 // typeParameter
	case "enum_declaration":
		return 13 // enum
	case "internal_module":
		return 1 // namespace
	case "formal_parameters", "required_parameter", "optional_parameter", "rest_parameter":
		return tokenParameter
	}
	return tokenVariable
}

func scriptTokenClasses(declarations []scriptBindingDeclaration) []bindingClass {
	var classes []bindingClass
	for _, d := range declarations {
		if d.tokenKind != tokenVariable {
			classes = append(classes, bindingClass{int32(d.span.Start), d.tokenKind})
		}
	}
	sort.Slice(classes, func(i, j int) bool { return classes[i].start < classes[j].start })
	return classes
}
