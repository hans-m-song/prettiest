package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestPythonHoverOnFunctionUse(t *testing.T) {
	src := "def size(x: int) -> int:\n    # Documentation belongs to the declaration.\n    \"\"\"Return the size.\"\"\"\n    return x\nanswer = size(4)\n"
	doc, err := textdoc.New(context.Background(), "untitled:demo", "python", src, 1)
	if err != nil {
		t.Fatal(err)
	}
	uses, err := buildPythonBindings(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	w := navigationWork{ctx: context.Background(), snapshot: doc, offset: strings.LastIndex(src, "size")}
	hover, err := w.pythonHover(uses)
	if err != nil || hover == nil {
		t.Fatal(hover, err)
	}
	h := hover.(map[string]any)["contents"].(completionMarkup)
	if h.Value != "def size(x: int) -> int:\n\nReturn the size." {
		t.Fatal(h.Value)
	}
}
