package lint

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type eslintFileResult struct {
	FilePath string          `json:"filePath"`
	Messages []eslintMessage `json:"messages"`
}

type eslintMessage struct {
	RuleID    string `json:"ruleId"`
	Severity  int    `json:"severity"`
	Message   string `json:"message"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"endLine"`
	EndColumn int    `json:"endColumn"`
}

var (
	tsLocationPattern = regexp.MustCompile(`^(.*)\(([0-9]+),([0-9]+)\): (error|warning) TS([0-9]+): ?(.*)$`)
	tsLinePattern     = regexp.MustCompile(`^(.*)\(([0-9]+)\): (error|warning) TS([0-9]+): ?(.*)$`)
	tsPlainPattern    = regexp.MustCompile(`^(?:(.*?): )?(error|warning) TS([0-9]+): ?(.*)$`)
	tsVersionPattern  = regexp.MustCompile(`(?m)(?:^|\s)(?:Version\s+)?([0-9]+)\.([0-9]+)\.[0-9]+(?:[-+][^\s]+)?(?:\s|$)`)
)

func runESLint(ctx context.Context, target Target) (ProviderResult, []Finding, *ProviderFailure) {
	args := []string{"--format", "json", "--no-color"}
	var root, toolRoot, boundary string
	var env []string
	if target.ProjectRoot != "" {
		toolRoot, boundary = filepath.Dir(target.File), target.ProjectRoot
		config, err := findProjectFile(boundary, toolRoot,
			"eslint.config.js", "eslint.config.mjs", "eslint.config.cjs",
			"eslint.config.ts", "eslint.config.mts", "eslint.config.cts")
		if config == "" || err != nil {
			message := "ESLint requires a flat config in the project root or an ancestor of the saved file within it"
			if err != nil {
				message += ": " + err.Error()
			}
			return ProviderResult{Provider: ProviderESLint}, nil, &ProviderFailure{Provider: ProviderESLint, Message: message}
		}
		// With an explicit config, ESLint evaluates its patterns relative to cwd.
		root = filepath.Dir(config)
		args = append(args, "--no-config-lookup", "--config", config)
		env = []string{"ESLINT_USE_FLAT_CONFIG=true"}
	} else {
		root, boundary = eslintRoot(target)
		toolRoot = root
	}
	executable, ok := findNodeTool(toolRoot, boundary, "eslint", target.ProjectRoot != "")
	if !ok {
		return ProviderResult{Provider: ProviderESLint}, nil, &ProviderFailure{
			Provider: ProviderESLint,
			Message:  "ESLint executable was not found in project node_modules/.bin or PATH",
		}
	}
	tool := filepath.Base(executable)
	if target.Workspace != "" {
		args = append(args, target.Workspace)
	} else {
		args = append(args, target.File)
	}

	output, runErr := runToolWithEnv(ctx, root, executable, env, args...)
	if output.exceeded {
		return failedResult(ProviderESLint, tool, output), nil, failure(ProviderESLint, "provider output exceeded the 8 MiB per-stream limit", output)
	}
	if runErr != nil {
		return failedResult(ProviderESLint, tool, output), nil, commandFailure(ProviderESLint, runErr, output)
	}

	findings, reported, ignored, parseErr := parseESLintOutput(output.stdout, root)
	if parseErr != nil {
		return failedResult(ProviderESLint, tool, output), nil, failure(ProviderESLint, "provider returned unrecognized diagnostic output", output)
	}
	if target.File != "" && !containsPath(reported, target.File) {
		return failedResult(ProviderESLint, tool, output), findings, failure(ProviderESLint, "ESLint did not analyze the requested file; it may be ignored or unsupported", output)
	}
	if target.File != "" && ignored {
		return failedResult(ProviderESLint, tool, output), findings, failure(ProviderESLint, "ESLint ignored the requested file", output)
	}
	if output.exitCode != 0 && (output.exitCode != 1 || len(findings) == 0) {
		return failedResult(ProviderESLint, tool, output), findings, failure(ProviderESLint, "provider exited without a complete diagnostic report", output)
	}
	result := completedResult(ProviderESLint, tool, output)
	return result, findings, nil
}

