package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestTOMLKeyTypeHover(t *testing.T) {
	const src = "[[server]]\n\"log.level\" = 3\nenabled = true\nconfig = { hosts = [] }\n"
	d, e := textdoc.New(context.Background(), "untitled:config", "toml", src, 1)
	if e != nil {
		t.Fatal(e)
	}
	for key, want := range map[string]string{"server": "server (array of tables)", "log.level": "server.\"log.level\" (integer)", "enabled": "server.enabled (bool)", "config": "server.config (inline table)", "true": ""} {
		w := navigationWork{ctx: context.Background(), snapshot: d, offset: strings.Index(src, key)}
		h, e := w.tomlHover()
		if e != nil {
			t.Fatal(e)
		}
		if h == nil && want == "" {
			continue
		}
		if h == nil || h.(map[string]any)["contents"].(completionMarkup).Value != want {
			t.Fatal(key, h)
		}
	}
}
