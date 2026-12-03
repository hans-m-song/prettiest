package lsp

import (
	"context"
	"fmt"
	"github.com/pelletier/go-toml/v2/unstable"
)

// A nested table header names each enclosing table. An array-table header
// starts a new element, so later paths select its most recent element.
func buildTOMLBindings(ctx context.Context, src string) (*documentBindings, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(src) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("TOML navigation source exceeds 4 MiB")
	}
	type table struct {
		children  map[string]*table
		decl      outlineSpan
		arrayItem bool
	}
	type use struct {
		span outlineSpan
		dest *table
	}
	var parser unstable.Parser
	parser.Reset([]byte(src))
	root := new(table)
	var uses []use
	for parser.NextExpression() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		expr := parser.Expression()
		if expr.Kind != unstable.Table && expr.Kind != unstable.ArrayTable {
			continue
		}
		curr := root
		keys := expr.Key()
		if !keys.Next() {
			continue
		}
		for {
			part := keys.Node()
			key := string(part.Data)
			span := outlineSpan{int(part.Raw.Offset), int(part.Raw.Offset + part.Raw.Length)}
			last := !keys.Next()
			if curr.children == nil {
				curr.children = map[string]*table{}
			}
			entry := curr.children[key]
			if last && expr.Kind == unstable.ArrayTable && entry != nil && !entry.arrayItem {
				return &documentBindings{}, nil
			}
			if entry == nil || last && expr.Kind == unstable.ArrayTable {
				entry = new(table)
				curr.children[key] = entry
			}
			if last {
				if entry.decl.End != 0 {
					return &documentBindings{}, nil
				}
				entry.decl = span
				entry.arrayItem = expr.Kind == unstable.ArrayTable
			}
			uses = append(uses, use{span, entry})
			if len(uses) > 100000 {
				return nil, fmt.Errorf("TOML navigation exceeds 100000 path components")
			}
			if last {
				break
			}
			curr = entry
		}
	}
	result := &documentBindings{}
	if parser.Error() != nil {
		return result, nil
	}
	for i, u := range uses {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if t := u.dest; t.decl.End > 0 {
			result.entries = append(result.entries, bindingOccurrence{int32(u.span.Start), int32(u.span.End), int32(t.decl.Start), int32(t.decl.End)})
		}
	}
	return result, nil
}
