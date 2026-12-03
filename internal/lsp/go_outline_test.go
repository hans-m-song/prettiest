package lsp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestRunGoDocumentSymbols(t *testing.T) {
	const uri = "untitled:outline.go"
	const source = "package demo\r\n" +
		"//line other.go:900\r\n" +
		"type Box[T any] struct { Value T; *pkg.Parent[T] }\r\n" +
		"type Reader interface { Read() int }\r\n" +
		"func (b *Box[T]) Reset() {}\r\n" +
		"const (first = iota; second)\r\n" +
		"var title = \"🚀\"; var 𐐀 = 1\r\n" +
		"func Healthy() {}\r\n" +
		"func Broken() { _ = 0x }\r\n"

	want := []outlineExpectation{
		goOutlineExpectation("Box", symbolStruct, 2, 5, 8),
		goOutlineExpectation("Reader", symbolInterface, 3, 5, 11),
		goOutlineExpectation("(*Box[T]).Reset", symbolMethod, 4, 17, 22),
		goOutlineExpectation("first", symbolConstant, 5, 7, 12),
		goOutlineExpectation("second", symbolConstant, 5, 21, 27),
		goOutlineExpectation("title", symbolVariable, 6, 4, 9),
		goOutlineExpectation("𐐀", symbolVariable, 6, 22, 24),
		goOutlineExpectation("Healthy", symbolFunction, 7, 5, 12),
		goOutlineExpectation("Broken", symbolFunction, 8, 5, 11),
	}
	flat := []outlineExpectation{
		goOutlineExpectation("Box", symbolStruct, 2, 5, 50),
		goOutlineExpectation("Reader", symbolInterface, 3, 5, 36),
		goOutlineExpectation("(*Box[T]).Reset", symbolMethod, 4, 0, 27),
		goOutlineExpectation("first", symbolConstant, 5, 7, 19),
		goOutlineExpectation("second", symbolConstant, 5, 21, 27),
		goOutlineExpectation("title", symbolVariable, 6, 4, 16),
		goOutlineExpectation("𐐀", symbolVariable, 6, 22, 28),
		goOutlineExpectation("Healthy", symbolFunction, 7, 0, 17),
		goOutlineExpectation("Broken", symbolFunction, 8, 0, 24),
	}
	for _, hierarchical := range []bool{true, false} {
		name := "flat"
		expected := flat
		if hierarchical {
			name = "hierarchical"
			expected = want
		}
		t.Run(name, func(t *testing.T) {
			session := startProtocolSession(t)
			initializeOutlineSession(t, session, hierarchical)
			openDocument(t, session, uri, "go", 1, source)
			symbols := requestOutlineSymbols(t, session, 2, uri)
			assertOutlineSymbols(t, symbols, expected, uri, hierarchical)

			if hierarchical {
				checkGoOutlineChildren(t, symbols[0], "struct{...}", []outlineExpectation{
					goOutlineExpectation("Value", symbolField, 2, 25, 30),
					goOutlineExpectation("Parent", symbolField, 2, 39, 45),
				})
				checkGoOutlineChildren(t, symbols[1], "interface{...}", []outlineExpectation{
					goOutlineExpectation("Read", symbolMethod, 3, 24, 28),
				})
			}

			session.send(t, map[string]any{
				"jsonrpc": "2.0", "method": "textDocument/didChange",
				"params": map[string]any{
					"textDocument": map[string]any{"uri": uri, "version": 2},
					"contentChanges": []any{map[string]any{
						"range": want[7].selection, "text": "Renamed",
					}},
				},
			})
			updated := slices.Clone(expected)
			updated[7].name = "Renamed"
			assertOutlineSymbols(t, requestOutlineSymbols(t, session, 3, uri), updated, uri, hierarchical)
			shutdownSession(t, session)
		})
	}
}

func goOutlineExpectation(name string, kind, line, start, end int) outlineExpectation {
	return outlineExpectation{
		name: name, kind: kind,
		selection: textdoc.Range{
			Start: textdoc.Position{Line: line, Character: start},
			End:   textdoc.Position{Line: line, Character: end},
		},
	}
}

func checkGoOutlineChildren(t *testing.T, raw json.RawMessage, detail string, want []outlineExpectation) {
	t.Helper()
	var parent struct {
		Detail   string
		Children []json.RawMessage
	}
	if err := json.Unmarshal(raw, &parent); err != nil {
		t.Fatal(err)
	}
	if parent.Detail != detail {
		t.Errorf("parent detail = %q, want %q", parent.Detail, detail)
	}
	assertOutlineSymbols(t, parent.Children, want, "", true)
}

