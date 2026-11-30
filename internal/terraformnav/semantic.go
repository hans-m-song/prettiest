package terraformnav

import (
	"context"
	"sort"
)

// IdentitySpans returns the byte ranges for Terraform address identities in a
// source document. Each range is half-open and excludes attributes that follow
// the referenced identity.
func IdentitySpans(ctx context.Context, filename, source string) [][2]int {
	symbols, err := Parse(ctx, source, filename)
	if err != nil || ctx.Err() != nil {
		return nil
	}

	spans := make([]Span, 0, len(symbols.Uses))
	for _, use := range symbols.Uses {
		if ctx.Err() != nil {
			return nil
		}
		switch use.Kind {
		case Variable, Local, Module, Resource, Data:
		default:
			continue
		}
		if !validSpan(use.Span, len(source)) {
			continue
		}
		spans = append(spans, use.Span)
		for _, alias := range use.Aliases {
			// Resource traversals also retain trailing attributes as aliases for
			// navigation. Only aliases before the primary range are address parts.
			if alias.End > use.Span.Start || !validSpan(alias, len(source)) {
				continue
			}
			spans = append(spans, alias)
		}
	}

	sort.Slice(spans, func(i, j int) bool {
		if spans[i].Start != spans[j].Start {
			return spans[i].Start < spans[j].Start
		}
		return spans[i].End < spans[j].End
	})

	ranges := make([][2]int, 0, len(spans))
	for _, span := range spans {
		if ctx.Err() != nil {
			return nil
		}
		if len(ranges) > 0 && span.Start < ranges[len(ranges)-1][1] {
			if span.End > ranges[len(ranges)-1][1] {
				ranges[len(ranges)-1][1] = span.End
			}
			continue
		}
		ranges = append(ranges, [2]int{span.Start, span.End})
	}
	return ranges
}