func parseESLintOutput(data []byte, cwd string) ([]Finding, []string, bool, error) {
	var files []eslintFileResult
	if err := json.Unmarshal(data, &files); err != nil || files == nil {
		return nil, nil, false, errors.New("invalid ESLint output")
	}
	findings := make([]Finding, 0)
	reported := make([]string, 0, len(files))
	ignored := false
	for _, file := range files {
		path := normalizeDiagnosticPath(file.FilePath, cwd)
		reported = append(reported, path)
		for _, message := range file.Messages {
			text := strings.TrimSpace(message.Message)
			if text == "" {
				text = "ESLint reported a diagnostic without a message"
			}
			if message.RuleID == "" && message.Severity == 1 && message.Line == 0 && message.Column == 0 && strings.HasPrefix(strings.ToLower(text), "file ignored") {
				ignored = true
			}
			findings = append(findings, Finding{
				Provider:   ProviderESLint,
				Rule:       message.RuleID,
				Severity:   eslintSeverity(message.Severity),
				Message:    text,
				Path:       path,
				Line:       message.Line,
				Column:     message.Column,
				EndLine:    message.EndLine,
				EndColumn:  message.EndColumn,
				ColumnUnit: CoordinateUTF16,
			})
		}
	}
	return findings, reported, ignored, nil
}

func eslintSeverity(severity int) string {
	switch severity {
	case 1:
		return "warning"
	case 2:
		return "error"
	default:
		return ""
	}
}

func runTSGo(ctx context.Context, target Target) (result ProviderResult, findings []Finding, providerFailure *ProviderFailure) {
	configPath, err := findTSConfig(target)
	if err != nil || configPath == "" {
		message := "TypeScript lint requires tsconfig.json in the explicit workspace or an ancestor of the saved file"
		if target.ProjectRoot != "" {
			message = "TypeScript lint requires tsconfig.json in the project root or an ancestor of the saved file within it"
		}
		if err != nil {
			message += ": " + err.Error()
		}
		return ProviderResult{Provider: ProviderTSGo}, nil, &ProviderFailure{
			Provider: ProviderTSGo,
			Message:  message,
		}
	}

	configRoot := filepath.Dir(configPath)
	toolRoot, boundary := configRoot, configRoot
	if target.ProjectRoot != "" {
		toolRoot, boundary = filepath.Dir(target.File), target.ProjectRoot
	} else if target.File != "" {
		boundary = repositoryBoundary(filepath.Dir(target.File))
	}
	executable, tool, ok := findTSCompiler(ctx, configRoot, toolRoot, boundary, target.ProjectRoot != "")
	if !ok {
		return ProviderResult{Provider: ProviderTSGo}, nil, &ProviderFailure{
			Provider: ProviderTSGo,
			Message:  "native TypeScript compiler was not found (expected tsgo or TypeScript 7+ tsc in project node_modules/.bin or PATH)",
		}
	}
	tempDir, err := os.MkdirTemp("", "prettiest-tsgo-")
	if err != nil {
		return ProviderResult{Provider: ProviderTSGo, Tool: tool}, nil, &ProviderFailure{
			Provider: ProviderTSGo,
			Message:  "could not create a temporary TypeScript build-info directory",
		}
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			result.Completed = false
			if providerFailure == nil {
				providerFailure = &ProviderFailure{Provider: ProviderTSGo, Message: "temporary TypeScript build-info directory could not be removed"}
			} else {
				providerFailure.Message += "; temporary TypeScript build-info directory could not be removed"
			}
		}
	}()
	var projectFiles []string
	var projectOutput processOutput
	var projectErr error
	if target.File != "" {
		projectFiles, projectOutput, projectErr = tsProjectFiles(ctx, configRoot, executable, configPath, filepath.Join(tempDir, "listing.tsbuildinfo"))
	} else {
		projectFiles, projectOutput, projectErr = tsConfigFiles(ctx, configRoot, executable, configPath)
	}
	if projectErr != nil {
		return failedResult(ProviderTSGo, tool, projectOutput), nil, failure(ProviderTSGo, projectErr.Error(), projectOutput)
	}
	if target.File != "" && !containsPath(projectFiles, target.File) {
		return ProviderResult{Provider: ProviderTSGo, Tool: tool}, nil, &ProviderFailure{
			Provider: ProviderTSGo,
			Message:  "requested file is not part of the selected TypeScript project",
		}
	}
	if target.Workspace != "" && len(projectFiles) == 0 {
		return ProviderResult{Provider: ProviderTSGo, Tool: tool}, nil, &ProviderFailure{
			Provider: ProviderTSGo,
			Message:  "TypeScript workspace has no root files; solution-only project references are not supported",
		}
	}
	buildInfoPath := filepath.Join(tempDir, "analysis.tsbuildinfo")
	args := []string{
		"--noEmit",
		"--incremental",
		"--noCheck",
		"false",
		"--tsBuildInfoFile",
		buildInfoPath,
		"--pretty",
		"false",
		"--locale",
		"en",
		"--project",
		configPath,
	}
	output, runErr := runTool(ctx, configRoot, executable, args...)
	if output.exceeded {
		return failedResult(ProviderTSGo, tool, output), nil, failure(ProviderTSGo, "provider output exceeded the 8 MiB per-stream limit", output)
	}
	if runErr != nil {
		return failedResult(ProviderTSGo, tool, output), nil, commandFailure(ProviderTSGo, runErr, output)
	}

	allFindings, unrecognizedOutput := parseTSGoOutput(output.stdout, output.stderr, configRoot)
	if unrecognizedOutput {
		return failedResult(ProviderTSGo, tool, output), filterTSFileFindings(allFindings, target.File, configPath), failure(ProviderTSGo, "native TypeScript compiler returned unrecognized output", output)
	}
	if output.exitCode != 0 && ((output.exitCode != 1 && output.exitCode != 2) || len(allFindings) == 0) {
		return failedResult(ProviderTSGo, tool, output), filterTSFileFindings(allFindings, target.File, configPath), failure(ProviderTSGo, "native TypeScript compiler exited without a complete diagnostic report", output)
	}
	for _, finding := range allFindings {
		if finding.Path == "" || samePath(finding.Path, configPath) {
			return failedResult(ProviderTSGo, tool, output), filterTSFileFindings(allFindings, target.File, configPath), failure(ProviderTSGo, "native TypeScript compiler could not use the project configuration", output)
		}
	}
	result = completedResult(ProviderTSGo, tool, output)
	return result, filterTSFileFindings(allFindings, target.File, configPath), nil
}

