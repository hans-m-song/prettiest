// Package lint runs report-only diagnostics for explicit saved files or
// workspaces. It never applies provider fixes.
package lint

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Language selects the providers used for a lint request.
type Language string

const (
	LanguagePython     Language = "python"
	LanguageJSON       Language = "json"
	LanguageGo         Language = "go"
	LanguageTerraform  Language = "terraform"
	LanguageJavaScript Language = "javascript"
	LanguageTypeScript Language = "typescript"
)

const (
	ProviderPython            = "python-native"
	ProviderTerraform         = "terraform-hcl"
	ProviderTerraformValidate = "terraform-validate"
	ProviderJSONSyntax        = "json-syntax"
	ProviderGoVet             = "govet"
	ProviderGolangCILint      = "golangci-lint"
	ProviderESLint            = "eslint"
	ProviderTSGo              = "tsgo"
)

// CoordinateUnit describes how a provider counts a diagnostic's columns.
// Lines and columns are one-based; byte columns count UTF-8 bytes, while utf16
// columns count UTF-16 code units as used by JavaScript tooling.
type CoordinateUnit string

const (
	CoordinateBytes CoordinateUnit = "byte"
	CoordinateUTF16 CoordinateUnit = "utf16"
)

// Target is one explicit saved file or workspace. Set exactly one of File and
// Workspace. An empty Provider runs the default providers for Language; a provider
// name from Providers runs only that provider. ProjectRoot optionally bounds
// discovery for a saved file to a trusted absolute directory.
type Target struct {
	Language    Language `json:"language"`
	Workspace   string   `json:"workspace,omitempty"`
	File        string   `json:"file,omitempty"`
	Provider    string   `json:"provider,omitempty"`
	ProjectRoot string   `json:"projectRoot,omitempty"`
}

// Finding is a normalized provider diagnostic. Message contains the
// provider's diagnostic text, but never a source excerpt.
type Finding struct {
	Provider   string         `json:"provider"`
	Rule       string         `json:"rule,omitempty"`
	Severity   string         `json:"severity,omitempty"`
	Message    string         `json:"message"`
	Path       string         `json:"path,omitempty"`
	Line       int            `json:"line,omitempty"`
	Column     int            `json:"column,omitempty"`
	EndLine    int            `json:"endLine,omitempty"`
	EndColumn  int            `json:"endColumn,omitempty"`
	ColumnUnit CoordinateUnit `json:"columnUnit,omitempty"`
}

// ProviderFailure records a missing, canceled, malformed, or otherwise
// incomplete provider run. A report with failures is never a clean report.
type ProviderFailure struct {
	Provider string `json:"provider"`
	Message  string `json:"message"`
	ExitCode *int   `json:"exitCode,omitempty"`
}

// ProviderResult describes one provider attempt. Completed is false whenever
// the provider could not produce a complete diagnostic report.
type ProviderResult struct {
	Provider  string `json:"provider"`
	Tool      string `json:"tool,omitempty"`
	Findings  int    `json:"findings"`
	Completed bool   `json:"completed"`
	ExitCode  int    `json:"exitCode,omitempty"`
}

// Report combines findings and provider execution status. Callers should
// consider a report clean only when Findings and ProviderFailures are empty.
type Report struct {
	Findings         []Finding         `json:"findings"`
	ProviderFailures []ProviderFailure `json:"providerFailures"`
	Providers        []ProviderResult  `json:"providers"`
}

// Providers returns the selectable provider names for a language. The returned
// slice is independent of the package's internal list.
func Providers(language Language) []string {
	var names []string
	switch language {
	case LanguagePython:
		names = []string{ProviderPython}
	case LanguageTerraform:
		names = []string{ProviderTerraform, ProviderTerraformValidate}
	case LanguageJSON:
		names = []string{ProviderJSONSyntax}
	case LanguageGo:
		names = []string{ProviderGoVet, ProviderGolangCILint}
	case LanguageJavaScript:
		names = []string{ProviderESLint}
	case LanguageTypeScript:
		names = []string{ProviderESLint, ProviderTSGo}
	}
	return names
}

