package format

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

var goTextFixtureNames = [...]string{"small-tag-edge", "upstream-net-url"}

// The upstream fixture is Go 1.27.1's src/net/url/url.go, with only its
// package-clause spacing changed in the input. Its source header is retained,
// and the Go BSD license is copied beside the fixture as GO-LICENSE.
func TestFormatGoTextFixtures(t *testing.T) {
	for _, name := range goTextFixtureNames {
		t.Run(name, func(t *testing.T) {
			input := readGoTextFixture(t, name, ".input.go.txt")
			want := readGoTextFixture(t, name, ".want.go.txt")
			result, err := Format(context.Background(), "go", input)
			if err != nil {
				t.Fatalf("Format returned error: %v", err)
			}
			if result == nil {
				t.Fatal("Format returned no result")
			}
			if result.Text != want {
				t.Fatalf("formatted fixture differs at byte %d (got %d bytes, want %d bytes)", firstGoTextMismatch(result.Text, want), len(result.Text), len(want))
			}
		})
	}
}

// Inputs are the same static files asserted by TestFormatGoTextFixtures.
// SetBytes reports fixture throughput, while ReportAllocs reports B/op and
// allocs/op. Fixture loading and expected-output checks stay outside timing.
func BenchmarkGoTextFixtures(b *testing.B) {
	for _, name := range goTextFixtureNames {
		b.Run(name, func(b *testing.B) {
			source := readGoTextFixture(b, name, ".input.go.txt")
			want := readGoTextFixture(b, name, ".want.go.txt")

			result, err := Format(context.Background(), "go", source)
			if err != nil || result == nil || result.Text != want {
				b.Fatalf("fixture does not match expected formatting: result=%+v error=%v", result, err)
			}

			b.SetBytes(int64(len(source)))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				result, err := Format(context.Background(), "go", source)
				if err != nil || result == nil {
					b.Fatalf("format fixture: result=%+v error=%v", result, err)
				}
				benchmarkResult = result
			}
		})
	}
}

func readGoTextFixture(tb testing.TB, name, suffix string) string {
	tb.Helper()

	path := filepath.Join("testdata", "go-fixtures", name+suffix)
	content, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read Go fixture %q: %v", path, err)
	}
	return string(content)
}

func firstGoTextMismatch(got, want string) int {
	for offset := 0; offset < len(got) && offset < len(want); offset++ {
		if got[offset] != want[offset] {
			return offset
		}
	}
	return min(len(got), len(want))
}
