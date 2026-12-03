package lsp

import (
	"context"
	"fmt"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/yaml"
)

// Each alias names the most recent preceding anchor in the same YAML document.
// The syntax tree distinguishes anchors from quoted or commented lookalikes.
func buildYAMLBindings(ctx context.Context, source string) (*documentBindings, error) {
	grammar := yaml.Language()
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	table := &documentBindings{}
	anchors := make(map[string]outlineSpan)
	visited := 0
	var visit func(*ts.Node, int) error
	visit = func(node *ts.Node, depth int) error {
		if depth > 512 || visited >= 1_000_000 {
			return fmt.Errorf("YAML navigation exceeds syntax traversal limit")
		}
		visited++
		if visited%128 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		switch node.Type(grammar) {
		case "document":
			clear(anchors)
		case "anchor", "alias":
			if node.HasErrorOrMissing() {
				return nil
			}
			name := node.NamedChild(0)
			if name == nil || name.EndByte() <= name.StartByte() || int(name.EndByte()) > len(source) {
				return nil
			}
			key := source[name.StartByte():name.EndByte()]
			origin := outlineSpan{int(node.StartByte()), int(node.EndByte())}
			if node.Type(grammar) == "anchor" {
				anchors[key] = origin
			}
			if target, ok := anchors[key]; ok {
				if len(table.entries) >= 100_000 {
					return fmt.Errorf("YAML navigation exceeds 100000 anchor occurrences")
				}
				table.entries = append(table.entries, bindingOccurrence{int32(origin.Start), int32(origin.End), int32(target.Start), int32(target.End)})
			}
			return nil
		}
		for i := 0; i < node.ChildCount(); i++ {
			child := node.Child(i)
			if child != nil && child.IsNamed() {
				if err := visit(child, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(tree.RootNode(), 0); err != nil {
		return nil, err
	}
	return table, ctx.Err()
}
