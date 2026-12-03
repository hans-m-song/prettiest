package lsp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestBuildPythonBindingsResolvesFunctionsClassesAndClosures(t *testing.T) {
	const source = "def target(arg):\n" +
		"    local = arg\n" +
		"    def inner():\n" +
		"        return local + target(arg)\n" +
		"    return inner()\n\n" +
		"global_value = 1\n" +
		"class Model:\n" +
		"    global_value = 2\n" +
		"    def method(self, parameter):\n" +
		"        local = parameter\n" +
		"        self.attribute = local\n" +
		"        return local + global_value + Model()\n"
	bindings := buildPythonBindingsForTest(t, source)

	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "target", 1), "target")
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "target", 2), "target")
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "arg", 3), "arg")
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "local", 2), occurrenceOffset(t, source, "local", 1))
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "inner", 2), "inner")
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "parameter", 2), "parameter")
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "global_value", 3), occurrenceOffset(t, source, "global_value", 1))
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "Model", 2), "Model")
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "self", 2), "self")
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "attribute", 1))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "global_value", 2))
}

func TestBuildPythonBindingsRespectsShadowingImportsAndAmbiguity(t *testing.T) {
	const source = "def shared(): pass\n" +
		"def caller(): return shared()\n" +
		"def parameter_shadow(shared): return shared()\n" +
		"def imported_shadow():\n" +
		"    import shared\n" +
		"    return shared()\n" +
		"def attribute_shadow(obj): return obj.shared()\n" +
		"from elsewhere import shared as alias\n" +
		"def alias_use(): return alias()\n" +
		"if flag:\n" +
		"    def ambiguous(): pass\n" +
		"else:\n" +
		"    def ambiguous(): pass\n" +
		"ambiguous()\n"
	bindings := buildPythonBindingsForTest(t, source)

	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "shared", 2), "shared")
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "shared", 4), occurrenceOffset(t, source, "shared", 3))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "shared", 6))
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "obj", 2), "obj")
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "shared", 7))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "alias", 2))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "ambiguous", 3))
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "ambiguous", 1), "ambiguous")
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "ambiguous", 2), "ambiguous")
}

func TestBuildPythonBindingsScopesComprehensionsAndDirectives(t *testing.T) {
	const source = "global_value = 0\n" +
		"def outer(items, item):\n" +
		"    outer_local = item\n" +
		"    values = [item + outer_local for item in items if item]\n" +
		"    def counter():\n" +
		"        nonlocal outer_local\n" +
		"        outer_local = outer_local + 1\n" +
		"        return outer_local\n" +
		"    return item, values, counter\n" +
		"def update():\n" +
		"    global global_value\n" +
		"    global_value = global_value + 1\n" +
		"    return global_value\n"
	bindings := buildPythonBindingsForTest(t, source)

	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "items", 2), "items")
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "item", 3), occurrenceOffset(t, source, "item", 4))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "item", 4), occurrenceOffset(t, source, "item", 4))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "item", 5), occurrenceOffset(t, source, "item", 4))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "item", 6), occurrenceOffset(t, source, "item", 1))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "outer_local", 2), occurrenceOffset(t, source, "outer_local", 1))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "outer_local", 4), occurrenceOffset(t, source, "outer_local", 1))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "outer_local", 6), occurrenceOffset(t, source, "outer_local", 1))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "global_value", 3), occurrenceOffset(t, source, "global_value", 1))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "global_value", 5), occurrenceOffset(t, source, "global_value", 1))
}

func TestPythonNestedNonlocalReferencesUseTheEnclosingDeclaration(t *testing.T) {
	const source = "def outer():\n" +
		"    value = 0\n" +
		"    def middle():\n" +
		"        nonlocal value\n" +
		"        value = 1\n" +
		"        def inner():\n" +
		"            nonlocal value\n" +
		"            value = 2\n" +
		"            return value\n" +
		"        return inner()\n" +
		"    return middle()\n" +
		"def skipped_scope():\n" +
		"    distant = 0\n" +
		"    def empty_middle():\n" +
		"        def inner():\n" +
		"            nonlocal distant\n" +
		"            return distant\n" +
		"        return inner()\n" +
		"    return empty_middle()\n"
	bindings := buildPythonBindingsForTest(t, source)
	for _, occurrence := range []int{3, 5, 6} {
		assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "value", occurrence), occurrenceOffset(t, source, "value", 1))
	}
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "distant", 3), occurrenceOffset(t, source, "distant", 1))
}

func TestPythonDeleteBlocksOuterCaptureWithoutBecomingTarget(t *testing.T) {
	const source = "module_value = 0\n" +
		"def delete_only():\n" +
		"    del module_value\n" +
		"    return module_value\n" +
		"def delete_local():\n" +
		"    local_value = 1\n" +
		"    del local_value\n" +
		"    return local_value\n"
	bindings := buildPythonBindingsForTest(t, source)
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "module_value", 2))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "module_value", 3))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "local_value", 2))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "local_value", 3), occurrenceOffset(t, source, "local_value", 1))
}

