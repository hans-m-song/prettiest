package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"prettiest/internal/languages"
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/parse"
)

func TestRunJSONDocumentSymbols(t *testing.T) {
	const uri = "untitled:outline.json"
	const source = "{\r\n" +
		"  \"rocket🚀\": [{\"\": 9007199254740993}, false],\r\n" +
		"  \"line\\nkey\": {\" \": {}, \"deep\": [null]},\r\n" +
		"  \"label\": \"moon\"\r\n" +
		"}"
	lineRange := func(line, start, end int) textdoc.Range {
		return textdoc.Range{
			Start: textdoc.Position{Line: line, Character: start},
			End:   textdoc.Position{Line: line, Character: end},
		}
	}

	// Observed from the stock VS Code JSON language server over stdio.
	emptyKey := documentSymbol{
		Name: "\"\"", Kind: 16, Detail: "9007199254740993",
		Range: lineRange(1, 16, 36), SelectionRange: lineRange(1, 16, 18),
	}
	spaceKey := documentSymbol{
		Name: "\" \"", Kind: 2, Detail: "{}",
		Range: lineRange(2, 16, 23), SelectionRange: lineRange(2, 16, 19),
	}
	deep := documentSymbol{
		Name: "deep", Kind: 18, Range: lineRange(2, 25, 39), SelectionRange: lineRange(2, 25, 31),
		Children: []documentSymbol{
			{Name: "0", Kind: 13, Range: lineRange(2, 34, 38), SelectionRange: lineRange(2, 34, 38)},
		},
	}
	want := []documentSymbol{
		{
			Name: "rocket🚀", Kind: 18, Range: lineRange(1, 2, 45), SelectionRange: lineRange(1, 2, 12),
			Children: []documentSymbol{
				{
					Name: "0", Kind: 2, Range: lineRange(1, 15, 37), SelectionRange: lineRange(1, 15, 37),
					Children: []documentSymbol{emptyKey},
				},
				{Name: "1", Kind: 17, Range: lineRange(1, 39, 44), SelectionRange: lineRange(1, 39, 44)},
			},
		},
		{
			Name: "line↵key", Kind: 2, Range: lineRange(2, 2, 40), SelectionRange: lineRange(2, 2, 13),
			Children: []documentSymbol{spaceKey, deep},
		},
		{Name: "label", Kind: 15, Detail: "moon", Range: lineRange(3, 2, 17), SelectionRange: lineRange(3, 2, 9)},
	}

	for _, hierarchical := range []bool{true, false} {
		name := "flat"
		if hierarchical {
			name = "hierarchical"
		}
		t.Run(name, func(t *testing.T) {
			session := startProtocolSession(t)
			initializeOutlineSession(t, session, hierarchical)
			openDocument(t, session, uri, "json", 1, source)
			symbols := requestOutlineSymbols(t, session, 2, uri)
			if hierarchical {
				if got := decodeJSONOutlineSymbols[documentSymbol](t, symbols); !reflect.DeepEqual(got, want) {
					t.Fatalf("hierarchical symbols = %+v, want %+v", got, want)
				}
			} else {
				flat := []documentSymbol{want[0], want[1], want[2], spaceKey, deep, emptyKey}
				containers := []string{"", "", "", "line\nkey", "line\nkey", "rocket🚀"}
				got := decodeJSONOutlineSymbols[symbolInformation](t, symbols)
				if len(got) != len(flat) {
					t.Fatalf("got %d flat symbols, want %d", len(got), len(flat))
				}
				for index, symbol := range got {
					wanted := flat[index]
					if symbol.Name != wanted.Name || symbol.Kind != wanted.Kind || symbol.Location.URI != uri ||
						symbol.Location.Range != wanted.Range || symbol.ContainerName == nil || *symbol.ContainerName != containers[index] {
						t.Errorf("flat symbol %d = %s, want %s at %+v in %q", index, symbols[index], wanted.Name, wanted.Range, containers[index])
					}
				}
			}
			session.send(t, map[string]any{
				"jsonrpc": "2.0", "method": "textDocument/didChange",
				"params": map[string]any{
					"textDocument": map[string]any{"uri": uri, "version": 2},
					"contentChanges": []any{map[string]any{
						"range": want[2].SelectionRange, "text": "\"title\"",
					}},
				},
			})
			updated := decodeJSONOutlineSymbols[documentSymbol](t, requestOutlineSymbols(t, session, 3, uri))
			if len(updated) < 3 || updated[2].Name != "title" {
				t.Errorf("unsaved JSON symbols = %+v, want title", updated)
			}
			shutdownSession(t, session)
		})
	}
}

