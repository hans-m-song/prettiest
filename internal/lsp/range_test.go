package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	formatting "prettiest/internal/format"
	"prettiest/internal/lsp/textdoc"
)

const rangeFixtureDir = "testdata/json-range"

var rangeUnicodeSelection = textdoc.Range{
	Start: textdoc.Position{Line: 0, Character: 9},
	End:   textdoc.Position{Line: 0, Character: 12},
}

var rangeLockfileSelection = textdoc.Range{
	Start: textdoc.Position{Line: 6016, Character: 12},
	End:   textdoc.Position{Line: 6018, Character: 7},
}

func rangeFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(rangeFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func rangeLockfile(t testing.TB) string {
	t.Helper()
	data, err := os.ReadFile("../format/testdata/json-fixtures/npm-cli-lock/input.json.txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func rangeRequest(id int, uri string, selection textdoc.Range) any {
	return map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "textDocument/rangeFormatting",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": uri},
			"range":        selection,
			"options":      map[string]any{"tabSize": 2, "insertSpaces": true},
		},
	}
}

func requireRangeFixture(t testing.TB, got []byte, name string) {
	t.Helper()
	want := rangeFixture(t, name)
	if !bytes.Equal(got, bytes.TrimSuffix(want, []byte("\n"))) {
		t.Fatalf("response = %q, want %q", got, want)
	}
}

func TestJSONRangeTextFixtures(t *testing.T) {
	for _, fixture := range []struct {
		name, input, want string
		selection         textdoc.Range
	}{
		{"unicode", "unicode.input.txt", "unicode.edits.txt", rangeUnicodeSelection},
		{"malformed", "malformed.input.txt", "empty.edits.txt", rangeUnicodeSelection},
		{"empty-selection", "unicode.input.txt", "empty.edits.txt", textdoc.Range{}},
		{"npm-lockfile", "", "npm-lockfile.edits.txt", rangeLockfileSelection},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			var source string
			if fixture.input == "" {
				source = rangeLockfile(t)
			} else {
				source = string(rangeFixture(t, fixture.input))
			}
			session := startProtocolSession(t)
			initializeSession(t, session)
			const uri = "untitled:range.json"
			openDocument(t, session, uri, "json", 1, source)
			session.send(t, rangeRequest(2, uri, fixture.selection))
			response, _ := session.response(t, "2")
			if len(response["error"]) > 0 {
				t.Fatal(string(response["error"]))
			}
			requireRangeFixture(t, response["result"], fixture.want)
			shutdownSession(t, session)
		})
	}
}

func TestLargeJSONRangeTextFixtures(t *testing.T) {
	var source strings.Builder
	source.WriteString("{\n  \"packages\": {\n")
	value := strings.Repeat("x", 97)
	for index := range 74500 {
		fmt.Fprintf(&source, "    \"p%05d\": \"%s\",\n", index, value)
	}
	source.WriteString("    \"café🚀\": {\"arr\": [1,2,3], \"n\": 4}\n  }\n}\n")
	valid := source.String()
	selection := textdoc.Range{
		Start: textdoc.Position{Line: 74502, Character: 22},
		End:   textdoc.Position{Line: 74502, Character: 29},
	}
	for _, fixture := range []struct {
		name, source, want string
	}{
		{"nested-selection", valid, "large-nested.edits.txt"},
		{"late-syntax-error", strings.TrimSuffix(valid, "}\n"), "empty.edits.txt"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			session := startProtocolSession(t)
			initializeSession(t, session)
			const uri = "untitled:large-range.json"
			openDocument(t, session, uri, "json", 1, fixture.source)
			session.send(t, rangeRequest(2, uri, selection))
			response, _ := session.response(t, "2")
			if len(response["error"]) > 0 {
				t.Fatal(string(response["error"]))
			}
			requireRangeFixture(t, response["result"], fixture.want)
			shutdownSession(t, session)
		})
	}
}

func TestJSONRangeObsoleteResponseFixtures(t *testing.T) {
	const uri = "untitled:state.json"
	for _, fixture := range []struct {
		name, want string
		event      any
	}{
		{"cancelled", "cancelled.response.txt", map[string]any{
			"jsonrpc": "2.0", "method": "$/cancelRequest", "params": map[string]any{"id": 7},
		}},
		{"superseded", "stale.response.txt", map[string]any{
			"jsonrpc": "2.0", "method": "textDocument/didChange",
			"params": map[string]any{
				"textDocument":   map[string]any{"uri": uri, "version": 2},
				"contentChanges": []any{map[string]any{"text": "{}"}},
			},
		}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			state, _ := newStateServer(t, string(rangeFixture(t, "unicode.input.txt")))
			receiveStateMessage(t, state, rangeRequest(7, uri, rangeUnicodeSelection))
			if err := state.dispatch(); err != nil {
				t.Fatal(err)
			}
			job := <-state.tasks
			edits, problem := rangeEdits(job)
			if problem != nil || len(edits) == 0 {
				t.Fatalf("could not prepare range completion: %v", problem)
			}
			receiveStateMessage(t, state, fixture.event)
			if err := state.complete(completion{task: job, rangeEdits: edits}); err != nil {
				t.Fatal(err)
			}
			responses := stateOutputMessages(t, state)
			if len(responses) != 1 {
				t.Fatalf("got %d responses, want one", len(responses))
			}
			requireRangeFixture(t, responses[0], fixture.want)
		})
	}
}

func BenchmarkJSONRangeFixtures(b *testing.B) {
	for _, fixture := range []struct {
		name, source, want string
		selection          textdoc.Range
	}{
		{"unicode", string(rangeFixture(b, "unicode.input.txt")), "unicode.edits.txt", rangeUnicodeSelection},
		{"npm-lockfile", rangeLockfile(b), "npm-lockfile.edits.txt", rangeLockfileSelection},
	} {
		for _, cached := range []bool{false, true} {
			mode := "cold"
			if cached {
				mode = "cached"
			}
			b.Run(fixture.name+"/"+mode, func(b *testing.B) {
				ctx := context.Background()
				document, err := textdoc.New(ctx, "untitled:range.json", "json", fixture.source, 1)
				if err != nil {
					b.Fatal(err)
				}
				job := task{job: &job{ctx: ctx, selection: &fixture.selection}, document: document}
				if cached {
					result, tree, err := formatting.FormatSnapshot(ctx, "json", fixture.source, nil)
					if err != nil || tree == nil || result == nil || len(result.Diagnostics) != 0 {
						b.Fatalf("could not prepare a validated snapshot: %v", err)
					}
					job.previous, job.validated = tree, true
				}
				edits, problem := rangeEdits(job)
				if problem != nil {
					b.Fatal(problem)
				}
				got, err := json.Marshal(edits)
				if err != nil {
					b.Fatal(err)
				}
				requireRangeFixture(b, got, fixture.want)
				b.ReportAllocs()
				for b.Loop() {
					if _, problem := rangeEdits(job); problem != nil {
						b.Fatal(problem)
					}
				}
			})
		}
	}
}