func TestGoOutlineGroupedAndRecoveredDeclarations(t *testing.T) {
	const source = "package demo\n" +
		"import \"pkg\"\n" +
		"type (Alias = string; Factory func() Alias)\n" +
		"var (Left, Right int; _ = 1)\n" +
		"const Missing\n" +
		"var Malformed int 1\n" +
		"var After = 1\n" +
		"func _() {}\n"

	symbols, err := goOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range symbols {
		names = append(names, s.Name)
	}
	want := []string{"Alias", "Factory", "Left", "Right", "After"}
	if !slices.Equal(names, want) {
		t.Fatalf("symbols = %v, want %v", names, want)
	}
	if factory := symbols[1]; factory.Kind != symbolFunction || factory.Detail != "func() Alias" {
		t.Errorf("Factory = %+v, want class with func() Alias detail", factory)
	}
}

func TestGoOutlineNestedTypes(t *testing.T) {
	const source = "package demo\n" +
		"type Constraint interface { ~int | ~string }\n" +
		"var Left, Right struct { Nested struct { Flag bool } }\n"

	symbols, err := goOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 3 || symbols[0].Name != "Constraint" || symbols[1].Name != "Left" || symbols[2].Name != "Right" {
		t.Fatalf("unexpected symbols: %+v", symbols)
	}
	terms := symbols[0].Children
	if len(terms) != 1 || terms[0].Name != "~int | ~string" || terms[0].Selection != terms[0].Range {
		t.Errorf("unexpected constraint terms: %+v", terms)
	}
	for _, variable := range symbols[1:] {
		nested := variable.Children
		if variable.Kind != symbolVariable || len(nested) != 1 || nested[0].Name != "Nested" ||
			len(nested[0].Children) != 1 || nested[0].Children[0].Name != "Flag" {
			t.Errorf("unexpected nested fields for %s: %+v", variable.Name, variable)
		}
	}
}

func TestGoOutlineInvalidPackage(t *testing.T) {
	for _, source := range []string{"", "package\nvar Invalid int\n", "var NoPackage int\n"} {
		symbols, err := goOutline(context.Background(), source)
		if err != nil || len(symbols) != 0 {
			t.Errorf("goOutline(%q) returned %v, %v, want empty symbols", source, symbols, err)
		}
	}
}

func TestGoOutlineLimits(t *testing.T) {
	ctx := context.Background()
	t.Run("symbol count", func(t *testing.T) {
		source := "package demo\n" + strings.Repeat("var n int\n", maxGoOutlineSymbols+1)
		symbols, err := goOutline(ctx, source)
		if err == nil || !strings.Contains(err.Error(), "exceeds 16384 symbols") || symbols != nil {
			t.Fatalf("got %d symbols and %v, want symbol limit error without a result", len(symbols), err)
		}
	})
	t.Run("source bytes", func(t *testing.T) {
		source := "package demo\n//" + strings.Repeat("a", maxOutlineSourceBytes)
		doc, err := textdoc.New(ctx, "untitled:outline.go", "go", source, 1)
		if err != nil {
			t.Fatal(err)
		}
		work := navigationWork{ctx: ctx, snapshot: doc, hierarchicalSymbols: true}
		result, err := work.outline()
		if err == nil || !strings.Contains(err.Error(), "Go outline source exceeds 4 MiB") || result != nil {
			t.Fatalf("got %T and %v, want source limit error without a result", result, err)
		}
	})
	t.Run("expanded tree bytes", func(t *testing.T) {
		// A and B have the same anonymous type at every level. The AST is
		// small but each occurrence must count toward the response limit.
		source := "package demo\ntype Tree " +
			strings.Repeat("struct { A, B ", 15) + "int" + strings.Repeat(" }", 15) + "\n"
		doc, err := textdoc.New(ctx, "untitled:outline.go", "go", source, 1)
		if err != nil {
			t.Fatal(err)
		}
		work := navigationWork{ctx: ctx, snapshot: doc, hierarchicalSymbols: true}
		result, err := work.outline()
		symbols, _ := result.([]documentSymbol)
		if err == nil || !strings.Contains(err.Error(), "Go outline response exceeds 4 MiB") || len(symbols) != 0 {
			t.Fatalf("got %d symbols and %v, want response limit error without a result", len(symbols), err)
		}
	})
}
