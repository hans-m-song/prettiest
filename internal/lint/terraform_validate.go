package lint

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

var errTerraformDependenciesNotInitialized = errors.New("terraform validation requires initialized modules and provider plugins")

type terraformValidateOutput struct {
	FormatVersion string                        `json:"format_version"`
	Valid         *bool                         `json:"valid"`
	ErrorCount    *int                          `json:"error_count"`
	WarningCount  *int                          `json:"warning_count"`
	Diagnostics   []terraformValidateDiagnostic `json:"diagnostics"`
}

type terraformValidateDiagnostic struct {
	Severity string                    `json:"severity"`
	Summary  string                    `json:"summary"`
	Detail   string                    `json:"detail"`
	Range    *terraformDiagnosticRange `json:"range"`
}

type terraformDiagnosticRange struct {
	Filename string                   `json:"filename"`
	Start    terraformDiagnosticPoint `json:"start"`
	End      terraformDiagnosticPoint `json:"end"`
}

type terraformDiagnosticPoint struct {
	Line   int `json:"line"`
	Column int `json:"column"`
	Byte   int `json:"byte"`
}

func runTerraformValidate(ctx context.Context, cwd string, target Target) (ProviderResult, []Finding, *ProviderFailure) {
	if target.Workspace == "" || target.File != "" {
		return ProviderResult{Provider: ProviderTerraformValidate, Tool: "terraform"}, nil, &ProviderFailure{
			Provider: ProviderTerraformValidate,
			Message:  "Terraform validation requires an explicit workspace directory",
		}
	}

	entries, err := os.ReadDir(cwd)
	if err != nil {
		return failedTerraform(ProviderResult{Provider: ProviderTerraformValidate, Tool: "terraform"}, nil, err.Error())
	}
	if !slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return !entry.IsDir() && IsTerraformModuleFile(entry.Name()) }) {
		return failedTerraform(ProviderResult{Provider: ProviderTerraformValidate, Tool: "terraform"}, nil, "no Terraform configuration files were found")
	}
	executable, err := exec.LookPath("terraform")
	if err != nil {
		return ProviderResult{Provider: ProviderTerraformValidate, Tool: "terraform"}, nil, &ProviderFailure{
			Provider: ProviderTerraformValidate,
			Message:  "Terraform executable was not found in PATH",
		}
	}

	output, runErr := runToolWithEnv(ctx, cwd, executable, []string{
		"TF_CLI_ARGS=",
		"TF_CLI_ARGS_validate=",
	}, "validate", "-json")
	if output.exceeded {
		return failedResult(ProviderTerraformValidate, "terraform", output), nil,
			failure(ProviderTerraformValidate, "provider output exceeded the 8 MiB per-stream limit", output)
	}
	if runErr != nil {
		return failedResult(ProviderTerraformValidate, "terraform", output), nil,
			commandFailure(ProviderTerraformValidate, runErr, output)
	}

	parsed, findings, parseErr := parseTerraformValidateOutput(output.stdout, cwd)
	if parseErr != nil {
		if errors.Is(parseErr, errTerraformDependenciesNotInitialized) {
			return failedResult(ProviderTerraformValidate, "terraform", output), findings,
				failure(ProviderTerraformValidate, parseErr.Error(), output)
		}
		return failedResult(ProviderTerraformValidate, "terraform", output), nil,
			failure(ProviderTerraformValidate, parseErr.Error(), output)
	}
	if output.exitCode != 0 && output.exitCode != 1 {
		return failedResult(ProviderTerraformValidate, "terraform", output), findings,
			failure(ProviderTerraformValidate, "Terraform exited without a complete validation result", output)
	}
	if (*parsed.Valid && output.exitCode != 0) || (!*parsed.Valid && output.exitCode != 1) {
		return failedResult(ProviderTerraformValidate, "terraform", output), findings,
			failure(ProviderTerraformValidate, "Terraform validation result did not match its exit status", output)
	}

	return completedResult(ProviderTerraformValidate, "terraform", output), findings, nil
}

