package lsp

import (
	"context"
	"strings"
	"testing"
)

func TestCSSCustomPropertyReferences(t *testing.T) {
	src := `:root { --ink: red; --bg: white; } a { color: var(--ink, var(--bg)); content: "var(--ink)"; } /* var(--ink) */`
	b, e := buildCSSBindings(context.Background(), src)
	if e != nil || len(b.entries) != 4 {
		t.Fatal(b, e)
	}
	for _, name := range []string{"--ink", "--bg"} {
		target := strings.Index(src, name)
		uses, e := b.references(context.Background(), target, false)
		if e != nil || len(uses) != 1 || uses[0].Start != strings.Index(src, "var("+name)+4 {
			t.Fatal(uses, e)
		}
	}
	b, e = buildCSSBindings(context.Background(), src+" b {--ink:blue}")
	if e != nil || len(b.entries) != 2 {
		t.Fatal(b, e)
	}
}
