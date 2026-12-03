package lsp

import (
	"context"
	"fmt"
)

const (
	maxGoReferenceResults       = 4096
	maxGoReferenceResponseBytes = 4 << 20
	maxGoReferencePositionBytes = 16 << 20
)

func (definitions *documentBindings) references(ctx context.Context, offset int, includeDeclaration bool) ([]outlineSpan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, declaration, found := definitions.lookup(offset)
	if !found {
		return nil, nil
	}

	// Entries are ordered by origin and already deduplicated. Matching the
	// declaration span groups references to the same object without retaining
	// another index or conflating two declarations with identical names.
	var result []outlineSpan
	targetStart, targetEnd := int32(declaration.Start), int32(declaration.End)
	for i, entry := range definitions.entries {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if entry.targetStart != targetStart || entry.targetEnd != targetEnd {
			continue
		}
		origin := outlineSpan{Start: int(entry.originStart), End: int(entry.originEnd)}
		if !includeDeclaration && origin == declaration {
			continue
		}
		if len(result) == maxGoReferenceResults {
			return nil, fmt.Errorf("Document references exceed %d locations", maxGoReferenceResults)
		}
		result = append(result, origin)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *navigationWork) goReferences(table *documentBindings) (any, error) {
	spans, err := table.references(r.ctx, r.offset, r.includeDeclaration)
	if err != nil {
		return nil, err
	}
	// The fixed cost bounds Location syntax, numeric positions and separators.
	// A JSON string may need six bytes per byte of the original URI.
	if len(spans)*(192+6*len(r.documentURI)) > maxGoReferenceResponseBytes {
		return nil, fmt.Errorf("Document references response exceeds 4 MiB")
	}

	locations := make([]navigationLocation, 0, len(spans))
	remaining := maxGoReferencePositionBytes
	for _, span := range spans {
		for _, offset := range [...]int{span.Start, span.End} {
			work, err := r.snapshot.PositionScanBytes(offset)
			if err != nil {
				return nil, err
			}
			if work > remaining {
				return nil, fmt.Errorf("Document references position mapping exceeds 16 MiB")
			}
			remaining -= work
		}
		location, err := bufferNavigationRange(r.ctx, r.snapshot, span)
		if err != nil {
			return nil, err
		}
		locations = append(locations, navigationLocation{URI: r.documentURI, Range: location})
	}
	return locations, nil
}
