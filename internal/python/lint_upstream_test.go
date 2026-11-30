package python

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Golden file produced by Ruff 0.17.5:
// ruff check --isolated --select E722 --output-format json - < testdata/ruff/handlers.py
func TestBareExceptAgainstRuff(t *testing.T) {
	input, err := os.ReadFile("testdata/ruff/handlers.py")
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/ruff/handlers.json")
	if err != nil {
		t.Fatal(err)
	}
	type location struct{ Row, Column int }
	var want []struct {
		Code, Message string
		Location      location
		End           location `json:"end_location"`
	}
	if err := json.Unmarshal(golden, &want); err != nil {
		t.Fatal(err)
	}
	got, err := Lint(t.Context(), string(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %v; want %v", got, want)
	}
	for i, w := range want {
		g := got[i]
		if g.Code != w.Code || g.Message != w.Message || (location{g.StartPoint.Row + 1, g.StartPoint.Column + 1}) != w.Location || (location{g.EndPoint.Row + 1, g.EndPoint.Column + 1}) != w.End {
			t.Errorf("got %+v; want %+v", g, w)
		}
	}
}

func TestFileNoqaAgainstRuff(t *testing.T) {
	for _, tt := range []struct {
		line  string
		count int
	}{
		{"#ruff:noqa", 0}, {"   # ruff: NOQA: E501, E722", 0}, {"# flake8: noqa: E722", 0},
		{"# ruff: noqa: invalid E722", 1}, {"# ruff: noqa: E501; E722", 1}, {"# ruff: noqa: E501 E722", 0},
		{"# ruff: noqa: F401", 1}, {"# ruff: noqa: E7", 1}, {"# RUFF: NOQA", 1}, {"x=2 # ruff: noqa", 1}, {`x="# ruff: noqa"`, 1},
	} {
		t.Run(tt.line, func(t *testing.T) {
			d, e := Lint(t.Context(), tt.line+"\ntry:\n    run()\nexcept:\n    pass\n")
			if e != nil || len(d) != tt.count {
				t.Fatalf("findings %v, error %v", d, e)
			}
		})
	}
}

func BenchmarkLintHandlers(b *testing.B) {
	data, err := os.ReadFile("testdata/ruff/handlers.py")
	if err != nil {
		b.Fatal(err)
	}
	source := strings.Repeat(string(data)+"\n", 32)
	b.SetBytes(int64(len(source)))
	b.ReportAllocs()
	for b.Loop() {
		d, err := Lint(b.Context(), source)
		if err != nil || len(d) != 32 {
			b.Fatalf("got %d findings: %v", len(d), err)
		}
	}
}
