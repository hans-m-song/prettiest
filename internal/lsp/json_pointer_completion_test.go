package lsp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestJSONPointerCompletionEscapesAndFiltersTopLevelDefinitionNames(t *testing.T) {
	const source = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$defs": {
    "slash/name~": {"type": "string"},
    "space name": {"type": "integer"},
    "nested-resource": {"$id": "nested.json", "type": "object"}
  },
  "definitions": {"Legacy": true},
  "properties": {"value": {"$ref": "#/$defs/slash~1"}}
}`
	offset := strings.Index(source, `#/$defs/slash~1`) + len(`#/$defs/slash~1`)
	items := jsonPointerCompletionTest(t, source, offset)
	if len(items) != 1 || items[0].Label != `#/$defs/slash~1name~0` {
		t.Fatalf("completion items = %+v, want only the escaped slash/name~ target", items)
	}
	if items[0].Kind != 18 || items[0].Detail != "JSON Schema definition" || items[0].Edit.NewText != items[0].Label {
		t.Fatalf("completion item = %+v, want a reference with full text edit", items[0])
	}
	assertJSONPointerCompletionEdit(t, source, items[0], `#/$defs/slash~1`)

	all := jsonPointerCompletionTest(t, source, strings.Index(source, `#/$defs/slash~1`)+len(`#/$defs/`))
	labels := make([]string, len(all))
	for index, item := range all {
		labels[index] = item.Label
	}
	want := []string{`#/$defs/slash~1name~0`, `#/$defs/space%20name`}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("all $defs completions = %q, want %q", labels, want)
	}

	legacySource := `{"$schema":"https://json-schema.org/draft/2020-12/schema","definitions":{"Legacy":true},"properties":{"x":{"$ref":"#/definitions/"}}}`
	legacy := jsonPointerCompletionTest(t, legacySource, strings.Index(legacySource, `#/definitions/`)+len(`#/definitions/`))
	if len(legacy) != 1 || legacy[0].Label != `#/definitions/Legacy` {
		t.Fatalf("legacy definition completions = %+v", legacy)
	}
}

func TestJSONPointerCompletionHandlesIncompleteStringsAndDocuments(t *testing.T) {
	source := `{"$schema":"https://json-schema.org/draft/2020-12/schema","$defs":{"Target":{"type":"string"}},"properties":{"x":{"$ref":"#/$defs/Tar`
	items := jsonPointerCompletionTest(t, source, len(source))
	if len(items) != 1 || items[0].Label != `#/$defs/Target` {
		t.Fatalf("incomplete string completion items = %+v", items)
	}
	assertJSONPointerCompletionEdit(t, source, items[0], `#/$defs/Tar`)
}

func TestJSONPointerCompletionDeclinesUnknownAndInstanceScopes(t *testing.T) {
	const unknown = `{"$schema":"https://json.schemastore.org/package","$defs":{"Target":{"type":"string"}},"properties":{"x":{"$ref":"#/$defs/"}}}`
	if items := jsonPointerCompletionTest(t, unknown, strings.Index(unknown, `#/$defs/`)+len(`#/$defs/`)); len(items) != 0 {
		t.Fatalf("unknown schema URL produced completions: %+v", items)
	}

	const instance = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$defs":{"Target":{"type":"string"}},"examples":[{"$ref":"#/$defs/"}],"default":{"$ref":"#/$defs/"}}`
	for _, field := range []string{"examples", "default"} {
		fieldStart := strings.Index(instance, `"`+field+`"`)
		ref := strings.Index(instance[fieldStart:], `#/$defs/`) + fieldStart
		if items := jsonPointerCompletionTest(t, instance, ref+len(`#/$defs/`)); len(items) != 0 {
			t.Errorf("instance field %q produced completions: %+v", field, items)
		}
	}

	const external = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$defs":{"Target":{"type":"string"}},"properties":{"x":{"$ref":"external.json#/"}}}`
	if items := jsonPointerCompletionTest(t, external, strings.Index(external, `external.json#/`)+len(`external.json#/`)); len(items) != 0 {
		t.Fatalf("external reference produced completions: %+v", items)
	}
}

