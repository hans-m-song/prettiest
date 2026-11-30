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

// SourceLimit returns the input size limit for the selected built-in formatter.
// Unknown and omitted language IDs use the default JSON/Tree-sitter limit.
func SourceLimit(languageName string) int {
	if resolved, ok := languages.ResolveFormatting(languageName, ""); ok && resolved == "go" {
		return maxGoSourceBytes
	}
	return MaxSourceBytes
}

type Result struct {
	Text        string
	Changed     bool
	Diagnostics []parse.Diagnostic
}

func Format(ctx context.Context, languageName, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("format requires a context")
	}
	resolved, ok := languages.ResolveCLIFormatting(languageName, "")
	if !ok {
		return nil, fmt.Errorf("unsupported formatting language %q", languageName)
	}
	if resolved == "go" {
		return formatGo(ctx, source)
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("input exceeds 64 MiB source limit")
	}
	switch resolved {
	case "swift":
		return formatSwift(ctx, source)
	case "html", "javascriptreact":
		return formatMarkup(ctx, resolved, source)
	case "ansible":
		return formatYAMLSource(ctx, source, true)
	case "markdown":
		return formatMarkdown(ctx, source)
	case "css":
		return formatCSS(ctx, source)
	case "toml":
		return formatTOML(ctx, source)
	case "typescript":
		return formatTypeScript(ctx, source)
	case "python":
		return formatPython(ctx, source)
	case "terraform":
		return formatTerraform(ctx, source)
	case "yaml":
		return formatYAML(ctx, source)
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
	if resolved != "json" {
		result, err := Format(ctx, resolved, source)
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
	diagnostics, budget, err := validateParsedJSON(ctx, parsed)
	if err != nil {
		return nil, err
	}
	if len(diagnostics) > 0 {
		return &Result{Text: parsed.Tree.Source(), Diagnostics: diagnostics}, nil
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

// ValidateJSONSnapshot reports syntax and dialect diagnostics without printing.
func ValidateJSONSnapshot(ctx context.Context, source string, previous *parse.Result) ([]parse.Diagnostic, error) {
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("input exceeds 64 MiB source limit")
	}
	language, _ := languages.Lookup("json")
	parsed, err := parse.Reparse(ctx, language, previous, source)
	if err != nil {
		return nil, err
	}
	diagnostics, _, err := validateParsedJSON(ctx, parsed)
	return diagnostics, err
}

func validateParsedJSON(ctx context.Context, parsed *parse.Result) ([]parse.Diagnostic, *work.Budget, error) {
	if parsed == nil || !parsed.Complete || parsed.Tree == nil {
		return nil, nil, fmt.Errorf("formatter requires a complete parse")
	}
	budget := work.New(ctx)
	if err := budget.Use(parsed.WorkUsed()); err != nil {
		return nil, nil, err
	}
	dialect, err := jsonfmt.Validate(parsed.Tree, budget)
	if err != nil {
		return nil, nil, err
	}
	diagnostics := append(append([]parse.Diagnostic{}, parsed.Diagnostics...), dialect...)
	if len(diagnostics) == 0 {
		root, ok := parsed.Tree.Node(parsed.Tree.Root())
		if !ok || root.HasError {
			return nil, nil, fmt.Errorf("recovered JSON tree has no diagnostics")
		}
	}
	return diagnostics, budget, nil
}
