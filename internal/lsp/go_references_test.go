package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestGoReferencesKeepShadowedObjectsSeparate(t *testing.T) {
	const source = "package demo\n" +
		"const name = 1\n" +
		"func f() { const name = 2; _ = name; _ = name }\n" +
		"func g() { _ = name }\n"
	definitions := buildGoDefinitionTestTable(t, source)
	spans := make([]outlineSpan, 5)
	for index := range spans {
		spans[index] = goDefinitionTestSpan(source, "name", index)
	}
	for _, test := range []struct {
		name               string
		origin             int
		includeDeclaration bool
		want               []outlineSpan
	}{
		{"local from declaration", 1, true, spans[1:4]},
		{"local from use", 3, false, spans[2:4]},
		{"package from use", 4, true, []outlineSpan{spans[0], spans[4]}},
		{"package from declaration", 0, false, spans[4:]},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := definitions.references(context.Background(), spans[test.origin].Start, test.includeDeclaration)
			if err != nil || !slices.Equal(got, test.want) {
				t.Fatalf("references = %v, %v; want %v", got, err, test.want)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := definitions.references(ctx, spans[1].Start, true); !errors.Is(err, context.Canceled) || result != nil {
		t.Fatalf("canceled references = %v, %v; want cancellation without results", result, err)
	}
}

func TestGoReferenceLimits(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name, uri, uses, message string
	}{
		{"locations", "untitled:references.go", strings.Repeat("_ = item\n", maxGoReferenceResults), "exceed 4096 locations"},
		{"response", "untitled:" + strings.Repeat("a", 6000) + ".go", strings.Repeat("_ = item\n", 140), "response exceeds 4 MiB"},
		{"positions", "untitled:references.go", strings.Repeat("_ = item; ", 2000), "position mapping exceeds 16 MiB"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "package demo\nvar item int\nfunc f() {\n" + test.uses + "\n}\n"
			document, err := textdoc.New(ctx, test.uri, "go", source, 1)
			if err != nil {
				t.Fatal(err)
			}
			table := buildGoDefinitionTestTable(t, source)
			work := navigationWork{
				ctx: ctx, snapshot: document, documentURI: test.uri,
				offset: strings.Index(source, "item"), includeDeclaration: true,
			}
			got, err := work.goReferences(table)
			if err == nil || !strings.Contains(err.Error(), test.message) || got != nil {
				t.Fatalf("got %T and %v, want %q without a result", got, err, test.message)
			}
		})
	}
}

func TestRunGoReferencesUsesOpenSnapshot(t *testing.T) {
	const uri = "file:///prettiest-reference-test/main.go"
	const source = "package demo\r\n" +
		"var 𐐀 = 1\r\n" +
		"func use() {\r\n" +
		"  𐐀 := 2\r\n" +
		"  _ = \"🚀\"; _ = 𐐀\r\n" +
		"  _ = 𐐀\r\n" +
		"}\r\n" +
		"var outside = 𐐀\r\n"
	session := startProtocolSession(t)
	initializeSession(t, session)
	openDocument(t, session, uri, "go", 1, source)
	openDocument(t, session, "file:///prettiest-reference-test/other.go", "go", 1, "package demo\nvar another = 𐐀\n")

	location := func(line, column int) navigationLocation {
		return navigationLocation{
			URI: uri,
			Range: textdoc.Range{
				Start: textdoc.Position{Line: line, Character: column},
				End:   textdoc.Position{Line: line, Character: column + 2},
			},
		}
	}
	local := []navigationLocation{location(3, 2), location(4, 16), location(5, 6)}
	global := []navigationLocation{location(1, 4), location(7, 14)}
	assertGoReferences(t, session, 2, uri, local[1].Range.Start, true, local)
	assertGoReferences(t, session, 3, uri, local[0].Range.Start, false, local[1:])
	assertGoReferences(t, session, 4, uri, global[1].Range.Start, true, global)

	session.send(t, map[string]any{
		"jsonrpc": "2.0", "method": "textDocument/didChange",
		"params": map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": 2},
			"contentChanges": []textdoc.Change{{Range: &local[2].Range, Text: "0"}},
		},
	})
	assertGoReferences(t, session, 5, uri, local[1].Range.Start, false, local[1:2])
	shutdownSession(t, session)
}

func assertGoReferences(t *testing.T, session *protocolSession, id int, uri string, point textdoc.Position, declaration bool, want []navigationLocation) {
	t.Helper()
	session.send(t, map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "textDocument/references",
		"params": map[string]any{
			"textDocument": map[string]string{"uri": uri}, "position": point,
			"context": map[string]bool{"includeDeclaration": declaration},
		},
	})
	response, _ := session.response(t, strconv.Itoa(id))
	if len(response["error"]) != 0 {
		t.Fatalf("Go references returned error: %s", response["error"])
	}
	var actual []navigationLocation
	if err := json.Unmarshal(response["result"], &actual); err != nil || !slices.Equal(actual, want) {
		t.Fatalf("Go references = %s, want %+v: %v", response["result"], want, err)
	}
}
