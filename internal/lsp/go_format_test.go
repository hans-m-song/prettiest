package lsp

import (
	"encoding/json"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

func TestRunFormatsUnsavedGoTagsAndIsIdempotentAfterFullReplacement(t *testing.T) {
	session := startProtocolSession(t)
	initializeSession(t, session)

	uri := "file:///tmp/unsaved.json"
	source := "package p\n\n" +
		"type Config struct {\n" +
		"\tA int ` json:\"a\" xml:\"a\" `\n" +
		"\tLonger string `yaml:\"long\" env:\"longer\"`\n" +
		"\tC bool ` env:\"c\" `\n" +
		"}\n"
	openDocument(t, session, uri, "go", 1, source)
	diagnostics := session.diagnostics(t)
	if diagnostics.URI != uri || diagnostics.Version == nil || *diagnostics.Version != 1 || len(diagnostics.Diagnostics) != 0 {
		t.Fatalf("open diagnostics = %+v, want empty diagnostics for version 1", diagnostics)
	}

	response, _ := requestFormatting(t, session, 2, uri)
	if len(response["error"]) != 0 {
		t.Fatalf("formatting returned error: %s", response["error"])
	}
	var edits []textEdit
	if err := json.Unmarshal(response["result"], &edits); err != nil {
		t.Fatalf("decode formatting result: %v", err)
	}
	wantText := "package p\n\n" +
		"type Config struct {\n" +
		"\tA      int    `json:\"a\"    xml:\"a\"`\n" +
		"\tLonger string `yaml:\"long\" env:\"longer\"`\n" +
		"\tC      bool   `env:\"c\"`\n" +
		"}\n"
	if len(edits) != 1 || edits[0].NewText != wantText {
		t.Fatalf("formatting edits = %+v, want one full-document edit with %q", edits, wantText)
	}
	wantRange := textdoc.Range{Start: textdoc.Position{}, End: textdoc.Position{Line: 7, Character: 0}}
	if edits[0].Range != wantRange {
		t.Fatalf("format range = %+v, want full-document range %+v", edits[0].Range, wantRange)
	}

	session.send(t, map[string]any{
		"jsonrpc": "2.0", "method": "textDocument/didChange",
		"params": map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": 2},
			"contentChanges": []any{map[string]any{"text": edits[0].NewText}},
		},
	})
	updated := session.diagnostics(t)
	if updated.Version == nil || *updated.Version != 2 || len(updated.Diagnostics) != 0 {
		t.Fatalf("full-replacement diagnostics = %+v, want clean version 2", updated)
	}
	response, _ = requestFormatting(t, session, 3, uri)
	if len(response["error"]) != 0 {
		t.Fatalf("second formatting returned error: %s", response["error"])
	}
	var repeated []textEdit
	if err := json.Unmarshal(response["result"], &repeated); err != nil {
		t.Fatalf("decode second formatting result: %v", err)
	}
	if len(repeated) != 0 {
		t.Fatalf("second formatting returned edits: %+v, want an empty result", repeated)
	}
	shutdownSession(t, session)
}

func TestRunMalformedGoReportsPhysicalUTF16RangeAndReturnsNoEdits(t *testing.T) {
	session := startProtocolSession(t)
	initializeSession(t, session)

	uri := "untitled:invalid.go"
	source := "//line virtual.go:900\npackage p\n\nfunc f() { _ = \"😀\" + }\n"
	openDocument(t, session, uri, "go", 1, source)
	diagnostics := session.diagnostics(t)
	if diagnostics.URI != uri || diagnostics.Version == nil || *diagnostics.Version != 1 || len(diagnostics.Diagnostics) == 0 {
		t.Fatalf("malformed Go diagnostics = %+v, want syntax diagnostics for version 1", diagnostics)
	}
	gotDiagnostic := diagnostics.Diagnostics[0]
	if gotDiagnostic.Code != "go-syntax" {
		t.Fatalf("diagnostic code = %q, want go-syntax", gotDiagnostic.Code)
	}
	wantRange := textdoc.Range{
		Start: textdoc.Position{Line: 3, Character: 22},
		End:   textdoc.Position{Line: 3, Character: 23},
	}
	if gotDiagnostic.Range != wantRange {
		t.Fatalf("diagnostic range = %+v, want physical UTF-16 range %+v", gotDiagnostic.Range, wantRange)
	}

	response, _ := requestFormatting(t, session, 2, uri)
	if len(response["error"]) != 0 {
		t.Fatalf("formatting malformed Go returned error: %s", response["error"])
	}
	var edits []textEdit
	if err := json.Unmarshal(response["result"], &edits); err != nil {
		t.Fatalf("decode formatting result: %v", err)
	}
	if len(edits) != 0 {
		t.Fatalf("malformed Go produced formatting edits: %+v", edits)
	}
	shutdownSession(t, session)
}
