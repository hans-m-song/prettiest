package lsp

import (
	"fmt"
	"prettiest/internal/lsp/textdoc"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (r *navigationWork) pythonCompletions() (any, error) {
	src := r.snapshot.Text()
	ident := func(ch rune) bool {
		return ch == '_' || unicode.IsLetter(ch) || unicode.IsDigit(ch) || unicode.IsMark(ch)
	}
	start, end := r.offset, r.offset
	for start > 0 {
		ch, n := utf8.DecodeLastRuneInString(src[:start])
		if !ident(ch) {
			break
		}
		start -= n
	}
	for end < len(src) {
		ch, n := utf8.DecodeRuneInString(src[end:])
		if !ident(ch) {
			break
		}
		end += n
	}
	prefix := src[start:r.offset]
	const cursor = "__prettiest_completion_cursor__"
	analysis, err := analyzePythonBindings(r.ctx, src[:start]+cursor+src[end:])
	if err != nil {
		return nil, err
	}
	var scope *pythonBindingScope
	for _, use := range analysis.uses {
		if use.span.Start == start && use.name == cursor {
			scope = use.scope
			break
		}
	}
	items := []moduleCompletionItem{}
	if scope == nil {
		return items, nil
	}
	from, err := r.snapshot.Position(r.ctx, start)
	if err != nil {
		return nil, err
	}
	to, err := r.snapshot.Position(r.ctx, end)
	if err != nil {
		return nil, err
	}
	replace := textdoc.Range{Start: from, End: to}
	seen := map[string]bool{}
	size := 0
	for outer := scope; outer != nil; outer = outer.parent {
		for name := range outer.bindings {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
			if seen[name] || !strings.HasPrefix(name, prefix) {
				continue
			}
			target, ok := analysis.resolve(scope, name)
			if !ok {
				continue
			}
			seen[name] = true
			size += len(name)
			if len(seen) > 4096 || size > 1<<20 {
				return nil, fmt.Errorf("Python lexical completion exceeds response budget")
			}
			kind := 6
			if site := analysis.roles[target]; site != nil && site.kind == pythonBindingDefinition {
				before := strings.TrimRight(analysis.source[:target.Start], " \t")
				if strings.HasSuffix(before, "class") {
					kind = 7
				} else if strings.HasSuffix(before, "def") {
					kind = 3
				}
			}
			items = append(items, moduleCompletionItem{Label: name, Kind: kind, Detail: "Python lexical binding", Edit: textEdit{Range: replace, NewText: name}})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Label < items[j].Label })
	return items, nil
}
