package lsp

import (
	"context"
	"encoding/json"
	"prettiest/internal/lsp/textdoc"
	"strconv"
	"strings"
	"testing"
)

func TestGoLocalIntelligence(t *testing.T) {
	src := "package demo\n// Count is the current number.\nconst Count = 42\nfunc example(argument int) { local := 1; _ = local; _ = argument; _ = Count }\n"
	doc, err := textdoc.New(context.Background(), "untitled:example.go", "go", src, 1)
	if err != nil {
		t.Fatal(err)
	}
	work := navigationWork{ctx: context.Background(), snapshot: doc, offset: strings.LastIndex(src, "Count")}
	value, err := work.goHover()
	if err != nil || value == nil {
		t.Fatal(value, err)
	}
	info := value.(map[string]any)["contents"].(completionMarkup)
	if !strings.Contains(info.Value, "42") || !strings.Contains(info.Value, "Count is the current number.") {
		t.Fatal(info)
	}
	work.offset = strings.LastIndex(src, "local") + 2
	raw, err := work.goCompletions()
	if err != nil {
		t.Fatal(err)
	}
	items := raw.([]map[string]any)
	if len(items) != 1 || items[0]["label"] != "local" {
		t.Fatal(items)
	}
	work.offset = strings.Index(src, "// Count") + 5
	raw, err = work.goCompletions()
	if err != nil || len(raw.([]any)) != 0 {
		t.Fatal(raw, err)
	}
}

func TestGoMemberCompletionWhileTyping(t *testing.T) {
	for _, ending := range []string{"b.", "b.R"} {
		src := "package demo\ntype Base struct{ Rate int };type Box struct{Base};func(b *Box) Reset(){}\nfunc use(b Box){ _ = " + ending + " }"
		doc, err := textdoc.New(context.Background(), "untitled:box.go", "go", src, 1)
		if err != nil {
			t.Fatal(err)
		}
		w := navigationWork{ctx: context.Background(), snapshot: doc, offset: strings.LastIndex(src, ending) + len(ending)}
		raw, err := w.goCompletions()
		if err != nil {
			t.Fatal(err)
		}
		labels := map[string]bool{}
		items, ok := raw.([]map[string]any)
		if !ok {
			t.Fatalf("missing members: %+v", raw)
		}
		for _, item := range items {
			labels[item["label"].(string)] = true
		}
		if !labels["Rate"] || !labels["Reset"] || labels["Base"] != (ending == "b.") {
			t.Fatalf("%s: %+v", ending, items)
		}
	}
}

func TestGoTypedTokensUseUTF16AndPreserveTerraformIndex(t *testing.T) {
	src := "package demo\r\nconst 𐐀=1\r\nvar _=𐐀\r\n"
	d, _ := textdoc.New(context.Background(), "untitled:x.go", "go", src, 1)
	w := navigationWork{ctx: context.Background(), snapshot: d}
	raw, err := w.goTokens()
	if err != nil {
		t.Fatal(err)
	}
	data := raw.(map[string]any)["data"].([]int)
	found := 0
	line, col := 0, 0
	for i := 0; i < len(data); i += 5 {
		line += data[i]
		if data[i] == 0 {
			col += data[i+1]
		} else {
			col = data[i+1]
		}
		if data[i+2] == 2 && editorTokenTypes[data[i+3]] == "variable" && col == 6 {
			if line == 1 && data[i+4] == 3 || line == 2 && data[i+4] == 2 {
				found++
			}
		}
	}
	if found != 2 || editorTokenTypes[0] != "terraformAddress" {
		t.Fatal(data)
	}
}

func TestRunGoIntelligenceOnUnsavedBuffer(t *testing.T) {
	const uri = "untitled:live.go"
	s := startProtocolSession(t)
	initializeSession(t, s)
	openDocument(t, s, uri, "go", 1, "package demo\n// Rate is in Hz.\nconst Rate=7\nfunc use(){ _=Rate }\n")
	query := func(id int, method string, pos textdoc.Position) json.RawMessage {
		s.send(t, map[string]any{"id": id, "jsonrpc": "2.0", "method": method, "params": map[string]any{"textDocument": map[string]string{"uri": uri}, "position": pos}})
		resp, _ := s.response(t, strconv.Itoa(id))
		if resp["error"] != nil {
			t.Fatal(string(resp["error"]))
		}
		return resp["result"]
	}
	point := textdoc.Position{Line: 3, Character: 15}
	if h := query(2, "textDocument/hover", point); !strings.Contains(string(h), "Rate is in Hz.") {
		t.Fatal(string(h))
	}
	if c := query(3, "textDocument/completion", point); !strings.Contains(string(c), `"label":"Rate"`) {
		t.Fatal(string(c))
	}
	if h := query(4, "textDocument/semanticTokens/full", point); !strings.Contains(string(h), `"data":[`) || strings.Contains(string(h), `"data":[]`) {
		t.Fatal(string(h))
	}
	l := query(5, "textDocument/codeLens", point)
	if !strings.Contains(string(l), "1 reference in this file") {
		t.Fatal(string(l))
	}
	shutdownSession(t, s)
}

func TestGoFieldHoverOnSelector(t *testing.T) {
	const src = "package demo\ntype Box struct {\n // Width in pixels.\n Width int\n}\nfunc read(b Box) int { return b.Width }"
	d, err := textdoc.New(context.Background(), "untitled:box.go", "go", src, 1)
	if err != nil {
		t.Fatal(err)
	}
	w := navigationWork{ctx: context.Background(), snapshot: d, offset: strings.LastIndex(src, "Width")}
	v, err := w.goHover()
	if err != nil || v == nil || !strings.Contains(v.(map[string]any)["contents"].(completionMarkup).Value, "Width in pixels.") {
		t.Fatal(v, err)
	}
}
