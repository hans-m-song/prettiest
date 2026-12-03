package lsp

import (
	"context"
	"fmt"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/css"
)

// Resolve var() to a unique declaration in this document. Multiple
// declarations of the same name need cascade context to disambiguate.
func buildCSSBindings(ctx context.Context, source string) (*documentBindings, error) {
	grammar := css.Language()
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	type site struct {
		name string
		span outlineSpan
	}
	var sites []site
	targets := map[string]outlineSpan{}
	nodes := 0
	var visit func(*ts.Node, int) error
	visit = func(n *ts.Node, depth int) error {
		nodes++
		if depth > 512 || nodes > 250000 {
			return fmt.Errorf("CSS variable navigation exceeds syntax limit")
		}
		if nodes%128 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		var name *ts.Node
		declaration := false
		switch n.Type(grammar) {
		case "declaration":
			name = n.NamedChild(0)
			declaration = true
			if name != nil && name.Type(grammar) != "property_name" {
				name = nil
			}
		case "call_expression":
			fn, args := n.NamedChild(0), n.NamedChild(1)
			if fn != nil && args != nil && strings.EqualFold(source[fn.StartByte():fn.EndByte()], "var") && args.Type(grammar) == "arguments" && !args.HasErrorOrMissing() {
				for i := 0; i < args.NamedChildCount(); i++ {
					v := args.NamedChild(i)
					if v.Type(grammar) == "comment" {
						continue
					}
					if v.Type(grammar) == "plain_value" {
						name = v
					}
					break
				}
			}
		}
		if name != nil {
			span := outlineSpan{int(name.StartByte()), int(name.EndByte())}
			key := source[span.Start:span.End]
			if len(key) > 2 && strings.HasPrefix(key, "--") && !strings.Contains(key, "\\") {
				if declaration {
					if _, ok := targets[key]; ok {
						targets[key] = outlineSpan{}
					} else {
						targets[key] = span
					}
				}
				sites = append(sites, site{key, span})
				if len(sites) > 100000 {
					return fmt.Errorf("CSS navigation exceeds 100000 occurrences")
				}
			}
		}
		for i := 0; i < n.NamedChildCount(); i++ {
			if err := visit(n.NamedChild(i), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(tree.RootNode(), 0); err != nil {
		return nil, err
	}
	b := &documentBindings{}
	for _, s := range sites {
		if dest := targets[s.name]; dest.End > 0 {
			b.entries = append(b.entries, bindingOccurrence{int32(s.span.Start), int32(s.span.End), int32(dest.Start), int32(dest.End)})
		}
	}
	return b, ctx.Err()
}
