package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"prettiest/internal/grammar"
)

func writeCheckReport(w io.Writer, report *grammar.CheckReport, asJSON bool) error {
	if asJSON {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s: frontend decoded %d rules\ngrammar SHA-256: %s\nscope: %s; compiler verified: false\n\nfeatures (all rules and metadata):\n", report.Name, report.Rules, report.GrammarSHA256, report.Scope)
	for _, feature := range report.Features {
		fmt.Fprintf(&out, "  %s: %d\n", feature.Name, feature.Count)
	}
	if len(report.Externals) > 0 {
		out.WriteString("\nordered external scanner IDs (not runtime table symbol IDs):\n")
		for _, external := range report.Externals {
			fmt.Fprintf(&out, "  %d: %s %q\n", external.ID, external.Type, external.Value)
		}
	}
	fmt.Fprintf(&out, "\nknown compiler/runtime blocker groups: %d\n", len(report.Blockers))
	for _, blocker := range report.Blockers {
		fmt.Fprintf(&out, "  %s: %d occurrence(s)\n    %s\n", blocker.Code, blocker.Count, blocker.Message)
		limit := min(3, len(blocker.Paths))
		for _, path := range blocker.Paths[:limit] {
			fmt.Fprintf(&out, "    %s\n", path)
		}
		if remaining := len(blocker.Paths) - limit; remaining > 0 {
			fmt.Fprintf(&out, "    ... %d more path(s); use -check -json for the complete report\n", remaining)
		}
	}
	out.WriteString("\nlimits:\n")
	for _, limitation := range report.Limitations {
		fmt.Fprintf(&out, "  %s\n", limitation)
	}
	_, err := io.WriteString(w, out.String())
	return err
}
