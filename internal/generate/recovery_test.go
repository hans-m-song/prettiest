package generate_test

import (
	"context"
	"os"
	"reflect"
	"testing"

	"prettiest/internal/generate"
)

func TestJSONRecoveryTokenEligibility(t *testing.T) {
	source, err := os.ReadFile("../../grammars/json/grammar.json")
	if err != nil {
		t.Fatal(err)
	}
	language, err := generate.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	// The pinned JSON reference error state excludes string_content, while
	// retaining escape_sequence despite both tokens being immediate.
	// tree-sitter-json ee35a6ebefcef0c5c416c0d1ccec7370cfca5a24,
	// src/parser.c:549-563.
	want := map[string]bool{
		"end": true, "escape_sequence": true, "number": true,
		"true": true, "false": true, "null": true, "comment": true,
		"{": true, ",": true, "}": true, ":": true, "[": true,
		"]": true, `"`: true,
	}
	inlineExtras := make(map[int]bool)
	for _, symbol := range language.Extras {
		if !language.Symbols[symbol].Named {
			inlineExtras[symbol] = true
		}
	}
	seen := make(map[int]bool)
	got := make(map[string]bool)
	for i, symbol := range language.RecoveryTokens {
		if symbol < 0 || symbol >= len(language.Symbols) || (i > 0 && symbol <= language.RecoveryTokens[i-1]) {
			t.Fatalf("invalid, duplicate or unsorted recovery token %d", symbol)
		}
		seen[symbol] = true
		if !inlineExtras[symbol] {
			got[language.Symbols[symbol].Name] = true
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("recovery eligibility: got %v, want %v", got, want)
	}
	for _, symbol := range language.Extras {
		if !seen[symbol] {
			t.Fatalf("recovery omitted extra %q", language.Symbols[symbol].Name)
		}
	}
}
