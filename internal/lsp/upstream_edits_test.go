package lsp

import (
	"encoding/json"
	"testing"

	"prettiest/internal/lsp/textdoc"
)

// Pinned Prettier 3.10.1, --parser typescript --range-start 27 --range-end 28.
func TestTypeScriptRangeMatchesPrettierAfterAstralCharacter(t *testing.T) {
	session := startProtocolSession(t)
	initializeSession(t, session)
	const uri = "untitled:module.ts"
	source := "const label = \"😀\"; const retry=3;\nconst next=4;\n"
	openDocument(t, session, uri, "typescript", 1, source)
	selection := textdoc.Range{Start: textdoc.Position{Character: 27}, End: textdoc.Position{Character: 28}}
	session.send(t, rangeRequest(2, uri, selection))
	response, _ := session.response(t, "2")
	var edits []textEdit
	if err := json.Unmarshal(response["result"], &edits); err != nil || len(edits) != 1 {
		t.Fatalf("response %v: %v", response, err)
	}
	want := textdoc.Range{Start: textdoc.Position{Character: 26}, End: textdoc.Position{Character: 33}}
	if edits[0].Range != want || edits[0].NewText != "retry = 3" {
		t.Fatalf("edit %+v", edits)
	}
	shutdownSession(t, session)
}

// Ruff 0.17.5 reports E722 while its formatter still spaces the assignment.
func TestPythonLintDoesNotBlockFormatEdits(t *testing.T) {
	s := startProtocolSession(t)
	initializeSession(t, s)
	const uri = "untitled:client.py"
	openDocument(t, s, uri, "python", 1, "try:\n    retries=3\nexcept:\n    pass\n")
	d := s.diagnostics(t)
	if len(d.Diagnostics) != 1 || d.Diagnostics[0].Code != "E722" || d.Diagnostics[0].Range != (textdoc.Range{Start: textdoc.Position{Line: 2}, End: textdoc.Position{Line: 2, Character: 6}}) {
		t.Fatalf("diagnostics %+v", d)
	}
	response, _ := requestFormatting(t, s, 2, uri)
	var edits []textEdit
	if err := json.Unmarshal(response["result"], &edits); err != nil || len(edits) != 1 || edits[0].NewText != "try:\n    retries = 3\nexcept:\n    pass\n" {
		t.Fatalf("response %+v, error %v", response, err)
	}
	shutdownSession(t, s)
}
