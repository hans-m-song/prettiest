package lsp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestBuildSwiftBindingsResolvesParametersLocalsAndClosures(t *testing.T) {
	const source = "let outside = 1\n" +
		"func calculate(input value: Int, _ offset: Int) -> Int {\n" +
		"    let local = value\n" +
		"    let closure = { item in item + local + outside }\n" +
		"    func nested() -> Int { local + offset }\n" +
		"    return local + nested() + closure(0)\n" +
		"}\n" +
		"let result = calculate(input: outside, 0)\n"
	bindings := buildSwiftBindingsForTest(t, source)

	assertSwiftBindingTarget(t, source, bindings, swiftIdentifierOffset(t, source, "calculate", 1), "calculate")
	assertSwiftBindingTarget(t, source, bindings, swiftIdentifierOffset(t, source, "calculate", 2), "calculate")
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "value", 2), swiftIdentifierOffset(t, source, "value", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "offset", 2), swiftIdentifierOffset(t, source, "offset", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "local", 2), swiftIdentifierOffset(t, source, "local", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "local", 3), swiftIdentifierOffset(t, source, "local", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "local", 4), swiftIdentifierOffset(t, source, "local", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "nested", 2), swiftIdentifierOffset(t, source, "nested", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "closure", 2), swiftIdentifierOffset(t, source, "closure", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "item", 2), swiftIdentifierOffset(t, source, "item", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "outside", 2), swiftIdentifierOffset(t, source, "outside", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "outside", 3), swiftIdentifierOffset(t, source, "outside", 1))
}

func TestBuildSwiftBindingsKeepsTypeAndValueScopesDistinct(t *testing.T) {
	const source = "let size = 1\n" +
		"struct Box {\n" +
		"    let size: Int\n" +
		"    func value() -> Int { size }\n" +
		"}\n" +
		"typealias Label = String\n" +
		"func read(_ box: Box, label: Label) -> Int { box.size }\n" +
		"let box = Box()\n"
	bindings := buildSwiftBindingsForTest(t, source)

	assertSwiftBindingTarget(t, source, bindings, swiftIdentifierOffset(t, source, "Box", 1), "Box")
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "Box", 2), swiftIdentifierOffset(t, source, "Box", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "Box", 3), swiftIdentifierOffset(t, source, "Box", 1))
	assertSwiftBindingTarget(t, source, bindings, swiftIdentifierOffset(t, source, "Label", 1), "Label")
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "Label", 2), swiftIdentifierOffset(t, source, "Label", 1))
	assertNoSwiftBinding(t, source, bindings, swiftIdentifierOffset(t, source, "size", 3))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "box", 2), swiftIdentifierOffset(t, source, "box", 1))
}

func TestBuildSwiftBindingsPreservesShadowingAndSkipsOverloads(t *testing.T) {
	const source = "let value = 1\n" +
		"func shadow(_ value: Int) -> Int { value }\n" +
		"func overloaded(_ value: Int) {}\n" +
		"func overloaded(_ value: String) {}\n" +
		"let result = shadow(value)\n" +
		"overloaded(1)\n"
	bindings := buildSwiftBindingsForTest(t, source)
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "value", 3), swiftIdentifierOffset(t, source, "value", 2))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "shadow", 2), swiftIdentifierOffset(t, source, "shadow", 1))
	assertNoSwiftBinding(t, source, bindings, swiftIdentifierOffset(t, source, "overloaded", 3))
}

func TestBuildSwiftBindingsKeepsExtensionMethodsOutOfFileScope(t *testing.T) {
	const source = "func invoke() {}\n" +
		"extension String {\n" +
		"    func invoke() {}\n" +
		"    func member() { invoke() }\n" +
		"}\n" +
		"func caller() { invoke() }\n"
	bindings := buildSwiftBindingsForTest(t, source)
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "invoke", 4), swiftIdentifierOffset(t, source, "invoke", 1))
	assertNoSwiftBinding(t, source, bindings, swiftIdentifierOffset(t, source, "invoke", 3))
}

func TestBuildSwiftBindingsScopesOptionalAndLoopBindings(t *testing.T) {
	const source = "let value = 0\n" +
		"func scoped(value: Int?, values: [Int]) -> Int {\n" +
		"    if let value { print(value) }\n" +
		"    for value in values { print(value) }\n" +
		"    return value ?? 0\n" +
		"}\n"
	bindings := buildSwiftBindingsForTest(t, source)
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "value", 4), swiftIdentifierOffset(t, source, "value", 3))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "value", 6), swiftIdentifierOffset(t, source, "value", 5))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "value", 7), swiftIdentifierOffset(t, source, "value", 2))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "values", 2), swiftIdentifierOffset(t, source, "values", 1))
}