// Run executes report-only providers for an explicit saved file or workspace.
// Individual provider failures are returned in Report so remaining providers
// can still contribute findings. Invalid targets return an error.
func Run(parent context.Context, target Target) (Report, error) {
	report := Report{
		Findings:         []Finding{},
		ProviderFailures: []ProviderFailure{},
		Providers:        []ProviderResult{},
	}
	if parent == nil {
		return report, errors.New("lint requires a context")
	}
	providers := Providers(target.Language)
	if len(providers) == 0 {
		return report, fmt.Errorf("unsupported lint language %q", target.Language)
	}
	if (target.Workspace == "") == (target.File == "") {
		return report, errors.New("lint requires exactly one explicit workspace or saved file")
	}
	if target.ProjectRoot != "" {
		if target.Workspace != "" || !filepath.IsAbs(target.ProjectRoot) {
			return report, errors.New("project root requires a saved file and an absolute directory")
		}
		root, err := resolveProjectRoot(target.ProjectRoot)
		if err != nil {
			return report, err
		}
		target.ProjectRoot = root
	}

	if target.Provider != "" {
		found := false
		for _, provider := range providers {
			if provider == target.Provider {
				found = true
				break
			}
		}
		if !found {
			return report, fmt.Errorf("provider %q is not available for language %q", target.Provider, target.Language)
		}
		providers = []string{target.Provider}
	} else if target.Language == LanguageTerraform {
		providers = []string{ProviderTerraform}
	}

	isWorkspace := target.Workspace != ""
	path, cwd, err := resolveTargetPath(target)
	if err != nil {
		return report, err
	}
	target.Workspace = ""
	target.File = ""
	if isWorkspace {
		target.Workspace = path
	} else {
		target.File = path
	}

	ctx, cancel := context.WithTimeout(parent, lintTimeout)
	defer cancel()
	if target.Language == LanguageGo && target.File != "" {
		included, membershipErr := goFileIncluded(ctx, cwd, target)
		if membershipErr != nil || !included {
			message := "requested Go file is not part of the current package build; build-tag selection is not supported for file lint"
			if membershipErr != nil {
				message = membershipErr.Error()
			}
			for _, provider := range providers {
				report.Providers = append(report.Providers, ProviderResult{Provider: provider, Tool: "go"})
				report.ProviderFailures = append(report.ProviderFailures, ProviderFailure{Provider: provider, Message: message})
			}
			return report, nil
		}
	}

	for _, provider := range providers {
		if ctx.Err() != nil {
			failure := ProviderFailure{Provider: provider, Message: "provider was not started because the lint operation stopped"}
			report.ProviderFailures = append(report.ProviderFailures, failure)
			report.Providers = append(report.Providers, ProviderResult{Provider: provider})
			continue
		}
		result, findings, failure := runProvider(ctx, cwd, target, provider)
		result.Findings = len(findings)
		report.Providers = append(report.Providers, result)
		report.Findings = append(report.Findings, findings...)
		if failure != nil {
			report.ProviderFailures = append(report.ProviderFailures, *failure)
		}
	}

	sort.SliceStable(report.Findings, func(i, j int) bool {
		a, b := report.Findings[i], report.Findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		return a.Message < b.Message
	})
	return report, nil
}

func resolveTargetPath(target Target) (path, cwd string, err error) {
	if target.Workspace != "" {
		path, err = filepath.Abs(target.Workspace)
		if err != nil {
			return "", "", errors.New("could not resolve workspace path")
		}
		info, statErr := os.Stat(path)
		if statErr != nil || !info.IsDir() {
			return "", "", errors.New("workspace must be an existing directory")
		}
		return path, path, nil
	}

	path, err = filepath.Abs(target.File)
	if err != nil {
		return "", "", errors.New("could not resolve file path")
	}
	if target.ProjectRoot != "" {
		path, err = resolveProjectPath(target.ProjectRoot, path)
		if err != nil {
			return "", "", fmt.Errorf("could not use saved file in project root: %w", err)
		}
	}
	info, statErr := os.Stat(path)
	if statErr != nil || !info.Mode().IsRegular() {
		return "", "", errors.New("file must be an existing regular file")
	}
	return path, filepath.Dir(path), nil
}
