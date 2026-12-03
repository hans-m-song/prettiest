package lsp

import (
	"context"
	"encoding/json"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestYAMLAliasResolvesClosestAnchorInDocument(t *testing.T) {
	src := "before: *item\na: &item 1\nb: *item\ns: '*item' # *item\nc: &item 2\nd: *item\n---\nlost: *item\n"
	bindings, err := buildYAMLBindings(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct{ use, decl string }{{"b: *item", "a: &item"}, {"d: *item", "c: &item"}} {
		pos := strings.Index(src, pair.use) + 4
		_, target, ok := bindings.lookup(pos)
		if !ok || target.Start != strings.Index(src, pair.decl)+3 {
			t.Fatalf("%s: %+v %v", pair.use, target, ok)
		}
		refs, err := bindings.references(context.Background(), pos, false)
		if err != nil || len(refs) != 1 || refs[0].Start != pos-1 {
			t.Fatalf("references: %+v %v", refs, err)
		}
	}
	for _, pos := range []int{strings.Index(src, "*item"), strings.Index(src, "'*item") + 1, strings.LastIndex(src, "*item")} {
		if _, _, ok := bindings.lookup(pos); ok {
			t.Fatal("unexpected binding", pos)
		}
	}
}

func TestRunYAMLBindings(t *testing.T) {
	for _, language := range []string{"yaml", "ansible"} {
		uri := "untitled:buffer-" + language
		session := startProtocolSession(t)
		initializeSession(t, session)
		openDocument(t, session, uri, language, 1, "base: &item 1\r\ncopy: *item\r\n")
		loc := func(line int) navigationLocation {
			return navigationLocation{URI: uri, Range: textdoc.Range{Start: textdoc.Position{Line: line, Character: 6}, End: textdoc.Position{Line: line, Character: 11}}}
		}
		assertGoDefinition(t, session, 2, uri, false, loc(1).Range, loc(0).Range)
		assertGoReferences(t, session, 3, uri, loc(0).Range.Start, false, []navigationLocation{loc(1)})
		session.send(t, map[string]any{"jsonrpc": "2.0", "id": 6, "method": "textDocument/codeLens", "params": map[string]any{"textDocument": map[string]any{"uri": uri}}})
		lens, _ := session.response(t, "6")
		var lenses []struct {
			Command struct{ Title, Command string }
		}
		if err := json.Unmarshal(lens["result"], &lenses); err != nil || len(lenses) != 1 || lenses[0].Command.Title != "1 reference" || lenses[0].Command.Command != "prettiest.showDocumentReferences" {
			t.Fatalf("bad lenses: %s", lens["result"])
		}
		session.send(t, map[string]any{"jsonrpc": "2.0", "method": "textDocument/didChange", "params": map[string]any{"textDocument": map[string]any{"uri": uri, "version": 2}, "contentChanges": []any{map[string]string{"text": "base: &other 1\ncopy: *item\n"}}}})
		assertGoReferences(t, session, 4, uri, loc(1).Range.Start, true, nil)
		shutdownSession(t, session)
	}
}
