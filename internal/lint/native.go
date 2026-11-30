package lint

import (
	"context"
	"fmt"

	"prettiest/internal/files"
	"prettiest/internal/parse"
)

const maxSyntaxFindings = 4096

func runFileChecks(ctx context.Context, target Target, result ProviderResult, label string, check func(context.Context, string, int) ([]Finding, bool, error)) (ProviderResult, []Finding, *ProviderFailure) {
	input := target.File
	if target.Workspace != "" {
		input = target.Workspace
	}
	findings := make([]Finding, 0)
	var failures syntaxFailureSummary
	err := files.Walk(ctx, []string{input}, false, string(target.Language), func(entry files.Entry) bool {
		path := entry.Path // Run resolved the operand to an absolute path.
		if entry.Excluded {
			failures.add(path, fmt.Errorf("input is excluded by built-in path exclusions"))
			return true
		}
		if entry.Err != nil {
			failures.add(path, entry.Err)
			return true
		}
		if ctx.Err() != nil {
			return false
		}

		remaining := maxSyntaxFindings - len(findings)
		fileFindings, capped, fileErr := check(ctx, path, remaining)
		findings = append(findings, fileFindings...)
		if fileErr != nil {
			if ctx.Err() != nil {
				return false // Walk returns the cancellation error.
			}
			failures.add(path, fileErr)
			return true
		}
		if capped {
			failures.capped = true
			return false
		}
		return true
	})
	if err != nil {
		failures.add(input, err)
	}

	if failures.count != 0 || failures.capped {
		result.Completed = false
		result.Findings = len(findings)
		return result, findings, &ProviderFailure{Provider: result.Provider, Message: failures.message(label)}
	}
	result.Completed = true
	result.Findings = len(findings)
	return result, findings, nil
}

type syntaxFailureSummary struct {
	count  int
	first  string
	capped bool
}

func (s *syntaxFailureSummary) add(path string, err error) {
	s.count++
	if s.first == "" {
		s.first = fmt.Sprintf("%s: %s", path, err)
	}
}

func (s syntaxFailureSummary) message(label string) string {
	message := label + " analysis was incomplete"
	if s.count > 0 {
		message += fmt.Sprintf("; %d input error(s), first: %s", s.count, s.first)
	}
	if s.capped {
		message += fmt.Sprintf("; stopped after the %d-finding output limit", maxSyntaxFindings)
	}
	return message
}

func syntaxFindings(provider string, diagnostics []parse.Diagnostic, path string, limit int) []Finding {
	if len(diagnostics) > limit {
		diagnostics = diagnostics[:limit]
	}
	findings := make([]Finding, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		findings = append(findings, Finding{
			Provider:   provider,
			Rule:       diagnostic.Code,
			Severity:   "error",
			Message:    diagnostic.Message,
			Path:       path,
			Line:       diagnostic.StartPoint.Row + 1,
			Column:     diagnostic.StartPoint.Column + 1,
			EndLine:    diagnostic.EndPoint.Row + 1,
			EndColumn:  diagnostic.EndPoint.Column + 1,
			ColumnUnit: CoordinateBytes,
		})
	}
	return findings
}