func findTSConfig(target Target) (string, error) {
	if target.ProjectRoot != "" {
		return findProjectFile(target.ProjectRoot, filepath.Dir(target.File), "tsconfig.json")
	}
	if target.Workspace != "" {
		candidate := filepath.Join(target.Workspace, "tsconfig.json")
		info, err := os.Stat(candidate)
		if err != nil || !info.Mode().IsRegular() {
			return "", nil
		}
		configPath, err := filepath.Abs(candidate)
		if err != nil || !pathWithin(target.Workspace, configPath) {
			return "", nil
		}
		return configPath, nil
	}

	start := filepath.Dir(target.File)
	boundary := repositoryBoundary(start)
	for directory := start; ; directory = filepath.Dir(directory) {
		candidate := filepath.Join(directory, "tsconfig.json")
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() {
			configPath, err := filepath.Abs(candidate)
			if err == nil && pathWithin(boundary, configPath) {
				return configPath, nil
			}
		}
		if directory == boundary {
			return "", nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", nil
		}
	}
}

func tsProjectFiles(ctx context.Context, cwd, executable, configPath, buildInfoPath string) ([]string, processOutput, error) {
	args := []string{
		"--noEmit",
		"--incremental",
		"--tsBuildInfoFile",
		buildInfoPath,
		"--listFilesOnly",
		"--pretty",
		"false",
		"--locale",
		"en",
		"--project",
		configPath,
	}
	output, err := runTool(ctx, cwd, executable, args...)
	if output.exceeded {
		return nil, output, errors.New("TypeScript project file listing exceeded the 8 MiB output limit")
	}
	if err != nil {
		return nil, output, errors.New(withToolReason("TypeScript project file listing could not complete", output))
	}
	if output.exitCode != 0 {
		return nil, output, errors.New(withToolReason("TypeScript project file listing failed", output))
	}
	files := make([]string, 0)
	for _, line := range strings.Split(string(output.stdout), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, normalizeDiagnosticPath(line, cwd))
		}
	}
	return files, output, nil
}

