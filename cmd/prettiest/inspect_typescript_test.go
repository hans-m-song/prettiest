package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var typeScriptBenchmarkFixturePath = flag.String(
	"typescript-benchmark-fixture",
	"",
	"TypeScript source path used by BenchmarkInspectTypeScriptFixture",
)

var typeScriptShippedFixtures = []struct {
	name    string
	hasTree bool
}{
	{name: "typed_value", hasTree: true},
	{name: "template_unicode", hasTree: true},
	{name: "upstream_typescript_5_9_3_parser"},
}

func TestInspectTypeScriptValidStdin(t *testing.T) {
	const source = "const greeting: string = \"hello\";\ntype User = { id: number; name: string };\nfunction greet(user: User) { return `${user.name}: ${user.id}`; }\n"
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"inspect", "--language", "typescript", "--json"}, strings.NewReader(source), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("inspect exit=%d stderr=%q", code, stderr.String())
	}

	var dump inspectionDump
	if err := json.Unmarshal(stdout.Bytes(), &dump); err != nil {
		t.Fatalf("decode inspection: %v", err)
	}
	if !dump.Complete || dump.Source != source || len(dump.Diagnostics) != 0 {
		t.Fatalf("inspection lost valid source or reported errors: %+v", dump)
	}
	if dump.Root < 0 || dump.Root >= len(dump.Nodes) {
		t.Fatalf("root index %d outside %d nodes", dump.Root, len(dump.Nodes))
	}
	root := dump.Nodes[dump.Root]
	if root.Type != "program" || root.StartByte != 0 || root.EndByte != len(source) || root.HasError {
		t.Fatalf("unexpected TypeScript root: %+v", root)
	}

	var topLevel []string
	seenTemplate := false
	for _, child := range root.Children {
		if child.Node < 0 || child.Node >= len(dump.Nodes) {
			t.Fatalf("root child index %d outside %d nodes", child.Node, len(dump.Nodes))
		}
		topLevel = append(topLevel, dump.Nodes[child.Node].Type)
	}
	if want := []string{"lexical_declaration", "type_alias_declaration", "function_declaration"}; !slices.Equal(topLevel, want) {
		t.Fatalf("top-level declarations = %v, want %v", topLevel, want)
	}
	for _, node := range dump.Nodes {
		if node.Type == "template_string" {
			seenTemplate = true
			break
		}
	}
	if !seenTemplate {
		t.Fatal("inspection omitted the template string from the function body")
	}
}

func TestInspectTypeScriptSummaryMatchesExpectedOutput(t *testing.T) {
	const source = "const value: number = 1;"
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"inspect", "--language", "typescript", "--summary"}, strings.NewReader(source), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("inspect exit=%d stderr=%q", code, stderr.String())
	}
	const want = "complete: true; source: 24 bytes; nodes: 12; syntax diagnostics: 0\n"
	if stdout.String() != want {
		t.Fatalf("summary = %q, want %q", stdout.String(), want)
	}
}

func TestInspectTypeScriptStaticFixtures(t *testing.T) {
	for _, fixture := range typeScriptShippedFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			base := filepath.Join("testdata", "typescript-inspect", fixture.name)
			source, err := os.ReadFile(base + ".ts.txt")
			if err != nil {
				t.Fatal(err)
			}
			wantSummary, err := os.ReadFile(base + ".summary")
			if err != nil {
				t.Fatal(err)
			}
			t.Run("summary", func(t *testing.T) {
				assertInspectTypeScriptOutput(t, source, []string{"inspect", "--language", "typescript", "--summary"}, wantSummary)
			})
			if fixture.hasTree {
				wantTree, err := os.ReadFile(base + ".tree")
				if err != nil {
					t.Fatal(err)
				}
				t.Run("tree", func(t *testing.T) {
					assertInspectTypeScriptOutput(t, source, []string{"inspect", "--language", "typescript"}, wantTree)
				})
			}
		})
	}
}

func assertInspectTypeScriptOutput(t testing.TB, source []byte, args []string, want []byte) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, bytes.NewReader(source), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("inspect exit=%d stderr=%q", code, stderr.String())
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Fatalf("output = %q, want %q", stdout.String(), want)
	}
}

func TestInspectTypeScriptInfersFileExtension(t *testing.T) {
	const source = "const answer: number = 42;\n"
	path := filepath.Join(t.TempDir(), "answer.ts")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"inspect", "--summary", path}, strings.NewReader("unused stdin"), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("inspect %q exit=%d stderr=%q", path, code, stderr.String())
	}
	if output := stdout.String(); !strings.Contains(output, fmt.Sprintf("source: %d bytes", len(source))) || !strings.Contains(output, "syntax diagnostics: 0") {
		t.Fatalf("unexpected inferred TypeScript summary: %q", output)
	}
}

