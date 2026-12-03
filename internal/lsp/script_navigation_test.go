package lsp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestScriptBindingsResolveLexicalDeclarationsAndSkipMembers(t *testing.T) {
	const source = `const top = 1;
import { external as imported } from "pkg";
function outer(arg, {source: alias, shorthand}) {
	const local = arg;
	{
		let local = alias;
		local;
	}
	const {property: picked, short} = source;
	const object = { property: local, method() { return local; }, short };
	object.property;
	return local + top + imported + alias + shorthand + picked + short;
}
`
	bindings, err := buildScriptBindings(context.Background(), source, "javascript")
	if err != nil {
		t.Fatal(err)
	}

	outerLocal := strings.Index(source, "local = arg")
	innerLocal := strings.Index(source, "local = alias")
	paramArg := strings.Index(source, "arg,")
	paramAlias := strings.Index(source, "source: alias") + len("source: ")
	paramShorthand := strings.Index(source, "shorthand}")
	shortDeclaration := strings.Index(source, "short} =")
	objectDeclaration := strings.Index(source, "object =")
	topDeclaration := strings.Index(source, "top =")
	checkScriptBinding(t, bindings, source, strings.Index(source, "local;"), innerLocal)
	checkScriptBinding(t, bindings, source, strings.LastIndex(source, "return local")+len("return "), outerLocal)
	checkScriptBinding(t, bindings, source, strings.Index(source, "property: local")+len("property: "), outerLocal)
	checkScriptBinding(t, bindings, source, strings.LastIndex(source, "return local")+len("return local + "), topDeclaration)
	checkScriptBinding(t, bindings, source, strings.Index(source, "local = arg")+len("local = "), paramArg)
	checkScriptBinding(t, bindings, source, strings.Index(source, "local = alias")+len("local = "), paramAlias)
	checkScriptBinding(t, bindings, source, strings.Index(source, "+ shorthand")+2, paramShorthand)
	checkScriptBinding(t, bindings, source, strings.Index(source, "picked +"), strings.Index(source, "property: picked")+len("property: "))
	checkScriptBinding(t, bindings, source, strings.Index(source, "object.property"), objectDeclaration)
	checkScriptBinding(t, bindings, source, shortDeclaration, shortDeclaration)
	checkScriptBinding(t, bindings, source, strings.LastIndex(source, ", short }")+2, shortDeclaration)

	for _, unsupported := range []int{
		strings.Index(source, "source: alias"),
		strings.Index(source, "property: picked"),
		strings.Index(source, "method()"),
		strings.Index(source, "object.property") + len("object."),
		strings.LastIndex(source, "imported"),
	} {
		if _, _, ok := bindings.lookup(unsupported); ok {
			t.Errorf("lookup(%d, %q) resolved an unsupported import/member/property key", unsupported, source[unsupported:min(unsupported+8, len(source))])
		}
	}

	refs, err := bindings.references(context.Background(), shortDeclaration, false)
	if err != nil || len(refs) != 2 {
		t.Errorf("references for destructured shorthand = %+v, %v; want the two value uses", refs, err)
	}
}

func TestScriptBindingsRespectShadowingAndJSXNames(t *testing.T) {
	const source = `const value = 1;
const div = "intrinsic";
function Widget({title}) {
	{
		const value = 2;
		value;
	}
	return <div title={title}><Widget value={value} /></div>;
}
value;
`
	bindings, err := buildScriptBindings(context.Background(), source, "javascriptreact")
	if err != nil {
		t.Fatal(err)
	}
	rootValue := strings.Index(source, "value = 1")
	innerValue := strings.Index(source, "value = 2")
	checkScriptBinding(t, bindings, source, strings.Index(source, "value;"), innerValue)
	checkScriptBinding(t, bindings, source, strings.LastIndex(source, "value;"), rootValue)
	checkScriptBinding(t, bindings, source, strings.Index(source, "value}"), rootValue)
	paramTitle := strings.Index(source, "title})")
	checkScriptBinding(t, bindings, source, strings.LastIndex(source, "{title}")+1, paramTitle)
	checkScriptBinding(t, bindings, source, strings.Index(source, "<Widget")+1, strings.Index(source, "function Widget")+len("function "))
	assertScriptReferences(t, bindings, innerValue, false, []outlineSpan{{Start: strings.Index(source, "value;"), End: strings.Index(source, "value;") + len("value")}})
	assertScriptReferences(t, bindings, rootValue, false, []outlineSpan{
		{Start: strings.Index(source, "value}") + 1 - 1, End: strings.Index(source, "value}") + len("value")},
		{Start: strings.LastIndex(source, "value;"), End: strings.LastIndex(source, "value;") + len("value")},
	})
	titleUse := strings.LastIndex(source, "{title}") + 1
	assertScriptReferences(t, bindings, paramTitle, false, []outlineSpan{{Start: titleUse, End: titleUse + len("title")}})
	assertScriptReferences(t, bindings, strings.Index(source, "function Widget")+len("function "), false, []outlineSpan{{Start: strings.Index(source, "<Widget") + 1, End: strings.Index(source, "<Widget") + 1 + len("Widget")}})
	if _, _, ok := bindings.lookup(strings.Index(source, "<div") + 1); ok {
		t.Error("lowercase intrinsic JSX tag resolved to a same-named variable")
	}
	if _, _, ok := bindings.lookup(strings.Index(source, "title={") + 1); ok {
		t.Error("JSX property name resolved as a lexical reference")
	}
}

