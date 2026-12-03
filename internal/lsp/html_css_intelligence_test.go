package lsp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestHTMLFragmentCompletionEncodesIDsAndSkipsDuplicates(t *testing.T) {
	const source = `<h1 id="caf&eacute;"></h1><h1 id="x&amp;y"></h1><h1 id="quote&quot;mark"></h1><h1 id="duplicate"></h1><h1 id="duplicate"></h1><a href="#">go</a>`
	offset := strings.LastIndex(source, `href="#"`) + len(`href="#`)
	items := htmlCSSCompletionItems(t, "html", source, offset, func(r *navigationWork) (any, error) {
		return r.htmlFragmentCompletion()
	})
	want := []string{"#caf%C3%A9", "#quote%22mark", "#x%26y"}
	if got := htmlCSSCompletionLabels(items); !equalHTMLCSSStrings(got, want) {
		t.Fatalf("HTML fragment labels = %q, want %q", got, want)
	}
	for _, item := range items {
		if strings.ContainsAny(item.Edit.NewText, `&"'`) {
			t.Errorf("completion text %q is not safe inside a quoted href", item.Edit.NewText)
		}
	}
	start, end := htmlCSSTextEditOffsets(t, source, items[0].Edit)
	updated := source[:start] + items[0].Edit.NewText + source[end:]
	if !strings.Contains(updated, `<a href="#caf%C3%A9">`) {
		t.Fatalf("applying entity-safe completion did not preserve the quoted attribute: %s", updated)
	}
}

func TestHTMLFragmentCompletionRespectsBaseHrefAndParserContext(t *testing.T) {
	const base = `<base href="other.html"><h1 id="section"></h1><a href="#sec">go</a>`
	if items := htmlCSSCompletionItems(t, "html", base, strings.Index(base, `#sec`)+len(`#sec`), func(r *navigationWork) (any, error) {
		return r.htmlFragmentCompletion()
	}); len(items) != 0 {
		t.Fatalf("base href allowed same-document completion: %+v", items)
	}

	const lookalikes = `<!-- <base href="other.html"><a href="#fake"> --><script>const x = '<base href="bad">'</script><h1 id="real"></h1><a href="#">go</a>`
	items := htmlCSSCompletionItems(t, "html", lookalikes, strings.LastIndex(lookalikes, `href="#"`)+len(`href="#`), func(r *navigationWork) (any, error) {
		return r.htmlFragmentCompletion()
	})
	if got, want := htmlCSSCompletionLabels(items), []string{"#real"}; !equalHTMLCSSStrings(got, want) {
		t.Fatalf("HTML parser-context labels = %q, want %q", got, want)
	}

	incomplete := `<h1 id="target"></h1><a href="#tar`
	items = htmlCSSCompletionItems(t, "html", incomplete, len(incomplete), func(r *navigationWork) (any, error) {
		return r.htmlFragmentCompletion()
	})
	if got, want := htmlCSSCompletionLabels(items), []string{"#target"}; !equalHTMLCSSStrings(got, want) {
		t.Fatalf("incomplete HTML attribute labels = %q, want %q", got, want)
	}
}

func TestCSSVariableCompletionFiltersUniqueDeclarations(t *testing.T) {
	const source = `:root { --color: red; --column: 2px; --color: blue; } .x { color: var(--col); content: "var(--column)"; } /* var(--column) */`
	offset := strings.Index(source, `--col)`) + len(`--col`)
	items := htmlCSSCompletionItems(t, "css", source, offset, func(r *navigationWork) (any, error) {
		return r.cssVariableCompletion()
	})
	if got, want := htmlCSSCompletionLabels(items), []string{"--column"}; !equalHTMLCSSStrings(got, want) {
		t.Fatalf("CSS variable labels = %q, want %q", got, want)
	}
	start, end := htmlCSSTextEditOffsets(t, source, items[0].Edit)
	if got := source[start:end]; got != "--col" {
		t.Fatalf("CSS text edit selects %q, want current variable prefix", got)
	}
}

