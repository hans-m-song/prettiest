package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestTerraformLocalModuleObjectCompletion(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	const variable = `variable "office_network" {
  type = object({
    public_ip = string
    office_cidrs = set(string)
    peer = optional(object({ address = string }))
    peers = list(object({ address = string }))
    labels = map(string)
  })
}`
	if err := os.WriteFile(filepath.Join(child, "variables.tf"), []byte(variable), 0600); err != nil {
		t.Fatal(err)
	}
	s := startProtocolSession(t)
	s.send(t, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"rootUri": terraformTestFileURI(root), "capabilities": map[string]any{}}})
	s.response(t, "1")
	s.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
	for i, tc := range []struct {
		body string
		want []string
		edit string
	}{
		{"{|}", []string{"labels", "office_cidrs", "peer", "peers", "public_ip"}, ""},
		{"{\n  |\n}", []string{"labels", "office_cidrs", "peer", "peers", "public_ip"}, ""},
		{"{ public_ip = \"example\", off| }", []string{"office_cidrs"}, "office_cidrs = "},
		{"{ public_ip = \"example\", | }", []string{"labels", "office_cidrs", "peer", "peers"}, ""},
		{"{ peer = { ad| } }", []string{"address"}, "address = "},
		{"{ peers = [{ ad| }] }", []string{"address"}, "address = "},
		{"{ pub|lic_ip = \"keep\" }", []string{"public_ip"}, "public_ip"},
		{"{ labels = { | } }", nil, ""},
		{"{ public_ip = \"pu|b\" }", nil, ""},
	} {
		name := "caller" + strconv.Itoa(i)
		uri := terraformTestFileURI(filepath.Join(root, name+".tf"))
		src := "module \"" + name + "\" {\n  source = \"./child\"\n  office_network = " + tc.body + "\n}\n"
		before, after, _ := strings.Cut(src, "|")
		pos := textdoc.Position{Line: strings.Count(before, "\n"), Character: len(before) - strings.LastIndexByte(before, '\n') - 1}
		openDocument(t, s, uri, "terraform", 1, before+after)
		id := i + 2
		s.send(t, map[string]any{"jsonrpc": "2.0", "id": id, "method": "textDocument/completion", "params": map[string]any{"textDocument": map[string]string{"uri": uri}, "position": pos}})
		resp, _ := s.response(t, strconv.Itoa(id))
		var list argumentCompletionList
		if err := json.Unmarshal(resp["result"], &list); err != nil {
			t.Fatal(err, string(resp["error"]))
		}
		if tc.body == "{|}" && !slices.ContainsFunc(list.Items, func(item terraformCompletionItem) bool { return item.Label == "for … in … : … => …" }) {
			t.Error("empty object lost its comprehension snippet")
		}
		var labels []string
		for _, item := range list.Items {
			if item.Label == "for … in … : … => …" {
				continue
			}
			labels = append(labels, item.Label)
			if tc.edit != "" && strings.TrimPrefix(strings.TrimRight(item.TextEdit.NewText, "\n"), "\n\t") != tc.edit {
				t.Errorf("%s: edit %q", tc.body, item.TextEdit.NewText)
			}
		}
		slices.Sort(labels)
		if !slices.Equal(labels, tc.want) {
			t.Errorf("%s: got %v want %v", tc.body, labels, tc.want)
		}
	}
	shutdownSession(t, s)
}