func TestInspectTypeScriptMalformedInputKeepsLaterDeclaration(t *testing.T) {
	const source = "const bad: = 1;\nconst later = 2;\n"
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"inspect", "--language", "typescript", "--json"}, strings.NewReader(source), &stdout, &stderr)
	if code != 2 || stdout.Len() == 0 {
		t.Fatalf("inspect exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	var dump inspectionDump
	if err := json.Unmarshal(stdout.Bytes(), &dump); err != nil {
		t.Fatalf("decode recovered inspection: %v", err)
	}
	if !dump.Complete || dump.Source != source || dump.Root < 0 || dump.Root >= len(dump.Nodes) {
		t.Fatalf("incomplete recovered inspection: %+v", dump)
	}
	if root := dump.Nodes[dump.Root]; root.Type != "program" || !root.HasError {
		t.Fatalf("unexpected recovered root: %+v", root)
	}

	var declarations []string
	for _, node := range dump.Nodes {
		if node.Type == "lexical_declaration" {
			declarations = append(declarations, dump.Source[node.StartByte:node.EndByte])
		}
	}
	if want := []string{"const bad: = 1;", "const later = 2;"}; !slices.Equal(declarations, want) {
		t.Fatalf("recovered declarations = %q, want %q", declarations, want)
	}
	if len(dump.Diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want one: %+v", len(dump.Diagnostics), dump.Diagnostics)
	}
	diagnostic := dump.Diagnostics[0]
	if diagnostic.Code != "syntax-error" || diagnostic.Message != "unrecognized syntax" || diagnostic.StartByte != 9 || diagnostic.EndByte != 10 || diagnostic.StartPoint.Row != 0 || diagnostic.StartPoint.Column != 9 {
		t.Fatalf("unexpected syntax diagnostic: %+v", diagnostic)
	}
	if !strings.Contains(stderr.String(), "syntax-error at row 0, byte column 9 (bytes 9:10)") {
		t.Fatalf("missing positional stderr diagnostic: %q", stderr.String())
	}
}

func TestInspectTypeScriptIncrementalMatchesFresh(t *testing.T) {
	old := filepath.Join(t.TempDir(), "old.ts")
	if err := os.WriteFile(old, []byte("const label = \"old\";\nconst n = 1;"), 0600); err != nil {
		t.Fatal(err)
	}
	var fresh []byte
	for _, flags := range [][]string{nil, {"--incremental"}, {"--previous", old}} {
		args := append([]string{"inspect", "--language", "typescript", "--json"}, flags...)
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), args, strings.NewReader("const label = \"新\";\nconst n = 10;"), &stdout, &stderr); code != 0 {
			t.Fatalf("%v: %s", flags, stderr.String())
		}
		var output map[string]json.RawMessage
		if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
			t.Fatal(err)
		}
		if _, ok := output["typescriptIncremental"]; ok != (flags != nil) {
			t.Fatalf("unexpected incremental metadata for %v", flags)
		}
		delete(output, "typescriptIncremental")
		data, err := json.Marshal(output)
		if err != nil {
			t.Fatal(err)
		}
		if flags == nil {
			fresh = data
		} else if !bytes.Equal(fresh, data) {
			t.Fatalf("inspection differs from fresh for %v", flags)
		}
	}
}

func BenchmarkInspectTypeScriptFresh(b *testing.B) {
	const source = "const greeting: string = \"hello\";\ntype User = { id: number; name: string };\nfunction greet(user: User) { return `${user.name}: ${user.id}`; }\n"
	benchmarkInspectTypeScript(b, source)
}

func BenchmarkInspectTypeScriptShippedFixtures(b *testing.B) {
	for _, fixture := range typeScriptShippedFixtures {
		b.Run(fixture.name, func(b *testing.B) {
			base := filepath.Join("testdata", "typescript-inspect", fixture.name)
			source, err := os.ReadFile(base + ".ts.txt")
			if err != nil {
				b.Fatal(err)
			}
			wantSummary, err := os.ReadFile(base + ".summary")
			if err != nil {
				b.Fatal(err)
			}
			assertInspectTypeScriptOutput(b, source, []string{"inspect", "--language", "typescript", "--summary"}, wantSummary)
			benchmarkInspectTypeScript(b, string(source))
		})
	}
}

func BenchmarkInspectTypeScriptFixture(b *testing.B) {
	if *typeScriptBenchmarkFixturePath == "" {
		b.Skip("set -typescript-benchmark-fixture to a representative .ts source file")
	}
	source, err := os.ReadFile(*typeScriptBenchmarkFixturePath)
	if err != nil {
		b.Fatal(err)
	}
	benchmarkInspectTypeScript(b, string(source))
}

func benchmarkInspectTypeScript(b *testing.B, source string) {
	b.Helper()
	b.SetBytes(int64(len(source)))
	b.ReportAllocs()
	ctx := context.Background()
	probe, diagnostics, err := inspectTypeScript(ctx, source)
	if err != nil {
		b.Fatal(err)
	}
	probe.parsed.Release()
	if len(diagnostics) != 0 {
		b.Fatalf("benchmark source has %d syntax diagnostics", len(diagnostics))
	}
	for b.Loop() {
		tree, diagnostics, err := inspectTypeScript(ctx, source)
		if err != nil {
			b.Fatal(err)
		}
		tree.parsed.Release()
		if len(diagnostics) != 0 {
			b.Fatalf("benchmark source has %d syntax diagnostics", len(diagnostics))
		}
	}
}
