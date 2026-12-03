package lsp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestGoDefinitionResolvesSameFileObjects(t *testing.T) {
	const source = `// 🚀 source offsets remain physical bytes
package demo

type item struct {
	field int
}

func (x item) method() int { return x.field }
var global int
func helper() {}

func use() {
	global = 1
	var local = global
	_ = local
	var x item
	_ = x.field
	_ = x.method()
	helper()
}
`
	definitions := buildGoDefinitionTestTable(t, source)
	if definitions.entryCount() == 0 || definitions.retainedBytes() <= 0 {
		t.Fatal("built definition table is empty or has no reported cache weight")
	}

	checks := []struct {
		name, originNeedle, targetText                                string
		originOccurrence, originDelta, originLength, targetOccurrence int
	}{
		{name: "package variable", originNeedle: "global", targetText: "global", originOccurrence: 1, originLength: len("global"), targetOccurrence: 0},
		{name: "local variable", originNeedle: "local", targetText: "local", originOccurrence: 1, originLength: len("local"), targetOccurrence: 0},
		{name: "type", originNeedle: "item", targetText: "item", originOccurrence: 2, originLength: len("item"), targetOccurrence: 0},
		{name: "field selector", originNeedle: "x.field", targetText: "field", originOccurrence: 1, originDelta: 2, originLength: len("field"), targetOccurrence: 0},
		{name: "method selector", originNeedle: "x.method", targetText: "method", originDelta: 2, originLength: len("method"), targetOccurrence: 0},
		{name: "function", originNeedle: "helper()", targetText: "helper", originOccurrence: 1, originLength: len("helper"), targetOccurrence: 0},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			originOffset := goDefinitionTestOccurrence(source, check.originNeedle, check.originOccurrence) + check.originDelta
			origin, target, ok := definitions.lookup(originOffset)
			wantOrigin := outlineSpan{Start: originOffset, End: originOffset + check.originLength}
			wantTarget := goDefinitionTestSpan(source, check.targetText, check.targetOccurrence)
			if !ok || origin != wantOrigin || target != wantTarget {
				t.Fatalf("goDefinition = (%+v, %+v, %t), want (%+v, %+v, true)", origin, target, ok, wantOrigin, wantTarget)
			}
		})
	}
}

func TestGoDefinitionUsesLexicalShadowing(t *testing.T) {
	const source = `package demo
var value = 1
func use() {
	value := 2
	_ = value
}

`
	definitions := buildGoDefinitionTestTable(t, source)
	originOffset := goDefinitionTestOccurrence(source, "_ = value", 0) + len("_ = ")
	origin, target, ok := definitions.lookup(originOffset)
	wantOrigin := outlineSpan{Start: originOffset, End: originOffset + len("value")}
	wantTarget := goDefinitionTestSpan(source, "value", 1)
	if !ok || origin != wantOrigin || target != wantTarget {
		t.Fatalf("goDefinition = (%+v, %+v, %t), want (%+v, %+v, true)", origin, target, ok, wantOrigin, wantTarget)
	}
}

func TestGoDefinitionResolvesShadowedConstants(t *testing.T) {
	const source = "package demo\n" +
		"const value = 1\n" +
		"func use() { const value = 2; _ = value; _ = true }\n" +
		"var _ = value\n"
	definitions := buildGoDefinitionTestTable(t, source)
	for _, test := range []struct {
		use, declaration int
	}{
		{use: 2, declaration: 1},
		{use: 3, declaration: 0},
	} {
		origin := goDefinitionTestSpan(source, "value", test.use)
		target := goDefinitionTestSpan(source, "value", test.declaration)
		gotOrigin, gotTarget, found := definitions.lookup(origin.Start)
		if !found || gotOrigin != origin || gotTarget != target {
			t.Errorf("constant use at %+v resolved to %+v, want %+v", origin, gotTarget, target)
		}
	}
	if _, _, found := definitions.lookup(goDefinitionTestOccurrence(source, "true", 0)); found {
		t.Error("predeclared true has no source declaration in the current buffer")
	}
}

func TestGoDefinitionDoesNotLoadOrGuessOtherPackages(t *testing.T) {
	tests := []struct {
		name, source, needle string
	}{
		{
			name:   "imported selector",
			source: "package demo\nimport \"fmt\"\nfunc use() { fmt.Println(\"x\") }\n",
			needle: "Println",
		},
		{
			name:   "unloaded sibling declaration",
			source: "package demo\nfunc use() { shared() }\n",
			needle: "shared",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			definitions := buildGoDefinitionTestTable(t, test.source)
			_, _, ok := definitions.lookup(goDefinitionTestOccurrence(test.source, test.needle, 0))
			if ok {
				t.Fatal("goDefinition returned a target outside the open source")
			}
		})
	}
}

func TestGoDefinitionRequiresAnIdentifierAndValidSyntax(t *testing.T) {
	const source = "package demo\nfunc helper() {}\nvar text = \"helper\"\n// helper\n"
	definitions := buildGoDefinitionTestTable(t, source)
	for _, needle := range []string{"text = \"helper\"", "// helper"} {
		offset := goDefinitionTestOccurrence(source, needle, 0) + strings.Index(needle, "helper")
		if _, _, ok := definitions.lookup(offset); ok {
			t.Errorf("lookup at %q found a target; want no target", needle)
		}
	}

	const malformed = "package demo\nfunc use() { unresolved( }\n"
	definitions = buildGoDefinitionTestTable(t, malformed)
	if _, _, ok := definitions.lookup(goDefinitionTestOccurrence(malformed, "unresolved", 0)); ok {
		t.Fatal("malformed source produced a definition target")
	}
}

func TestGoDefinitionHonorsCancellationAndResourceLimits(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildGoDefinitions(cancelled, "package demo\n"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled buildGoDefinitions error = %v; want context cancellation", err)
	}

	large := strings.Repeat(" ", maxGoDefinitionSourceBytes+1)
	if _, err := buildGoDefinitions(context.Background(), large); err == nil {
		t.Fatal("oversized source built successfully; want a size-limit error")
	}

	deep := "package demo\nvar _ = " + strings.Repeat("(", maxGoDefinitionASTDepth+8) + "1" + strings.Repeat(")", maxGoDefinitionASTDepth+8) + "\n"
	if _, err := buildGoDefinitions(context.Background(), deep); err == nil {
		t.Fatal("deep source built successfully; want an AST-depth error")
	}
}

func buildGoDefinitionTestTable(t *testing.T, source string) *documentBindings {
	t.Helper()
	definitions, err := buildGoDefinitions(context.Background(), source)
	if err != nil {
		t.Fatalf("buildGoDefinitions returned error: %v", err)
	}
	return definitions
}

func goDefinitionTestOccurrence(source, needle string, occurrence int) int {
	start := 0
	for range occurrence {
		index := strings.Index(source[start:], needle)
		if index < 0 {
			return -1
		}
		start += index + len(needle)
	}
	index := strings.Index(source[start:], needle)
	if index < 0 {
		return -1
	}
	return start + index
}

func goDefinitionTestSpan(source, needle string, occurrence int) outlineSpan {
	start := goDefinitionTestOccurrence(source, needle, occurrence)
	return outlineSpan{Start: start, End: start + len(needle)}
}
