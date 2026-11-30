package terraformnav

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

const (
	ExpressionReference ExpressionSuggestionKind = ExpressionKeyword + 1
	ExpressionSnippet   ExpressionSuggestionKind = ExpressionReference + 1
)

type builtinReferenceContext struct {
	forEach   bool
	count     bool
	inForEach bool
	inCount   bool
	terraform bool
}

// BuiltinReferences returns Terraform's built-in objects and context-specific
// iteration objects for ordinary configuration expressions.
func (site CompletionSite) BuiltinReferences(ctx context.Context, file, source string, offset int) []ExpressionSuggestion {
	if filepath.Ext(file) != ".tf" || len(source) > maxFileBytes || offset < 0 || offset > len(source) ||
		site.functionNamespace != "" || site.referenceOnly || site.TypeCompletions() {
		return nil
	}

	var suggestions []ExpressionSuggestion
	add := func(label, detail, documentation, plainText string, kind ExpressionSuggestionKind) {
		if !strings.HasPrefix(label, site.prefix) {
			return
		}
		suggestions = append(suggestions, ExpressionSuggestion{
			Label: label, Detail: detail, Documentation: documentation,
			PlainText: plainText, Kind: kind,
		})
	}

	if site.mode == addressCompletion && site.expression {
		if site.qualifier == "" {
			addNamespace := func(label, detail, documentation string) {
				plainText := label + "."
				if site.followedByDot {
					plainText = label
				}
				add(label, detail, documentation, plainText, ExpressionReference)
			}
			addNamespace("path", "Path information", "[Terraform path references](https://developer.hashicorp.com/terraform/language/expressions/references#filesystem-and-workspace-info)")
			addNamespace("terraform", "Terraform information", "[Terraform references](https://developer.hashicorp.com/terraform/language/expressions/references#filesystem-and-workspace-info)")

			needsIterationContext := site.prefix == "" || strings.HasPrefix("each", site.prefix) || strings.HasPrefix("count", site.prefix)
			if needsIterationContext {
				context := builtinReferenceContextFromTokens(site.tokens, source, offset)
				if !context.terraform && !(context.forEach && context.count) {
					if context.forEach && !context.inForEach {
						addNamespace("each", "Current for_each instance", "[Terraform for_each references](https://developer.hashicorp.com/terraform/language/meta-arguments/for_each)")
					}
					if context.count && !context.inCount {
						addNamespace("count", "Current count instance", "[Terraform count references](https://developer.hashicorp.com/terraform/language/meta-arguments/count)")
					}
				}
			}
		} else {
			var members []struct {
				name, detail, documentation string
			}
			switch site.qualifier {
			case "path.":
				members = []struct {
					name, detail, documentation string
				}{
					{"cwd", "Current working directory", "[Terraform path references](https://developer.hashicorp.com/terraform/language/expressions/references#filesystem-and-workspace-info)"},
					{"module", "Current module directory", "[Terraform path references](https://developer.hashicorp.com/terraform/language/expressions/references#filesystem-and-workspace-info)"},
					{"root", "Root module directory", "[Terraform path references](https://developer.hashicorp.com/terraform/language/expressions/references#filesystem-and-workspace-info)"},
				}
			case "terraform.":
				members = []struct {
					name, detail, documentation string
				}{
					{"workspace", "Selected workspace name", "[Terraform workspace reference](https://developer.hashicorp.com/terraform/language/expressions/references#filesystem-and-workspace-info)"},
				}
			case "each.":
				context := builtinReferenceContextFromTokens(site.tokens, source, offset)
				if context.forEach && !context.inForEach && !(context.forEach && context.count) && !context.terraform {
					members = []struct {
						name, detail, documentation string
					}{
						{"key", "Map key or set member", "[Terraform for_each references](https://developer.hashicorp.com/terraform/language/meta-arguments/for_each)"},
						{"value", "Map value, or set member", "[Terraform for_each references](https://developer.hashicorp.com/terraform/language/meta-arguments/for_each)"},
					}
				}
			case "count.":
				context := builtinReferenceContextFromTokens(site.tokens, source, offset)
				if context.count && !context.inCount && !(context.forEach && context.count) && !context.terraform {
					members = []struct {
						name, detail, documentation string
					}{
						{"index", "Zero-based instance number", "[Terraform count references](https://developer.hashicorp.com/terraform/language/meta-arguments/count)"},
					}
				}
			}
			for _, member := range members {
				add(member.name, member.detail, member.documentation, member.name, ExpressionReference)
			}
		}
	}

	if opener, tokens, index, ok := collectionOpenerAt(source, offset, site); ok {
		context, _ := completionContext(ctx, tokens[:index], source, false)
		if context.mode == addressCompletion && context.expression && !context.referenceOnly && !context.typeExpression {
			if scope := builtinReferenceContextFromTokens(tokens, source, offset); !scope.terraform {
				suggestion := forExpressionSuggestion(opener)
				if suggestion.Label != "" {
					suggestions = append(suggestions, suggestion)
				}
			}
		}
	}

	slices.SortFunc(suggestions, func(a, b ExpressionSuggestion) int {
		return strings.Compare(a.Label, b.Label)
	})
	return suggestions
}

