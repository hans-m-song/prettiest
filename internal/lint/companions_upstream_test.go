package lint

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompanionReportNormalization(t *testing.T) {
	dir := filepath.Join("testdata", "companions")
	golden := func(tool string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, tool+".json"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	js, paths, ignored, err := parseESLintOutput(golden("eslint"), dir)
	if err != nil || ignored || len(js) != 1 || len(paths) != 1 {
		t.Fatalf("ESLint: findings %v, paths %v, ignored %t, error %v", js, paths, ignored, err)
	}
	f := js[0]
	if f.Rule != "no-debugger" || f.Message != "Unexpected 'debugger' statement." || f.Severity != "error" || f.Line != 2 || f.EndLine != 2 || f.Column != 3 || f.EndColumn != 12 || f.ColumnUnit != CoordinateUTF16 || filepath.Base(f.Path) != "sample.js" {
		t.Errorf("ESLint finding: %+v", f)
	}

	golang, err := parseGolangCILintOutput(golden("golangci"), dir)
	if err != nil || len(golang) != 3 {
		t.Fatalf("golangci-lint: findings %v, error %v", golang, err)
	}
	want := map[string]struct {
		line, column int
		message      string
	}{
		"staticcheck": {6, 13, "SA5009: Printf format %d has arg #1 of wrong type string"},
		"govet":       {6, 14, "printf: fmt.Printf format %d has arg \"test\" of wrong type string"},
		"unused":      {5, 6, "func printName is unused"},
	}
	for _, f := range golang {
		w, ok := want[f.Rule]
		if !ok || w.line != f.Line || w.column != f.Column || w.message != f.Message || filepath.Base(f.Path) != "check.go" || f.ColumnUnit != CoordinateBytes {
			t.Errorf("golangci-lint finding: %+v", f)
		}
		delete(want, f.Rule)
	}
}
