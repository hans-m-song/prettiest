package terraformnav

import (
	"slices"
	"strings"
	"testing"
)

func TestTerraformEditorCompletion(t *testing.T) {
	for _, tc := range []struct {
		name, buffer string
		want, absent []string
	}{
		{"after object type", "variable \"client_security_group\" {\n type = object({\n name = string\n vpc_id = string\n })\n |\n}", []string{"description", "nullable", "validation"}, []string{"type", "depends_on"}},
		{"inside validation", "variable \"v\" {\n validation {\n |\n }\n}", []string{"condition", "error_message"}, []string{"nullable"}},
		{"output fields", "output \"v\" {\n |\n}", []string{"depends_on", "precondition", "value"}, []string{"validation", "nullable"}},
		{"function prefix", "output \"v\" {\n value = len|\n}", []string{"length"}, []string{"core::length"}},
		{"type constraint", "variable \"v\" {\n type = |\n}", []string{"object", "list", "string"}, []string{"length"}},
		{"boolean flag", "variable \"v\" {\n nullable = |\n}", []string{"false", "true"}, []string{"null", "length"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after, _ := strings.Cut(tc.buffer, "|")
			source := before + after
			var labels []string
			if site := ArgumentCompletionAt("main.tf", source, len(before)); site != nil {
				_, candidates := site.Candidates(nil, "main.tf")
				for _, candidate := range candidates {
					labels = append(labels, candidate.Name)
				}
			} else {
				site, err := CompletionAt(t.Context(), "main.tf", source, len(before))
				if err != nil {
					t.Fatal(err)
				}
				for _, candidate := range append(site.ExpressionSuggestions(), site.TypeSuggestions()...) {
					labels = append(labels, candidate.Label)
				}
			}
			for _, label := range tc.want {
				if !slices.Contains(labels, label) {
					t.Errorf("missing %q in %v", label, labels)
				}
			}
			for _, label := range tc.absent {
				if slices.Contains(labels, label) {
					t.Errorf("unexpected %q in %v", label, labels)
				}
			}
		})
	}
}
