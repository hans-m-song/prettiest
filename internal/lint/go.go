package lint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type goVetTree map[string]map[string]json.RawMessage

type goVetDiagnostic struct {
	Category string `json:"category"`
	Posn     string `json:"posn"`
	End      string `json:"end"`
	Message  string `json:"message"`
}

type goVetError struct {
	Error string `json:"error"`
}

type goPackageFiles struct {
	Dir          string   `json:"Dir"`
	GoFiles      []string `json:"GoFiles"`
	CgoFiles     []string `json:"CgoFiles"`
	TestGoFiles  []string `json:"TestGoFiles"`
	XTestGoFiles []string `json:"XTestGoFiles"`
}

type golangciReport struct {
	Issues *[]golangciIssue `json:"Issues"`
}

type golangciIssue struct {
	FromLinter string `json:"FromLinter"`
	Text       string `json:"Text"`
	Severity   string `json:"Severity"`
	Pos        struct {
		Filename string `json:"Filename"`
		Line     int    `json:"Line"`
		Column   int    `json:"Column"`
	} `json:"Pos"`
}

var goCompilerDiagnosticPattern = regexp.MustCompile(`^(?:vet:\s*)?(.+):([0-9]+):([0-9]+):\s*(.+)$`)

func runGoVet(ctx context.Context, cwd string, target Target) (ProviderResult, []Finding, *ProviderFailure) {
	executable, err := exec.LookPath("go")
	if err != nil {
		result := ProviderResult{Provider: ProviderGoVet}
		return result, nil, &ProviderFailure{Provider: ProviderGoVet, Message: "Go executable was not found in PATH"}
	}
	tool := filepath.Base(executable)
	mode, err := goModuleMode(cwd, target.ProjectRoot)
	if err != nil {
		return ProviderResult{Provider: ProviderGoVet, Tool: tool}, nil, &ProviderFailure{Provider: ProviderGoVet, Message: err.Error()}
	}
	args := []string{"vet", "-mod=" + mode, "-json"}
	if target.File != "" {
		args = append(args, ".")
	} else {
		args = append(args, "./...")
	}

	output, runErr := runGoTool(ctx, cwd, executable, target.ProjectRoot != "", args...)
	if output.exceeded {
		return failedResult(ProviderGoVet, tool, output), nil, failure(ProviderGoVet, "provider output exceeded the 8 MiB per-stream limit", output)
	}
	if runErr != nil {
		return failedResult(ProviderGoVet, tool, output), nil, commandFailure(ProviderGoVet, runErr, output)
	}

	findings, analysisFailed, parseErr := parseGoVetOutput(output.stdout, cwd)
	compilerFindings, nonDiagnosticStderr := parseGoCompilerOutput(output.stderr, cwd)
	if parseErr != nil && len(compilerFindings) == 0 {
		message := "provider returned unrecognized diagnostic output"
		if nonDiagnosticStderr {
			message = "Go vet could not analyze the selected package"
		}
		return failedResult(ProviderGoVet, tool, output), nil, failure(ProviderGoVet, message, output)
	}
	findings = append(findings, compilerFindings...)
	if target.File != "" && hasSiblingCompilerError(findings, target.File) {
		return failedResult(ProviderGoVet, tool, output), filterFileFindings(findings, target.File), failure(ProviderGoVet, "Go package compilation failed outside the requested file; targeted analysis is incomplete", output)
	}
	if nonDiagnosticStderr && output.exitCode != 0 {
		return failedResult(ProviderGoVet, tool, output), filterFileFindings(findings, target.File), failure(ProviderGoVet, "Go vet reported a package or tool error", output)
	}
	if analysisFailed {
		return failedResult(ProviderGoVet, tool, output), filterFileFindings(findings, target.File), failure(ProviderGoVet, "Go vet could not complete one or more package analyses", output)
	}
	if output.exitCode != 0 && (output.exitCode != 1 || len(findings) == 0) {
		return failedResult(ProviderGoVet, tool, output), filterFileFindings(findings, target.File), failure(ProviderGoVet, "provider exited without a complete diagnostic report", output)
	}
	result := completedResult(ProviderGoVet, tool, output)
	return result, filterFileFindings(findings, target.File), nil
}

