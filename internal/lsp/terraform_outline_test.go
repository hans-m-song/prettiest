package lsp

import (
	"encoding/json"
	"fmt"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestRunTerraformDocumentSymbols(t *testing.T) {
	const uri = "untitled:outline.tf"
	const source = "resource \"aws_vpc\" \"main\" {}\n" +
		"data \"aws_vpc\" \"main\" {}\n" +
		"module \"network\" {}\n" +
		"variable \"region\" {}\n" +
		"output \"zone\" {}\n" +
		"locals {\n  first = \"🚀\"\n  second = 2\n}\n"
	want := []outlineExpectation{
		{name: "aws_vpc.main", kind: 5, selection: textdoc.Range{Start: textdoc.Position{Line: 0, Character: 20}, End: textdoc.Position{Line: 0, Character: 24}}},
		{name: "data.aws_vpc.main", kind: 5, selection: textdoc.Range{Start: textdoc.Position{Line: 1, Character: 16}, End: textdoc.Position{Line: 1, Character: 20}}},
		{name: "module.network", kind: 2, selection: textdoc.Range{Start: textdoc.Position{Line: 2, Character: 8}, End: textdoc.Position{Line: 2, Character: 15}}},
		{name: "var.region", kind: 13, selection: textdoc.Range{Start: textdoc.Position{Line: 3, Character: 10}, End: textdoc.Position{Line: 3, Character: 16}}},
		{name: "output.zone", kind: 13, selection: textdoc.Range{Start: textdoc.Position{Line: 4, Character: 8}, End: textdoc.Position{Line: 4, Character: 12}}},
		{name: "local.first", kind: 13, selection: textdoc.Range{Start: textdoc.Position{Line: 6, Character: 2}, End: textdoc.Position{Line: 6, Character: 7}}},
		{name: "local.second", kind: 13, selection: textdoc.Range{Start: textdoc.Position{Line: 7, Character: 2}, End: textdoc.Position{Line: 7, Character: 8}}},
	}

	for _, hierarchical := range []bool{true, false} {
		name := "legacy locations"
		if hierarchical {
			name = "hierarchical symbols"
		}
		t.Run(name, func(t *testing.T) {
			session := startProtocolSession(t)
			initializeOutlineSession(t, session, hierarchical)
			openDocument(t, session, uri, "terraform", 1, source)

			symbols := requestOutlineSymbols(t, session, 2, uri)
			assertOutlineSymbols(t, symbols, want, uri, hierarchical)
			if hierarchical {
				var resource struct {
					Range textdoc.Range `json:"range"`
				}
				if err := json.Unmarshal(symbols[5], &resource); err != nil {
					t.Fatalf("decode Unicode local range: %v", err)
				}
				if got, expected := resource.Range.End, (textdoc.Position{Line: 6, Character: 14}); got != expected {
					t.Fatalf("local.first range end = %+v, want UTF-16 position %+v", got, expected)
				}

				updated := "resource \"aws_vpc\" \"main\" {}\n" +
					"data \"aws_vpc\" \"main\" {}\n" +
					"module \"network\" {}\n" +
					"variable \"region\" {}\n" +
					"output \"zone\" {}\n" +
					"locals {\n  renamed = \"🚀\"\n  second = 2\n}\n"
				session.send(t, map[string]any{
					"jsonrpc": "2.0", "method": "textDocument/didChange",
					"params": map[string]any{
						"textDocument":   map[string]any{"uri": uri, "version": 2},
						"contentChanges": []any{map[string]any{"text": updated}},
					},
				})
				updatedSymbols := requestOutlineSymbols(t, session, 3, uri)
				updatedWant := append([]outlineExpectation(nil), want...)
				updatedWant[5].name = "local.renamed"
				updatedWant[5].selection.End.Character = 9
				assertOutlineSymbols(t, updatedSymbols, updatedWant, uri, true)
			}
			shutdownSession(t, session)
		})
	}
}

type outlineExpectation struct {
	name      string
	kind      int
	selection textdoc.Range
}

func initializeOutlineSession(t *testing.T, session *protocolSession, hierarchical bool) {
	t.Helper()
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"capabilities": map[string]any{
			"textDocument": map[string]any{"documentSymbol": map[string]any{
				"hierarchicalDocumentSymbolSupport": hierarchical,
			}},
		}},
	})
	response, _ := session.response(t, "1")
	if len(response["error"]) != 0 {
		t.Fatalf("initialize returned error: %s", response["error"])
	}
	var result struct {
		Capabilities struct {
			DocumentSymbolProvider bool `json:"documentSymbolProvider"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(response["result"], &result); err != nil {
		t.Fatalf("decode initialize result: %v", err)
	}
	if !result.Capabilities.DocumentSymbolProvider {
		t.Fatal("documentSymbolProvider = false, want true")
	}
	session.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
}

func requestOutlineSymbols(t *testing.T, session *protocolSession, id int, uri string) []json.RawMessage {
	t.Helper()
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "textDocument/documentSymbol",
		"params": map[string]any{"textDocument": map[string]string{"uri": uri}},
	})
	response, _ := session.response(t, fmt.Sprint(id))
	if len(response["error"]) != 0 {
		t.Fatalf("textDocument/documentSymbol returned error: %s", response["error"])
	}
	var symbols []json.RawMessage
	if err := json.Unmarshal(response["result"], &symbols); err != nil {
		t.Fatalf("decode document symbols: %v", err)
	}
	return symbols
}

func assertOutlineSymbols(t *testing.T, symbols []json.RawMessage, want []outlineExpectation, uri string, hierarchical bool) {
	t.Helper()
	if len(symbols) != len(want) {
		t.Fatalf("got %d document symbols, want %d", len(symbols), len(want))
	}
	for index, raw := range symbols {
		expected := want[index]
		var item struct {
			Name           string        `json:"name"`
			Kind           int           `json:"kind"`
			Range          textdoc.Range `json:"range"`
			SelectionRange textdoc.Range `json:"selectionRange"`
			Location       *struct {
				URI   string        `json:"uri"`
				Range textdoc.Range `json:"range"`
			} `json:"location"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			t.Fatalf("decode symbol %d: %v", index, err)
		}
		if item.Name != expected.name || item.Kind != expected.kind {
			t.Errorf("symbol %d = (%q, %d), want (%q, %d)", index, item.Name, item.Kind, expected.name, expected.kind)
		}
		if hierarchical {
			if item.SelectionRange != expected.selection {
				t.Errorf("symbol %q selectionRange = %+v, want %+v", item.Name, item.SelectionRange, expected.selection)
			}
			if item.Range.Start.Line > expected.selection.Start.Line || item.Range.End.Line < expected.selection.End.Line ||
				(item.Range.Start.Line == expected.selection.Start.Line && item.Range.Start.Character > expected.selection.Start.Character) ||
				(item.Range.End.Line == expected.selection.End.Line && item.Range.End.Character < expected.selection.End.Character) {
				t.Errorf("symbol %q range %+v does not contain selection %+v", item.Name, item.Range, expected.selection)
			}
			if item.Location != nil {
				t.Errorf("hierarchical symbol %q unexpectedly has a location", item.Name)
			}
		} else {
			if item.Location == nil {
				t.Errorf("legacy symbol %q has no location", item.Name)
				continue
			}
			if item.Location.URI != uri || item.Location.Range != expected.selection {
				t.Errorf("legacy symbol %q location = (%q, %+v), want (%q, %+v)", item.Name, item.Location.URI, item.Location.Range, uri, expected.selection)
			}
			if _, ok := rawField(raw, "selectionRange"); ok {
				t.Errorf("legacy symbol %q unexpectedly has selectionRange", item.Name)
			}
		}
	}
}

func rawField(raw json.RawMessage, name string) (json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return nil, false
	}
	field, ok := fields[name]
	return field, ok
}
