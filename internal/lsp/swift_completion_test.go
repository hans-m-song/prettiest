package lsp

import (
	"context"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestSwiftParameterCompletion(t *testing.T) {
	src := "func compute(_ amount: Int) -> Int { return amo }\n"
	d, e := textdoc.New(context.Background(), "untitled:swift", "swift", src, 1)
	if e != nil {
		t.Fatal(e)
	}
	w := navigationWork{ctx: context.Background(), snapshot: d, offset: len(src) - 3}
	v, e := w.swiftCompletions()
	if e != nil {
		t.Fatal(e)
	}
	items := v.([]moduleCompletionItem)
	if len(items) != 1 || items[0].Label != "amount" {
		t.Fatal(items)
	}
}