func tsConfigFiles(ctx context.Context, cwd, executable, configPath string) ([]string, processOutput, error) {
	output, err := runTool(ctx, cwd, executable, "--showConfig", "--project", configPath)
	if output.exceeded {
		return nil, output, errors.New("TypeScript configuration output exceeded the 8 MiB output limit")
	}
	if err != nil {
		return nil, output, errors.New(withToolReason("TypeScript configuration could not be inspected", output))
	}
	if output.exitCode != 0 {
		return nil, output, errors.New(withToolReason("TypeScript configuration inspection failed", output))
	}
	var config struct {
		Files []string `json:"files"`
	}
	if err := json.Unmarshal(output.stdout, &config); err != nil {
		return nil, output, errors.New(withToolReason("TypeScript configuration returned unrecognized output", output))
	}
	files := make([]string, 0, len(config.Files))
	for _, file := range config.Files {
		files = append(files, normalizeDiagnosticPath(file, cwd))
	}
	return files, output, nil
}

func containsPath(paths []string, target string) bool {
	for _, path := range paths {
		if samePath(path, target) {
			return true
		}
	}
	return false
}

func eslintRoot(target Target) (cwd, boundary string) {
	if target.Workspace != "" {
		return target.Workspace, target.Workspace
	}
	start := filepath.Dir(target.File)
	boundary = repositoryBoundary(start)
	cwd = nearestPackageRoot(start, boundary)
	if target.Language == LanguageTypeScript {
		if config, _ := findTSConfig(target); config != "" {
			cwd = filepath.Dir(config)
		}
	}
	return cwd, boundary
}

func nearestPackageRoot(start, boundary string) string {
	for directory := start; ; directory = filepath.Dir(directory) {
		if info, err := os.Stat(filepath.Join(directory, "package.json")); err == nil && info.Mode().IsRegular() {
			return directory
		}
		if directory == boundary {
			return boundary
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return boundary
		}
	}
}

func repositoryBoundary(start string) string {
	for directory := start; ; directory = filepath.Dir(directory) {
		if _, err := os.Lstat(filepath.Join(directory, ".git")); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
	}
	for directory := start; ; directory = filepath.Dir(directory) {
		for _, marker := range []string{"package.json", "tsconfig.json"} {
			if info, err := os.Stat(filepath.Join(directory, marker)); err == nil && info.Mode().IsRegular() {
				return directory
			}
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return start
		}
	}
}

func filterTSFileFindings(findings []Finding, file, configPath string) []Finding {
	if file == "" {
		return findings
	}
	filtered := make([]Finding, 0, len(findings))
	for _, finding := range findings {
		if finding.Path == "" || samePath(finding.Path, file) || samePath(finding.Path, configPath) {
			filtered = append(filtered, finding)
		}
	}
	return filtered
}

func parseTSGoOutput(stdout, stderr []byte, cwd string) ([]Finding, bool) {
	text := strings.TrimSpace(string(stdout))
	if text != "" && len(stderr) != 0 {
		text += "\n"
	}
	text += strings.TrimSpace(string(stderr))
	if text == "" {
		return []Finding{}, false
	}

	findings := make([]Finding, 0)
	unrecognized := false
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "Found ") {
			continue
		}
		if finding, ok := parseTSLine(line, cwd); ok {
			findings = append(findings, finding)
			continue
		}
		if len(findings) > 0 && (strings.HasPrefix(rawLine, " ") || strings.HasPrefix(rawLine, "\t")) {
			last := &findings[len(findings)-1]
			last.Message += "\n" + line
		} else {
			unrecognized = true
		}
	}
	return findings, unrecognized
}

