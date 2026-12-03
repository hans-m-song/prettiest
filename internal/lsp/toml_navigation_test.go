package lsp

import (
	"context"
	"strings"
	"testing"
)

func TestTOMLTablePathsSelectCorrectArrayElement(t *testing.T) {
	src := "[[fruit]]\n[fruit.physical]\ncolor='red'\n[[fruit]]\n[fruit.physical]\ncolor='green'\n[\"a.b\".child]\n['a.b']\n"
	b, e := buildTOMLBindings(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []struct{ use, decl int }{{strings.Index(src, "fruit.physical"), strings.Index(src, "fruit")}, {strings.LastIndex(src, "fruit.physical"), strings.LastIndex(src, "[[fruit") + 2}, {strings.Index(src, "\"a.b\""), strings.Index(src, "'a.b'")}} {
		_, dest, ok := b.lookup(p.use)
		if !ok || dest.Start != p.decl {
			t.Fatal(p, dest, ok)
		}
	}
	if _, _, ok := b.lookup(strings.Index(src, "red")); ok {
		t.Fatal("value resolved as table")
	}
}
