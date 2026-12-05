package lsp

import (
	"fmt"
	"sort"
	"strings"

	"prettiest/internal/lsp/textdoc"
)

func (r *navigationWork) swiftCompletions() (any, error) {
	src := r.snapshot.Text()
	empty := []moduleCompletionItem{}
	start, end := scriptCompletionWord(src, r.offset)
	if scriptMemberCompletion(src[:start]) {
		return empty, nil
	}
	prefix := src[start:r.offset]
	const marker = "PrettiestSwiftCursor"
	b, err := analyzeSwiftBindings(r.ctx, src[:start]+marker+src[end:])
	if err != nil || b == nil {
		return empty, err
	}
	var active *swiftBindingUse
	for i := range b.uses {
		u := &b.uses[i]
		if u.span.Start == start && u.name == marker {
			active = u
			break
		}
	}
	if active == nil {
		return empty, nil
	}
	from, err := r.snapshot.Position(r.ctx, start)
	if err != nil {
		return nil, err
	}
	to, err := r.snapshot.Position(r.ctx, end)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var items []moduleCompletionItem
	bytes := 0
	for s := active.scope; s != nil; s = s.parent {
		for _, kind := range []swiftBindingNamespace{swiftValueNamespace, swiftTypeNamespace} {
			if active.namespace&kind == 0 {
				continue
			}
			candidates := s.values
			if kind == swiftTypeNamespace {
				candidates = s.types
			}
			for name := range candidates {
				if err := r.ctx.Err(); err != nil {
					return nil, err
				}
				if seen[name] || !strings.HasPrefix(name, prefix) {
					continue
				}
				if _, ok := resolveSwiftBinding(active.scope, name, active.namespace, start); !ok {
					continue
				}
				seen[name] = true
				bytes += len(name)
				if len(seen) > 4096 || bytes > 1<<20 {
					return nil, fmt.Errorf("the Swift lexical completion exceeds response budget")
				}
				itemKind := 6
				if kind == swiftTypeNamespace {
					itemKind = 7
				}
				items = append(items, moduleCompletionItem{Label: name, Kind: itemKind, Detail: "Swift lexical binding", Edit: textEdit{Range: textdoc.Range{Start: from, End: to}, NewText: name}})
			}
		}
	}
	if len(items) == 0 {
		return empty, nil
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Label < items[j].Label })
	return items, nil
}