func parseGoVetOutput(data []byte, cwd string) ([]Finding, bool, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	sawDocument := false
	findings := make([]Finding, 0)
	analysisFailed := false
	for {
		var tree goVetTree
		err := decoder.Decode(&tree)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || tree == nil {
			return nil, false, errors.New("invalid Go vet output")
		}
		sawDocument = true
		packages := sortedKeys(tree)
		for _, packageName := range packages {
			analyzers := sortedKeys(tree[packageName])
			for _, analyzer := range analyzers {
				raw := tree[packageName][analyzer]
				var diagnostics []goVetDiagnostic
				if err := json.Unmarshal(raw, &diagnostics); err == nil {
					for _, diagnostic := range diagnostics {
						path, line, column := parseGoPosition(diagnostic.Posn, cwd)
						endPath, endLine, endColumn := parseGoPosition(diagnostic.End, cwd)
						if endPath != "" && path != "" && endPath != path {
							endLine, endColumn = 0, 0
						}
						rule := diagnostic.Category
						if rule == "" {
							rule = analyzer
						}
						findings = append(findings, Finding{
							Provider:   ProviderGoVet,
							Rule:       rule,
							Severity:   "warning",
							Message:    diagnostic.Message,
							Path:       path,
							Line:       line,
							Column:     column,
							EndLine:    endLine,
							EndColumn:  endColumn,
							ColumnUnit: CoordinateBytes,
						})
					}
					continue
				}

				var issue goVetError
				if err := json.Unmarshal(raw, &issue); err == nil && issue.Error != "" {
					analysisFailed = true
					continue
				}
				return nil, false, errors.New("invalid Go vet analyzer result")
			}
		}
	}
	if !sawDocument {
		return nil, false, errors.New("empty Go vet output")
	}
	return findings, analysisFailed, nil
}

func runGolangCILint(ctx context.Context, cwd string, target Target) (ProviderResult, []Finding, *ProviderFailure) {
	executable, ok := findPathTool("golangci-lint")
	if !ok {
		return ProviderResult{Provider: ProviderGolangCILint}, nil, &ProviderFailure{
			Provider: ProviderGolangCILint,
			Message:  "golangci-lint executable was not found in PATH",
		}
	}
	tool := filepath.Base(executable)
	mode, err := goModuleMode(cwd, target.ProjectRoot)
	if err != nil {
		return ProviderResult{Provider: ProviderGolangCILint, Tool: tool}, nil, &ProviderFailure{Provider: ProviderGolangCILint, Message: err.Error()}
	}
	args := []string{
		"run",
		"--no-config",
		"--modules-download-mode=" + mode,
		"--output.json.path=stdout",
		"--output.text.path=stderr",
		"--show-stats=false",
		"--issues-exit-code=1",
		"--fix=false",
		"--path-mode=abs",
		"--max-issues-per-linter=0",
		"--max-same-issues=0",
		"--uniq-by-line=false",
		"--color=never",
	}
	if target.File != "" {
		args = append(args, ".")
	} else {
		args = append(args, "./...")
	}

	output, runErr := runGoTool(ctx, cwd, executable, target.ProjectRoot != "", args...)
	if output.exceeded {
		return failedResult(ProviderGolangCILint, tool, output), nil, failure(ProviderGolangCILint, "provider output exceeded the 8 MiB per-stream limit", output)
	}
	if runErr != nil {
		return failedResult(ProviderGolangCILint, tool, output), nil, commandFailure(ProviderGolangCILint, runErr, output)
	}

	findings, parseErr := parseGolangCILintOutput(output.stdout, cwd)
	if parseErr != nil {
		return failedResult(ProviderGolangCILint, tool, output), nil, failure(ProviderGolangCILint, "provider returned unrecognized diagnostic output", output)
	}
	if target.File != "" && hasSiblingTypecheckIssue(findings, target.File) {
		return failedResult(ProviderGolangCILint, tool, output), filterFileFindings(findings, target.File), failure(ProviderGolangCILint, "Go package type checking failed outside the requested file; targeted analysis is incomplete", output)
	}
	if output.exitCode != 0 && (output.exitCode != 1 || len(findings) == 0) {
		return failedResult(ProviderGolangCILint, tool, output), filterFileFindings(findings, target.File), failure(ProviderGolangCILint, "provider exited without a complete diagnostic report", output)
	}
	result := completedResult(ProviderGolangCILint, tool, output)
	return result, filterFileFindings(findings, target.File), nil
}

