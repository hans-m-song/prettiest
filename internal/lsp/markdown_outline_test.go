package lsp

import (
	"context"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestMarkdownOutlineHierarchyAndCRLFSpans(t *testing.T) {
	const source = "# 🚀 Root ###\r\n" +
		"intro\r\n" +
		"```md\r\n" +
		"# Hidden\r\n" +
		"```\r\n" +
		"## Child **bold**\r\n" +
		"child 🚀 body\r\n" +
		"# Tail\r\n" +
		"\r\n" +
		"Under\r\n" +
		"=====\r\n" +
		"last"

	symbols, err := markdownOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 3 {
		t.Fatalf("got %d top-level symbols, want 3: %+v", len(symbols), symbols)
	}

	rootEnd := strings.Index(source, "child 🚀 body") + len("child 🚀 body")
	childStart := strings.Index(source, "## Child")
	tailStart := strings.Index(source, "# Tail")
	setextStart := strings.Index(source, "Under\r\n")
	want := []outlineSymbol{
		{
			Name: "# 🚀 Root", Kind: markdownSymbolString,
			Range:     outlineSpan{Start: 0, End: rootEnd},
			Selection: outlineSpan{Start: 0, End: rootEnd},
			Children: []outlineSymbol{{
				Name: "## Child bold", Kind: markdownSymbolString,
				Range:     outlineSpan{Start: childStart, End: rootEnd},
				Selection: outlineSpan{Start: childStart, End: rootEnd},
			}},
		},
		{
			Name: "# Tail", Kind: markdownSymbolString,
			Range:     outlineSpan{Start: tailStart, End: setextStart - len("\r\n")},
			Selection: outlineSpan{Start: tailStart, End: setextStart - len("\r\n")},
		},
		{
			Name: "# Under", Kind: markdownSymbolString,
			Range:     outlineSpan{Start: setextStart, End: len(source)},
			Selection: outlineSpan{Start: setextStart, End: len(source)},
		},
	}
	assertMarkdownOutline(t, symbols, want)

	document, err := textdoc.New(context.Background(), "untitled:outline.md", "markdown", source, 1)
	if err != nil {
		t.Fatal(err)
	}
	mapping := outlineMapping{ctx: context.Background(), snapshot: document, label: "Markdown"}
	rootRange, err := mapping.convertRange(symbols[0].Range)
	if err != nil {
		t.Fatal(err)
	}
	wantRootRange := textdoc.Range{
		Start: textdoc.Position{Line: 0, Character: 0},
		End:   textdoc.Position{Line: 6, Character: 13},
	}
	if rootRange != wantRootRange {
		t.Errorf("root LSP range = %+v, want %+v", rootRange, wantRootRange)
	}
	tailRange, err := mapping.convertRange(symbols[1].Range)
	if err != nil {
		t.Fatal(err)
	}
	wantTailRange := textdoc.Range{
		Start: textdoc.Position{Line: 7, Character: 0},
		End:   textdoc.Position{Line: 8, Character: 0},
	}
	if tailRange != wantTailRange {
		t.Errorf("tail LSP range = %+v, want %+v", tailRange, wantTailRange)
	}
	setextRange, err := mapping.convertRange(symbols[2].Range)
	if err != nil {
		t.Fatal(err)
	}
	wantSetextRange := textdoc.Range{
		Start: textdoc.Position{Line: 9, Character: 0},
		End:   textdoc.Position{Line: 11, Character: 4},
	}
	if setextRange != wantSetextRange {
		t.Errorf("Setext LSP range = %+v, want %+v", setextRange, wantSetextRange)
	}
}

func TestMarkdownOutlineEmptyATXHeadingAndCancellation(t *testing.T) {
	const source = "##\r\n# Visible\n"
	symbols, err := markdownOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 2 {
		t.Fatalf("got %d symbols, want 2: %+v", len(symbols), symbols)
	}
	if symbols[0].Name != "## " || symbols[0].Range != (outlineSpan{Start: 0, End: 2}) {
		t.Errorf("empty heading = %+v, want name %q and span [0,2)", symbols[0], "## ")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := markdownOutline(ctx, "# Cancelled"); err != context.Canceled {
		t.Errorf("cancelled markdownOutline error = %v, want context.Canceled", err)
	}
}

func assertMarkdownOutline(t *testing.T, got, want []outlineSymbol) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d symbols, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].Kind != want[i].Kind || got[i].Range != want[i].Range || got[i].Selection != want[i].Selection {
			t.Errorf("symbol %d = (%q, kind %d, range %+v, selection %+v), want (%q, kind %d, range %+v, selection %+v)",
				i, got[i].Name, got[i].Kind, got[i].Range, got[i].Selection,
				want[i].Name, want[i].Kind, want[i].Range, want[i].Selection)
		}
		assertMarkdownOutline(t, got[i].Children, want[i].Children)
	}
}
