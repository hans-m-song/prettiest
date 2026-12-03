package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestJSONSchemaRefHover(t *testing.T) {
	const src = `{"$defs":{"port":{"title":"Port","type":["integer","null"],"description":"Listening port."}},"$ref":"#/$defs/port"}`
	doc, e := textdoc.New(context.Background(), "untitled:json", "json", src, 1)
	if e != nil {
		t.Fatal(e)
	}
	b, e := buildJSONBindings(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	w := navigationWork{ctx: context.Background(), snapshot: doc, offset: strings.LastIndex(src, "port")}
	v, e := w.jsonSchemaHover(b)
	if e != nil || v == nil || v.(map[string]any)["contents"].(completionMarkup).Value != "Port\n\nType: integer | null\n\nListening port." {
		t.Fatal(v, e)
	}
}
