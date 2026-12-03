package lsp

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
)

func TestBuildJSONBindingsResolvesLocalJSONPointers(t *testing.T) {
	const source = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$defs": {
    "A/B~C": {"type": "object", "properties": {"child": {"$ref": "#/$defs/A~1B~0C"}}},
    "Array": {"allOf": [{"$ref": "#/$defs/A~1B~0C"}]}
  },
  "properties": {
    "same": {"$ref": "#/$defs/A~1B~0C"},
    "arrayItem": {"$ref": "#/$defs/Array/allOf/0"},
    "root": {"$ref": "#"}
  }
}`
	bindings, err := buildJSONBindings(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := bindings.entryCount(), 8; got != want {
		t.Fatalf("got %d bindings including declarations, want %d", got, want)
	}
	assertJSONBindingTarget(t, source, bindings, `#/$defs/A~1B~0C`, `"A/B~C"`)
	assertJSONBindingTarget(t, source, bindings, `#/$defs/Array/allOf/0`, `{`)
	assertJSONBindingTarget(t, source, bindings, `#`, `"$schema"`)

	for index, entry := range bindings.entries {
		if index > 0 && compareJSONBindingOccurrence(bindings.entries[index-1], entry) > 0 {
			t.Fatalf("entries are not sorted at %d: %+v before %+v", index, bindings.entries[index-1], entry)
		}
		if index > 0 && entry.originStart < bindings.entries[index-1].originEnd {
			t.Fatalf("origin spans overlap: %+v and %+v", bindings.entries[index-1], entry)
		}
	}

	// The declaration for the array schema item is only its opening token. Its
	// enclosing object contains a nested $ref and must not claim that position.
	item := strings.Index(source, `{"$ref": "#/$defs/A~1B~0C"}`)
	if item < 0 {
		t.Fatal("array item schema was not found in test source")
	}
	if _, _, ok := bindings.lookup(item + 1); ok {
		t.Fatal("a position inside an array-item object unexpectedly resolved")
	}
}

func TestBuildJSONBindingsUsesDefinitionsAndIgnoresInstanceData(t *testing.T) {
	const source = `{
  "definitions": {"Target": {"type": "string"}},
  "examples": [{"$ref": "#/definitions/Target"}],
  "default": {"properties": {"fake": {"$ref": "#/definitions/Target"}}},
  "x-vendor": {"$ref": "#/definitions/Target"},
  "properties": {"real": {"$ref": "#/definitions/Target"}}
}`
	bindings, err := buildJSONBindings(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := bindings.entryCount(), 2; got != want {
		t.Fatalf("got %d bindings, want one declaration and one schema reference", got)
	}
	assertJSONBindingTarget(t, source, bindings, `#/definitions/Target`, `"Target"`)

	for _, field := range []string{`"examples"`, `"default"`, `"x-vendor"`} {
		start := strings.Index(source, field)
		if start < 0 {
			t.Fatalf("test field %q not found", field)
		}
		if _, _, ok := bindings.lookup(start); ok {
			t.Errorf("unrelated instance field %q unexpectedly resolved", field)
		}
	}
}

func TestBuildJSONBindingsRecognizesOnlyKnownMetaSchemaURLs(t *testing.T) {
	const packageJSON = `{
  "$schema": "https://json.schemastore.org/package",
  "definitions": {"Fake": {"type": "object"}},
  "properties": {"fake": {"$ref": "#/definitions/Fake"}}
}`
	bindings, err := buildJSONBindings(context.Background(), packageJSON)
	if err != nil {
		t.Fatal(err)
	}
	if bindings.entryCount() != 0 {
		t.Fatalf("package manifest-like JSON was treated as a schema: %+v", bindings.entries)
	}

	const knownSchema = `{"$schema":"http://json-schema.org/draft-07/schema#","$ref":"#"}`
	bindings, err = buildJSONBindings(context.Background(), knownSchema)
	if err != nil {
		t.Fatal(err)
	}
	assertJSONBindingTarget(t, knownSchema, bindings, `#`, `"$schema"`)
}

func TestBuildJSONBindingsDeclinesAmbiguousOrOutOfScopeReferences(t *testing.T) {
	const source = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$defs": {
    "Target": {"type": "string"},
    "Resource": {"$id": "nested.json", "$ref": "#/$defs/Target"},
    "Duplicate": {"type": "object"},
    "Duplicate": {"type": "array"}
  },
  "properties": {
    "external": {"$ref": "other.json#/$defs/Target"},
    "anchor": {"$ref": "#Target"},
    "badEscape": {"$ref": "#/$defs/Bad~2Escape"},
    "missing": {"$ref": "#/$defs/Absent"},
    "nestedResource": {"$ref": "#/$defs/Resource"},
    "duplicate": {"$ref": "#/$defs/Duplicate"}
  }
}`
	bindings, err := buildJSONBindings(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if bindings.entryCount() != 0 {
		t.Fatalf("out-of-scope or ambiguous references unexpectedly resolved: %+v", bindings.entries)
	}
	for _, ref := range []string{
		`other.json#/$defs/Target`, `#Target`, `#/$defs/Bad~2Escape`,
		`#/$defs/Absent`, `#/$defs/Resource`, `#/$defs/Duplicate`,
	} {
		if _, _, ok := bindings.lookup(strings.Index(source, ref)); ok {
			t.Errorf("out-of-scope reference %q unexpectedly resolved", ref)
		}
	}
}

