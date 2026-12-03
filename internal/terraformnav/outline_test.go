package terraformnav

import (
	"context"
	"strings"
	"testing"
)

func TestTerraformOutlineScopesDeclarations(t *testing.T) {
	source := `locals {
  first = "value"
  first = "duplicate"
  second = local.first
}
resource "aws_vpc" "main" {
  lifecycle { prevent_destroy = true }
}
data "aws_vpc" "main" {}
locals { first = 3 }
`
	want := []struct{ name, selection string }{
		{"local.first", "first"},
		{"local.second", "second"},
		{"aws_vpc.main", "main"},
		{"data.aws_vpc.main", "main"},
		{"local.first", "first"},
	}
	symbols, err := Outline(context.Background(), source)
	if err != nil || len(symbols) != len(want) {
		t.Fatalf("Outline returned %d symbols, err %v", len(symbols), err)
	}
	lastEnd := 0
	for i, symbol := range symbols {
		r, sel := symbol.Range, symbol.Selection
		if r.Start < lastEnd || r.Start > sel.Start || sel.Start >= sel.End || sel.End > r.End || r.End > len(source) {
			t.Fatalf("invalid or overlapping declaration %d: %+v", i, symbol)
		}
		if symbol.Name != want[i].name || source[sel.Start:sel.End] != want[i].selection {
			t.Errorf("symbol %d: %q selecting %q, want %+v", i, symbol.Name, source[sel.Start:sel.End], want[i])
		}
		lastEnd = r.End
	}
	if !strings.Contains(source[symbols[2].Range.Start:symbols[2].Range.End], "prevent_destroy") {
		t.Error("resource range omits its nested body")
	}
}
