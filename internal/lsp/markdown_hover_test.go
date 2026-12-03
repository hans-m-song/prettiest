package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestMarkdownHeadingHoverAndTokens(t *testing.T) {
	const src = "# Engine room\n[go](#engine-room)"
	b, e := buildMarkdownBindings(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	d, e := textdoc.New(context.Background(), "untitled:md", "markdown", src, 1)
	if e != nil {
		t.Fatal(e)
	}
	w := navigationWork{ctx: context.Background(), snapshot: d, offset: strings.LastIndex(src, "engine")}
	v, e := w.markdownHeadingHover(b)
	if e != nil || v == nil || v.(map[string]any)["contents"].(completionMarkup).Value != "# Engine room" {
		t.Fatal(v, e)
	}
	tokens, e := w.bindingTokens(b)
	if e != nil {
		t.Fatal(e)
	}
	data := tokens.(map[string]any)["data"].([]int)
	if len(data) != 5 || data[0] != 1 {
		t.Fatal(data)
	}
}
