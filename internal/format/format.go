// Package format is the shared, fixed-policy formatting entry point for CLI
// and future LSP callers.
package format

import (
	"context"
	"fmt"

	"prettiest/internal/doc"
	"prettiest/internal/jsonfmt"
	"prettiest/internal/languages"
	"prettiest/internal/parse"
	"prettiest/internal/work"
)

const (
	PolicyVersion  = "json-1"
	LineWidth      = 80
	IndentWidth    = 2
	MaxSourceBytes = 64 << 20
	MaxOutputBytes = 128 << 20
)

type Result struct {
	Text        string
	Changed     bool
	Diagnostics []parse.Diagnostic
}

func Format(ctx context.Context, languageName, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("format requires a context")
	}
	resolved, ok := languages.ResolveFormatting(languageName, "")
	if !ok {
		return nil, fmt.Errorf("unsupported formatting language %q", languageName)
	}
	if resolved == "go" {
		return formatGo(ctx, source)
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("input exceeds 64 MiB source limit")
	}
	language, ok := languages.Lookup(resolved)
	if !ok {
		return nil, fmt.Errorf("unsupported formatting language %q", resolved)
	}
	parsed, err := parse.Recover(ctx, language, source)
	if err != nil {
		return nil, err
	}
	return printParsed(ctx, parsed)
}

// FormatSnapshot is the long-running document path. Unsuitable reuse contexts
// fall back to full recovery; CLI Format stays fresh. The parse is an immutable
// internal cache input for the next document version.
func FormatSnapshot(ctx context.Context, languageName, source string, previous *parse.Result) (*Result, *parse.Result, error) {
	if ctx == nil {
		return nil, nil, fmt.Errorf("format requires a context")
	}
	resolved, ok := languages.ResolveFormatting(languageName, "")
	if !ok {
		return nil, nil, fmt.Errorf("unsupported formatting language %q", languageName)
	}
	if resolved == "go" {
		result, err := formatGo(ctx, source)
		return result, nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, nil, fmt.Errorf("input exceeds 64 MiB source limit")
	}
	language, ok := languages.Lookup(resolved)
	if !ok {
		return nil, nil, fmt.Errorf("unsupported formatting language %q", resolved)
	}
	parsed, err := parse.Reparse(ctx, language, previous, source)
	if err != nil {
		return nil, nil, err
	}
	result, err := printParsed(ctx, parsed)
	if err != nil {
		return nil, nil, err
	}
	return result, parsed, nil
}

func printParsed(ctx context.Context, parsed *parse.Result) (*Result, error) {
	if parsed == nil || !parsed.Complete || parsed.Tree == nil {
		return nil, fmt.Errorf("formatter requires a complete parse")
	}
	budget := work.New(ctx)
	if err := budget.Use(parsed.WorkUsed()); err != nil {
		return nil, err
	}
	dialect, err := jsonfmt.Validate(parsed.Tree, budget)
	if err != nil {
		return nil, err
	}
	diagnostics := append(append([]parse.Diagnostic{}, parsed.Diagnostics...), dialect...)
	if len(diagnostics) > 0 {
		return &Result{Text: parsed.Tree.Source(), Diagnostics: diagnostics}, nil
	}
	root, ok := parsed.Tree.Node(parsed.Tree.Root())
	if !ok || root.HasError {
		return nil, fmt.Errorf("formatter cannot print a recovered tree without diagnostics")
	}
	document, err := jsonfmt.Print(parsed.Tree, budget)
	if err != nil {
		return nil, err
	}
	text, err := doc.Render(ctx, document, doc.Options{Width: LineWidth, Indent: IndentWidth, MaxBytes: MaxOutputBytes}, budget)
	if err != nil {
		return nil, err
	}
	return &Result{Text: text, Changed: text != parsed.Tree.Source(), Diagnostics: diagnostics}, nil
}