func TestCSSVariableCompletionHandlesIncompleteCallsAndIgnoresStringsAndComments(t *testing.T) {
	incomplete := `:root { --primary: #fff; } .x { color: var(--pri`
	items := htmlCSSCompletionItems(t, "css", incomplete, len(incomplete), func(r *navigationWork) (any, error) {
		return r.cssVariableCompletion()
	})
	if got, want := htmlCSSCompletionLabels(items), []string{"--primary"}; !equalHTMLCSSStrings(got, want) {
		t.Fatalf("incomplete CSS call labels = %q, want %q", got, want)
	}

	const lookalikes = `:root { --real: red; } .x { content: "var(--rea)"; } /* var(--rea) */`
	for _, token := range []string{`--rea`, `--rea) */`} {
		offset := strings.Index(lookalikes, token) + len(token)
		if items := htmlCSSCompletionItems(t, "css", lookalikes, offset, func(r *navigationWork) (any, error) {
			return r.cssVariableCompletion()
		}); len(items) != 0 {
			t.Errorf("string/comment lookalike %q produced completions: %+v", token, items)
		}
	}
}

func TestHTMLCSSHoverShowsDeclarationTargets(t *testing.T) {
	const htmlSource = `<a href="#target">go</a><h1 id="target" class="title">Heading</h1>`
	htmlBindings, err := buildHTMLBindings(context.Background(), htmlSource)
	if err != nil {
		t.Fatal(err)
	}
	htmlOffset := strings.Index(htmlSource, `href="#target"`) + len(`href="#`)
	htmlHover := htmlCSSHoverTest(t, "html", htmlSource, htmlOffset, htmlBindings)
	if got, want := htmlHover.Value, `<h1 id="target" class="title">`; got != want {
		t.Fatalf("HTML hover = %q, want opening tag %q", got, want)
	}

	const imageSource = `<a href="#icon">icon</a><img id="icon" alt="decorative"/>`
	imageBindings, err := buildHTMLBindings(context.Background(), imageSource)
	if err != nil {
		t.Fatal(err)
	}
	imageOffset := strings.Index(imageSource, `href="#icon"`) + len(`href="#`)
	imageHover := htmlCSSHoverTest(t, "html", imageSource, imageOffset, imageBindings)
	if got, want := imageHover.Value, `<img id="icon" alt="decorative"/>`; got != want {
		t.Fatalf("self-closing HTML hover = %q, want opening tag %q", got, want)
	}

	const cssSource = `:root { --color: blue; } .card { color: var(--color); }`
	cssBindings, err := buildCSSBindings(context.Background(), cssSource)
	if err != nil {
		t.Fatal(err)
	}
	cssOffset := strings.LastIndex(cssSource, `--color`)
	cssHover := htmlCSSHoverTest(t, "css", cssSource, cssOffset, cssBindings)
	if !strings.HasPrefix(cssHover.Value, `--color: blue`) {
		t.Fatalf("CSS hover = %q, want the target declaration text", cssHover.Value)
	}
}

func TestHTMLCSSHoverDeclinesAmbiguousTargets(t *testing.T) {
	const htmlSource = `<a href="#dup">go</a><h1 id="dup"></h1><h2 id="dup"></h2>`
	htmlBindings, err := buildHTMLBindings(context.Background(), htmlSource)
	if err != nil {
		t.Fatal(err)
	}
	if hover := htmlCSSHoverTestMaybe(t, "html", htmlSource, strings.Index(htmlSource, `#dup`)+1, htmlBindings); hover != nil {
		t.Fatalf("duplicate HTML id returned hover: %+v", hover)
	}

	const cssSource = `:root { --x: 1; --x: 2; } .a { value: var(--x); }`
	cssBindings, err := buildCSSBindings(context.Background(), cssSource)
	if err != nil {
		t.Fatal(err)
	}
	if hover := htmlCSSHoverTestMaybe(t, "css", cssSource, strings.LastIndex(cssSource, `--x`), cssBindings); hover != nil {
		t.Fatalf("duplicate CSS variable returned hover: %+v", hover)
	}
}

