package lint

import (
	"context"
	"fmt"

	"prettiest/internal/files"
	"prettiest/internal/format"
	"prettiest/internal/jsonfmt"
	"prettiest/internal/languages"
	"prettiest/internal/parse"
	"prettiest/internal/table"
	"prettiest/internal/work"
)

func runJSONSyntax(ctx context.Context, target Target) (ProviderResult, []Finding, *ProviderFailure) {
	result := ProviderResult{Provider: ProviderJSONSyntax, Tool: "prettiest"}

	language, ok := languages.Lookup("json")
	if !ok {
		return result, nil, &ProviderFailure{Provider: result.Provider, Message: "built-in JSON parser is unavailable"}
	}
	return runFileChecks(ctx, target, result, "JSON syntax", func(ctx context.Context, path string, limit int) ([]Finding, bool, error) {
		return lintJSONFile(ctx, path, language, limit)
	})
}

func lintJSONFile(ctx context.Context, path string, language *table.Language, limit int) ([]Finding, bool, error) {
	if limit < 0 {
		return nil, false, fmt.Errorf("JSON findings limit must not be negative")
	}
	snapshot, err := files.Read(ctx, path, format.MaxSourceBytes)
	if err != nil {
		return nil, false, err
	}
	parsed, err := parse.Recover(ctx, language, snapshot.Source())
	if err != nil {
		return nil, false, err
	}
	if parsed == nil || !parsed.Complete || parsed.Tree == nil {
		return nil, false, fmt.Errorf("JSON parser did not return a complete source tree")
	}

	findings := syntaxFindings(ProviderJSONSyntax, parsed.Diagnostics, path, limit)
	if len(parsed.Diagnostics) > limit {
		return findings, true, nil
	}
	budget := work.New(ctx)
	if err := budget.Use(parsed.WorkUsed()); err != nil {
		return findings, false, err
	}
	diagnostics, limited, err := jsonfmt.ValidateLimited(parsed.Tree, budget, limit-len(findings))
	if err != nil {
		return findings, false, err
	}
	findings = append(findings, syntaxFindings(ProviderJSONSyntax, diagnostics, path, limit-len(findings))...)
	return findings, limited, nil
}