func TestJSONPointerCompletionSkipsAmbiguousDefinitionScopes(t *testing.T) {
	const duplicateNames = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$defs":{"Target":{"type":"string"},"Target":{"type":"integer"}},"properties":{"x":{"$ref":"#/$defs/"}}}`
	if items := jsonPointerCompletionTest(t, duplicateNames, strings.Index(duplicateNames, `#/$defs/`)+len(`#/$defs/`)); len(items) != 0 {
		t.Fatalf("duplicate definition names produced completions: %+v", items)
	}

	const duplicateContainers = `{"$schema":"https://json-schema.org/draft/2020-12/schema","$defs":{"A":true},"$defs":{"B":true},"properties":{"x":{"$ref":"#/$defs/"}}}`
	if items := jsonPointerCompletionTest(t, duplicateContainers, strings.LastIndex(duplicateContainers, `#/$defs/`)+len(`#/$defs/`)); len(items) != 0 {
		t.Fatalf("duplicate definition containers produced completions: %+v", items)
	}
}

func TestJSONPointerCompletionHonorsCancellationAndSourceBounds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	doc, err := textdoc.New(context.Background(), "untitled:json-pointer.json", "json", `{}`, 1)
	if err != nil {
		t.Fatal(err)
	}
	work := navigationWork{ctx: ctx, snapshot: doc, offset: 1}
	if _, err := work.jsonPointerCompletion(); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled completion error = %v, want context cancellation", err)
	}
	if _, _, ok := closeJSONPointerCompletionSource("{\"$ref\":\"#/$defs/", len("{\"$ref\":\"#/$defs/")); !ok {
		t.Fatal("an incomplete reference string did not receive temporary closing delimiters")
	}
	if _, _, ok := closeJSONPointerCompletionSource("{\"x\": \"a\"", len("{\"x\": \"a\"")-1); !ok {
		t.Fatal("a closed reference context in an incomplete object was not closable")
	}
	large, err := textdoc.New(context.Background(), "untitled:json-pointer-large.json", "json", strings.Repeat(" ", maxOutlineSourceBytes+1), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (&navigationWork{ctx: context.Background(), snapshot: large}).jsonPointerCompletion(); err == nil || !strings.Contains(err.Error(), "4 MiB") {
		t.Fatalf("oversized completion error = %v, want the 4 MiB limit", err)
	}
}

func jsonPointerCompletionTest(t *testing.T, source string, offset int) []moduleCompletionItem {
	t.Helper()
	doc, err := textdoc.New(context.Background(), "untitled:json-pointer.json", "json", source, 1)
	if err != nil {
		t.Fatal(err)
	}
	work := navigationWork{ctx: context.Background(), snapshot: doc, offset: offset}
	value, err := work.jsonPointerCompletion()
	if err != nil {
		t.Fatal(err)
	}
	items, ok := value.([]moduleCompletionItem)
	if !ok {
		t.Fatalf("completion result has type %T, want []moduleCompletionItem", value)
	}
	return items
}

func assertJSONPointerCompletionEdit(t *testing.T, source string, item moduleCompletionItem, wantCurrent string) {
	t.Helper()
	doc, err := textdoc.New(context.Background(), "untitled:json-pointer-edit.json", "json", source, 1)
	if err != nil {
		t.Fatal(err)
	}
	start, err := doc.Offset(context.Background(), item.Edit.Range.Start)
	if err != nil {
		t.Fatal(err)
	}
	end, err := doc.Offset(context.Background(), item.Edit.Range.End)
	if err != nil {
		t.Fatal(err)
	}
	if start < 0 || end < start || end > len(source) || source[start:end] != wantCurrent {
		t.Fatalf("completion edit range selects %q, want %q", source[start:end], wantCurrent)
	}
}