func TestHTMLCSSCompletionsHonorCancellationAndSourceLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	doc, err := textdoc.New(context.Background(), "untitled:html-css-cancel.html", "html", `<a href="#">`, 1)
	if err != nil {
		t.Fatal(err)
	}
	work := navigationWork{ctx: ctx, snapshot: doc, offset: 10}
	if _, err := work.htmlFragmentCompletion(); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled HTML completion error = %v, want context cancellation", err)
	}
	if _, err := work.cssVariableCompletion(); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled CSS completion error = %v, want context cancellation", err)
	}

	large := strings.Repeat(" ", maxOutlineSourceBytes+1)
	for _, language := range []string{"html", "css"} {
		doc, err := textdoc.New(context.Background(), "untitled:html-css-large."+language, language, large, 1)
		if err != nil {
			t.Fatal(err)
		}
		work := navigationWork{ctx: context.Background(), snapshot: doc}
		var build func() (any, error)
		if language == "html" {
			build = work.htmlFragmentCompletion
		} else {
			build = work.cssVariableCompletion
		}
		if _, err := build(); err == nil || !strings.Contains(err.Error(), "4 MiB") {
			t.Errorf("%s oversized completion error = %v, want the 4 MiB limit", language, err)
		}
	}
}

func htmlCSSCompletionItems(t *testing.T, language, source string, offset int, complete func(*navigationWork) (any, error)) []moduleCompletionItem {
	t.Helper()
	doc, err := textdoc.New(context.Background(), "untitled:html-css-test."+language, language, source, 1)
	if err != nil {
		t.Fatal(err)
	}
	value, err := complete(&navigationWork{ctx: context.Background(), snapshot: doc, offset: offset})
	if err != nil {
		t.Fatal(err)
	}
	items, ok := value.([]moduleCompletionItem)
	if !ok {
		t.Fatalf("completion has type %T, want []moduleCompletionItem", value)
	}
	return items
}

func htmlCSSCompletionLabels(items []moduleCompletionItem) []string {
	labels := make([]string, len(items))
	for index, item := range items {
		labels[index] = item.Label
	}
	return labels
}

func htmlCSSHoverTest(t *testing.T, language, source string, offset int, bindings *documentBindings) completionMarkup {
	t.Helper()
	hover := htmlCSSHoverTestMaybe(t, language, source, offset, bindings)
	if hover == nil {
		t.Fatal("expected a hover preview")
	}
	return *hover
}

func htmlCSSHoverTestMaybe(t *testing.T, language, source string, offset int, bindings *documentBindings) *completionMarkup {
	t.Helper()
	doc, err := textdoc.New(context.Background(), "untitled:html-css-hover."+language, language, source, 1)
	if err != nil {
		t.Fatal(err)
	}
	work := navigationWork{ctx: context.Background(), snapshot: doc, offset: offset}
	value, err := work.htmlCSSHover(bindings)
	if err != nil {
		t.Fatal(err)
	}
	if value == nil {
		return nil
	}
	returnMarkup := value.(map[string]any)["contents"].(completionMarkup)
	return &returnMarkup
}

func htmlCSSTextEditOffsets(t *testing.T, source string, edit textEdit) (int, int) {
	t.Helper()
	doc, err := textdoc.New(context.Background(), "untitled:html-css-edit.json", "json", source, 1)
	if err != nil {
		t.Fatal(err)
	}
	start, err := doc.Offset(context.Background(), edit.Range.Start)
	if err != nil {
		t.Fatal(err)
	}
	end, err := doc.Offset(context.Background(), edit.Range.End)
	if err != nil {
		t.Fatal(err)
	}
	return start, end
}

func equalHTMLCSSStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
