package format

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

var jsonTextFixtures = []struct {
	name   string
	output string
}{
	{"lexical", "want.json.txt"},
	{"layout", "want.json.txt"},
	{"truncated", "input.json.txt"},
	{"comment", "input.json.txt"},
	{"tree-sitter-web-lock", "want.json.txt"},
	{"npm-cli-lock", "want.json.txt"},
}

func TestJSONTextFixtures(t *testing.T) {
	for _, fixture := range jsonTextFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			source, want := readJSONTextFixture(t, fixture.name, fixture.output)
			result, err := Format(context.Background(), "json", source)
			if err != nil || result == nil {
				t.Fatalf("format failed: result present=%t, error=%v", result != nil, err)
			}
			requireJSONFixtureText(t, result.Text, want)
		})
	}
}

func BenchmarkJSONTextFixtures(b *testing.B) {
	for _, fixture := range jsonTextFixtures {
		b.Run(fixture.name, func(b *testing.B) {
			source, want := readJSONTextFixture(b, fixture.name, fixture.output)
			ctx := context.Background()
			baseline, err := Format(ctx, "json", source)
			if err != nil || baseline == nil {
				b.Fatalf("format failed: result present=%t, error=%v", baseline != nil, err)
			}
			requireJSONFixtureText(b, baseline.Text, want)
			b.SetBytes(int64(len(source)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Format(ctx, "json", source); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func readJSONTextFixture(t testing.TB, name, output string) (string, string) {
	t.Helper()
	root := filepath.Join("testdata", "json-fixtures", name)
	input, err := os.ReadFile(filepath.Join(root, "input.json.txt"))
	if err != nil {
		t.Fatal(err)
	}
	source := string(input)
	if output == "input.json.txt" {
		return source, source
	}
	expected, err := os.ReadFile(filepath.Join(root, output))
	if err != nil {
		t.Fatal(err)
	}
	return source, string(expected)
}

func requireJSONFixtureText(t testing.TB, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	offset := 0
	for offset < min(len(got), len(want)) && got[offset] == want[offset] {
		offset++
	}
	t.Fatalf("output differs at byte %d (got %d bytes, want %d):\n got: %q\nwant: %q",
		offset, len(got), len(want), got[offset:min(len(got), offset+40)], want[offset:min(len(want), offset+40)])
}
