package format

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestFormatJSONAcceptedPrintingAndIdempotence(t *testing.T) {
	firstNumber := strings.Repeat("1", 38)
	secondNumber := strings.Repeat("2", 38)
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "compact object and nested array",
			source: `{"a":1,"b":[2,3]}`,
			want:   "{ \"a\": 1, \"b\": [2, 3] }\n",
		},
		{
			name:   "expanded object hint",
			source: "{\n\"a\":1,\n\"b\":[2,3]\n}",
			want:   "{\n  \"a\": 1,\n  \"b\": [2, 3]\n}\n",
		},
		{
			name:   "duplicate member order",
			source: `{"a":1,"a":null}`,
			want:   "{ \"a\": 1, \"a\": null }\n",
		},
		{
			name:   "number normalization and raw string escapes",
			source: `[-0,-0.0,1.000,12.3400,1E+002,2e-000,"\/","\u0061","\uD83D\uDE00","\uD800"]`,
			want:   `[-0, -0.0, 1.0, 12.34, 1e2, 2, "\/", "\u0061", "\uD83D\uDE00", "\uD800"]` + "\n",
		},
		{
			name:   "numeric fill accounts for the second comma",
			source: "[" + firstNumber + "," + secondNumber + ",0]",
			want:   "[\n  " + firstNumber + ",\n  " + secondNumber + ", 0\n]\n",
		},
		{
			name:   "comma between object newlines does not invent a blank line",
			source: "{\n\"a\":1\n,\n\"b\":2\n}",
			want:   "{\n  \"a\": 1,\n  \"b\": 2\n}\n",
		},
		{
			name:   "object blank line before comma is retained",
			source: "{\n\"a\":1\n\n,\n\"b\":2\n}",
			want:   "{\n  \"a\": 1,\n\n  \"b\": 2\n}\n",
		},
		{
			name:   "array blank line before comma is not retained",
			source: "[[1,2]\n\n,\n[3,4]]",
			want:   "[\n  [1, 2],\n  [3, 4]\n]\n",
		},
		{
			name:   "array blank line after comma is retained",
			source: "[[1,2],\n\n[3,4]]",
			want:   "[\n  [1, 2],\n\n  [3, 4]\n]\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Format(context.Background(), "json", test.source)
			if err != nil {
				t.Fatalf("Format returned error: %v", err)
			}
			if result == nil {
				t.Fatal("Format returned no result")
			}
			if result.Text != test.want {
				t.Fatalf("formatted text mismatch:\n got: %q\nwant: %q", result.Text, test.want)
			}
			if result.Changed != (result.Text != test.source) {
				t.Fatalf("Changed=%t does not match source comparison", result.Changed)
			}
			if len(result.Diagnostics) != 0 {
				t.Fatalf("valid input returned diagnostics: %+v", result.Diagnostics)
			}

			repeated, err := Format(context.Background(), "json", result.Text)
			if err != nil {
				t.Fatalf("second Format returned error: %v", err)
			}
			if repeated == nil || repeated.Text != result.Text || repeated.Changed || len(repeated.Diagnostics) != 0 {
				t.Fatalf("formatting is not idempotent: first=%+v second=%+v", result, repeated)
			}
		})
	}
}

func TestFormatJSONPreservesInvalidInputAndDiagnostics(t *testing.T) {
	invalidUTF8 := string([]byte{'[', '1', ',', 0xff, ']'})
	tests := []struct {
		name     string
		source   string
		wantCode string
	}{
		{name: "syntax error", source: `{"a":1`, wantCode: "missing-syntax"},
		{name: "comment", source: `{"a":1,/*comment*/"b":2}`, wantCode: "json-comment"},
		{name: "multiple roots", source: `{} {}`, wantCode: "json-value"},
		{name: "empty input", source: "", wantCode: "json-value"},
		{name: "invalid number spelling", source: `{"n":1.}`},
		{name: "raw string control", source: "{\"s\":\"a\x01b\"}", wantCode: "json-string"},
		{name: "non-JSON whitespace", source: "[1,\u00a02]", wantCode: "json-whitespace"},
		{name: "leading BOM", source: "\xef\xbb\xbf{\"a\":1}", wantCode: "json-encoding"},
		{name: "invalid UTF-8", source: invalidUTF8, wantCode: "json-encoding"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Format(context.Background(), "json", test.source)
			if err != nil {
				t.Fatalf("Format returned error: %v", err)
			}
			if result == nil {
				t.Fatal("Format returned no result for invalid input")
			}
			if result.Text != test.source || result.Changed {
				t.Fatalf("invalid input was not preserved: got text=%q changed=%t", result.Text, result.Changed)
			}
			if len(result.Diagnostics) == 0 {
				t.Fatal("invalid input returned no diagnostics")
			}
			foundExpectedCode := test.wantCode == ""
			for _, diagnostic := range result.Diagnostics {
				if diagnostic.Code == "" || diagnostic.Message == "" {
					t.Fatalf("diagnostic lacks a code or message: %+v", diagnostic)
				}
				if diagnostic.Code == test.wantCode {
					foundExpectedCode = true
				}
			}
			if !foundExpectedCode {
				t.Fatalf("diagnostics %+v do not include code %q", result.Diagnostics, test.wantCode)
			}
		})
	}
}

func TestFormatReturnsNoResultOnCancellationOrDepthFailure(t *testing.T) {
	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		result, err := Format(ctx, "json", `[1]`)
		if result != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("got result=%v err=%v; want cancellation and no result", result, err)
		}
	})

	t.Run("visible tree depth", func(t *testing.T) {
		source := strings.Repeat("[", 1100) + "0" + strings.Repeat("]", 1100)
		result, err := Format(context.Background(), "json", source)
		if result != nil || err == nil || !strings.Contains(err.Error(), "visible tree depth") {
			t.Fatalf("got result=%v err=%v; want depth failure and no result", result, err)
		}
	})
}
