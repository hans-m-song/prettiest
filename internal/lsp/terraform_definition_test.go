package lsp

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestRunTerraformDefinitionResponseMatchesLinkSupport(t *testing.T) {
	const source = "variable \"region\" {}\noutput \"zone\" { value = format(\"🚀%s\", var.region) }\n"
	for _, tc := range []struct {
		name        string
		linkSupport bool
	}{
		{name: "definition link", linkSupport: true},
		{name: "legacy location"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "main.tf")
			if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			rootURI := terraformTestFileURI(root)
			fileURI := terraformTestFileURI(file)
			session := startProtocolSession(t)
			session.send(t, map[string]any{
				"jsonrpc": "2.0", "id": 1, "method": "initialize",
				"params": map[string]any{
					"rootUri": rootURI,
					"capabilities": map[string]any{
						"textDocument": map[string]any{
							"definition": map[string]bool{"linkSupport": tc.linkSupport},
						},
					},
				},
			})
			initialized, _ := session.response(t, "1")
			if len(initialized["error"]) != 0 {
				t.Fatalf("initialize returned error: %s", initialized["error"])
			}
			var initializeResult struct {
				Capabilities struct {
					PositionEncoding string `json:"positionEncoding"`
				} `json:"capabilities"`
			}
			if err := json.Unmarshal(initialized["result"], &initializeResult); err != nil {
				t.Fatalf("decode initialize result: %v", err)
			}
			if initializeResult.Capabilities.PositionEncoding != "utf-16" {
				t.Fatalf("positionEncoding = %q, want utf-16", initializeResult.Capabilities.PositionEncoding)
			}
			session.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
			openDocument(t, session, fileURI, "terraform", 1, source)
			session.send(t, map[string]any{
				"jsonrpc": "2.0", "id": 2, "method": "textDocument/definition",
				"params": map[string]any{
					"textDocument": map[string]string{"uri": fileURI},
					"position":     textdoc.Position{Line: 1, Character: 45},
				},
			})
			response, _ := session.response(t, "2")
			if len(response["error"]) != 0 {
				t.Fatalf("textDocument/definition returned error: %s", response["error"])
			}
			var items []map[string]json.RawMessage
			if err := json.Unmarshal(response["result"], &items); err != nil || len(items) != 1 {
				t.Fatalf("definition result = %s, want one location", response["result"])
			}
			wantTarget := textdoc.Range{
				Start: textdoc.Position{Line: 0, Character: 10},
				End:   textdoc.Position{Line: 0, Character: 16},
			}
			if tc.linkSupport {
				var origin, targetRange, targetSelectionRange textdoc.Range
				if err := json.Unmarshal(items[0]["originSelectionRange"], &origin); err != nil {
					t.Fatalf("decode originSelectionRange: %v", err)
				}
				wantOrigin := textdoc.Range{
					Start: textdoc.Position{Line: 1, Character: 39},
					End:   textdoc.Position{Line: 1, Character: 49},
				}
				if origin != wantOrigin {
					t.Errorf("originSelectionRange = %+v, want full var.region range %+v", origin, wantOrigin)
				}
				var uri string
				if err := json.Unmarshal(items[0]["targetUri"], &uri); err != nil || uri != fileURI {
					t.Errorf("targetUri = %q, want %q (error %v)", uri, fileURI, err)
				}
				if err := json.Unmarshal(items[0]["targetRange"], &targetRange); err != nil || targetRange != wantTarget {
					t.Errorf("targetRange = %+v, want %+v (error %v)", targetRange, wantTarget, err)
				}
				if err := json.Unmarshal(items[0]["targetSelectionRange"], &targetSelectionRange); err != nil || targetSelectionRange != wantTarget {
					t.Errorf("targetSelectionRange = %+v, want %+v (error %v)", targetSelectionRange, wantTarget, err)
				}
				if _, ok := items[0]["uri"]; ok {
					t.Errorf("DefinitionLink unexpectedly has Location uri field: %s", items[0]["uri"])
				}
			} else {
				var uri string
				var target textdoc.Range
				if err := json.Unmarshal(items[0]["uri"], &uri); err != nil || uri != fileURI {
					t.Errorf("legacy location uri = %q, want %q (error %v)", uri, fileURI, err)
				}
				if err := json.Unmarshal(items[0]["range"], &target); err != nil || target != wantTarget {
					t.Errorf("legacy location range = %+v, want %+v (error %v)", target, wantTarget, err)
				}
				if _, ok := items[0]["originSelectionRange"]; ok {
					t.Errorf("legacy Location unexpectedly has originSelectionRange: %s", items[0]["originSelectionRange"])
				}
				if _, ok := items[0]["targetUri"]; ok {
					t.Errorf("legacy Location unexpectedly has targetUri: %s", items[0]["targetUri"])
				}
			}
			shutdownSession(t, session)
		})
	}
}

func terraformTestFileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}
