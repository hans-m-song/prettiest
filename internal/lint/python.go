package lint

import (
	"context"

	"prettiest/internal/files"
	"prettiest/internal/format"
	"prettiest/internal/python"
)

func runPython(ctx context.Context, target Target) (ProviderResult, []Finding, *ProviderFailure) {
	return runFileChecks(ctx, target, ProviderResult{Provider: ProviderPython, Tool: "prettiest"}, "Python", lintPythonFile)
}

func lintPythonFile(ctx context.Context, path string, limit int) ([]Finding, bool, error) {
	snapshot, err := files.Read(ctx, path, format.SourceLimit("python"))
	if err != nil {
		return nil, false, err
	}
	diagnostics, err := python.Lint(ctx, snapshot.Source())
	if err != nil {
		return nil, false, err
	}
	return syntaxFindings(ProviderPython, diagnostics, path, limit), len(diagnostics) > limit, nil
}
