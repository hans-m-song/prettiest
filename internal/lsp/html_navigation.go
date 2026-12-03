package lsp

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	htmlgrammar "github.com/odvcencio/gotreesitter/grammars/html"
)

// Follow literal same-document fragment links to unique element IDs. A base
// href can change the destination of every fragment URL, including earlier ones.
func buildHTMLBindings(ctx context.Context, source string) (*documentBindings, error) {
	grammar := htmlgrammar.Language()
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	type occurrence struct {
		name        string
		span        outlineSpan
		declaration bool
	}
	var occurrences []occurrence
	ids := map[string]outlineSpan{}
	baseHref := false
	visited := 0
	var visit func(*ts.Node, int) error
	visit = func(n *ts.Node, depth int) error {
		visited++
		if depth > 512 || visited > 250000 {
			return fmt.Errorf("HTML fragment navigation exceeds syntax limit")
		}
		if visited%128 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		switch n.Type(grammar) {
		case "element", "script_element", "style_element":
			opening := n.NamedChild(0)
			if opening != nil && opening.Type(grammar) == "start_tag" {
				tag := opening.NamedChild(0)
				if tag != nil && strings.EqualFold(source[tag.StartByte():tag.EndByte()], "template") {
					return visit(opening, depth+1)
				}
			}
		case "start_tag", "self_closing_tag":
			var tag string
			seen := map[string]bool{}
			for i := 0; i < n.NamedChildCount(); i++ {
				c := n.NamedChild(i)
				switch c.Type(grammar) {
				case "tag_name":
					tag = strings.ToLower(source[c.StartByte():c.EndByte()])
				case "attribute":
					if c.NamedChildCount() < 1 {
						continue
					}
					k := c.NamedChild(0)
					name := strings.ToLower(source[k.StartByte():k.EndByte()])
					if seen[name] {
						continue
					}
					seen[name] = true
					if tag == "base" && name == "href" {
						baseHref = true
					}
					if name != "id" && (name != "href" || (tag != "a" && tag != "area")) {
						continue
					}
					if c.HasErrorOrMissing() || c.NamedChildCount() != 2 {
						continue
					}
					v := c.NamedChild(1)
					if v.Type(grammar) == "quoted_attribute_value" {
						if v.NamedChildCount() != 1 {
							continue
						}
						v = v.NamedChild(0)
					}
					if v.Type(grammar) != "attribute_value" {
						continue
					}
					s := outlineSpan{int(v.StartByte()), int(v.EndByte())}
					value := html.UnescapeString(source[s.Start:s.End])
					if name == "href" {
						if !strings.HasPrefix(value, "#") {
							continue
						}
						decoded, e := url.PathUnescape(value[1:])
						if e != nil {
							continue
						}
						value = decoded
					}
					if value == "" {
						continue
					}
					if name == "id" {
						if _, ok := ids[value]; ok {
							ids[value] = outlineSpan{}
						} else {
							ids[value] = s
						}
					}
					occurrences = append(occurrences, occurrence{value, s, name == "id"})
					if len(occurrences) > 100000 {
						return fmt.Errorf("HTML navigation exceeds 100000 occurrences")
					}
				}
			}
			return nil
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
	result := &documentBindings{}
	for _, o := range occurrences {
		target := ids[o.name]
		if target.End == 0 || (!o.declaration && baseHref) {
			continue
		}
		result.entries = append(result.entries, bindingOccurrence{int32(o.span.Start), int32(o.span.End), int32(target.Start), int32(target.End)})
	}
	return result, ctx.Err()
}
