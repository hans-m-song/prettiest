package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestYAMLAliasCompletionAndHover(t *testing.T) {
	for _, tail := range []string{"*", "*fi", "*first", "'*fi'", "# *fi"} {
		src := "before: &forgot 0\n---\na: &first 42\nb: " + tail + "\n"
		doc, err := textdoc.New(context.Background(), "untitled:x", "yaml", src, 1)
		if err != nil {
			t.Fatal(err)
		}
		off := strings.LastIndex(src, "*") + 1
		if len(tail) > 1 {
			off += 2
		}
		w := navigationWork{ctx: context.Background(), snapshot: doc, offset: off}
		got, err := w.yamlAliasCompletions()
		if err != nil {
			t.Fatal(err)
		}
		items, _ := got.([]moduleCompletionItem)
		if tail[0] != '*' {
			if len(items) != 0 {
				t.Fatal(tail, items)
			}
			continue
		}
		if len(items) != 1 || items[0].Label != "first" || items[0].Edit.Range.End.Character != 3+len(tail) || items[0].Edit.Range.Start.Character != 4 {
			t.Fatal(tail, got)
		}
		if tail == "*first" {
			bindings, e := buildYAMLBindings(w.ctx, src)
			if e != nil {
				t.Fatal(e)
			}
			hover, e := w.yamlAliasHover(bindings)
			if e != nil || hover.(map[string]any)["contents"].(completionMarkup).Value != "YAML anchor &first\n42" {
				t.Fatal(hover, e)
			}
		}
	}
}
