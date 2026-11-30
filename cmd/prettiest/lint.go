package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"prettiest/internal/lint"
)

func runLint(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("lint", flag.ContinueOnError)
	flags.SetOutput(stderr)
	override := flags.String("language", "", "go, javascript, json, python, terraform or typescript (default: infer from target)")
	provider := flags.String("provider", "", "run one provider listed by prettiest capabilities")
	workspace := flags.String("workspace", "", "lint this trusted saved project directory")
	var projectRoot string
	flags.Func("project-root", "bound project discovery for one saved file to this absolute directory", func(root string) error {
		if !filepath.IsAbs(root) {
			return errors.New("requires an absolute directory")
		}
		projectRoot = root
		return nil
	})
	asJSON := flags.Bool("json", false, "write an array of per-target reports to stdout")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: prettiest lint [flags] (FILE... | --workspace DIR)\nPut flags before operands. Report only. Findings exit 1; incomplete checks exit 2.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if (*workspace == "") == (flags.NArg() == 0) {
		return fail(stderr, "lint requires saved file operands or --workspace DIR")
	}
	if projectRoot != "" && (*workspace != "" || flags.NArg() != 1) {
		return fail(stderr, "--project-root requires exactly one saved file operand")
	}
	if *override != "" && len(lint.Providers(lint.Language(*override))) == 0 {
		return fail(stderr, fmt.Sprintf("unsupported lint language %q", *override))
	}
	var targets []lint.Target
	if *workspace != "" {
		langs := []lint.Language{lint.Language(*override)}
		if *override == "" {
			var err error
			langs, err = workspaceLanguages(*workspace, *provider)
			if err != nil {
				return fail(stderr, err)
			}
		}
		for _, language := range langs {
			targets = append(targets, lint.Target{Workspace: *workspace, Language: language, Provider: *provider})
		}
	} else {
		seen := make(map[string]bool)
		for _, file := range flags.Args() {
			key, err := filepath.Abs(file)
			if err != nil {
				return fail(stderr, err)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			language := lint.Language(*override)
			if language == "" {
				language = fileLintLanguage(file)
				if *provider == lint.ProviderTerraform && strings.HasSuffix(file, ".tfvars.json") {
					language = lint.LanguageTerraform
				}
			}
			targets = append(targets, lint.Target{File: file, Language: language, Provider: *provider, ProjectRoot: projectRoot})
		}
	}
	return reportLintTargets(ctx, targets, *asJSON, stdout, stderr)
}

func fileLintLanguage(path string) lint.Language {
	if lint.IsTerraformModuleFile(filepath.Base(path)) || filepath.Ext(path) == ".tfvars" {
		return lint.LanguageTerraform
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		return lint.LanguageJSON
	case ".py", ".pyi":
		return lint.LanguagePython
	case ".go":
		return lint.LanguageGo
	case ".js", ".jsx", ".cjs", ".mjs":
		return lint.LanguageJavaScript
	case ".ts", ".tsx", ".cts", ".mts":
		return lint.LanguageTypeScript
	}
	return ""
}

// Look only at the explicitly named directory. A mixed Go/Node project can
// select both; a TS workspace already runs ESLint, so it covers JS there too.
func workspaceLanguages(root, provider string) ([]lint.Language, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q: --workspace requires a directory", root)
	}
	if provider == lint.ProviderPython {
		return []lint.Language{lint.LanguagePython}, nil
	}
	if provider == lint.ProviderJSONSyntax {
		return []lint.Language{lint.LanguageJSON}, nil
	}
	if slices.Contains(lint.Providers(lint.LanguageTerraform), provider) {
		return []lint.Language{lint.LanguageTerraform}, nil
	}
	markers := make(map[string]bool)
	for _, name := range []string{"go.mod", "tsconfig.json", "package.json", "pyproject.toml"} {
		info, err := os.Stat(filepath.Join(root, name))
		if err == nil {
			markers[name] = info.Mode().IsRegular()
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var languages []lint.Language
	if markers["pyproject.toml"] || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return !e.IsDir() && fileLintLanguage(e.Name()) == lint.LanguagePython }) {
		languages = append(languages, lint.LanguagePython)
	}
	for _, entry := range entries {
		if !entry.IsDir() && lint.IsTerraformModuleFile(entry.Name()) {
			languages = append(languages, lint.LanguageTerraform)
			break
		}
	}
	if markers["go.mod"] {
		languages = append(languages, lint.LanguageGo)
	}
	if markers["tsconfig.json"] {
		languages = append(languages, lint.LanguageTypeScript)
	} else if markers["package.json"] {
		languages = append(languages, lint.LanguageJavaScript)
	}
	if len(languages) == 0 {
		return nil, fmt.Errorf("%q: no Python or Terraform project, go.mod, tsconfig.json or package.json; select --language explicitly", root)
	}
	if provider != "" {
		languages = slices.DeleteFunc(languages, func(language lint.Language) bool {
			return !slices.Contains(lint.Providers(language), provider)
		})
		if len(languages) == 0 {
			return nil, fmt.Errorf("%q: provider %q does not match a detected project language", root, provider)
		}
	}
	return languages, nil
}

