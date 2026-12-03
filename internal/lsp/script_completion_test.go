package lsp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestScriptCompletionsRespectLexicalScopesAndReplaceTheWord(t *testing.T) {
	const source = `const globalName = 1;
function outer(parameter) {
	const localName = parameter;
	{
		const localNested = localName;
		lo|calName;
	}
}
`
	items := requestScriptCompletions(t, source, "javascript")
	if got := scriptCompletionLabels(items); !reflect.DeepEqual(got, []string{"localName", "localNested"}) {
		t.Fatalf("labels = %v, want localName and localNested", got)
	}
	for _, item := range items {
		if item.Edit.NewText != item.Label {
			t.Errorf("%q edit inserts %q", item.Label, item.Edit.NewText)
		}
		if item.Edit.Range.Start != (textdoc.Position{Line: 5, Character: 2}) || item.Edit.Range.End != (textdoc.Position{Line: 5, Character: 11}) {
			t.Errorf("%q edit range = %+v, want the full identifier", item.Label, item.Edit.Range)
		}
	}
}

func TestTypeScriptCompletionsUseTheActiveNamespace(t *testing.T) {
	const typeSource = `type Shape = {};
const ShapeValue = 1;
function use(ShapeParam: number) {
	let item: Sh|;
	return ShapeParam;
}
`
	typeItems := requestScriptCompletions(t, typeSource, "typescript")
	if got := scriptCompletionLabels(typeItems); !reflect.DeepEqual(got, []string{"Shape"}) {
		t.Fatalf("type-position labels = %v, want only the type binding Shape", got)
	}
	const valueSource = `type Shape = {};
const ShapeValue = 1;
function use(ShapeParam: number) {
	let item: Shape;
	return Sh|;
}
`
	valueItems := requestScriptCompletions(t, valueSource, "typescript")
	if got := scriptCompletionLabels(valueItems); !reflect.DeepEqual(got, []string{"ShapeParam", "ShapeValue"}) {
		t.Fatalf("value-position labels = %v, want ShapeParam and ShapeValue", got)
	}
}

func TestJSXCompletionsDistinguishComponentsAndIntrinsicTags(t *testing.T) {
	const source = `const Widget = () => null;
const div = 1;
function render(title) {
	return <Wi| />;
}
`
	items := requestScriptCompletions(t, source, "javascriptreact")
	if got := scriptCompletionLabels(items); !reflect.DeepEqual(got, []string{"Widget"}) {
		t.Fatalf("component labels = %v, want Widget", got)
	}

	const intrinsic = `const div = 1;
function render() { return <d|iv />; }
`
	items = requestScriptCompletions(t, intrinsic, "javascriptreact")
	if len(items) != 0 {
		t.Fatalf("lowercase intrinsic tag completed from local variables: %+v", items)
	}

	const expression = `function render(title) { return <Widget title={ti|tle} />; }
`
	items = requestScriptCompletions(t, expression, "javascriptreact")
	if got := scriptCompletionLabels(items); !reflect.DeepEqual(got, []string{"title"}) {
		t.Fatalf("JSX expression labels = %v, want title", got)
	}

	const attribute = `function render(title) { return <Widget ti|tle={title} />; }
`
	items = requestScriptCompletions(t, attribute, "javascriptreact")
	if len(items) != 0 {
		t.Fatalf("JSX attribute key received lexical suggestions: %+v", items)
	}
}

func TestScriptCompletionsSkipMembersImportsAndNonCode(t *testing.T) {
	cases := []struct {
		language string
		source   string
	}{
		{"javascript", `const object = { longName: 1 }; function f() { object.lo|ngName; }`},
		{"javascript", `const localName = 1; const text = "lo|calName";`},
		{"javascript", "const localName = 1; // lo|calName\n"},
		{"javascript", `const object = { lo|ngName: 1 };`},
		{"javascript", `import { localName } from "pkg"; local|Name;`},
		{"typescript", `import { localName } from "pkg"; local|Name;`},
	}
	for _, testCase := range cases {
		if items := requestScriptCompletions(t, testCase.source, testCase.language); len(items) != 0 {
			t.Errorf("%s %q returned unsupported suggestions: %+v", testCase.language, testCase.source, items)
		}
	}
}

func TestScriptCompletionsHonorCancellationAndLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	document, err := textdoc.New(context.Background(), "untitled:test.js", "javascript", "const value = 1; val", 1)
	if err != nil {
		t.Fatal(err)
	}
	work := navigationWork{ctx: ctx, snapshot: document, offset: len(document.Text())}
	if _, err := work.scriptCompletions(); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled scriptCompletions error = %v, want context.Canceled", err)
	}

	tooLarge := strings.Repeat("x", maxOutlineSourceBytes+1)
	document, err = textdoc.New(context.Background(), "untitled:test.js", "javascript", tooLarge, 1)
	if err != nil {
		t.Fatal(err)
	}
	work = navigationWork{ctx: context.Background(), snapshot: document, offset: len(tooLarge)}
	if _, err := work.scriptCompletions(); err == nil {
		t.Error("oversized script completion source succeeded")
	}
}

func requestScriptCompletions(t *testing.T, source, language string) []moduleCompletionItem {
	t.Helper()
	marker := strings.Index(source, "|")
	if marker < 0 {
		t.Fatal("completion marker not found")
	}
	source = source[:marker] + source[marker+1:]
	document, err := textdoc.New(context.Background(), "untitled:test.script", language, source, 1)
	if err != nil {
		t.Fatal(err)
	}
	work := navigationWork{ctx: context.Background(), snapshot: document, offset: marker}
	value, err := work.scriptCompletions()
	if err != nil {
		t.Fatal(err)
	}
	items, ok := value.([]moduleCompletionItem)
	if !ok {
		t.Fatalf("completion result has type %T, want []moduleCompletionItem", value)
	}
	return items
}

func scriptCompletionLabels(items []moduleCompletionItem) []string {
	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = item.Label
	}
	return labels
}
