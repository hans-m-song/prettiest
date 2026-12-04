package terraformnav

import (
	"cmp"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"prettiest/internal/terraformdocs"
)

// Candidate describes one Terraform argument or nested block suggestion.
type Candidate struct {
	Name        string
	Detail      string
	Description string
	Block       bool
	Required    bool
	MaxItems    int
	Snippet     string
	PlainText   string
}

type argumentForm uint8

const (
	newArgument argumentForm = iota
	attributeName
	blockName
	invalidArgumentName
)

// ArgumentCompletionSite is a Terraform argument or block-name location.
type ArgumentCompletionSite struct {
	objectKey *moduleObjectSite
	typeLabel string
	span      Span
	prefix    string
	source    string
	body      *hclsyntax.Body
	bodyStart int
	rootBody  *hclsyntax.Body
	ownerBody *hclsyntax.Body
	block     *hclsyntax.Block
	path      []string
	nested    []*hclsyntax.Block
	form      argumentForm

	dynamicBody      bool
	needsChildModule bool
}

// ArgumentCompletionAt returns the deepest supported body containing offset
// when the cursor is at an argument or nested-block name.
func ArgumentCompletionAt(file, source string, offset int) *ArgumentCompletionSite {
	if len(source) > maxFileBytes || offset < 0 || offset > len(source) {
		return nil
	}

	tokens, _ := hclsyntax.LexConfig([]byte(source), file, hcl.Pos{Line: 1, Column: 1})
	if site := declarationTypeLabel(file, source, tokens, offset); site != nil {
		return site
	}
	span, prefix, ok := argumentReplacement(tokens, source, offset)
	if !ok {
		return nil
	}

	if site := moduleObjectKeyAt(file, source, tokens, span, prefix); site != nil {
		return site
	}
	form := argumentNameForm(tokens, span)
	if form == invalidArgumentName {
		return nil
	}
	parseSource := []byte(source)
	if form == newArgument {
		// A lone key before a closing brace is invalid HCL. Parse the body
		// as if this key were still blank so recovery cannot eat the brace or
		// hide existing fields. Byte ranges stay relative to the editor text.
		for i := span.Start; i < span.End; i++ {
			parseSource[i] = ' '
		}
	}
	parsed, _ := hclsyntax.ParseConfig(parseSource, file, hcl.InitialPos)
	if parsed == nil {
		return nil
	}
	root, ok := parsed.Body.(*hclsyntax.Body)
	if !ok {
		return nil
	}

	site := &ArgumentCompletionSite{
		span:     span,
		prefix:   prefix,
		source:   source,
		body:     root,
		rootBody: root,
		form:     form,
	}
	for _, block := range root.Blocks {
		if !blockBodyContains(source, block, offset) {
			continue
		}
		site.body = block.Body
		site.bodyStart = block.OpenBraceRange.End.Byte
		site.ownerBody = block.Body
		site.block = block
		findNestedArgumentBody(source, block, offset, site, "")
		if block.Type == string(Module) && site.body == block.Body {
			moduleSource, _ := relativeModuleSource(source, block.Body.Attributes["source"])
			site.needsChildModule = moduleSource != ""
		}
		break
	}
	if argumentNamePosition(tokens, source, site.bodyStart, offset) {
		return site
	}
	return nil
}

func argumentNameForm(tokens hclsyntax.Tokens, span Span) argumentForm {
	if span.Start == span.End {
		return newArgument
	}
	for _, token := range tokens {
		if token.Range.Start.Byte < span.End {
			continue
		}
		switch token.Type {
		case hclsyntax.TokenEqual:
			return attributeName
		case hclsyntax.TokenOBrace, hclsyntax.TokenOQuote, hclsyntax.TokenIdent:
			return blockName
		case hclsyntax.TokenNewline, hclsyntax.TokenCBrace, hclsyntax.TokenEOF:
			return newArgument
		case hclsyntax.TokenComment:
			if !strings.ContainsAny(string(token.Bytes), "\r\n") {
				continue
			}
			return newArgument
		default:
			return invalidArgumentName
		}
	}
	return newArgument
}

func argumentReplacement(tokens hclsyntax.Tokens, source string, offset int) (Span, string, bool) {
	span := Span{Start: offset, End: offset}
	prefix := ""
	for _, token := range tokens {
		start, end := token.Range.Start.Byte, token.Range.End.Byte
		if token.Type == hclsyntax.TokenComment && start <= offset {
			if offset < end {
				return Span{}, "", false
			}
			if offset == end && len(token.Bytes) != 0 &&
				(token.Bytes[0] != '/' || len(token.Bytes) < 2 || token.Bytes[1] != '*') &&
				token.Bytes[len(token.Bytes)-1] != '\n' {
				return Span{}, "", false
			}
		}
		if token.Type == hclsyntax.TokenIdent && start <= offset && offset <= end {
			span = Span{Start: start, End: end}
			prefix = source[start:offset]
			continue
		}
		if start < offset && offset < end {
			return Span{}, "", false
		}
	}
	return span, prefix, true
}

