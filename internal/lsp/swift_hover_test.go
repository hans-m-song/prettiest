package lsp

import (
	"context"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestSwiftFunctionDocumentationHover(t *testing.T) {
	const src = "/// Calculate speed.\nfunc speed(_ value: Int) -> Int { value }\nlet result = speed(2)\n"
	b, e := buildSwiftBindings(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	d, e := textdoc.New(context.Background(), "untitled:swift", "swift", src, 1)
	if e != nil {
		t.Fatal(e)
	}
	w := navigationWork{ctx: context.Background(), snapshot: d, offset: strings.LastIndex(src, "speed")}
	v, e := w.swiftHover(b)
	if e != nil || v == nil || v.(map[string]any)["contents"].(completionMarkup).Value != "func speed(_ value: Int) -> Int\n\nCalculate speed." {
		t.Fatal(v, e)
	}
}

func TestSwiftSemanticTokensClassifyFunctionAndParameter(t *testing.T) {
	const src = "func speed(_ value: Int) -> Int { value }\nlet result = speed(2)\n"
	b, e := buildSwiftBindings(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	d, e := textdoc.New(context.Background(), "untitled:swift", "swift", src, 1)
	if e != nil {
		t.Fatal(e)
	}
	w := navigationWork{ctx: context.Background(), snapshot: d}
	v, e := w.swiftTokens(b)
	if e != nil {
		t.Fatal(e)
	}
	counts := map[int]int{}
	data := v.(map[string]any)["data"].([]int)
	for i := 0; i < len(data); i += 5 {
		counts[data[i+3]]++
	}
	if counts[tokenFunction] != 2 || counts[tokenParameter] != 2 {
		t.Fatal(data, counts)
	}
}
