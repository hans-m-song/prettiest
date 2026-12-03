package lsp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestHTMLOutlineMatchesVSCodeHTMLSymbols(t *testing.T) {
	// The expected document-symbol shape was observed with
	// vscode-html-languageservice@5.6.0 findDocumentSymbols2.
	const source = "<!doctype html>\n" +
		"<main id=\"app\" class=\"shell app\">\n" +
		"  <h1 class=\"title\">Café 🚀</h1>\n" +
		"  <img src=\"x\" class=\"icon\" />\n" +
		"  <style>.x { color: red; }</style>\n" +
		"  <script>const x = 1;</script>\n" +
		"</main>"

	span := func(start, end string) outlineSpan {
		offset := strings.Index(source, start)
		if offset < 0 {
			t.Fatalf("test source is missing %q", start)
		}
		endOffset := strings.Index(source[offset:], end)
		if endOffset < 0 {
			t.Fatalf("test source after %q is missing %q", start, end)
		}
		return outlineSpan{Start: offset, End: offset + endOffset + len(end)}
	}
	whole := func(name string, span outlineSpan, children ...outlineSymbol) outlineSymbol {
		return outlineSymbol{Name: name, Kind: symbolField, Range: span, Selection: span, Children: children}
	}
	want := []outlineSymbol{
		whole("main#app.shell.app", span("<main", "</main>"),
			whole("h1.title", span("<h1", "</h1>")),
			whole("img.icon", span("<img", "/>")),
			whole("style", span("<style>", "</style>")),
			whole("script", span("<script>", "</script>")),
		),
	}

	got, err := htmlOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("HTML symbols = %+v, want VS Code HTML language service 5.6.0 shape %+v", got, want)
	}
}

func TestHTMLOutlineMatchesVSCodeMismatchedAndVoidElementRanges(t *testing.T) {
	// The HTML service closes void tags at their opening tag and closes
	// mismatched descendants at the matching ancestor's end-tag start.
	const source = "<main><img><section><p>x</p></main><footer />"
	start := func(text string) int {
		offset := strings.Index(source, text)
		if offset < 0 {
			t.Fatalf("test source is missing %q", text)
		}
		return offset
	}
	span := func(opening, closing string) outlineSpan {
		begin := start(opening)
		end := strings.Index(source[begin:], closing)
		if end < 0 {
			t.Fatalf("test source after %q is missing %q", opening, closing)
		}
		return outlineSpan{Start: begin, End: begin + end + len(closing)}
	}
	whole := func(name string, span outlineSpan, children ...outlineSymbol) outlineSymbol {
		return outlineSymbol{Name: name, Kind: symbolField, Range: span, Selection: span, Children: children}
	}
	mainClose := start("</main>")
	imgStart := start("<img")
	imgEnd := start("<img>") + len("<img>")
	sectionStart := start("<section>")
	want := []outlineSymbol{
		whole("main", outlineSpan{Start: start("<main>"), End: mainClose + len("</main>")},
			whole("img", outlineSpan{Start: imgStart, End: imgEnd}),
			whole("section", outlineSpan{Start: sectionStart, End: mainClose},
				whole("p", span("<p>", "</p>")),
			),
		),
		whole("footer", span("<footer", "/>")),
	}

	got, err := htmlOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("HTML symbols = %+v, want %+v", got, want)
	}
}

func TestHTMLOutlineToleratesIncompleteElements(t *testing.T) {
	// VS Code HTML language service 5.6.0 retains unclosed elements through EOF.
	const source = "<main id=\"root\"><section><h1>open"
	symbols, err := htmlOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 1 || symbols[0].Name != "main#root" || symbols[0].Range != (outlineSpan{Start: 0, End: len(source)}) {
		t.Fatalf("incomplete HTML outline = %+v", symbols)
	}
	if len(symbols[0].Children) != 1 || symbols[0].Children[0].Name != "section" ||
		len(symbols[0].Children[0].Children) != 1 || symbols[0].Children[0].Children[0].Name != "h1" {
		t.Fatalf("incomplete HTML hierarchy = %+v", symbols)
	}
}

func TestHTMLOutlineRejectsCancelledAndOversizeRequests(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := htmlOutline(cancelled, "<div />"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled outline error = %v, want context.Canceled", err)
	}
	if _, err := htmlOutline(context.Background(), strings.Repeat("x", maxOutlineSourceBytes+1)); err == nil {
		t.Fatal("oversize HTML outline unexpectedly succeeded")
	}
}

func BenchmarkHTMLOutline(b *testing.B) {
	var fixture strings.Builder
	fixture.WriteString("<!doctype html><main id=\"app\" class=\"layout\">")
	for index := 0; index < 256; index++ {
		fixture.WriteString("<section class=\"panel\"><h2>Title</h2><p>Content</p></section>")
	}
	fixture.WriteString("</main>")
	source := fixture.String()
	ctx := context.Background()
	b.ReportAllocs()
	b.SetBytes(int64(len(source)))
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := htmlOutline(ctx, source); err != nil {
			b.Fatal(err)
		}
	}
}