func TestPythonClassBodyShadowingDoesNotFallThroughToModule(t *testing.T) {
	const source = "shadowed = 0\n" +
		"class Container:\n" +
		"    before = shadowed\n" +
		"    shadowed = 1\n" +
		"    after = shadowed\n" +
		"    def method(self):\n" +
		"        return shadowed\n"
	bindings := buildPythonBindingsForTest(t, source)
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "shadowed", 2))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "shadowed", 4))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "shadowed", 5), occurrenceOffset(t, source, "shadowed", 1))
}

func TestBuildPythonBindingsKeepsGoodDeclarationsBeforeSyntaxErrors(t *testing.T) {
	const source = "def available(): pass\n\ndef unfinished(\n"
	bindings := buildPythonBindingsForTest(t, source)
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "available", 1), "available")
}

func TestPythonComprehensionFirstIterableUsesOuterScope(t *testing.T) {
	const source = "def repeat(item):\n" +
		"    values = [item for item in item]\n" +
		"    return values\n"
	bindings := buildPythonBindingsForTest(t, source)
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "item", 2), occurrenceOffset(t, source, "item", 3))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "item", 3), occurrenceOffset(t, source, "item", 3))
	assertPythonBindingTo(t, source, bindings, occurrenceOffset(t, source, "item", 4), occurrenceOffset(t, source, "item", 1))
}

func TestPythonGenericParametersDoNotCaptureOuterNames(t *testing.T) {
	const source = "T = 0\n" +
		"def identity[T](value: T) -> T:\n" +
		"    return T\n"
	bindings := buildPythonBindingsForTest(t, source)
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "T", 1), "T")
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "T", 2))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "T", 3))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "T", 4))
	assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "T", 5))
}

func TestPythonGenericClassAndAliasParametersDoNotCaptureOuterNames(t *testing.T) {
	const source = "T = 0\n" +
		"type Alias[T] = list[T]\n" +
		"class Box[T]:\n" +
		"    def get(self, value: T) -> T:\n" +
		"        return T\n"
	bindings := buildPythonBindingsForTest(t, source)
	assertPythonBindingTarget(t, source, bindings, occurrenceOffset(t, source, "T", 1), "T")
	for occurrence := 2; occurrence <= 7; occurrence++ {
		assertNoPythonBinding(t, source, bindings, occurrenceOffset(t, source, "T", occurrence))
	}
}

func TestBuildPythonBindingsHonorsCancellationAndSourceLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildPythonBindings(ctx, "def ignored(): pass"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Python bindings error = %v, want context.Canceled", err)
	}
	if _, err := buildPythonBindings(context.Background(), strings.Repeat("x", maxPythonBindingSourceBytes+1)); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("oversized Python bindings error = %v, want 4 MiB limit", err)
	}
}

func buildPythonBindingsForTest(t *testing.T, source string) *documentBindings {
	t.Helper()
	bindings, err := buildPythonBindings(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	return bindings
}

func occurrenceOffset(t *testing.T, source, name string, occurrence int) int {
	t.Helper()
	start := 0
	found := 0
	for start < len(source) {
		index := strings.Index(source[start:], name)
		if index < 0 {
			break
		}
		position := start + index
		end := position + len(name)
		if !isPythonTestIdentifierByte(source, position-1) && !isPythonTestIdentifierByte(source, end) {
			found++
			if found == occurrence {
				return position
			}
		}
		start = end
	}
	t.Fatalf("identifier occurrence %d of %q is absent", occurrence, name)
	return -1
}

func isPythonTestIdentifierByte(source string, offset int) bool {
	if offset < 0 || offset >= len(source) {
		return false
	}
	char := source[offset]
	return char == '_' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
}

func assertPythonBindingTarget(t *testing.T, source string, bindings *documentBindings, offset int, targetName string) {
	t.Helper()
	origin, target, ok := bindings.lookup(offset)
	if !ok {
		t.Fatalf("no Python binding at byte %d (%q)", offset, source[offset:min(offset+16, len(source))])
	}
	if origin.Start != offset || origin.End > len(source) || target.End > len(source) || source[target.Start:target.End] != targetName {
		t.Fatalf("binding at %d = origin %#v -> %q, want target %q", offset, origin, source[target.Start:target.End], targetName)
	}
}

func assertPythonBindingTo(t *testing.T, source string, bindings *documentBindings, offset, targetOffset int) {
	t.Helper()
	origin, target, ok := bindings.lookup(offset)
	if !ok {
		t.Fatalf("no Python binding at byte %d (%q)", offset, source[offset:min(offset+16, len(source))])
	}
	if origin.Start != offset || target.Start != targetOffset {
		t.Fatalf("binding at %d targets byte %d (%q), want byte %d (%q)", offset, target.Start, source[target.Start:target.End], targetOffset, source[targetOffset:min(targetOffset+24, len(source))])
	}
}

func assertNoPythonBinding(t *testing.T, source string, bindings *documentBindings, offset int) {
	t.Helper()
	if origin, target, ok := bindings.lookup(offset); ok {
		t.Fatalf("unexpected Python binding at %d: %q -> %q", offset, source[origin.Start:origin.End], source[target.Start:target.End])
	}
}

func TestPythonNonlocalCannotCrossGlobalDirective(t *testing.T) {
	const s = "def outer():\n x=1\n def middle():\n  global x\n  def inner():\n   nonlocal x\n   return x\n"
	b := buildPythonBindingsForTest(t, s)
	assertNoPythonBinding(t, s, b, strings.LastIndex(s, "x"))
}
