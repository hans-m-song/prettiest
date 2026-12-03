package lsp

import (
	"context"
	"testing"
)

func TestScriptOutlineDeclarations(t *testing.T) {
	for _, id := range []string{"javascript", "javascriptreact", "typescript"} {
		source := "class Box { field=1; method() {} }\r\nconst run = () => 1; const 𐐀=1; function outer(){ function inner(){} }"
		expected := []string{"Box", "field", "method", "run", "𐐀", "outer", "inner"}
		if id == "typescript" {
			source += "\ninterface User { active:boolean }\ntype Id = number;"
			expected = append(expected, "User", "active", "Id")
		}
		if id == "javascriptreact" {
			source += "\nfunction View() {return <Box/>}"
			expected = append(expected, "View")
		}
		syms, err := scriptOutline(context.Background(), source, id)
		if err != nil {
			t.Fatal(err)
		}
		flat := flattenOutline(syms, nil, nil)
		if len(flat) != len(expected) {
			t.Fatalf("%s: %+v", id, flat)
		}
		for i, want := range expected {
			s := flat[i]
			if s.Name != want || source[s.Selection.Start:s.Selection.End] != want {
				t.Errorf("%s: got %+v; want %s", id, s, want)
			}
		}
		if flat[2].ContainerName == nil || *flat[2].ContainerName != "Box" || flat[3].Kind != symbolVariable {
			t.Fatalf("bad outline for %s: %+v", id, flat)
		}
	}
}

func TestRunScriptOutlineUpdatedBuffer(t *testing.T) {
	for _, id := range []string{"typescript", "javascript", "javascriptreact"} {
		session := startProtocolSession(t)
		initializeOutlineSession(t, session, true)
		uri := "untitled:script-" + id
		openDocument(t, session, uri, id, 1, "function before() {}")
		for _, entry := range []struct {
			id   int
			name string
		}{{2, "before"}, {3, "after"}} {
			if entry.id == 3 {
				session.send(t, map[string]any{"jsonrpc": "2.0", "method": "textDocument/didChange", "params": map[string]any{"textDocument": map[string]any{"uri": uri, "version": 2}, "contentChanges": []any{map[string]string{"text": "function after() {}"}}}})
			}
			symbols := requestOutlineSymbols(t, session, entry.id, uri)
			assertOutlineSymbols(t, symbols, []outlineExpectation{goOutlineExpectation(entry.name, symbolFunction, 0, 9, 9+len(entry.name))}, uri, true)
		}
		shutdownSession(t, session)
	}
}

func TestDestructuredInitializersDoNotLeakSymbols(t *testing.T) {
	result, err := scriptOutline(context.Background(), "const {x} = { stray() {} }; class Keep {}", "javascript")
	if err != nil || len(result) != 1 || result[0].Name != "Keep" {
		t.Fatal(result, err)
	}
}
