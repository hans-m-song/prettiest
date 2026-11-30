package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestRunTerraformModuleInputHoverDescribesChildVariable(t *testing.T) {
	root := t.TempDir()
	callerPath := filepath.Join(root, "main.tf")
	childDirectory := filepath.Join(root, "modules", "network")
	childPath := filepath.Join(childDirectory, "variables.tf")
	caller := "module \"network\" {\n  source = \"./modules/network\"\n  settings = {}\n}\n"
	child := `variable "settings" {
  type = object({
    endpoint = string
    limits = object({
      burst = number
      window = string
    })
    tags = optional(map(string), {})
  })
  nullable = false
  description = "Settings consumed by the network child."
}
`
	if err := os.MkdirAll(childDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(callerPath, []byte(caller), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(childPath, []byte(child), 0o600); err != nil {
		t.Fatal(err)
	}

	session := startProtocolSession(t)
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"rootUri":               terraformTestFileURI(root),
			"initializationOptions": map[string]any{"terraformWorkspaceFiles": true},
			"capabilities": map[string]any{
				"textDocument": map[string]any{"publishDiagnostics": map[string]bool{"versionSupport": true}},
			},
		},
	})
	initialized, _ := session.response(t, "1")
	if len(initialized["error"]) != 0 {
		t.Fatalf("initialize returned error: %s", initialized["error"])
	}
	session.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "method": "prettiest/terraformWorkspaceTrust",
		"params": map[string]bool{"trusted": true},
	})
	callerURI := terraformTestFileURI(callerPath)
	openDocument(t, session, callerURI, "terraform", 1, caller)
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "textDocument/hover",
		"params": map[string]any{
			"textDocument": map[string]string{"uri": callerURI},
			"position":     textdoc.Position{Line: 2, Character: 5},
		},
	})
	response, _ := session.response(t, "2")
	if len(response["error"]) != 0 {
		t.Fatalf("textDocument/hover returned error: %s", response["error"])
	}
	var hover struct {
		Contents struct {
			Kind  string `json:"kind"`
			Value string `json:"value"`
		} `json:"contents"`
		Range textdoc.Range `json:"range"`
	}
	if err := json.Unmarshal(response["result"], &hover); err != nil {
		t.Fatalf("decode hover result: %v", err)
	}
	if hover.Contents.Kind != "markdown" {
		t.Errorf("hover kind = %q, want markdown", hover.Contents.Kind)
	}
	wantRange := textdoc.Range{
		Start: textdoc.Position{Line: 2, Character: 2},
		End:   textdoc.Position{Line: 2, Character: 10},
	}
	if hover.Range != wantRange {
		t.Errorf("hover range = %+v, want module input name range %+v", hover.Range, wantRange)
	}
	for _, want := range []string{
		"var.settings",
		"object({",
		"endpoint = string",
		"limits = object({",
		"burst = number",
		"window = string",
		"tags = optional(map(string), {})",
		"**Required:** yes",
		"**Default:** not declared",
		"**Nullable:** `false`",
		"Settings consumed by the network child.",
	} {
		if !strings.Contains(hover.Contents.Value, want) {
			t.Errorf("hover markdown missing %q:\n%s", want, hover.Contents.Value)
		}
	}
	shutdownSession(t, session)
}
