package terraformnav

import (
	"slices"
	"strings"

	"prettiest/internal/terraformdocs"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func (s *ArgumentCompletionSite) IsTypeLabel() bool { return s != nil && s.typeLabel != "" }

// Recognize a first quoted label even before a block body has been written.
func declarationTypeLabel(file, source string, tokens hclsyntax.Tokens, offset int) *ArgumentCompletionSite {
	depth := 0
	for i, token := range tokens {
		if token.Range.Start.Byte >= offset {
			break
		}
		switch token.Type {
		case hclsyntax.TokenOBrace:
			depth++
		case hclsyntax.TokenCBrace:
			if depth > 0 {
				depth--
			}
		case hclsyntax.TokenOQuote:
			if depth != 0 || i == 0 || tokens[i-1].Type != hclsyntax.TokenIdent {
				continue
			}
			keyword := tokens[i-1]
			kind := string(keyword.Bytes)
			if kind != "resource" && kind != "data" {
				continue
			}
			start := token.Range.End.Byte
			end := start
			if i+1 < len(tokens) && tokens[i+1].Type == hclsyntax.TokenQuotedLit {
				end = tokens[i+1].Range.End.Byte
			}
			if offset < start || offset > end || end > start && !hclsyntax.ValidIdentifier(source[start:end]) {
				continue
			}
			body := parseHoverBody([]byte(source), file)
			if body == nil {
				return nil
			}
			site := &ArgumentCompletionSite{typeLabel: kind, span: Span{start, end}, prefix: source[start:offset], rootBody: body, source: source}
			for _, block := range body.Blocks {
				if block.TypeRange.Start.Byte == keyword.Range.Start.Byte {
					site.block = block
					break
				}
			}
			return site
		}
	}
	return nil
}

func (s *ArgumentCompletionSite) TypeLabelCandidates(idx *Index, file string, installed []string, resolve terraformdocs.Resolver) (Span, []Candidate) {
	requirements := collectProviderRequirements(s.rootBody)
	if idx != nil {
		requirements = idx.requirementsAt(file, s.source, s.rootBody)
	}
	sources := make(map[string]string)
	add := func(local string) {
		if req := requirementForProvider(local, requirements); req.source != "" {
			sources[req.source] = req.constraint
		}
	}
	local, _, hasPrefix := strings.Cut(s.prefix, "_")
	if s.block != nil && s.block.Body.Attributes["provider"] != nil {
		add(providerLocalName(s.block.Body.Attributes["provider"].Expr))
	} else if _, declared := requirements[local]; hasPrefix && declared {
		add(local)
	} else {
		if len(requirements) == 0 {
			for _, addr := range installed {
				sources[addr] = ""
			}
		}
		for local := range requirements {
			add(local)
		}
		if hasPrefix {
			add(local)
		}
	}
	var candidates []Candidate
	for source, constraint := range sources {
		catalog, _ := resolve(source, constraint)
		for _, name := range catalog.MatchingTypeNames(source, s.typeLabel, s.prefix) {
			candidates = append(candidates, Candidate{Name: name, Detail: source})
		}
	}
	slices.SortFunc(candidates, compareCandidates)
	return s.span, slices.CompactFunc(candidates, func(a, b Candidate) bool { return a.Name == b.Name })
}
