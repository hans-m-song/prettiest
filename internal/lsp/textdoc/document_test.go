package textdoc

import (
	"context"
	"testing"
)

func TestApplySequentialUTF16ChangesAcrossLineEndings(t *testing.T) {
	ctx := context.Background()
	document, err := New(ctx, "untitled:sample.json", "json", "😀a\r\nb\rc\n", 1)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	changes := []Change{
		{
			Range: &Range{Start: Position{Line: 0, Character: 2}, End: Position{Line: 0, Character: 3}},
			Text:  "XY",
		},
		{
			Range: &Range{Start: Position{Line: 0, Character: 2}, End: Position{Line: 0, Character: 4}},
			Text:  "z",
		},
	}

	updated, err := document.Apply(ctx, 2, changes)
	if err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	if got, want := updated.Text(), "😀z\r\nb\rc\n"; got != want {
		t.Fatalf("updated text = %q, want %q", got, want)
	}
	for _, test := range []struct {
		position Position
		want     int
	}{
		{Position{Line: 1, Character: 0}, len("😀z\r\n")},
		{Position{Line: 2, Character: 0}, len("😀z\r\nb\r")},
		{Position{Line: 3, Character: 0}, len("😀z\r\nb\rc\n")},
	} {
		got, err := updated.Offset(ctx, test.position)
		if err != nil {
			t.Fatalf("Offset(%+v) returned error: %v", test.position, err)
		}
		if got != test.want {
			t.Errorf("Offset(%+v) = %d, want %d", test.position, got, test.want)
		}
	}
	end, err := updated.Position(ctx, len(updated.Text()))
	if err != nil {
		t.Fatalf("Position at document end returned error: %v", err)
	}
	if want := (Position{Line: 3, Character: 0}); end != want {
		t.Fatalf("document end = %+v, want %+v", end, want)
	}
}

func TestApplyRejectsSplitSurrogateWithoutChangingSnapshot(t *testing.T) {
	ctx := context.Background()
	document, err := New(ctx, "untitled:sample.json", "json", "😀x", 1)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	changes := []Change{
		{
			Range: &Range{Start: Position{Line: 0, Character: 2}, End: Position{Line: 0, Character: 3}},
			Text:  "y",
		},
		{
			Range: &Range{Start: Position{Line: 0, Character: 1}, End: Position{Line: 0, Character: 2}},
			Text:  "z",
		},
	}

	updated, err := document.Apply(ctx, 2, changes)
	if err == nil || updated != nil {
		t.Fatalf("Apply returned snapshot=%v, error=%v; want rejected batch and no snapshot", updated, err)
	}
	if got := document.Text(); got != "😀x" {
		t.Fatalf("original snapshot text changed to %q", got)
	}
	if got := document.Version(); got != 1 {
		t.Fatalf("original snapshot version = %d, want 1", got)
	}
}