func blockBodyContains(source string, block *hclsyntax.Block, offset int) bool {
	if block == nil || block.Body == nil || !hasSourceToken(source, block.OpenBraceRange, '{') {
		return false
	}
	if offset < block.OpenBraceRange.End.Byte {
		return false
	}
	if hasSourceToken(source, block.CloseBraceRange, '}') {
		return offset <= block.CloseBraceRange.Start.Byte
	}
	return offset <= len(source)
}

func hasSourceToken(source string, r hcl.Range, want byte) bool {
	return r.Start.Byte >= 0 && r.End.Byte == r.Start.Byte+1 &&
		r.End.Byte <= len(source) && source[r.Start.Byte] == want
}

func findNestedArgumentBody(
	source string,
	parent *hclsyntax.Block,
	offset int,
	site *ArgumentCompletionSite,
	dynamicLabel string,
) {
	if parent == nil || parent.Body == nil {
		return
	}
	for _, child := range parent.Body.Blocks {
		if !blockBodyContains(source, child, offset) {
			continue
		}

		nextPath := site.path
		nextDynamic := false
		nextDynamicLabel := ""
		switch {
		case child.Type == "dynamic" && len(child.Labels) == 1:
			nextDynamic = true
			nextDynamicLabel = child.Labels[0]
		case child.Type == "content" && dynamicLabel != "":
			nextPath = appendCompletionPath(site.path, dynamicLabel)
		default:
			nextPath = appendCompletionPath(site.path, child.Type)
		}

		site.body = child.Body
		site.bodyStart = child.OpenBraceRange.End.Byte
		site.path = nextPath
		site.nested = append(site.nested, child)
		site.dynamicBody = nextDynamic
		findNestedArgumentBody(source, child, offset, site, nextDynamicLabel)
		return
	}
}

func appendCompletionPath(path []string, name string) []string {
	result := make([]string, len(path)+1)
	copy(result, path)
	result[len(path)] = name
	return result
}

func argumentNamePosition(tokens hclsyntax.Tokens, source string, bodyStart, offset int) bool {
	if bodyStart < 0 {
		return false
	}
	start := bodyStart
	if start > offset {
		return false
	}

	var current []hclsyntax.Token
	var nesting []hclsyntax.TokenType
	for _, token := range tokens {
		tokenStart, tokenEnd := token.Range.Start.Byte, token.Range.End.Byte
		if tokenEnd <= start || tokenStart >= offset {
			continue
		}
		if token.Type == hclsyntax.TokenSlash && strings.HasPrefix(source[tokenEnd:], "*") {
			return false
		}
		if token.Type == hclsyntax.TokenComment {
			if len(nesting) == 0 && strings.ContainsAny(string(token.Bytes), "\r\n") {
				if !expectsOperand(current) {
					current = current[:0]
				}
			}
			continue
		}
		kind := token.Type
		if kind == hclsyntax.TokenNewline && len(nesting) == 0 {
			if !expectsOperand(current) {
				current = current[:0]
			}
			continue
		}

		if close, opens := argumentDelimiter(kind); opens {
			nesting = append(nesting, close)
		} else if len(nesting) > 0 && kind == nesting[len(nesting)-1] {
			nesting = nesting[:len(nesting)-1]
		}
		current = append(current, token)
	}
	if len(nesting) != 0 || len(current) > 1 {
		return false
	}
	return len(current) == 0 || (current[0].Type == hclsyntax.TokenIdent && current[0].Range.End.Byte >= offset)
}

func argumentDelimiter(kind hclsyntax.TokenType) (hclsyntax.TokenType, bool) {
	switch kind {
	case hclsyntax.TokenOBrace:
		return hclsyntax.TokenCBrace, true
	case hclsyntax.TokenOBrack:
		return hclsyntax.TokenCBrack, true
	case hclsyntax.TokenOParen:
		return hclsyntax.TokenCParen, true
	case hclsyntax.TokenOQuote:
		return hclsyntax.TokenCQuote, true
	case hclsyntax.TokenOHeredoc:
		return hclsyntax.TokenCHeredoc, true
	case hclsyntax.TokenTemplateInterp, hclsyntax.TokenTemplateControl:
		return hclsyntax.TokenTemplateSeqEnd, true
	default:
		return hclsyntax.TokenNil, false
	}
}

func expectsOperand(tokens []hclsyntax.Token) bool {
	if len(tokens) == 0 {
		return false
	}
	switch tokens[len(tokens)-1].Type {
	case hclsyntax.TokenEqual, hclsyntax.TokenEqualOp, hclsyntax.TokenPlus, hclsyntax.TokenMinus,
		hclsyntax.TokenStar, hclsyntax.TokenSlash, hclsyntax.TokenPercent, hclsyntax.TokenDot,
		hclsyntax.TokenComma, hclsyntax.TokenQuestion, hclsyntax.TokenColon, hclsyntax.TokenFatArrow,
		hclsyntax.TokenNotEqual, hclsyntax.TokenLessThan,
		hclsyntax.TokenLessThanEq, hclsyntax.TokenGreaterThan, hclsyntax.TokenGreaterThanEq,
		hclsyntax.TokenAnd, hclsyntax.TokenOr, hclsyntax.TokenBang:
		return true
	default:
		return false
	}
}