func TestBuildJSONBindingsPointerDecoding(t *testing.T) {
	for _, test := range []struct {
		ref   string
		want  []string
		valid bool
	}{
		{ref: "#", want: []string{}, valid: true},
		{ref: "#/a~1b/~0key", want: []string{"a/b", "~key"}, valid: true},
		{ref: "#/%24defs/name%20with%20space", want: []string{"$defs", "name with space"}, valid: true},
		{ref: "#/$defs/bad~", valid: false},
		{ref: "#/$defs/bad~2", valid: false},
		{ref: "#anchor", valid: false},
		{ref: "external.json#/a", valid: false},
		{ref: "#/%ZZ", valid: false},
	} {
		got, valid := jsonPointerFragment(test.ref)
		if valid != test.valid || (valid && strings.Join(got, "\x00") != strings.Join(test.want, "\x00")) {
			t.Errorf("jsonPointerFragment(%q) = %#v, %t; want %#v, %t", test.ref, got, valid, test.want, test.valid)
		}
	}
}

func TestBuildJSONBindingsHandlesMalformedAndBoundedRequests(t *testing.T) {
	if bindings, err := buildJSONBindings(context.Background(), `{"$defs":`); err != nil || bindings == nil || bindings.entryCount() != 0 {
		t.Fatalf("incomplete JSON result = (%+v, %v), want empty bindings", bindings, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := buildJSONBindings(cancelled, `{}`); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled build error = %v, want context.Canceled", err)
	}
	if _, err := buildJSONBindings(context.Background(), strings.Repeat(" ", maxOutlineSourceBytes+1)); err == nil {
		t.Fatal("oversize source was accepted")
	}
}

func assertJSONBindingTarget(t *testing.T, source string, bindings *documentBindings, ref, wantTarget string) {
	t.Helper()
	start := strings.LastIndex(source, `"`+ref+`"`)
	if start < 0 {
		t.Fatalf("reference %q not found", ref)
	}
	_, target, ok := bindings.lookup(start)
	if !ok {
		t.Fatalf("reference %q did not resolve", ref)
	}
	if got := source[target.Start:target.End]; got != wantTarget {
		t.Fatalf("reference %q target = %q, want %q", ref, got, wantTarget)
	}
	foundDeclaration := false
	for _, entry := range bindings.entries {
		if int(entry.originStart) == target.Start && int(entry.originEnd) == target.End &&
			int(entry.targetStart) == target.Start && int(entry.targetEnd) == target.End {
			foundDeclaration = true
			break
		}
	}
	if !foundDeclaration {
		t.Errorf("target %q has no declaration binding row", wantTarget)
	}
}

func BenchmarkBuildJSONBindings(b *testing.B) {
	var source strings.Builder
	source.WriteString(`{"$schema":"https://json-schema.org/draft/2020-12/schema","$defs":{`)
	for index := 0; index < 256; index++ {
		if index > 0 {
			source.WriteByte(',')
		}
		source.WriteString(`"Type`)
		source.WriteString(strconv.Itoa(index))
		source.WriteString(`":{"type":"object","properties":{"next":{"$ref":"#/$defs/Type`)
		source.WriteString(strconv.Itoa((index + 1) % 256))
		source.WriteString(`"}}}`)
	}
	source.WriteString(`}}`)
	input := source.String()
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := buildJSONBindings(context.Background(), input); err != nil {
			b.Fatal(err)
		}
	}
}