func TestTypeScriptBindingsResolveTypesAndGenericScopes(t *testing.T) {
	const source = `interface Shape { value: string }
type Box<T> = { item: T };
function identity<T>(value: T): Box<T> { return { item: value }; }
const result: Box<string> = identity("x");
`
	bindings, err := buildScriptBindings(context.Background(), source, "typescript")
	if err != nil {
		t.Fatal(err)
	}
	shapeDeclaration := strings.Index(source, "Shape")
	boxDeclaration := strings.Index(source, "Box<T>")
	boxTypeParameter := strings.Index(source, "Box<T>") + len("Box<")
	boxTypeUse := strings.Index(source, "item: T") + len("item: ")
	functionTypeParameter := strings.Index(source, "identity<T>") + len("identity<")
	checkScriptBinding(t, bindings, source, strings.Index(source, "Shape {"), shapeDeclaration)
	checkScriptBinding(t, bindings, source, strings.Index(source, "type Box")+len("type "), boxDeclaration)
	checkScriptBinding(t, bindings, source, boxTypeUse, boxTypeParameter)
	checkScriptBinding(t, bindings, source, strings.Index(source, "value: T")+len("value: "), functionTypeParameter)
	checkScriptBinding(t, bindings, source, strings.Index(source, ": Box<T>")+2, boxDeclaration)
	checkScriptBinding(t, bindings, source, strings.Index(source, ": Box<T>")+len(": Box<"), functionTypeParameter)
	checkScriptBinding(t, bindings, source, strings.LastIndex(source, "Box<string>"), boxDeclaration)
	assertScriptReferences(t, bindings, boxTypeParameter, false, []outlineSpan{{Start: boxTypeUse, End: boxTypeUse + 1}})
	if _, _, ok := bindings.lookup(strings.Index(source, "value: string")); ok {
		t.Error("interface property name resolved as a lexical reference")
	}
}

func TestTypeScriptBindingsKeepValueAndTypeNamespacesSeparate(t *testing.T) {
	const source = `type T = string;
function f(T: number) {
	const x: T = "";
	return T;
}
export { Foo } from "module";
`
	bindings, err := buildScriptBindings(context.Background(), source, "typescript")
	if err != nil {
		t.Fatal(err)
	}
	typeDeclaration := strings.Index(source, "type T") + len("type ")
	valueParameter := strings.Index(source, "function f(") + len("function f(")
	typeUse := strings.Index(source, "x: T") + len("x: ")
	valueUse := strings.LastIndex(source, "return T") + len("return ")
	checkScriptBinding(t, bindings, source, typeUse, typeDeclaration)
	checkScriptBinding(t, bindings, source, valueUse, valueParameter)
	assertScriptReferences(t, bindings, typeDeclaration, false, []outlineSpan{{Start: typeUse, End: typeUse + 1}})
	assertScriptReferences(t, bindings, valueParameter, false, []outlineSpan{{Start: valueUse, End: valueUse + 1}})
	if _, _, ok := bindings.lookup(strings.Index(source, "Foo")); ok {
		t.Error("re-export from an external module resolved as a local reference")
	}
}

func TestScriptBindingsSortCheckBoundsAndHonorCancellation(t *testing.T) {
	const source = "const item = 1; function f() { return item; }"
	bindings, err := buildScriptBindings(context.Background(), source, "javascript")
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings.entries) != 3 || bindings.entries[0].originStart >= bindings.entries[1].originStart || bindings.entries[1].originStart >= bindings.entries[2].originStart {
		t.Fatalf("bindings are not source ordered or lack a declaration identity: %+v", bindings.entries)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildScriptBindings(ctx, source, "javascript"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled buildScriptBindings error = %v, want context.Canceled", err)
	}
	if _, err := buildScriptBindings(context.Background(), strings.Repeat("x", maxOutlineSourceBytes+1), "javascript"); err == nil {
		t.Error("oversized source built successfully, want source-limit error")
	}
	if _, err := buildScriptBindings(context.Background(), source, "unknown"); err == nil {
		t.Error("unsupported language built successfully, want language error")
	}
}

func checkScriptBinding(t *testing.T, bindings *documentBindings, source string, originStart, targetStart int) {
	t.Helper()
	if originStart < 0 || targetStart < 0 {
		t.Fatalf("test source span not found: origin=%d target=%d", originStart, targetStart)
	}
	originEnd := originStart + len(scriptIdentifierAt(source, originStart))
	targetEnd := targetStart + len(scriptIdentifierAt(source, targetStart))
	wantOrigin := outlineSpan{Start: originStart, End: originEnd}
	wantTarget := outlineSpan{Start: targetStart, End: targetEnd}
	origin, target, ok := bindings.lookup(originStart)
	if !ok || origin != wantOrigin || target != wantTarget {
		t.Errorf("lookup(%d) = (%+v, %+v, %t), want (%+v, %+v, true); entries=%+v", originStart, origin, target, ok, wantOrigin, wantTarget, bindings.entries)
	}
}

func assertScriptReferences(t *testing.T, bindings *documentBindings, declarationOffset int, includeDeclaration bool, want []outlineSpan) {
	t.Helper()
	got, err := bindings.references(context.Background(), declarationOffset, includeDeclaration)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("references(%d, %t) = %+v, %v; want %+v", declarationOffset, includeDeclaration, got, err, want)
	}
}

func scriptIdentifierAt(source string, start int) string {
	end := start
	for end < len(source) {
		r := rune(source[end])
		if !(r == '_' || r == '$' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r >= 0x80) {
			break
		}
		end++
	}
	return source[start:end]
}
