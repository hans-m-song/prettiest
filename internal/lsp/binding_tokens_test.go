package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"reflect"
	"testing"
)

func TestYAMLSemanticTokensFollowResolvedNames(t *testing.T) {
	const src = "a: &𐐀 yes\r\nb: *𐐀\nc: *missing"
	d, e := textdoc.New(context.Background(), "untitled:yaml", "yaml", src, 1)
	if e != nil {
		t.Fatal(e)
	}
	b, e := buildYAMLBindings(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	w := navigationWork{ctx: context.Background(), snapshot: d}
	v, e := w.bindingTokens(b)
	if e != nil || !reflect.DeepEqual(v.(map[string]any)["data"], []int{0, 3, 3, 8, 1, 1, 3, 3, 8, 0}) {
		t.Fatal(v, e)
	}
}