type targetReport struct {
	Target   string        `json:"target"`
	Scope    string        `json:"scope"`
	Language lint.Language `json:"language,omitempty"`
	lint.Report
	Error string `json:"error,omitempty"`
}

func reportLintTargets(ctx context.Context, targets []lint.Target, asJSON bool, stdout, stderr io.Writer) int {
	if asJSON {
		if _, err := io.WriteString(stdout, "["); err != nil {
			return fail(stderr, err)
		}
	}
	status := 0
	encoder := json.NewEncoder(stdout)
	for i, target := range targets {
		result := targetReport{Target: target.File, Scope: "file", Language: target.Language}
		if target.Workspace != "" {
			result.Target, result.Scope = target.Workspace, "workspace"
		}
		report, err := lint.Run(ctx, target)
		result.Report = report
		if target.Language == "" {
			err = fmt.Errorf("cannot infer lint language; specify --language")
		}
		if err != nil {
			result.Error = err.Error()
		}
		if result.Error != "" || len(result.ProviderFailures) > 0 {
			status = 2
		} else if len(result.Findings) > 0 {
			status = max(1, status)
		}
		if asJSON {
			if i > 0 {
				if _, err := io.WriteString(stdout, ","); err != nil {
					return fail(stderr, err)
				}
			}
			err = encoder.Encode(result)
		} else {
			err = printLintReport(stdout, stderr, result)
		}
		if err != nil {
			return fail(stderr, err)
		}
		if ctx.Err() != nil {
			status = 2
			break
		}
	}
	if asJSON {
		if _, err := io.WriteString(stdout, "]\n"); err != nil {
			return fail(stderr, err)
		}
	}
	return status
}

func printLintReport(stdout, stderr io.Writer, result targetReport) error {
	for _, finding := range result.Findings {
		location := finding.Path
		if location == "" {
			location = result.Target
		}
		if finding.Line > 0 {
			location += fmt.Sprintf(":%d", finding.Line)
			if finding.Column > 0 {
				location += fmt.Sprintf(":%d", finding.Column)
			}
		}
		source := finding.Provider
		if finding.Rule != "" {
			source += "/" + finding.Rule
		}
		message := finding.Message
		if finding.Severity != "" {
			message = finding.Severity + ": " + message
		}
		if _, err := fmt.Fprintf(stdout, "%s: %s [%s]\n", location, message, source); err != nil {
			return err
		}
	}
	for _, failure := range result.ProviderFailures {
		if _, err := fmt.Fprintf(stderr, "%q: %s: %s\n", result.Target, failure.Provider, failure.Message); err != nil {
			return err
		}
	}
	if result.Error != "" {
		_, err := fmt.Fprintf(stderr, "%q: %s\n", result.Target, result.Error)
		return err
	}
	return nil
}
