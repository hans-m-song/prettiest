package terraformnav

import (
	"net/url"
	"slices"
	"strings"
)

type ExpressionSuggestionKind uint8

const (
	ExpressionFunction ExpressionSuggestionKind = iota + 1
	ExpressionConstant
	ExpressionType
	ExpressionKeyword
)

// ExpressionSuggestion contains the display and insertion details for one
// built-in expression or type constraint completion.
type ExpressionSuggestion struct {
	Label         string
	Detail        string
	Documentation string
	PlainText     string
	Snippet       string
	Kind          ExpressionSuggestionKind
	Call          bool
}

func (site CompletionSite) ExpressionSuggestions() []ExpressionSuggestion {
	var suggestions []ExpressionSuggestion
	if site.FunctionCompletions() {
		for _, function := range terraformBuiltinFunctions {
			name := function.name
			if site.functionNamespace == "core::" {
				var ok bool
				name, ok = strings.CutPrefix(name, "core::")
				if !ok {
					continue
				}
			} else if strings.HasPrefix(name, "core::") {
				continue
			}
			if !strings.HasPrefix(name, site.prefix) {
				continue
			}
			documentationName, _ := strings.CutPrefix(name, "core::")
			documentation := "https://developer.hashicorp.com/terraform/language/functions/" + url.PathEscape(documentationName)
			suggestions = append(suggestions, ExpressionSuggestion{
				Label: name, Detail: function.signature,
				Documentation: "[Terraform function documentation](" + documentation + ")",
				PlainText:     name + "()", Snippet: name + "($0)",
				Kind: ExpressionFunction, Call: true,
			})
		}
	}
	if site.LiteralCompletions() {
		values := []string{"false", "null", "true"}
		if site.BooleanLiteralsOnly() {
			values = []string{"false", "true"}
		}
		for _, value := range values {
			if !strings.HasPrefix(value, site.prefix) {
				continue
			}
			detail := "Boolean literal"
			if value == "null" {
				detail = "Null literal"
			}
			suggestions = append(suggestions, ExpressionSuggestion{
				Label: value, Detail: detail, PlainText: value,
				Kind: ExpressionConstant,
			})
		}
	}
	slices.SortFunc(suggestions, func(a, b ExpressionSuggestion) int {
		return strings.Compare(a.Label, b.Label)
	})
	return suggestions
}

func (site CompletionSite) TypeSuggestions() []ExpressionSuggestion {
	if !site.TypeCompletions() {
		return nil
	}
	type typeConstructor struct {
		name      string
		call      bool
		plainText string
		snippet   string
	}
	constructors := []typeConstructor{
		{name: "any"},
		{name: "bool"},
		{name: "list", call: true, plainText: "list()", snippet: "list($0)"},
		{name: "map", call: true, plainText: "map()", snippet: "map($0)"},
		{name: "number"},
		{name: "object", call: true, plainText: "object({})", snippet: "object({$0})"},
		{name: "set", call: true, plainText: "set()", snippet: "set($0)"},
		{name: "string"},
		{name: "tuple", call: true, plainText: "tuple([])", snippet: "tuple([$0])"},
	}
	if site.OptionalTypeCompletions() {
		constructors = append(constructors, typeConstructor{
			name: "optional", call: true, plainText: "optional()", snippet: "optional($0)",
		})
	}
	suggestions := make([]ExpressionSuggestion, 0, len(constructors))
	for _, constructor := range constructors {
		if !strings.HasPrefix(constructor.name, site.prefix) {
			continue
		}
		suggestion := ExpressionSuggestion{
			Label: constructor.name, Detail: "Terraform type constraint",
			Documentation: "[Terraform type constraints](https://developer.hashicorp.com/terraform/language/expressions/type-constraints)",
			PlainText:     constructor.name, Kind: ExpressionType,
		}
		if constructor.call {
			suggestion.Call = true
			suggestion.PlainText = constructor.plainText
			suggestion.Snippet = constructor.snippet
		}
		suggestions = append(suggestions, suggestion)
	}
	slices.SortFunc(suggestions, func(a, b ExpressionSuggestion) int {
		return strings.Compare(a.Label, b.Label)
	})
	return suggestions
}
