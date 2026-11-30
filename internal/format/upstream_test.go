package format

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"path"
	"strings"
	"testing"
)

//go:embed testdata/upstream/cases.json testdata/upstream/*.input testdata/upstream/*.expected testdata/upstream/httpx-0.28.1/*.py
var upstreamFixtures embed.FS

type upstreamCase struct {
	ID       string `json:"id,omitempty"`
	Language string `json:"language"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
	Tool     string `json:"tool"`
}

func safeFixturePath(value string) bool {
	return value != "" && !path.IsAbs(value) && path.Clean(value) == value && value != ".." && !strings.HasPrefix(value, "../")
}

func loadUpstreamCases(tb testing.TB) []upstreamCase {
	tb.Helper()
	manifest, err := upstreamFixtures.ReadFile("testdata/upstream/cases.json")
	if err != nil {
		tb.Fatalf("read upstream case manifest: %v", err)
	}
	var cases []upstreamCase
	if err := json.Unmarshal(manifest, &cases); err != nil {
		tb.Fatalf("decode upstream case manifest: %v", err)
	}
	if len(cases) == 0 {
		tb.Fatal("upstream case manifest is empty")
	}
	for _, fixture := range cases {
		if fixture.Language == "" || fixture.Tool == "" || !safeFixturePath(fixture.Input) || !safeFixturePath(fixture.Expected) {
			tb.Fatalf("invalid upstream fixture entry: %+v", fixture)
		}
		for _, name := range []string{fixture.Input, fixture.Expected} {
			if !safeFixturePath(name) {
				tb.Fatalf("fixture path escapes fixture directory: %q", name)
			}
			if _, err := fs.Stat(upstreamFixtures, "testdata/upstream/"+name); err != nil {
				tb.Fatalf("fixture %q is unavailable: %v", name, err)
			}
		}
	}
	return cases
}

func upstreamCaseName(fixture upstreamCase) string {
	if fixture.ID != "" {
		return fixture.ID
	}
	return fixture.Language + "/" + fixture.Input
}

func readUpstreamCase(tb testing.TB, fixture upstreamCase) (string, string) {
	tb.Helper()
	read := func(name string) string {
		value, err := upstreamFixtures.ReadFile("testdata/upstream/" + name)
		if err != nil {
			tb.Fatalf("read fixture %q: %v", name, err)
		}
		return string(value)
	}
	return read(fixture.Input), read(fixture.Expected)
}

func TestFormatMatchesPinnedUpstreamOutput(t *testing.T) {
	for _, fixture := range loadUpstreamCases(t) {
		fixture := fixture
		t.Run(upstreamCaseName(fixture), func(t *testing.T) {
			source, expected := readUpstreamCase(t, fixture)
			result, err := Format(context.Background(), fixture.Language, source)
			if err != nil {
				t.Fatalf("Format returned error: %v", err)
			}
			if result == nil {
				t.Fatal("Format returned no result")
			}
			if len(result.Diagnostics) != 0 {
				t.Fatalf("Format returned diagnostics: %+v", result.Diagnostics)
			}
			if result.Text != expected {
				t.Fatalf("output differs from %s golden:\n got: %q\nwant: %q", fixture.Tool, result.Text, expected)
			}
			if result.Changed != (source != expected) {
				t.Fatalf("Changed=%t, want %t based on source/output comparison", result.Changed, source != expected)
			}
			repeated, err := Format(context.Background(), fixture.Language, result.Text)
			if err != nil {
				t.Fatalf("second Format returned error: %v", err)
			}
			if repeated.Text != result.Text || repeated.Changed || len(repeated.Diagnostics) != 0 {
				t.Fatalf("formatting is not idempotent: first=%q second=%q diagnostics=%+v", result.Text, repeated.Text, repeated.Diagnostics)
			}
		})
	}
}

var upstreamBenchmarkResult *Result

func BenchmarkFormatAgainstUpstreamCases(b *testing.B) {
	for _, fixture := range loadUpstreamCases(b) {
		fixture := fixture
		source, expected := readUpstreamCase(b, fixture)
		baseline, err := Format(context.Background(), fixture.Language, source)
		if err != nil || baseline == nil || baseline.Text != expected || len(baseline.Diagnostics) != 0 {
			b.Fatalf("case %s does not match its %s golden: result=%+v error=%v", fixture.Language, fixture.Tool, baseline, err)
		}
		b.Run(upstreamCaseName(fixture), func(b *testing.B) {
			b.SetBytes(int64(len(source)))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				result, err := Format(context.Background(), fixture.Language, source)
				if err != nil || result == nil || len(result.Diagnostics) != 0 {
					b.Fatalf("format failed: result=%+v error=%v", result, err)
				}
				upstreamBenchmarkResult = result
			}
		})
	}
}

func TestUpstreamManifestToolNames(t *testing.T) {
	allowed := map[string]bool{"prettier": true, "ruff": true, "gofmt": true, "terraform": true, "swift-format": true, "taplo": true}
	tools := make(map[string]bool)
	for _, fixture := range loadUpstreamCases(t) {
		if !allowed[fixture.Tool] {
			t.Errorf("case %s uses unsupported upstream tool label %q", fixture.Language, fixture.Tool)
		}
		tools[fixture.Tool] = true
	}
	for _, tool := range []string{"prettier", "ruff", "gofmt", "terraform", "swift-format", "taplo"} {
		if !tools[tool] {
			t.Errorf("manifest has no %s fixture", tool)
		}
	}
}
