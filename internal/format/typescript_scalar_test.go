package format

import (
	"strings"
	"testing"
)

func TestUntypedScalarDeclaration(t *testing.T) {
	source := "const retries=3;\nconst enabled=false;\n"
	want := "const retries = 3;\nconst enabled = false;\n"
	got, err := Format(t.Context(), "typescript", source)
	if err != nil || got.Text != want {
		t.Fatalf("got %+v, %v; want %q", got, err, want)
	}
	start := strings.Index(source, "enabled")
	edit, err := FormatTypeScriptRange(t.Context(), source, start, start+1)
	if err != nil || edit == nil {
		t.Fatalf("range: %v %v", edit, err)
	}
	if result := source[:edit.Start] + edit.Text + source[edit.End:]; result != "const retries=3;\nconst enabled = false;\n" {
		t.Fatal(result)
	}
}
