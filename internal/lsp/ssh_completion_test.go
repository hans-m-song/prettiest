package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestSSHCompletionWhileMirrorUpdates(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "host-1", "project")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "disk.tf"), []byte("variable \"on_disk\" {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	session := startProtocolSession(t)
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"rootUri": terraformTestFileURI(root), "capabilities": map[string]any{},
			"initializationOptions": map[string]any{"terraformRemoteMirrorBase": terraformTestFileURI(base), "terraformWorkspaceFiles": true}},
	})
	session.response(t, "1")
	session.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
	uri := terraformTestFileURI(filepath.Join(root, "main.tf"))
	const line = "output \"example\" { value = var."
	openDocument(t, session, uri, "terraform", 1, line+" }\n")
	openDocument(t, session, terraformTestFileURI(filepath.Join(root, "open.tf")), "terraform", 1, "variable \"unsaved\" {}\n")
	for i, bufferOnly := range []bool{true, false, true} {
		id := i + 2
		session.send(t, map[string]any{"jsonrpc": "2.0", "method": "textDocument/completion", "id": id,
			"params": map[string]any{"textDocument": map[string]string{"uri": uri}, "prettiestBufferOnly": bufferOnly,
				"position": textdoc.Position{Character: len(line)}}})
		response, _ := session.response(t, strconv.Itoa(id))
		var result moduleCompletionList
		if err := json.Unmarshal(response["result"], &result); err != nil {
			t.Fatalf("completion: %v (%s)", err, response["error"])
		}
		var labels []string
		for _, item := range result.Items {
			labels = append(labels, item.Label)
		}
		if !slices.Contains(labels, "unsaved") || slices.Contains(labels, "on_disk") == bufferOnly {
			t.Errorf("bufferOnly=%v: got %v", bufferOnly, labels)
		}
	}
	shutdownSession(t, session)
}
