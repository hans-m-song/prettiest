package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestScriptDeclarationDocumentation(t *testing.T) {
	for _, id := range []string{"typescript", "javascript", "javascriptreact"} {
		src := "/**\n * Compute the result.\n */\nexport function compute(x) { return x; }\nconst value = compute(7);"
		d, e := textdoc.New(context.Background(), "untitled:script", id, src, 1)
		if e != nil {
			t.Fatal(e)
		}
		b, e := buildScriptBindings(context.Background(), src, id)
		if e != nil {
			t.Fatal(e)
		}
		w := navigationWork{ctx: context.Background(), snapshot: d, offset: strings.LastIndex(src, "compute")}
		v, e := w.scriptHover(b)
		if e != nil || v == nil || v.(map[string]any)["contents"].(completionMarkup).Value != "function compute(x)\n\nCompute the result." {
			t.Fatal(id, v, e)
		}
	}
}
