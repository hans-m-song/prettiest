package format

import (
	"context"
	"strings"
	"testing"
)

func TestFormatSwiftRejectsMalformedMultilineString(t *testing.T) {
	source := "let message:String=\"\"\"content starts too early\nnext line\n\"\"\"\n"
	result, err := formatSwift(context.Background(), source)
	if err != nil {
		t.Fatalf("formatSwift returned error: %v", err)
	}
	if result.Text != source || result.Changed {
		t.Fatalf("malformed multiline source changed to %q", result.Text)
	}
	if len(result.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, want one malformed multiline diagnostic", result.Diagnostics)
	}
	diagnostic := result.Diagnostics[0]
	if diagnostic.Code != "syntax-error" || diagnostic.StartByte != 19 || diagnostic.EndByte != 22 {
		t.Fatalf("diagnostic = %+v, want syntax error over opening delimiter", diagnostic)
	}
}

func TestFormatSwiftPreservesInterpolatedAndRawLiteralBytes(t *testing.T) {
	cases := []struct {
		name    string
		source  string
		want    string
		literal string
	}{
		{
			name:    "interpolated string",
			source:  `let message:String="value \(1 + 2)"` + "\n",
			want:    `let message: String = "value \(1 + 2)"` + "\n",
			literal: `"value \(1 + 2)"`,
		},
		{
			name:    "raw interpolated string",
			source:  `let message:String=#"literal \#(1 + 2)"#` + "\n",
			want:    `let message: String = #"literal \#(1 + 2)"#` + "\n",
			literal: `#"literal \#(1 + 2)"#`,
		},
		{
			name:    "multiline string",
			source:  "let message:String=\"\"\"\n  first \\(1 + 2)\n  second  space\n  \"\"\"\n",
			want:    "let message: String = \"\"\"\n  first \\(1 + 2)\n  second  space\n  \"\"\"\n",
			literal: "\"\"\"\n  first \\(1 + 2)\n  second  space\n  \"\"\"",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := formatSwift(context.Background(), testCase.source)
			if err != nil {
				t.Fatalf("formatSwift returned error: %v", err)
			}
			if result.Text != testCase.want {
				t.Fatalf("formatted source = %q, want %q", result.Text, testCase.want)
			}
			if !strings.Contains(result.Text, testCase.literal) {
				t.Fatalf("formatted source lost literal bytes %q", testCase.literal)
			}

			repeated, err := formatSwift(context.Background(), result.Text)
			if err != nil {
				t.Fatalf("second formatSwift returned error: %v", err)
			}
			if repeated.Text != result.Text || repeated.Changed {
				t.Fatalf("second formatting changed source to %q", repeated.Text)
			}
		})
	}
}