func forExpressionSuggestion(opener hclsyntax.TokenType) ExpressionSuggestion {
	switch opener {
	case hclsyntax.TokenOBrack:
		return ExpressionSuggestion{
			Label: "for … in … : …", Detail: "Terraform list comprehension",
			PlainText: "for item in var.items : item",
			Snippet:   "for ${1:item} in ${2:var.items} : ${3:item}$0",
			Kind:      ExpressionSnippet,
		}
	case hclsyntax.TokenOBrace:
		return ExpressionSuggestion{
			Label: "for … in … : … => …", Detail: "Terraform object comprehension",
			PlainText: "for key, value in var.map : key => value",
			Snippet:   "for ${1:key}, ${2:value} in ${3:var.map} : ${4:key} => ${5:value}$0",
			Kind:      ExpressionSnippet,
		}
	default:
		return ExpressionSuggestion{}
	}
}

func collectionOpenerAt(source string, offset int, site CompletionSite) (hclsyntax.TokenType, hclsyntax.Tokens, int, bool) {
	if site.qualifier != "" || site.followedByDot || site.prefix != "" && !strings.HasPrefix("for", site.prefix) {
		return 0, nil, 0, false
	}
	before := strings.TrimRight(source[:site.Span.Start], " \t\r\n")
	if !strings.HasSuffix(before, "[") && !strings.HasSuffix(before, "{") {
		return 0, nil, 0, false
	}
	tokens := site.tokens
	current := -1
	for i, token := range tokens {
		if token.Type == hclsyntax.TokenIdent && token.Range.Start.Byte == site.Span.Start && token.Range.End.Byte == site.Span.End {
			current = i
			break
		}
	}
	previous := current - 1
	if current == -1 {
		if site.prefix != "" || site.Span.Start != offset {
			return 0, nil, 0, false
		}
		for i, token := range tokens {
			if token.Range.End.Byte <= offset && token.Type != hclsyntax.TokenEOF {
				previous = i
			}
		}
	}
	for previous >= 0 && tokens[previous].Type == hclsyntax.TokenNewline {
		previous--
	}
	if previous < 0 || tokens[previous].Type != hclsyntax.TokenOBrack && tokens[previous].Type != hclsyntax.TokenOBrace {
		return 0, nil, 0, false
	}
	end := offset
	if current >= 0 {
		end = tokens[current].Range.Start.Byte
	}
	if strings.TrimSpace(source[tokens[previous].Range.End.Byte:end]) != "" {
		return 0, nil, 0, false
	}
	if site.prefix != "" && !strings.HasPrefix("for", site.prefix) {
		return 0, nil, 0, false
	}
	return tokens[previous].Type, tokens, previous, true
}

func builtinReferenceContextFromTokens(tokens hclsyntax.Tokens, source string, offset int) builtinReferenceContext {
	depth := 0
	for i, token := range tokens {
		if token.Type == hclsyntax.TokenOBrace {
			if depth == 0 {
				kind, labels, ok := completionBlockHeader(tokens, i)
				if ok && completionBlockLabelsMatch(kind, labels) {
					close := matchingCompletionBrace(tokens, i)
					if token.Range.End.Byte <= offset && (close < 0 || offset < tokens[close].Range.Start.Byte) {
						if kind == "terraform" {
							return builtinReferenceContext{terraform: true}
						}
						return builtinBlockMetaArguments(tokens, source, i, close, offset, kind)
					}
				}
			}
			depth++
		} else if token.Type == hclsyntax.TokenCBrace && depth > 0 {
			depth--
		}
	}
	return builtinReferenceContext{}
}

func completionBlockLabelsMatch(kind string, labels int) bool {
	for _, block := range coreFields()[""] {
		if block.name == kind && block.block {
			return labels == len(strings.Fields(block.labels))
		}
	}
	return false
}