func parseGolangCILintOutput(data []byte, cwd string) ([]Finding, error) {
	var report golangciReport
	if err := json.Unmarshal(data, &report); err != nil || report.Issues == nil {
		return nil, errors.New("invalid golangci-lint output")
	}
	findings := make([]Finding, 0, len(*report.Issues))
	for _, issue := range *report.Issues {
		path := normalizeDiagnosticPath(issue.Pos.Filename, cwd)
		findings = append(findings, Finding{
			Provider:   ProviderGolangCILint,
			Rule:       issue.FromLinter,
			Severity:   issue.Severity,
			Message:    issue.Text,
			Path:       path,
			Line:       issue.Pos.Line,
			Column:     issue.Pos.Column,
			ColumnUnit: CoordinateBytes,
		})
	}
	return findings, nil
}

func parseGoPosition(value, cwd string) (string, int, int) {
	last := strings.LastIndexByte(value, ':')
	if last <= 0 {
		return "", 0, 0
	}
	previous := strings.LastIndexByte(value[:last], ':')
	if previous <= 0 {
		return "", 0, 0
	}
	line, lineErr := strconv.Atoi(value[previous+1 : last])
	column, columnErr := strconv.Atoi(value[last+1:])
	if lineErr != nil || columnErr != nil || line < 1 || column < 1 {
		return "", 0, 0
	}
	return normalizeDiagnosticPath(value[:previous], cwd), line, column
}

func parseGoCompilerOutput(data []byte, cwd string) ([]Finding, bool) {
	findings := make([]Finding, 0)
	nonDiagnostic := false
	current := -1
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "# ") {
			current = -1
			continue
		}
		match := goCompilerDiagnosticPattern.FindStringSubmatch(line)
		if match == nil {
			if current >= 0 && (strings.HasPrefix(rawLine, " ") || strings.HasPrefix(rawLine, "\t")) {
				findings[current].Message += "\n" + line
				continue
			}
			nonDiagnostic = true
			continue
		}
		lineNumber, _ := strconv.Atoi(match[2])
		columnNumber, _ := strconv.Atoi(match[3])
		findings = append(findings, Finding{
			Provider:   ProviderGoVet,
			Rule:       "compiler",
			Severity:   "error",
			Message:    match[4],
			Path:       normalizeDiagnosticPath(match[1], cwd),
			Line:       lineNumber,
			Column:     columnNumber,
			ColumnUnit: CoordinateBytes,
		})
		current = len(findings) - 1
	}
	return findings, nonDiagnostic
}

func hasSiblingCompilerError(findings []Finding, targetFile string) bool {
	for _, finding := range findings {
		if finding.Rule == "compiler" && finding.Path != "" && !samePath(finding.Path, targetFile) {
			return true
		}
	}
	return false
}

func hasSiblingTypecheckIssue(findings []Finding, targetFile string) bool {
	for _, finding := range findings {
		if strings.EqualFold(finding.Rule, "typecheck") && finding.Path != "" && !samePath(finding.Path, targetFile) {
			return true
		}
	}
	return false
}

