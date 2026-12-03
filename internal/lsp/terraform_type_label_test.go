package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestTerraformCustomProviderTypeLabels(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "host-1", "project")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	path := filepath.Join(cache, strings.Repeat("a", 64)+".json")
	const provider = "registry.terraform.io/hans-m-song/awscontrib"
	versions := map[string]string{provider: "1.2.3"}
	schema, err := json.Marshal(map[string]any{
		"prettiest_provider_versions": versions,
		"provider_schemas": map[string]any{provider: map[string]any{
			"resource_schemas":    map[string]any{"awscontrib_example_resource": map[string]any{"block": map[string]any{}}},
			"data_source_schemas": map[string]any{"awscontrib_example_data": map[string]any{"block": map[string]any{}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, schema, 0600); err != nil {
		t.Fatal(err)
	}
	session := startProtocolSession(t)
	session.send(t, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{
		"rootUri": terraformTestFileURI(root), "capabilities": map[string]any{},
		"initializationOptions": map[string]any{"terraformRemoteMirrorBase": terraformTestFileURI(base), "terraformSchemaDirectory": terraformTestFileURI(cache), "terraformWorkspaceFiles": true},
	}})
	session.response(t, "1")
	session.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
	session.send(t, map[string]any{"jsonrpc": "2.0", "method": "prettiest/terraformSchemaCache", "params": map[string]any{
		"rootUri": terraformTestFileURI(root), "cacheUri": terraformTestFileURI(path), "wanted": versions, "exported": versions,
	}})
	const source = `terraform {
  required_providers {
    aws = { source = "hashicorp/aws" }
    awscontrib = { source = "hans-m-song/awscontrib" }
  }
}
resource "awscontrib_" "name" {}
data "awscontrib_" "name" {}
`
	uri := terraformTestFileURI(filepath.Join(root, "main.tf"))
	openDocument(t, session, uri, "terraform", 1, source)
	id := 1
	for _, bufferOnly := range []bool{false, true} {
		for i, kind := range []string{"resource", "data"} {
			id++
			line := 6 + i
			start := len(kind) + 2
			end := start + len("awscontrib_")
			session.send(t, map[string]any{"jsonrpc": "2.0", "id": id, "method": "textDocument/completion", "params": map[string]any{
				"textDocument": map[string]string{"uri": uri}, "position": textdoc.Position{Line: line, Character: end}, "prettiestBufferOnly": bufferOnly,
			}})
			response, _ := session.response(t, strconv.Itoa(id))
			var list argumentCompletionList
			if err := json.Unmarshal(response["result"], &list); err != nil {
				t.Fatal(err)
			}
			wantRange := textdoc.Range{Start: textdoc.Position{Line: line, Character: start}, End: textdoc.Position{Line: line, Character: end}}
			wantName := "awscontrib_example_" + kind
			if len(list.Items) != 1 || list.Items[0].Label != wantName || list.Items[0].TextEdit.Range != wantRange || list.Items[0].TextEdit.NewText != wantName {
				t.Fatalf("%s (bufferOnly=%v): %+v", kind, bufferOnly, list.Items)
			}
		}
	}
	shutdownSession(t, session)
}
