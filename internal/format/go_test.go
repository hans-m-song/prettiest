package format

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const goTagDelimiter = "`"

func TestFormatGoAcceptedFileAndTagAlignment(t *testing.T) {
	source := goSource(
		"// Package sample formats complete files.",
		"package sample",
		"import(",
		`"strings"`,
		`"fmt"`,
		")",
		"// Config holds example values.",
		"type Config struct{",
		"Service string "+goTagDelimiter+`json:"name" xml:"long-name"`+goTagDelimiter,
		"LogLevel string "+goTagDelimiter+`xml:"short" json:"level"`+goTagDelimiter,
		"Directory string "+goTagDelimiter+`yaml:"dir"`+goTagDelimiter,
		"Repeated string "+goTagDelimiter+`yaml:"x" json:"same" json:"again"`+goTagDelimiter,
		"}",
		"// ready reports whether the config has a service.",
		`func ready(c Config)bool{return strings.TrimSpace(c.Service)!=""&&fmt.Sprint(c.LogLevel)!=""}`,
	)
	want := goSource(
		"// Package sample formats complete files.",
		"package sample",
		"",
		"import (",
		"\t\"fmt\"",
		"\t\"strings\"",
		")",
		"",
		"// Config holds example values.",
		"type Config struct {",
		"\tService   string "+goTagDelimiter+`json:"name" xml:"long-name"`+goTagDelimiter,
		"\tLogLevel  string "+goTagDelimiter+`xml:"short" json:"level"`+goTagDelimiter,
		"\tDirectory string "+goTagDelimiter+`yaml:"dir"`+goTagDelimiter,
		"\tRepeated  string "+goTagDelimiter+`yaml:"x"    json:"same"     json:"again"`+goTagDelimiter,
		"}",
		"",
		"// ready reports whether the config has a service.",
		`func ready(c Config) bool { return strings.TrimSpace(c.Service) != "" && fmt.Sprint(c.LogLevel) != "" }`,
	)
	assertValidGoFormat(t, source, want)
}

func TestFormatGoTagWhitespaceAndSingletons(t *testing.T) {
	source := goSource(
		"package sample",
		"type Tags struct{",
		"Alpha string "+goTagDelimiter+`    first:"  keep \"\n  "   second:"x"      `+goTagDelimiter,
		"Bravo string "+goTagDelimiter+`  only:"v"    `+goTagDelimiter,
		"",
		"Alone string "+goTagDelimiter+`    lone:"  exact  "   local:"three"      `+goTagDelimiter,
		"",
		"Tight string "+goTagDelimiter+`   left:"x"right:"y"  `+goTagDelimiter,
		"}",
	)
	want := goSource(
		"package sample",
		"",
		"type Tags struct {",
		"\tAlpha string "+goTagDelimiter+`first:"  keep \"\n  " second:"x"`+goTagDelimiter,
		"\tBravo string "+goTagDelimiter+`only:"v"`+goTagDelimiter,
		"",
		"\tAlone string "+goTagDelimiter+`lone:"  exact  "   local:"three"`+goTagDelimiter,
		"",
		"\tTight string "+goTagDelimiter+`left:"x"right:"y"`+goTagDelimiter,
		"}",
	)
	assertValidGoFormat(t, source, want)
}

func TestFormatGoIneligibleTagsAndGroupBoundaries(t *testing.T) {
	source := goSource(
		"package sample",
		"type Tags struct{",
		"First string "+goTagDelimiter+`a:"x" b:"x"`+goTagDelimiter,
		"Empty string ``",
		"After string "+goTagDelimiter+`long:"xxxx" b:"x"`+goTagDelimiter,
		"Blank string `   `",
		"Badly string `not a tag`",
		`Quoted string "json:\"x\""`,
		"Other string "+goTagDelimiter+`json:"café"`+goTagDelimiter,
		"}",
	)
	want := goSource(
		"package sample",
		"",
		"type Tags struct {",
		"\tFirst  string "+goTagDelimiter+`a:"x" b:"x"`+goTagDelimiter,
		"\tEmpty  string ``",
		"\tAfter  string "+goTagDelimiter+`long:"xxxx" b:"x"`+goTagDelimiter,
		"\tBlank  string `   `",
		"\tBadly  string `not a tag`",
		"\tQuoted string \"json:\\\"x\\\"\"",
		"\tOther  string "+goTagDelimiter+`json:"café"`+goTagDelimiter,
		"}",
	)
	assertValidGoFormat(t, source, want)
}