func filterFileFindings(findings []Finding, targetFile string) []Finding {
	if targetFile == "" {
		return findings
	}
	filtered := make([]Finding, 0, len(findings))
	for _, finding := range findings {
		if finding.Path == "" || samePath(finding.Path, targetFile) {
			filtered = append(filtered, finding)
		}
	}
	return filtered
}

func normalizeDiagnosticPath(path, cwd string) string {
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	return filepath.Clean(path)
}

func samePath(left, right string) bool {
	left, leftErr := filepath.Abs(left)
	right, rightErr := filepath.Abs(right)
	if leftErr != nil || rightErr != nil {
		return filepath.Clean(left) == filepath.Clean(right)
	}
	if filepath.Clean(left) == filepath.Clean(right) {
		return true
	}
	leftResolved, leftResolveErr := filepath.EvalSymlinks(left)
	rightResolved, rightResolveErr := filepath.EvalSymlinks(right)
	return leftResolveErr == nil && rightResolveErr == nil && filepath.Clean(leftResolved) == filepath.Clean(rightResolved)
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func findPathTool(name string) (string, bool) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", false
	}
	return path, true
}

func goFileIncluded(ctx context.Context, cwd string, target Target) (bool, error) {
	mode, err := goModuleMode(cwd, target.ProjectRoot)
	if err != nil {
		return false, err
	}
	executable, err := exec.LookPath("go")
	if err != nil {
		return false, errors.New("go executable was not found")
	}
	output, err := runGoTool(ctx, cwd, executable, target.ProjectRoot != "", "list", "-mod="+mode, "-json=Dir,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles", ".")
	if output.exceeded {
		return false, errors.New("go package listing exceeded the 8 MiB per-stream limit")
	}
	if err != nil {
		return false, errors.New(withToolReason("go package listing could not be started or was canceled", output))
	}
	if output.exitCode != 0 {
		return false, errors.New(withToolReason("go package listing failed", output))
	}
	decoder := json.NewDecoder(bytes.NewReader(output.stdout))
	requested := filepath.Clean(target.File)
	sawPackage := false
	for {
		var pkg goPackageFiles
		err := decoder.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, errors.New("go package listing returned invalid output")
		}
		sawPackage = true
		base := pkg.Dir
		if base == "" {
			base = cwd
		}
		for _, name := range append(append(append(append([]string{}, pkg.GoFiles...), pkg.CgoFiles...), pkg.TestGoFiles...), pkg.XTestGoFiles...) {
			candidate := normalizeDiagnosticPath(name, base)
			if samePath(candidate, requested) {
				return true, nil
			}
		}
	}
	if !sawPackage {
		return false, errors.New("go package listing was empty")
	}
	return false, nil
}

func goModuleMode(cwd, projectRoot string) (string, error) {
	if projectRoot != "" {
		module, err := findProjectFile(projectRoot, cwd, "go.mod")
		if err != nil {
			return "", fmt.Errorf("could not use Go module in project root: %w", err)
		}
		if module == "" {
			return "", errors.New("running Go lint requires go.mod in the project root or an ancestor of the saved file within it")
		}
		return moduleDownloadMode(filepath.Dir(module)), nil
	}
	for directory := cwd; ; directory = filepath.Dir(directory) {
		if info, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil && info.Mode().IsRegular() {
			return moduleDownloadMode(directory), nil
		}
		if filepath.Dir(directory) == directory {
			return "readonly", nil
		}
	}
}

func moduleDownloadMode(moduleDir string) string {
	if info, err := os.Stat(filepath.Join(moduleDir, "vendor", "modules.txt")); err == nil && info.Mode().IsRegular() {
		return "vendor"
	}
	return "readonly"
}

func commandFailure(provider string, err error, output processOutput) *ProviderFailure {
	if errors.Is(err, errLingeringProcessGroup) {
		return failure(provider, "provider left child processes running; owned processes were terminated", output)
	}
	if errors.Is(err, context.Canceled) {
		return failure(provider, "provider was canceled", output)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return failure(provider, "provider exceeded the two-minute execution deadline", output)
	}
	return failure(provider, "provider could not be started", output)
}
