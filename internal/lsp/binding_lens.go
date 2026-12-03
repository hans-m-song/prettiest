package lsp

import (
	"fmt"
)

// Group uses once per snapshot request. Keep declaration order stable and omit
// unused symbols. Go can have other uses outside the current file.
func (r *navigationWork) bindingLenses(bindings *documentBindings) (any, error) {
	counts := make(map[int32]int)
	for i, row := range bindings.entries {
		if i%256 == 0 {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
		}
		if row.originStart != row.targetStart {
			counts[row.targetStart]++
		}
	}
	lenses := make([]any, 0, min(len(counts), 4096))
	mapping := outlineMapping{ctx: r.ctx, snapshot: r.snapshot, label: "reference counts"}
	for i, row := range bindings.entries {
		if i%256 == 0 {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
		}
		n := counts[row.originStart]
		if n == 0 || row.originStart != row.targetStart {
			continue
		}
		if len(lenses) >= 4096 || (len(lenses)+1)*(384+6*len(r.documentURI)) > maxOutlineResponseBytes {
			return nil, fmt.Errorf("reference lenses exceed response budget")
		}
		span, err := mapping.convertRange(outlineSpan{int(row.originStart), int(row.originEnd)})
		if err != nil {
			return nil, err
		}
		unit := "reference"
		if n != 1 {
			unit += "s"
		}
		title := fmt.Sprintf("%d %s", n, unit)
		if r.snapshot.LanguageID() != "yaml" && r.snapshot.LanguageID() != "ansible" {
			title += " in this file"
		}
		lenses = append(lenses, map[string]any{"range": span, "command": map[string]any{"title": title, "command": "prettiest.showDocumentReferences", "arguments": []any{r.documentURI, span.Start}}})
	}
	return lenses, r.ctx.Err()
}
