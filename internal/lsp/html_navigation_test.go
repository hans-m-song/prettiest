package lsp

import (
	"context"
	"strings"
	"testing"
)

func TestHTMLFragmentNavigation(t *testing.T) {
	src := `<a href="#caf%C3%A9">go</a><h1 ID=café>Hi</h1><area href='#café'><a href='other#café'></a><!-- <a href='#café'> --><template><i id="café"></i></template>`
	bindings, err := buildHTMLBindings(context.Background(), src)
	if err != nil || len(bindings.entries) != 3 {
		t.Fatal(bindings, err)
	}
	_, target, ok := bindings.lookup(strings.Index(src, "#") + 1)
	if !ok || src[target.Start:target.End] != "café" {
		t.Fatal(target)
	}
	uses, err := bindings.references(context.Background(), target.Start, false)
	if err != nil || len(uses) != 2 {
		t.Fatal(uses, err)
	}
	for _, extra := range []string{`<i id='café'></i>`, `<base href='/different/'>`} {
		other, err := buildHTMLBindings(context.Background(), src+extra)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, ok := other.lookup(strings.Index(src, "#")); ok {
			t.Fatal(extra)
		}
	}
}