func TestBuildSwiftBindingsResolvesGenericTypeParameters(t *testing.T) {
	const source = "struct Item {}\n" +
		"func identity<Item>(_ value: Item) -> Item { value }\n"
	bindings := buildSwiftBindingsForTest(t, source)
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "Item", 3), swiftIdentifierOffset(t, source, "Item", 2))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "Item", 4), swiftIdentifierOffset(t, source, "Item", 2))
}

func TestBuildSwiftBindingsScopesClosureCaptureAliases(t *testing.T) {
	const source = "let item = 1\n" +
		"let alias = { [item = 2] in item }\n" +
		"let capture = { [item] in item }\n"
	bindings := buildSwiftBindingsForTest(t, source)
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "item", 3), swiftIdentifierOffset(t, source, "item", 2))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "item", 4), swiftIdentifierOffset(t, source, "item", 1))
	assertSwiftBindingTo(t, source, bindings, swiftIdentifierOffset(t, source, "item", 5), swiftIdentifierOffset(t, source, "item", 1))
}

func TestBuildSwiftBindingsSkipsMalformedInputAndHonorsLimits(t *testing.T) {
	malformed := buildSwiftBindingsForTest(t, "let available = 1\nfunc unfinished(")
	if malformed.entryCount() != 0 {
		t.Fatalf("malformed Swift bindings have %d rows, want none", malformed.entryCount())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildSwiftBindings(ctx, "let ignored = 1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Swift bindings error = %v, want context.Canceled", err)
	}
	if _, err := buildSwiftBindings(context.Background(), strings.Repeat("x", maxOutlineSourceBytes+1)); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("oversized Swift bindings error = %v, want 4 MiB limit", err)
	}
}

func buildSwiftBindingsForTest(t *testing.T, source string) *documentBindings {
	t.Helper()
	bindings, err := buildSwiftBindings(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	return bindings
}

func swiftIdentifierOffset(t *testing.T, source, name string, occurrence int) int {
	t.Helper()
	start, count := 0, 0
	for start < len(source) {
		index := strings.Index(source[start:], name)
		if index < 0 {
			break
		}
		position := start + index
		end := position + len(name)
		if !swiftIdentifierByte(source, position-1) && !swiftIdentifierByte(source, end) {
			count++
			if count == occurrence {
				return position
			}
		}
		start = end
	}
	t.Fatalf("identifier occurrence %d of %q is absent", occurrence, name)
	return -1
}

func swiftIdentifierByte(source string, offset int) bool {
	if offset < 0 || offset >= len(source) {
		return false
	}
	value := source[offset]
	return value == '_' || value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9'
}

func assertSwiftBindingTarget(t *testing.T, source string, bindings *documentBindings, offset int, targetName string) {
	t.Helper()
	origin, target, ok := bindings.lookup(offset)
	if !ok {
		t.Fatalf("no Swift binding at byte %d (%q)", offset, source[offset:min(offset+16, len(source))])
	}
	if origin.Start != offset || !swiftValidSpan(target, len(source)) || source[target.Start:target.End] != targetName {
		t.Fatalf("binding at %d = origin %#v -> %q, want target %q", offset, origin, source[target.Start:target.End], targetName)
	}
}

func assertSwiftBindingTo(t *testing.T, source string, bindings *documentBindings, offset, targetOffset int) {
	t.Helper()
	origin, target, ok := bindings.lookup(offset)
	if !ok {
		t.Fatalf("no Swift binding at byte %d (%q)", offset, source[offset:min(offset+16, len(source))])
	}
	if origin.Start != offset || target.Start != targetOffset {
		t.Fatalf("binding at %d targets byte %d (%q), want byte %d (%q)", offset, target.Start, source[target.Start:target.End], targetOffset, source[targetOffset:min(targetOffset+24, len(source))])
	}
}

func assertNoSwiftBinding(t *testing.T, source string, bindings *documentBindings, offset int) {
	t.Helper()
	if origin, target, ok := bindings.lookup(offset); ok {
		t.Fatalf("unexpected Swift binding at %d: %q -> %q", offset, source[origin.Start:origin.End], source[target.Start:target.End])
	}
}
