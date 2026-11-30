package lint

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Reference: terraform 1.15.8 -chdir=testdata/terraform-duplicate validate -json.
// HCL diagnostics focus the label; Terraform highlights its containing block header.
func TestDuplicateDeclarationsAgainstTerraform(t *testing.T) {
	dir := filepath.Join("testdata", "terraform-duplicate")
	raw, err := os.ReadFile(filepath.Join(dir, "validate.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reference struct {
		Diagnostics []struct {
			Summary, Severity string
			Range             struct {
				Filename   string
				Start, End struct{ Line, Column int }
			}
		}
	}
	if err := json.Unmarshal(raw, &reference); err != nil {
		t.Fatal(err)
	}
	result, got, failure := runTerraform(t.Context(), "", Target{Workspace: dir})
	if failure != nil || !result.Completed || len(got) != len(reference.Diagnostics) {
		t.Fatalf("result %+v findings %+v failure %v", result, got, failure)
	}
	rules := map[string]string{"Duplicate variable declaration": "terraform/duplicate-variable", "Duplicate output definition": "terraform/duplicate-output"}
	for i, d := range reference.Diagnostics {
		g := got[i]
		if rules[d.Summary] != g.Rule || g.Severity != d.Severity || filepath.Base(g.Path) != d.Range.Filename || g.Line != d.Range.Start.Line || g.EndLine != d.Range.End.Line || g.Column < d.Range.Start.Column || g.EndColumn > d.Range.End.Column || g.EndColumn <= g.Column {
			t.Errorf("got %+v for Terraform diagnostic %+v", g, d)
		}
	}
}
