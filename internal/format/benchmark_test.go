package format

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	pythonparser "prettiest/internal/python"
)

var benchmarkResult *Result
var pythonProfileFixturePath = flag.String("python-profile-fixture", "", "Python source file for BenchmarkPythonStages; defaults to the checked-in HTTPX fixture")

// Fixtures match the baseline script's deterministic inputs. Parsing, JSON
// validation, printing and rendering are all included; process startup is not.
func BenchmarkJSONEngine(b *testing.B) {
	var records, numeric, unicode strings.Builder
	records.WriteByte('[')
	for i := 0; i < 256; i++ {
		if i > 0 {
			records.WriteByte(',')
		}
		fmt.Fprintf(&records, `{"id":%d,"active":%t,"name":"record %d","values":[%d,%d,%d],"nested":{"a":1,"b":"text"}}`, i, i%2 == 0, i, i, i+1, i+2)
	}
	records.WriteByte(']')
	numeric.WriteByte('[')
	for i := 0; i < 5000; i++ {
		if i > 0 {
			numeric.WriteByte(',')
		}
		fmt.Fprintf(&numeric, "%d", i)
	}
	numeric.WriteByte(']')
	unicode.WriteByte('[')
	for i := 0; i < 64; i++ {
		if i > 0 {
			unicode.WriteByte(',')
		}
		fmt.Fprintf(&unicode, `{"label":"%s","id":%d}`, strings.Repeat("e\u0301界👩‍💻", 8), i)
	}
	unicode.WriteByte(']')
	for _, fixture := range []struct{ name, source string }{
		{"tiny", `{"a":1,"b":[2,3]}`},
		{"records", records.String()},
		{"numeric", numeric.String()},
		{"unicode", unicode.String()},
	} {
		b.Run(fixture.name, func(b *testing.B) {
			b.SetBytes(int64(len(fixture.source)))
			b.ReportAllocs()
			for b.Loop() {
				result, err := Format(context.Background(), "json", fixture.source)
				if err != nil || len(result.Diagnostics) != 0 {
					b.Fatalf("format failed: result=%+v error=%v", result, err)
				}
				benchmarkResult = result
			}
		})
	}
}

// BenchmarkPythonStages separates Python parser cost from formatting an
// existing parse snapshot and from the complete formatter path. By default it
// uses a checked-in HTTPX fixture; supply -python-profile-fixture to benchmark
// another file without adding it to the repository.
func BenchmarkPythonStages(b *testing.B) {
	fixturePath := *pythonProfileFixturePath
	if fixturePath == "" {
		fixturePath = "testdata/upstream/httpx-0.28.1/expected.py"
	}
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		b.Fatalf("read Python benchmark fixture %q: %v", fixturePath, err)
	}
	source := string(data)
	ctx := context.Background()

	b.Run("Full", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for b.Loop() {
			result, err := formatPython(ctx, source)
			if err != nil || len(result.Diagnostics) != 0 {
				b.Fatalf("format Python fixture: result=%+v error=%v", result, err)
			}
			benchmarkResult = result
		}
	})

	b.Run("Parse", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for b.Loop() {
			document, err := pythonparser.Parse(ctx, data)
			if err != nil {
				b.Fatal(err)
			}
			if len(document.Diagnostics) != 0 {
				document.Release()
				b.Fatalf("Python benchmark fixture produced %d diagnostics", len(document.Diagnostics))
			}
			document.Release()
		}
	})

	b.Run("FormatParsed", func(b *testing.B) {
		document, err := pythonparser.Parse(ctx, data)
		if err != nil {
			b.Fatal(err)
		}
		defer document.Release()
		if len(document.Diagnostics) != 0 {
			b.Fatalf("Python benchmark fixture produced %d diagnostics", len(document.Diagnostics))
		}
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			result, err := FormatPythonDocument(ctx, source, document)
			if err != nil || len(result.Diagnostics) != 0 {
				b.Fatalf("format parsed Python fixture: result=%+v error=%v", result, err)
			}
			benchmarkResult = result
		}
	})
}
