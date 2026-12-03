package lsp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPythonOutlineBuildsScopedDeclarations(t *testing.T) {
	const source = "module_value: int = 1\n" +
		"@decorate\n" +
		"def outer(arg: str) -> int:\n" +
		"    local = 2\n" +
		"    def inner():\n" +
		"        return local\n" +
		"    return inner()\n" +
		"class Service:\n" +
		"    name = \"service\"\n" +
		"    def render(self, value):\n" +
		"        return value\n"

	symbols, err := pythonOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 3 {
		t.Fatalf("got %d top-level symbols, want module variable, function, and class: %#v", len(symbols), symbols)
	}

	assertPythonSymbol(t, source, symbols[0], "module_value", pythonSymbolVariable, "module_value: int = 1")
	assertPythonSymbol(t, source, symbols[1], "outer", pythonSymbolFunction, "@decorate\ndef outer(arg: str) -> int:")
	if symbols[1].Detail != "(arg: str) -> int" {
		t.Errorf("outer detail = %q, want function signature", symbols[1].Detail)
	}
	if len(symbols[1].Children) != 1 {
		t.Fatalf("outer has %d children, want only its nested declaration", len(symbols[1].Children))
	}
	assertPythonSymbol(t, source, symbols[1].Children[0], "inner", pythonSymbolFunction, "def inner():")
	assertPythonSymbol(t, source, symbols[2], "Service", pythonSymbolClass, "class Service:")
	if len(symbols[2].Children) != 2 {
		t.Fatalf("Service has %d children, want class field and method", len(symbols[2].Children))
	}
	assertPythonSymbol(t, source, symbols[2].Children[0], "name", pythonSymbolField, "name = \"service\"")
	assertPythonSymbol(t, source, symbols[2].Children[1], "render", pythonSymbolMethod, "def render(self, value):")
}

func TestPythonOutlinePreservesUnicodeSelectionAndPartialDeclarations(t *testing.T) {
	const source = "class Café:\n" +
		"    def résumé(self, données):\n" +
		"        return données\n\n" +
		"def unfinished(\n"

	symbols, err := pythonOutline(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 1 {
		t.Fatalf("got %d top-level symbols, want the valid class before the syntax error: %#v", len(symbols), symbols)
	}
	assertPythonSymbol(t, source, symbols[0], "Café", pythonSymbolClass, "class Café:")
	if strings.Contains(source[symbols[0].Range.Start:symbols[0].Range.End], "unfinished") {
		t.Fatal("class range includes malformed top-level declaration")
	}
	if len(symbols[0].Children) != 1 {
		t.Fatalf("Café has %d children, want method", len(symbols[0].Children))
	}
	assertPythonSymbol(t, source, symbols[0].Children[0], "résumé", pythonSymbolMethod, "def résumé(self, données):")
}

func TestPythonOutlineHonorsCancellationAndSourceLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pythonOutline(ctx, "def ignored(): pass"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled outline error = %v, want context.Canceled", err)
	}
	if _, err := pythonOutline(context.Background(), strings.Repeat("x", maxOutlineSourceBytes+1)); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("oversized outline error = %v, want 4 MiB limit", err)
	}
}

func assertPythonSymbol(t *testing.T, source string, symbol outlineSymbol, name string, kind int, rangeText string) {
	t.Helper()
	if symbol.Name != name || symbol.Kind != kind {
		t.Fatalf("symbol = (%q, %d), want (%q, %d)", symbol.Name, symbol.Kind, name, kind)
	}
	if !symbol.Range.contains(symbol.Selection, len(source)) {
		t.Fatalf("symbol %q has invalid selection range %#v within %#v", name, symbol.Selection, symbol.Range)
	}
	if got := source[symbol.Selection.Start:symbol.Selection.End]; got != name {
		t.Fatalf("symbol %q selection text = %q", name, got)
	}
	if !strings.Contains(source[symbol.Range.Start:symbol.Range.End], rangeText) {
		t.Fatalf("symbol %q range %#v does not contain %q", name, symbol.Range, rangeText)
	}
}
