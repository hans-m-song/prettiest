package format

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

var benchmarkResult *Result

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
