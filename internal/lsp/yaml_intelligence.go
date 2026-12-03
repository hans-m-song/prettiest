package lsp

import (
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/yaml"
)

// yamlAliasCompletions uses the parsed alias at the cursor. Inserting a temporary
// name makes a just-typed '*' parse without changing the live document.
func (r *navigationWork) yamlAliasCompletions() (any, error) {
	source := r.snapshot.Text()
	start := r.offset
	for start > 0 {
		ch, w := utf8.DecodeLastRuneInString(source[:start])
		if unicode.IsSpace(ch) || strings.ContainsRune("*,[]{}", ch) {
			break
		}
		start -= w
	}
	empty := []any{}
	if start == 0 || source[start-1] != '*' {
		return empty, nil
	}
	prefix := source[start:r.offset]
	if prefix == "" {
		source = source[:start] + "prettiestCompletion" + source[start:]
	}
	grammar := yaml.Language()
	tree, err := documentSyntaxTree(r.ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	active := map[string]bool{}
	valid := false
	bytes := 0
	visited := 0
	var visit func(*ts.Node, int) error
	visit = func(node *ts.Node, depth int) error {
		if valid || int(node.StartByte()) > start {
			return nil
		}
		if depth > 512 || visited >= 1_000_000 {
			return errYAMLTraversal
		}
		visited++
		if visited%128 == 0 {
			if err := r.ctx.Err(); err != nil {
				return err
			}
		}
		switch node.Type(grammar) {
		case "document":
			clear(active)
			bytes = 0
		case "alias":
			if int(node.StartByte()) == start-1 {
				valid = true
			}
			return nil
		case "anchor":
			name := node.NamedChild(0)
			if name != nil && !node.HasErrorOrMissing() {
				key := source[name.StartByte():name.EndByte()]
				if !active[key] && strings.HasPrefix(key, prefix) {
					bytes += len(key)
					if len(active) >= 4096 || bytes > 1<<20 {
						return errors.New("YAML anchor completion exceeds response budget")
					}
					active[key] = true
				}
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
	if !valid {
		return empty, nil
	}
	labels := make([]string, 0, len(active))
	for name := range active {
		labels = append(labels, name)
	}
	sort.Strings(labels)
	// Replace the entire current alias name when completing in its middle.
	end := r.offset
	original := r.snapshot.Text()
	for end < len(original) {
		ch, w := utf8.DecodeRuneInString(original[end:])
		if unicode.IsSpace(ch) || strings.ContainsRune(",[]{}", ch) {
			break
		}
		end += w
	}
	mapping := outlineMapping{ctx: r.ctx, snapshot: r.snapshot, label: "YAML alias completion"}
	selection, err := mapping.convertRange(outlineSpan{start, end})
	if err != nil {
		return nil, err
	}
	items := make([]moduleCompletionItem, 0, len(labels))
	for _, label := range labels {
		items = append(items, moduleCompletionItem{Label: label, Detail: "YAML anchor", Kind: 18, Edit: textEdit{Range: selection, NewText: label}})
	}
	return items, r.ctx.Err()
}

func (r *navigationWork) yamlAliasHover(bindings *documentBindings) (any, error) {
	origin, target, ok := bindings.lookup(r.offset)
	if !ok {
		return nil, nil
	}
	source := r.snapshot.Text()
	rest := source[target.End:]
	if idx := strings.IndexAny(rest, "\r\n"); idx >= 0 {
		rest = rest[:idx]
	}
	value := strings.TrimSpace(rest)
	if len(value) > 512 {
		value = value[:512]
		for !utf8.ValidString(value) {
			value = value[:len(value)-1]
		}
		value += "…"
	}
	contents := "YAML anchor " + source[target.Start:target.End]
	if value != "" {
		contents += "\n" + value
	}
	where, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return map[string]any{"range": where, "contents": completionMarkup{Kind: "plaintext", Value: contents}}, nil
}

var errYAMLTraversal = errors.New("YAML traversal exceeds syntax limit")
