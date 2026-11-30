package lint

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	lintTimeout    = 2 * time.Minute
	maxOutputBytes = 8 << 20
)

var errLingeringProcessGroup = errors.New("provider left child processes running")

var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
var eslintVersionPattern = regexp.MustCompile(`(?i)^eslint:\s+[0-9]+\.[0-9]+(?:\.[0-9]+)?$`)

type cappedBuffer struct {
	data     bytes.Buffer
	exceeded bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	remaining := maxOutputBytes - b.data.Len()
	if remaining <= 0 {
		b.exceeded = true
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = b.data.Write(p[:remaining])
		b.exceeded = true
		return len(p), nil
	}
	_, _ = b.data.Write(p)
	return len(p), nil
}

type processOutput struct {
	stdout      []byte
	stderr      []byte
	exitCode    int
	hasExitCode bool
	exceeded    bool
}

func runTool(ctx context.Context, cwd, executable string, args ...string) (processOutput, error) {
	return runToolWithEnv(ctx, cwd, executable, nil, args...)
}

func runGoTool(ctx context.Context, cwd, executable string, bounded bool, args ...string) (processOutput, error) {
	env := []string{
		"GOWORK=off",
		"GOTOOLCHAIN=local",
		"GOFLAGS=",
		"GOPROXY=off",
		"GONOPROXY=none",
		"GOSUMDB=off",
	}
	if bounded {
		// Pin module mode and avoid per-user Go flags or ancestor VCS discovery.
		env = append(env, "GOENV=off", "GO111MODULE=on", "GOFLAGS=-buildvcs=false")
	}
	return runToolWithEnv(ctx, cwd, executable, env, args...)
}

func runToolWithEnv(ctx context.Context, cwd, executable string, overrides []string, args ...string) (processOutput, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = cwd
	if len(overrides) > 0 {
		cmd.Env = append(cmd.Environ(), overrides...)
	}
	cmd.WaitDelay = time.Second
	configureProcess(cmd)
	var stdout, stderr cappedBuffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	result := processOutput{
		stdout:   stdout.data.Bytes(),
		stderr:   stderr.data.Bytes(),
		exceeded: stdout.exceeded || stderr.exceeded,
	}
	if cmd.ProcessState != nil {
		result.exitCode = cmd.ProcessState.ExitCode()
		result.hasExitCode = true
	}
	lingering, cleanupErr := cleanupProcess(cmd)
	if cleanupErr != nil || lingering || errors.Is(err, exec.ErrWaitDelay) {
		return result, errLingeringProcessGroup
	}
	if err == nil {
		result.hasExitCode = true
		return result, nil
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		result.exitCode = exitErr.ExitCode()
		result.hasExitCode = true
		return result, nil
	}
	return result, err
}

func failure(provider, message string, output processOutput) *ProviderFailure {
	result := &ProviderFailure{Provider: provider, Message: withToolReason(message, output)}
	if output.hasExitCode {
		code := output.exitCode
		result.ExitCode = &code
	}
	return result
}

func withToolReason(message string, output processOutput) string {
	if reason := usefulToolReason(output); reason != "" && !strings.Contains(message, reason) {
		message += ": " + reason
	}
	return message
}

// usefulToolReason extracts a short reason from known tool-error formats. It
// deliberately ignores arbitrary output so diagnostic source excerpts and
// unrelated project text are never copied into provider failures.
func usefulToolReason(output processOutput) string {
	for _, data := range [][]byte{output.stderr, output.stdout} {
		for _, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(ansiEscapePattern.ReplaceAllString(rawLine, ""))
			if line == "" {
				continue
			}
			if reason := knownToolReason(line); reason != "" {
				return limitReason(reason, 240)
			}
		}
	}
	return ""
}

func knownToolReason(line string) string {
	if match := goCompilerDiagnosticPattern.FindStringSubmatch(line); match != nil {
		return match[4]
	}
	if match := tsLocationPattern.FindStringSubmatch(line); match != nil && strings.HasPrefix(strings.ToLower(filepath.Base(strings.Split(match[1], "(")[0])), "tsconfig") {
		return match[6]
	}
	if match := tsLinePattern.FindStringSubmatch(line); match != nil && strings.HasPrefix(strings.ToLower(filepath.Base(strings.Split(match[1], "(")[0])), "tsconfig") {
		return match[5]
	}
	if match := tsPlainPattern.FindStringSubmatch(line); match != nil && match[1] == "" {
		return match[4]
	}
	lower := strings.ToLower(line)
	if strings.HasPrefix(lower, "eslint couldn't") || strings.HasPrefix(lower, "eslint could not") || (strings.HasPrefix(lower, "eslint:") && !eslintVersionPattern.MatchString(line)) {
		return line
	}
	if strings.HasPrefix(line, "Error:") || strings.HasPrefix(line, "TypeError:") || strings.HasPrefix(line, "ReferenceError:") {
		return line
	}
	if strings.HasPrefix(line, "go: ") || strings.HasPrefix(line, "pattern ") || strings.HasPrefix(line, "package ") {
		return line
	}
	return ""
}

func limitReason(value string, maxBytes int) string {
	var result strings.Builder
	for _, character := range value {
		if result.Len()+len(string(character)) > maxBytes {
			break
		}
		result.WriteRune(character)
	}
	return result.String()
}

func failedResult(provider, tool string, output processOutput) ProviderResult {
	return ProviderResult{
		Provider:  provider,
		Tool:      tool,
		Completed: false,
		ExitCode:  output.exitCode,
	}
}

func completedResult(provider, tool string, output processOutput) ProviderResult {
	return ProviderResult{
		Provider:  provider,
		Tool:      tool,
		Completed: true,
		ExitCode:  output.exitCode,
	}
}