func parseTSLine(line, cwd string) (Finding, bool) {
	if match := tsLocationPattern.FindStringSubmatch(line); match != nil {
		return tsFinding(match[1], match[4], match[5], match[6], match[2], match[3], cwd), true
	}
	if match := tsLinePattern.FindStringSubmatch(line); match != nil {
		return tsFinding(match[1], match[3], match[4], match[5], match[2], "", cwd), true
	}
	if match := tsPlainPattern.FindStringSubmatch(line); match != nil {
		return tsFinding(match[1], match[2], match[3], match[4], "", "", cwd), true
	}
	return Finding{}, false
}

func tsFinding(path, severity, rule, message, line, column, cwd string) Finding {
	lineNumber, _ := strconv.Atoi(line)
	columnNumber, _ := strconv.Atoi(column)
	return Finding{
		Provider:   ProviderTSGo,
		Rule:       "TS" + rule,
		Severity:   severity,
		Message:    message,
		Path:       normalizeDiagnosticPath(path, cwd),
		Line:       lineNumber,
		Column:     columnNumber,
		ColumnUnit: CoordinateUTF16,
	}
}

func findTSCompiler(ctx context.Context, cwd, toolRoot, boundary string, checkSymlinks bool) (executable, tool string, ok bool) {
	localTSGo := nodeProjectToolCandidates(toolRoot, boundary, "tsgo", checkSymlinks)
	for _, candidate := range localTSGo {
		return candidate, "tsgo", true
	}
	if candidate, ok := findNativeTSCompiler(ctx, cwd, nodeProjectToolCandidates(toolRoot, boundary, "tsc", checkSymlinks)); ok {
		return candidate, "tsc", true
	}
	pathTSGo := nodePathToolCandidates("tsgo")
	for _, candidate := range pathTSGo {
		return candidate, "tsgo", true
	}
	if candidate, ok := findNativeTSCompiler(ctx, cwd, nodePathToolCandidates("tsc")); ok {
		return candidate, "tsc", true
	}
	return "", "", false
}

func findNativeTSCompiler(ctx context.Context, root string, candidates []string) (string, bool) {
	for _, candidate := range candidates {
		versionCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		output, err := runTool(versionCtx, root, candidate, "--version")
		cancel()
		if err != nil || output.exceeded || output.exitCode != 0 {
			continue
		}
		version := tsVersionPattern.FindSubmatch(output.stdout)
		if len(version) != 3 {
			continue
		}
		major, _ := strconv.Atoi(string(version[1]))
		if major >= 7 {
			return candidate, true
		}
	}
	return "", false
}

func findNodeTool(root, boundary, name string, checkSymlinks bool) (string, bool) {
	candidates := nodeToolCandidates(root, boundary, name, checkSymlinks)
	if len(candidates) == 0 {
		return "", false
	}
	return candidates[0], true
}

func nodeToolCandidates(root, boundary, name string, checkSymlinks bool) []string {
	candidates := nodeProjectToolCandidates(root, boundary, name, checkSymlinks)
	for _, candidate := range nodePathToolCandidates(name) {
		if !containsPath(candidates, candidate) {
			candidates = append(candidates, candidate)
		}
	}
	return candidates
}

func nodeProjectToolCandidates(root, boundary, name string, checkSymlinks bool) []string {
	seen := make(map[string]struct{})
	candidates := make([]string, 0)
	for directory := root; ; directory = filepath.Dir(directory) {
		candidate := filepath.Join(directory, "node_modules", ".bin", name)
		checked := candidate
		if checkSymlinks {
			checked, _ = resolveProjectPath(boundary, candidate)
		}
		if checked != "" && executableFile(checked) {
			absolute, err := filepath.Abs(candidate)
			if err == nil {
				if _, found := seen[absolute]; !found {
					seen[absolute] = struct{}{}
					candidates = append(candidates, absolute)
				}
			}
		}
		if directory == boundary {
			break
		}
		parent := filepath.Dir(directory)
		if parent == directory || !pathWithin(boundary, parent) {
			break
		}
	}
	return candidates
}

func nodePathToolCandidates(name string) []string {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	return []string{absolute}
}

func executableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}