func TestFormatGoMalformedInputPreservesBytesAndPhysicalPoints(t *testing.T) {
	source := goSource(
		"package sample",
		"//line imaginary.go:900",
		"var = 1",
	)

	result, err := Format(context.Background(), "go", source)
	if err != nil {
		t.Fatalf("Format returned error for malformed Go: %v", err)
	}
	if result == nil {
		t.Fatal("Format returned no result for malformed Go")
	}
	if result.Text != source || result.Changed {
		t.Fatalf("malformed input was not preserved: got text=%q changed=%t", result.Text, result.Changed)
	}

	wantOffset := strings.Index(source, "=")
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code != "go-syntax" {
			t.Fatalf("diagnostic has code %q, want go-syntax: %+v", diagnostic.Code, diagnostic)
		}
		if diagnostic.StartByte == wantOffset {
			if diagnostic.EndByte != wantOffset+1 {
				t.Errorf("diagnostic byte range is [%d,%d), want [%d,%d)", diagnostic.StartByte, diagnostic.EndByte, wantOffset, wantOffset+1)
			}
			if diagnostic.StartPoint.Row != 2 || diagnostic.StartPoint.Column != 4 {
				t.Errorf("diagnostic start point is %+v, want physical row 2 column 4", diagnostic.StartPoint)
			}
			if diagnostic.EndPoint.Row != 2 || diagnostic.EndPoint.Column != 5 {
				t.Errorf("diagnostic end point is %+v, want physical row 2 column 5", diagnostic.EndPoint)
			}
			return
		}
	}
	t.Fatalf("no go-syntax diagnostic starts at the physical '=' byte %d: %+v", wantOffset, result.Diagnostics)
}

func TestFormatGoSnapshotReturnsNoParseCache(t *testing.T) {
	source := goSource(
		"package snapshot",
		"type Item struct{Name string `json:\"name\"`}",
	)
	want := goSource(
		"package snapshot",
		"",
		"type Item struct {",
		"\tName string `json:\"name\"`",
		"}",
	)

	result, next, err := FormatSnapshot(context.Background(), "go", source, nil)
	if err != nil {
		t.Fatalf("FormatSnapshot returned error: %v", err)
	}
	if result == nil || result.Text != want || !result.Changed || len(result.Diagnostics) != 0 {
		t.Fatalf("FormatSnapshot returned result=%+v, want formatted Go text %q", result, want)
	}
	if next != nil {
		t.Fatalf("FormatSnapshot returned Go parse cache %p, want nil", next)
	}

	repeated, repeatedNext, err := FormatSnapshot(context.Background(), "go", result.Text, nil)
	if err != nil {
		t.Fatalf("second FormatSnapshot returned error: %v", err)
	}
	if repeated == nil || repeated.Text != want || repeated.Changed || len(repeated.Diagnostics) != 0 {
		t.Fatalf("second FormatSnapshot is not stable: result=%+v", repeated)
	}
	if repeatedNext != nil {
		t.Fatalf("second FormatSnapshot returned Go parse cache %p, want nil", repeatedNext)
	}
}

func TestFormatGoCancellationAndSourceLimit(t *testing.T) {
	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		result, err := Format(ctx, "go", "package sample\n")
		if result != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("got result=%v err=%v; want cancellation and no result", result, err)
		}
	})

	t.Run("source limit", func(t *testing.T) {
		source := strings.Repeat("x", (8<<20)+1)
		result, err := Format(context.Background(), "go", source)
		if result != nil || err == nil || !strings.Contains(err.Error(), "8 MiB") || !strings.Contains(err.Error(), "source") {
			t.Fatalf("got result=%v err=%v; want 8 MiB source-limit error", result, err)
		}
	})
}

func assertValidGoFormat(t *testing.T, source, want string) {
	t.Helper()

	result, err := Format(context.Background(), "go", source)
	if err != nil {
		t.Fatalf("Format returned error: %v", err)
	}
	if result == nil {
		t.Fatal("Format returned no result")
	}
	if result.Text != want {
		t.Fatalf("formatted text mismatch:\n got: %q\nwant: %q", result.Text, want)
	}
	if result.Changed != (source != want) {
		t.Fatalf("Changed=%t does not match source comparison", result.Changed)
	}
	if len(result.Diagnostics) != 0 {
		t.Fatalf("valid input returned diagnostics: %+v", result.Diagnostics)
	}

	repeated, err := Format(context.Background(), "go", result.Text)
	if err != nil {
		t.Fatalf("second Format returned error: %v", err)
	}
	if repeated == nil || repeated.Text != result.Text || repeated.Changed || len(repeated.Diagnostics) != 0 {
		t.Fatalf("formatting is not idempotent: first=%+v second=%+v", result, repeated)
	}
}

func goSource(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}