func completionBlockHeader(tokens hclsyntax.Tokens, open int) (string, int, bool) {
	i := open - 1
	for i >= 0 && tokens[i].Type == hclsyntax.TokenNewline {
		i--
	}
	labels := 0
	for i >= 0 && tokens[i].Type == hclsyntax.TokenCQuote {
		start := quotedLabelStart(tokens, i)
		if start < 0 {
			return "", 0, false
		}
		labels++
		i = start - 1
		for i >= 0 && tokens[i].Type == hclsyntax.TokenNewline {
			i--
		}
	}
	if i < 0 || tokens[i].Type != hclsyntax.TokenIdent {
		return "", 0, false
	}
	return string(tokens[i].Bytes), labels, true
}

func quotedLabelStart(tokens hclsyntax.Tokens, end int) int {
	for i := end - 1; i >= 0; i-- {
		switch tokens[i].Type {
		case hclsyntax.TokenOQuote:
			for j := i + 1; j < end; j++ {
				if tokens[j].Type != hclsyntax.TokenQuotedLit {
					return -1
				}
			}
			return i
		case hclsyntax.TokenQuotedLit:
		default:
			return -1
		}
	}
	return -1
}

func matchingCompletionBrace(tokens hclsyntax.Tokens, open int) int {
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch tokens[i].Type {
		case hclsyntax.TokenOBrace:
			depth++
		case hclsyntax.TokenCBrace:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func builtinBlockMetaArguments(tokens hclsyntax.Tokens, source string, open, close, offset int, kind string) builtinReferenceContext {
	context := builtinReferenceContext{}
	fields := coreFields()[kind]
	supports := func(name string) bool {
		for _, field := range fields {
			if field.name == name {
				return true
			}
		}
		return false
	}
	end := len(tokens)
	if close >= 0 {
		end = close
	}
	braceDepth, bracketDepth, parenDepth := 0, 0, 0
	quoteDepth, templateDepth, heredocDepth := 0, 0, 0
	active, activeStart := "", 0
	finishAttribute := func(endByte int) {
		if active != "" && offset >= activeStart && offset < endByte {
			switch active {
			case "for_each":
				context.inForEach = true
			case "count":
				context.inCount = true
			}
		}
		active, activeStart = "", 0
	}

	for i := open + 1; i < end; i++ {
		token := tokens[i]
		direct := braceDepth == 0 && bracketDepth == 0 && parenDepth == 0 && quoteDepth == 0 && templateDepth == 0 && heredocDepth == 0
		if direct && token.Type == hclsyntax.TokenNewline {
			finishAttribute(token.Range.Start.Byte)
			continue
		}
		if direct && token.Type == hclsyntax.TokenComment && len(token.Bytes) > 0 && token.Bytes[len(token.Bytes)-1] == '\n' {
			finishAttribute(token.Range.End.Byte)
			continue
		}
		if direct && token.Type == hclsyntax.TokenIdent && i+1 < end && tokens[i+1].Type == hclsyntax.TokenEqual {
			name := string(token.Bytes)
			if name == "for_each" && supports(name) {
				context.forEach = true
				active, activeStart = name, token.Range.Start.Byte
			} else if name == "count" && supports(name) {
				context.count = true
				active, activeStart = name, token.Range.Start.Byte
			} else {
				active, activeStart = "", 0
			}
		}
		switch token.Type {
		case hclsyntax.TokenOBrace:
			braceDepth++
		case hclsyntax.TokenCBrace:
			if braceDepth > 0 {
				braceDepth--
			}
		case hclsyntax.TokenOBrack:
			bracketDepth++
		case hclsyntax.TokenCBrack:
			if bracketDepth > 0 {
				bracketDepth--
			}
		case hclsyntax.TokenOParen:
			parenDepth++
		case hclsyntax.TokenCParen:
			if parenDepth > 0 {
				parenDepth--
			}
		case hclsyntax.TokenOQuote:
			quoteDepth++
		case hclsyntax.TokenCQuote:
			if quoteDepth > 0 {
				quoteDepth--
			}
		case hclsyntax.TokenTemplateInterp, hclsyntax.TokenTemplateControl:
			templateDepth++
		case hclsyntax.TokenTemplateSeqEnd:
			if templateDepth > 0 {
				templateDepth--
			}
		case hclsyntax.TokenOHeredoc:
			heredocDepth++
		case hclsyntax.TokenCHeredoc:
			if heredocDepth > 0 {
				heredocDepth--
			}
		}
	}
	endByte := len(source)
	if close >= 0 {
		endByte = tokens[close].Range.Start.Byte
	}
	finishAttribute(endByte)
	return context
}
