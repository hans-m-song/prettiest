package terraformnav

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/typeexpr"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

type objectStep struct {
	key   string
	index int // Nonnegative for a tuple literal element.
}

type moduleObjectSite struct {
	input    string
	path     []objectStep
	existing map[string]bool
	empty    bool
}

func moduleObjectKeyAt(file, source string, tokens hclsyntax.Tokens, span Span, prefix string) *ArgumentCompletionSite {
	var previous, next hclsyntax.TokenType
	insideModule := false
	depth := 0
	for _, token := range tokens {
		if token.Range.Start.Byte >= span.End {
			next = token.Type
			break
		}
		if token.Range.End.Byte > span.Start {
			continue
		}
		if depth == 0 && token.Type == hclsyntax.TokenIdent {
			insideModule = string(token.Bytes) == "module"
		}
		switch token.Type {
		case hclsyntax.TokenOBrace:
			depth++
		case hclsyntax.TokenCBrace:
			depth--
		}
		previous = token.Type
		if previous == hclsyntax.TokenComment && strings.HasSuffix(string(token.Bytes), "\n") {
			previous = hclsyntax.TokenNewline
		}
	}
	if !insideModule || depth < 2 || (previous != hclsyntax.TokenOBrace && previous != hclsyntax.TokenComma && previous != hclsyntax.TokenNewline) {
		return nil
	}
	// Parse a complete entry at the cursor so a partially typed key cannot
	// swallow the closing brace. Verify its AST position before offering fields.
	const marker = "__prettiest_object_key"
	insert := marker
	form := attributeName
	if next != hclsyntax.TokenEqual && next != hclsyntax.TokenColon {
		insert += " = null"
		form = newArgument
	}
	probe := source[:span.Start] + insert + source[span.End:]
	body := parseHoverBody([]byte(probe), file)
	if body == nil {
		return nil
	}
	for _, block := range body.Blocks {
		if block.Type != "module" || len(block.Labels) != 1 || !blockBodyContains(probe, block, span.Start) {
			continue
		}
		if child, _ := relativeModuleSource(probe, block.Body.Attributes["source"]); child == "" {
			continue
		}
		for input, attr := range block.Body.Attributes {
			if moduleMetaArgument(input) {
				continue
			}
			field := &moduleObjectSite{input: input}
			if field.locate(attr.Expr, span.Start, nil) {
				return &ArgumentCompletionSite{span: span, prefix: prefix, form: form, block: block, objectKey: field, needsChildModule: true}
			}
		}
	}
	return nil
}

func objectKeyName(expr hclsyntax.Expression) (string, bool) {
	key, ok := expr.(*hclsyntax.ObjectConsKeyExpr)
	if !ok || key.ForceNonLiteral {
		return "", false
	}
	if name := hcl.ExprAsKeyword(key.Wrapped); name != "" {
		return name, true
	}
	return literalString(key.Wrapped)
}

func (s *moduleObjectSite) locate(expr hclsyntax.Expression, offset int, path []objectStep) bool {
	r := expr.Range()
	if offset < r.Start.Byte || offset >= r.End.Byte {
		return false
	}
	switch e := expr.(type) {
	case *hclsyntax.ParenthesesExpr:
		return s.locate(e.Expression, offset, path)
	case *hclsyntax.TupleConsExpr:
		for i, item := range e.Exprs {
			if s.locate(item, offset, append(path, objectStep{index: i})) {
				return true
			}
		}
	case *hclsyntax.ObjectConsExpr:
		for _, item := range e.Items {
			if item.KeyExpr.Range().Start.Byte == offset {
				s.path = path
				s.empty = len(e.Items) == 1
				s.existing = map[string]bool{}
				for _, other := range e.Items {
					if other.KeyExpr.Range().Start.Byte != offset {
						if name, ok := objectKeyName(other.KeyExpr); ok {
							s.existing[name] = true
						}
					}
				}
				return true
			}
			if name, ok := objectKeyName(item.KeyExpr); ok && s.locate(item.ValueExpr, offset, append(path, objectStep{key: name, index: -1})) {
				return true
			}
		}
	}
	return false
}

func (site *ArgumentCompletionSite) objectCandidates(idx *Index, file string) []Candidate {
	if idx == nil {
		return nil
	}
	call, ok := idx.unique(symbol{filepath.Dir(file), Module, site.block.Labels[0]})
	if !ok || call.child == "" {
		return nil
	}
	field := site.objectKey
	decl, ok := idx.unique(symbol{call.child, Variable, field.input})
	if !ok || decl.typeName == "" {
		return nil
	}
	expr, diags := hclsyntax.ParseExpression([]byte(decl.typeName), file, hcl.InitialPos)
	if diags.HasErrors() {
		return nil
	}
	typ, _, diags := typeexpr.TypeConstraintWithDefaults(expr)
	if diags.HasErrors() {
		return nil
	}
	for _, step := range field.path {
		switch {
		case step.index >= 0 && (typ.IsListType() || typ.IsSetType()), step.index < 0 && typ.IsMapType():
			typ = typ.ElementType()
		case step.index >= 0 && typ.IsTupleType() && step.index < typ.Length():
			typ = typ.TupleElementType(step.index)
		case step.index < 0 && typ.IsObjectType() && typ.HasAttribute(step.key):
			typ = typ.AttributeType(step.key)
		default:
			return nil
		}
	}
	if !typ.IsObjectType() {
		return nil
	}
	var result []Candidate
	for name, t := range typ.AttributeTypes() {
		if field.existing[name] || !hclsyntax.ValidIdentifier(name) || !strings.HasPrefix(strings.ToLower(name), strings.ToLower(site.prefix)) {
			continue
		}
		result = append(result, Candidate{Name: name, Detail: t.FriendlyName(), Required: !typ.AttributeOptional(name)})
	}
	slices.SortFunc(result, compareCandidates)
	return result
}
