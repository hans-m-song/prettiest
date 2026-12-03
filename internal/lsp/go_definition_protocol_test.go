package lsp

import (
	"encoding/json"
	"strconv"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestRunGoDefinitionUsesOpenSnapshotAndNegotiatedShape(t *testing.T) {
	const source = "package demo\r\n" +
		"const 𐐀 = 1\r\n" +
		"func Use() int { _ = \"🚀\"; return 𐐀 }\r\n"
	for _, test := range []struct {
		name  string
		uri   string
		links bool
	}{
		{name: "untitled links", uri: "untitled:definition.go", links: true},
		{name: "file locations", uri: "file:///prettiest-definition-test/main.go"},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := startProtocolSession(t)
			session.send(t, map[string]any{
				"jsonrpc": "2.0", "id": 1, "method": "initialize",
				"params": map[string]any{"capabilities": map[string]any{
					"textDocument": map[string]any{"definition": map[string]bool{"linkSupport": test.links}},
				}},
			})
			initialized, _ := session.response(t, "1")
			var result struct {
				Capabilities struct {
					DefinitionProvider bool   `json:"definitionProvider"`
					PositionEncoding   string `json:"positionEncoding"`
				}
			}
			if err := json.Unmarshal(initialized["result"], &result); err != nil ||
				!result.Capabilities.DefinitionProvider || result.Capabilities.PositionEncoding != "utf-16" {
				t.Fatalf("initialize response = %s, want definition support and UTF-16: %v", initialized["result"], err)
			}
			session.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
			openDocument(t, session, test.uri, "go", 1, source)

			origin := textdoc.Range{Start: textdoc.Position{Line: 2, Character: 34}, End: textdoc.Position{Line: 2, Character: 36}}
			target := textdoc.Range{Start: textdoc.Position{Line: 1, Character: 6}, End: textdoc.Position{Line: 1, Character: 8}}
			assertGoDefinition(t, session, 2, test.uri, test.links, origin, target)
			assertGoDefinition(t, session, 3, test.uri, test.links, origin, target)

			insert := textdoc.Position{Line: 1, Character: 0}
			session.send(t, map[string]any{
				"jsonrpc": "2.0", "method": "textDocument/didChange",
				"params": map[string]any{
					"textDocument": map[string]any{"uri": test.uri, "version": 2},
					"contentChanges": []textdoc.Change{{
						Range: &textdoc.Range{Start: insert, End: insert}, Text: "\r\n",
					}},
				},
			})
			origin.Start.Line++
			origin.End.Line++
			target.Start.Line++
			target.End.Line++
			assertGoDefinition(t, session, 4, test.uri, test.links, origin, target)

			splitSurrogate := origin.Start
			splitSurrogate.Character++
			bad := requestGoDefinition(t, session, 5, test.uri, splitSurrogate)
			var problem struct{ Code int }
			if err := json.Unmarshal(bad["error"], &problem); err != nil || problem.Code != invalidParams {
				t.Fatalf("split surrogate response = %s, want invalid params: %v", bad["error"], err)
			}

			session.send(t, map[string]any{
				"jsonrpc": "2.0", "method": "textDocument/didClose",
				"params": map[string]any{"textDocument": map[string]string{"uri": test.uri}},
			})
			unopened := requestGoDefinition(t, session, 6, test.uri, origin.Start)
			if string(unopened["result"]) != "[]" {
				t.Errorf("closed document result = %s, want []", unopened["result"])
			}
			shutdownSession(t, session)
		})
	}
}

func requestGoDefinition(t *testing.T, session *protocolSession, id int, uri string, position textdoc.Position) map[string]json.RawMessage {
	t.Helper()
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "textDocument/definition",
		"params": map[string]any{
			"textDocument": map[string]string{"uri": uri}, "position": position,
		},
	})
	response, _ := session.response(t, strconv.Itoa(id))
	return response
}

func assertGoDefinition(t *testing.T, session *protocolSession, id int, uri string, links bool, origin, target textdoc.Range) {
	t.Helper()
	response := requestGoDefinition(t, session, id, uri, origin.Start)
	if len(response["error"]) != 0 {
		t.Fatalf("Go definition returned error: %s", response["error"])
	}
	if links {
		var actual []navigationDefinitionLink
		want := navigationDefinitionLink{
			OriginSelectionRange: origin, TargetURI: uri, TargetRange: target, TargetSelectionRange: target,
		}
		if err := json.Unmarshal(response["result"], &actual); err != nil || len(actual) != 1 || actual[0] != want {
			t.Fatalf("Go definition links = %s, want %+v: %v", response["result"], want, err)
		}
		return
	}
	var actual []navigationLocation
	want := navigationLocation{URI: uri, Range: target}
	if err := json.Unmarshal(response["result"], &actual); err != nil || len(actual) != 1 || actual[0] != want {
		t.Fatalf("Go definition locations = %s, want %+v: %v", response["result"], want, err)
	}
}