func decodeJSONOutlineSymbols[T any](t *testing.T, raw []json.RawMessage) []T {
	t.Helper()
	result := make([]T, len(raw))
	for index, entry := range raw {
		if err := json.Unmarshal(entry, &result[index]); err != nil {
			t.Fatalf("decode symbol %d: %v", index, err)
		}
	}
	return result
}

func TestJSONOutlineRecovery(t *testing.T) {
	const source = "{\"first\": 1, \"missing\": , \"later\": {\"ok\": true}, \"tail\": "
	symbols, err := jsonOutline(context.Background(), source, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 2 || symbols[0].Name != "first" || symbols[1].Name != "later" {
		t.Fatalf("unexpected recovered symbols: %+v", symbols)
	}
	children := symbols[1].Children
	if len(children) != 1 || children[0].Name != "ok" || children[0].Detail != "true" {
		t.Errorf("unexpected recovered child symbols: %+v", children)
	}

	symbols, err = jsonOutline(context.Background(), "{\"head\":1,\"nested\":{\"next\":true", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 1 || symbols[0].Name != "head" {
		t.Errorf("unexpected symbols for unclosed nested collection: %+v", symbols)
	}
}

func TestJSONOutlinePreservesUnpairedSurrogateEscapes(t *testing.T) {
	const source = `{"\uD800":0,"\uDC00":1,"\uD83D\uDE00":2,"prefix\uD800\nsuffix":3}`
	symbols, err := jsonOutline(context.Background(), source, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`\uD800`, `\uDC00`, "😀", `prefix\uD800↵suffix`}
	if len(symbols) != len(want) {
		t.Fatalf("got %d symbols, want %d: %+v", len(symbols), len(want), symbols)
	}
	for index, name := range want {
		if symbols[index].Name != name {
			t.Errorf("symbol %d name = %q, want %q", index, symbols[index].Name, name)
		}
	}
}

func TestJSONOutlineContainerDetailHonorsCancellationAndWorkLimit(t *testing.T) {
	ctx := context.Background()
	const source = `{"empty": {}}`
	language, _ := languages.Lookup("json")
	tree, err := parse.Parse(ctx, language, source)
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(source, "{}")
	var value jsonOutlineValue
	for id := 0; id < tree.Len(); id++ {
		kind, nodeStart, nodeEnd, ok := tree.NodeBounds(id)
		if ok && kind == "object" && nodeStart == start && nodeEnd == start+2 {
			value = jsonOutlineValue{id: id, kind: kind, span: outlineSpan{Start: nodeStart, End: nodeEnd}}
			break
		}
	}
	if value.kind == "" {
		t.Fatal("did not find the empty object in the parse tree")
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	builder := jsonOutlineBuilder{ctx: cancelled, tree: tree, source: source}
	if _, err := builder.detail(value); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled detail error = %v, want context cancellation", err)
	}

	builder = jsonOutlineBuilder{ctx: ctx, tree: tree, source: source, work: maxJSONOutlineWork - 1}
	if _, err := builder.detail(value); err == nil || !strings.Contains(err.Error(), "exceeds 250000 source nodes") {
		t.Fatalf("detail error = %v, want the source-work limit", err)
	}
}

func TestJSONOutlineUpperBoundCoversJSONMarshal(t *testing.T) {
	const source = `{"<tag>&": "\u2028", "line\nkey": {"inner\uD800": 3}, "emoji": "🚀"}`
	for _, hierarchical := range []bool{true, false} {
		t.Run(map[bool]string{true: "hierarchical", false: "flat"}[hierarchical], func(t *testing.T) {
			doc, result := mapJSONOutlineForTest(t, source, hierarchical)
			actual, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			bound, err := jsonOutlineResponseUpperBound(context.Background(), result, doc.URI())
			if err != nil {
				t.Fatal(err)
			}
			if bound < int64(len(actual)) {
				t.Fatalf("JSON outline bound %d is below json.Marshal size %d", bound, len(actual))
			}
		})
	}
}

func TestJSONOutlineUpperBoundCoversInvalidUTF8(t *testing.T) {
	container := "package"
	result := []symbolInformation{{Name: string([]byte{0xff}), Kind: 1, ContainerName: &container}}
	result[0].Location.URI = "file:///workspace/invalid.json"
	actual, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := jsonOutlineResponseUpperBound(context.Background(), result, result[0].Location.URI)
	if err != nil {
		t.Fatal(err)
	}
	if bound != int64(len(actual)) {
		t.Fatalf("populated symbol with invalid UTF-8: bound=%d, json.Marshal=%d (%s)", bound, len(actual), actual)
	}
	t.Logf("populated symbol encoding: %s", actual)
}

func TestJSONOutlineNpmLockfileFitsActualResponseBudget(t *testing.T) {
	const path = "../format/testdata/json-fixtures/npm-cli-lock/input.json.txt"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	for _, uriCase := range []struct{ name, uri string }{
		{"benchmark-uri", "file:///prettiest-benchmark/npm.json"},
		{"long-file-uri", "file:///Users/axatol/Workspace/hans-m-song/prettiest/node_modules/@example/deep-package/package-lock.json"},
	} {
		t.Run(uriCase.name, func(t *testing.T) {
			for _, hierarchical := range []bool{true, false} {
				shape := "flat"
				if hierarchical {
					shape = "hierarchical"
				}
				t.Run(shape, func(t *testing.T) {
					doc, result := mapJSONOutlineForTestWithURI(t, source, hierarchical, uriCase.uri)
					actual, err := json.Marshal(result)
					if err != nil {
						t.Fatal(err)
					}
					bound, err := jsonOutlineResponseUpperBound(context.Background(), result, doc.URI())
					if err != nil {
						t.Fatal(err)
					}
					if bound < int64(len(actual)) {
						t.Fatalf("JSON outline bound %d is below json.Marshal size %d", bound, len(actual))
					}
					if len(actual) > maxOutlineResponseBytes || bound > maxOutlineResponseBytes {
						t.Fatalf("npm outline actual/bound sizes are %d/%d bytes, above %d-byte response budget", len(actual), bound, maxOutlineResponseBytes)
					}
					t.Logf("npm %s URI(%d bytes) actual=%d upper-bound=%d bytes", shape, len(uriCase.uri), len(actual), bound)
				})
			}
		})
	}
}

func TestJSONOutlineBudgetFallbackAcceptsNearLimitResponse(t *testing.T) {
	baseSymbol := documentSymbol{Name: "x", Kind: 1}
	baseResult := []documentSymbol{baseSymbol}
	baseJSON, err := json.Marshal(baseResult)
	if err != nil {
		t.Fatal(err)
	}
	nameBytes := maxOutlineResponseBytes - len(baseJSON)
	if nameBytes > maxJSONOutlineStringBytes {
		t.Fatalf("near-limit symbol name is %d bytes, above the symbol-string bound", nameBytes)
	}
	baseSymbol.Name = strings.Repeat("a", nameBytes)
	result := []documentSymbol{baseSymbol}
	actual, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	const uri = "untitled:outline-size.json"
	doc, err := textdoc.New(context.Background(), uri, "json", "{}", 1)
	if err != nil {
		t.Fatal(err)
	}
	upperBound, omissionAllowance, err := jsonOutlineResponseBounds(context.Background(), result, doc.URI())
	if err != nil {
		t.Fatal(err)
	}
	if len(actual) > maxOutlineResponseBytes || upperBound <= maxOutlineResponseBytes || upperBound-omissionAllowance > maxOutlineResponseBytes {
		t.Fatalf("actual=%d bound=%d omitted=%d; want actual within budget but bound to require fallback", len(actual), upperBound, omissionAllowance)
	}
	if upperBound-int64(len(actual)) != omissionAllowance {
		t.Fatalf("bound slack %d differs from omission allowance %d", upperBound-int64(len(actual)), omissionAllowance)
	}
	mapping := outlineMapping{ctx: context.Background(), snapshot: doc, label: "JSON", checkEncodedJSONSize: true}
	if err := mapping.checkJSONResponse(result); err != nil {
		t.Fatalf("near-limit response rejected: %v", err)
	}
	t.Logf("near-limit actual=%d upper-bound=%d fallback-allocation-cap=%d bytes", len(actual), upperBound, upperBound)
}

func TestJSONOutlineActualResponseBudgetRejectsOversizedEncoding(t *testing.T) {
	source := `{"` + strings.Repeat("<", maxOutlineResponseBytes/6) + `":0}`
	doc, result := mapJSONOutlineForTest(t, source, true)
	actual, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := jsonOutlineResponseUpperBound(context.Background(), result, doc.URI())
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(actual)) <= maxOutlineResponseBytes || bound < int64(len(actual)) || bound <= maxOutlineResponseBytes {
		t.Fatalf("actual size %d, upper-bound %d; want both to exceed %d and bound to cover actual", len(actual), bound, maxOutlineResponseBytes)
	}
	mapping := outlineMapping{ctx: context.Background(), snapshot: doc, label: "JSON", checkEncodedJSONSize: true}
	if err := mapping.checkJSONResponse(result); err == nil || !strings.Contains(err.Error(), "response exceeds 4 MiB") {
		t.Fatalf("checkJSONResponse error = %v, want response-budget rejection", err)
	}

	work := navigationWork{ctx: context.Background(), snapshot: doc, documentURI: doc.URI(), hierarchicalSymbols: true}
	if result, err := work.outline(); err == nil || result != nil || !strings.Contains(err.Error(), "response exceeds 4 MiB") {
		t.Fatalf("navigationWork.outline = %T, %v; want response-budget rejection", result, err)
	}
}

func mapJSONOutlineForTest(t *testing.T, source string, hierarchical bool) (*textdoc.Document, any) {
	return mapJSONOutlineForTestWithURI(t, source, hierarchical, "untitled:outline-size.json")
}

func mapJSONOutlineForTestWithURI(t *testing.T, source string, hierarchical bool, uri string) (*textdoc.Document, any) {
	t.Helper()
	ctx := context.Background()
	doc, err := textdoc.New(ctx, uri, "json", source, 1)
	if err != nil {
		t.Fatal(err)
	}
	symbols, err := jsonOutline(ctx, source, nil, hierarchical)
	if err != nil {
		t.Fatal(err)
	}
	mapping := outlineMapping{ctx: ctx, snapshot: doc, label: "JSON", checkEncodedJSONSize: true}
	var result any
	if hierarchical {
		result, err = mapping.documentSymbols(symbols)
	} else {
		result, err = mapping.flatSymbols(uri, symbols, false)
	}
	if err != nil {
		t.Fatal(err)
	}
	return doc, result
}

func TestJSONOutlineCleanTree(t *testing.T) {
	ctx := context.Background()
	const original = "[{\"old\":null},{\"old\":true}]"
	language, _ := languages.Lookup("json")
	parsed, err := parse.Recover(ctx, language, original)
	if err != nil {
		t.Fatal(err)
	}
	first, err := jsonOutline(ctx, original, parsed.Tree, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].Name != "old" || first[1].Name != "old" {
		t.Fatalf("unexpected legacy root array symbols: %+v", first)
	}
	edit := strings.Replace(original, "old", "new", 1)
	next, err := jsonOutline(ctx, edit, parsed.Tree, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 2 || next[0].Name != "new" || next[1].Name != "old" {
		t.Errorf("unexpected symbols after changing snapshots: %+v", next)
	}
}

func TestJSONOutlineLimits(t *testing.T) {
	deep := strings.Repeat("[", maxJSONOutlineDepth+1) + "0" + strings.Repeat("]", maxJSONOutlineDepth+1)
	for _, tc := range []struct {
		name, source, message string
	}{
		{"source", strings.Repeat(" ", maxOutlineSourceBytes+1), "source exceeds 4 MiB"},
		{"nesting", deep, "exceeds 64 nested containers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := jsonOutline(context.Background(), tc.source, nil, true)
			if err == nil || !strings.Contains(err.Error(), tc.message) || len(got) != 0 {
				t.Fatalf("got %d symbols and %v, want %q without a result", len(got), err, tc.message)
			}
		})
	}
}
