package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"reflect"
	"strings"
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

func TestPythonTokensUseDeclarationClass(t *testing.T) {
	const src = "class Box:\n def run(self): return self\ndef build(count): return Box()\nb=build(3)"
	b, e := buildPythonBindings(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	for _, item := range []struct {
		name string
		kind int
	}{{"Box", tokenClass}, {"run", tokenMethod}, {"self", tokenParameter}, {"build", tokenFunction}, {"count", tokenParameter}} {
		_, target, ok := b.lookup(strings.LastIndex(src, item.name))
		if !ok || b.tokenClassAt(int32(target.Start)) != item.kind {
			t.Fatal(item, target)
		}
	}
}
