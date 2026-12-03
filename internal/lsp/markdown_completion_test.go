package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestMarkdownFragmentCompletion(t *testing.T) {
	for _, entry := range []string{"[go](#", "[go](#en", "[go](#en)", " `[go](#en)`", "\n```\n[go](#en)\n```"} {
		src := "# Engine\n## Engine\n" + entry
		d, e := textdoc.New(context.Background(), "untitled:md", "markdown", src, 1)
		if e != nil {
			t.Fatal(e)
		}
		offset := strings.LastIndex(src, "#") + 1
		if strings.HasPrefix(src[offset:], "en") {
			offset += 2
		}
		w := navigationWork{ctx: context.Background(), snapshot: d, offset: offset}
		raw, e := w.markdownCompletions()
		if e != nil {
			t.Fatal(e)
		}
		l := raw.([]moduleCompletionItem)
		if entry[0] != '[' {
			if len(l) != 0 {
				t.Fatal(entry, l)
			}
			continue
		}
		if len(l) != 2 || l[0].Label != "#engine" || l[1].Edit.NewText != "#engine-1" {
			t.Fatal(entry, l)
		}
	}
}