// NeedsChildModule reports whether module inputs must be read from a local
// child module before this completion site can be populated.
func (site *ArgumentCompletionSite) NeedsChildModule() bool {
	return site != nil && site.needsChildModule
}

// NameOnly reports whether the key already has a value or a block header.
func (site *ArgumentCompletionSite) NameOnly() bool {
	return site != nil && (site.form != newArgument || site.IsTypeLabel())
}

// Candidates returns matching argument and block suggestions for this site.
func (site *ArgumentCompletionSite) Candidates(idx *Index, file string, resolvers ...terraformdocs.Resolver) (Span, []Candidate) {
	if site == nil {
		return Span{}, nil
	}

	if site.objectKey != nil {
		fields := site.objectCandidates(idx, file)
		if site.objectKey.empty && site.form == newArgument && strings.HasPrefix("for", site.prefix) {
			loop := forExpressionSuggestion(hclsyntax.TokenOBrace)
			fields = append(fields, Candidate{Name: loop.Label, Detail: loop.Detail, PlainText: loop.PlainText, Snippet: loop.Snippet})
		}
		return site.span, fields
	}
	candidates := site.coreCandidates(idx, file)
	if site.needsChildModule && idx != nil {
		candidates = append(candidates, idx.moduleCandidates(file, site.block)...)
	}
	if target, path := site.providerSite(); target != nil && len(resolvers) != 0 {
		requirements := collectProviderRequirements(site.rootBody)
		if idx != nil {
			requirements = idx.requirementsAt(file, site.source, site.rootBody)
		}
		candidates = append(candidates, providerCandidates(target, path, requirements, resolvers)...)
	}

	candidates = site.filterCandidates(candidates)
	slices.SortStableFunc(candidates, compareCandidates)
	return site.span, candidates
}

func (site *ArgumentCompletionSite) filterCandidates(candidates []Candidate) []Candidate {
	if site.body == nil {
		return nil
	}
	filtered := make([]Candidate, 0, len(candidates))
	seen := make(map[string]bool, len(candidates))
	prefix := strings.ToLower(site.prefix)
	for _, candidate := range candidates {
		if candidate.Name == "" || seen[candidate.Name] || !strings.HasPrefix(strings.ToLower(candidate.Name), prefix) {
			continue
		}
		seen[candidate.Name] = true
		if site.form == blockName && !candidate.Block || site.form == attributeName && candidate.Block {
			continue
		}
		if !candidate.Block {
			if attribute, exists := site.body.Attributes[candidate.Name]; exists {
				if attribute == nil || byteSpan(attribute.NameRange) != site.span {
					continue
				}
			}
		} else if candidate.MaxItems > 0 && existingBlockCount(site.body, candidate.Name, site.span) >= candidate.MaxItems {
			continue
		}
		if candidate.Block && site.block != nil && site.block.Type == "terraform" && site.body == site.ownerBody {
			if candidate.Name == "backend" && existingBlockCount(site.body, "cloud", site.span) != 0 ||
				candidate.Name == "cloud" && existingBlockCount(site.body, "backend", site.span) != 0 {
				continue
			}
		}
		if site.body == site.ownerBody && site.ownerBody != nil {
			switch candidate.Name {
			case "count":
				if _, exists := site.ownerBody.Attributes["for_each"]; exists {
					continue
				}
			case "for_each":
				if _, exists := site.ownerBody.Attributes["count"]; exists {
					continue
				}
			}
		}
		filtered = append(filtered, candidate)
	}
	return filtered
}

func existingBlockCount(body *hclsyntax.Body, name string, edited Span) int {
	count := 0
	for _, block := range body.Blocks {
		if byteSpan(block.TypeRange) == edited {
			continue
		}
		blockName := block.Type
		if block.Type == "dynamic" && len(block.Labels) == 1 {
			blockName = block.Labels[0]
		}
		if blockName == name {
			count++
		}
	}
	return count
}

func compareCandidates(a, b Candidate) int {
	if a.Required != b.Required {
		if a.Required {
			return -1
		}
		return 1
	}
	if order := cmp.Compare(a.Name, b.Name); order != 0 {
		return order
	}
	if a.Block != b.Block {
		if !a.Block {
			return -1
		}
		return 1
	}
	if order := cmp.Compare(a.Detail, b.Detail); order != 0 {
		return order
	}
	if order := cmp.Compare(a.Description, b.Description); order != 0 {
		return order
	}
	if order := cmp.Compare(a.MaxItems, b.MaxItems); order != 0 {
		return order
	}
	return cmp.Compare(a.Snippet, b.Snippet)
}