func parseTerraformValidateOutput(data []byte, cwd string) (*terraformValidateOutput, []Finding, error) {
	var output terraformValidateOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, nil, errors.New("terraform returned invalid validation JSON")
	}
	if !supportedTerraformValidateVersion(output.FormatVersion) {
		return nil, nil, errors.New("terraform returned an unsupported validation JSON format version")
	}
	if output.Valid == nil || output.ErrorCount == nil || output.WarningCount == nil || output.Diagnostics == nil {
		return nil, nil, errors.New("terraform returned an incomplete validation JSON result")
	}
	if *output.ErrorCount < 0 || *output.WarningCount < 0 {
		return nil, nil, errors.New("terraform returned invalid diagnostic counts")
	}

	findings := make([]Finding, 0, len(output.Diagnostics))
	errorCount, warningCount := 0, 0
	dependenciesNotInitialized := false
	for _, diagnostic := range output.Diagnostics {
		severity := strings.TrimSpace(diagnostic.Severity)
		if severity == "" {
			return nil, nil, errors.New("terraform returned a diagnostic without a severity")
		}
		if severity != "error" && severity != "warning" {
			// Terraform may add severities in a compatible minor format version.
			continue
		}
		if strings.TrimSpace(diagnostic.Summary) == "" {
			return nil, nil, errors.New("terraform returned a diagnostic without a summary")
		}
		if severity == "error" {
			errorCount++
		} else {
			warningCount++
		}

		message := strings.TrimSpace(diagnostic.Summary)
		if detail := strings.TrimSpace(diagnostic.Detail); detail != "" {
			message += "\n\n" + detail
		}
		dependenciesNotInitialized = dependenciesNotInitialized || (severity == "error" && terraformDependencyDiagnostic(diagnostic.Summary))
		finding := Finding{
			Provider: ProviderTerraformValidate,
			Severity: severity,
			Message:  message,
		}
		if diagnostic.Range != nil {
			if err := validateTerraformDiagnosticRange(*diagnostic.Range); err != nil {
				return nil, nil, err
			}
			finding.Path = normalizeDiagnosticPath(diagnostic.Range.Filename, cwd)
			// Terraform columns count Unicode characters. Keep line-level ranges
			// until Finding can represent that coordinate unit without conversion.
			finding.Line = diagnostic.Range.Start.Line
			finding.EndLine = diagnostic.Range.End.Line
		}
		findings = append(findings, finding)
	}

	if errorCount != *output.ErrorCount || warningCount != *output.WarningCount {
		return nil, nil, errors.New("terraform validation diagnostic counts did not match its report")
	}
	if *output.Valid != (errorCount == 0) {
		return nil, nil, errors.New("terraform validation validity did not match its error count")
	}
	if dependenciesNotInitialized {
		return &output, findings, errTerraformDependenciesNotInitialized
	}
	return &output, findings, nil
}

func supportedTerraformValidateVersion(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, digit := range part {
			if digit < '0' || digit > '9' {
				return false
			}
		}
	}
	major, majorErr := strconv.Atoi(parts[0])
	minor, minorErr := strconv.Atoi(parts[1])
	return majorErr == nil && minorErr == nil && major == 1 && minor >= 0
}

func validateTerraformDiagnosticRange(value terraformDiagnosticRange) error {
	if value.Filename == "" {
		return errors.New("terraform returned an invalid diagnostic filename")
	}
	start, end := value.Start, value.End
	if start.Line < 1 || end.Line < start.Line || start.Column < 1 || end.Column < 1 || start.Byte < 0 || end.Byte < start.Byte || (start.Line == end.Line && end.Column < start.Column) {
		return errors.New("terraform returned an invalid diagnostic range")
	}
	return nil
}

func terraformDependencyDiagnostic(summary string) bool {
	value := strings.ToLower(strings.TrimSpace(summary))
	for _, marker := range []string{
		"module not installed",
		"module source has changed",
		"module version requirements have changed",
		"missing required provider",
		"failed to load plugin schemas",
		"required plugins are not installed",
		"provider plugins are not installed",
		"failed to query available provider packages",
		"could not retrieve the list of available versions for provider",
	} {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}
