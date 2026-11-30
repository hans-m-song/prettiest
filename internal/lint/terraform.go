package lint

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"

	"prettiest/internal/files"
)

const (
	maxTerraformFiles     = 2048
	maxTerraformBytes     = 64 << 20
	maxTerraformFindings  = 4096
	terraformFindingLimit = "Terraform lint exceeded the 4096-finding limit"
)

// IsTerraformModuleFile reports a visible Terraform module configuration
// filename. Variable-value files and hidden/editor temporary files are not
// module configuration inputs.
func IsTerraformModuleFile(name string) bool {
	name = filepath.Base(name)
	if name == "" || strings.HasPrefix(name, ".") || isTerraformEditorTemporary(name) {
		return false
	}
	return strings.HasSuffix(name, ".tf") || strings.HasSuffix(name, ".tf.json")
}

func runTerraform(ctx context.Context, _ string, target Target) (ProviderResult, []Finding, *ProviderFailure) {
	result := ProviderResult{Provider: ProviderTerraform, Tool: "hcl/v2"}
	paths, err := terraformInputPaths(target)
	if err != nil {
		return failedTerraform(result, nil, err.Error())
	}
	if len(paths) == 0 {
		return failedTerraform(result, nil, "no Terraform configuration files were found")
	}

	findings := make([]Finding, 0)
	type declaration struct{ kind, name string }
	declarations := make(map[declaration]string)
	remainingBytes := maxTerraformBytes
	incomplete := ""
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			incomplete = "Terraform lint was canceled"
			break
		}
		snapshot, readErr := files.Read(ctx, path, remainingBytes)
		if readErr != nil {
			incomplete = fmt.Sprintf("could not read Terraform input %s: %v", path, readErr)
			break
		}
		source := []byte(snapshot.Source())
		positions := terraformPositions{source: source, starts: make(map[int]int)}
		remainingBytes -= len(source)
		file, parseDiagnostics := parseTerraformConfig(source, path)
		var capped bool
		findings, capped = appendTerraformDiagnostics(findings, path, positions, parseDiagnostics)
		if capped {
			incomplete = terraformFindingLimit
			break
		}
		if file == nil || !IsTerraformModuleFile(path) {
			continue
		}
		content, _, bodyDiagnostics := file.Body.PartialContent(terraformDeclarationSchema)
		findings, capped = appendTerraformDiagnostics(findings, path, positions, bodyDiagnostics)
		if capped {
			incomplete = terraformFindingLimit
			break
		}
		if content == nil || isTerraformOverrideFile(path) {
			continue
		}
		for _, block := range content.Blocks {
			if len(block.Labels) != 1 || len(block.LabelRanges) != 1 {
				continue
			}
			name := block.Labels[0]
			key := declaration{block.Type, name}
			if previous, exists := declarations[key]; exists {
				r := block.LabelRanges[0]
				finding := Finding{
					Provider:   ProviderTerraform,
					Rule:       "terraform/duplicate-" + block.Type,
					Severity:   "error",
					Message:    fmt.Sprintf("%s %q is declared more than once in this module; first declaration is in %s", block.Type, name, previous),
					Path:       path,
					Line:       r.Start.Line,
					Column:     positions.column(r.Start),
					EndLine:    r.End.Line,
					EndColumn:  positions.column(r.End),
					ColumnUnit: CoordinateBytes,
				}
				var added bool
				findings, added = appendTerraformFinding(findings, finding)
				if !added {
					incomplete = terraformFindingLimit
					break
				}
				continue
			}
			declarations[key] = path
		}
		if incomplete != "" {
			break
		}
	}

	if incomplete == "" && ctx.Err() != nil {
		incomplete = "Terraform lint was canceled"
	}
	result.Findings = len(findings)
	if incomplete != "" {
		result.Completed = false
		return result, findings, &ProviderFailure{Provider: ProviderTerraform, Message: incomplete}
	}
	result.Completed = true
	return result, findings, nil
}

func terraformInputPaths(target Target) ([]string, error) {
	if target.File != "" {
		path := target.File
		if !IsTerraformModuleFile(path) && !isTerraformVariableFile(path) {
			return nil, fmt.Errorf("unsupported Terraform input file %q", filepath.Base(path))
		}
		return []string{path}, nil
	}

	workspace := target.Workspace
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return nil, fmt.Errorf("scan Terraform workspace: %w", err)
	}
	paths := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() || !IsTerraformModuleFile(entry.Name()) {
			continue
		}
		paths = append(paths, filepath.Join(workspace, entry.Name()))
		if len(paths) > maxTerraformFiles {
			return nil, fmt.Errorf("terraform workspace exceeded the %d-file limit", maxTerraformFiles)
		}
	}
	return paths, nil
}

func isTerraformVariableFile(path string) bool {
	name := filepath.Base(path)
	return strings.HasSuffix(name, ".tfvars") || strings.HasSuffix(name, ".tfvars.json")
}

func isTerraformEditorTemporary(name string) bool {
	return strings.HasSuffix(name, "~") ||
		strings.HasPrefix(name, "#") && strings.HasSuffix(name, "#") ||
		strings.HasSuffix(name, ".swp") || strings.HasSuffix(name, ".swo") ||
		strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, ".bak")
}

func parseTerraformConfig(source []byte, path string) (*hcl.File, hcl.Diagnostics) {
	if strings.HasSuffix(path, ".json") {
		return hcljson.Parse(source, path)
	}
	return hclsyntax.ParseConfig(source, path, hcl.Pos{Line: 1, Column: 1})
}

func appendTerraformDiagnostics(findings []Finding, path string, positions terraformPositions, diagnostics hcl.Diagnostics) ([]Finding, bool) {
	var capped bool
	for _, diagnostic := range diagnostics {
		severity := "warning"
		if diagnostic.Severity == hcl.DiagError {
			severity = "error"
		}
		message := diagnostic.Summary
		if diagnostic.Detail != "" {
			message += ": " + diagnostic.Detail
		}
		finding := Finding{
			Provider:   ProviderTerraform,
			Rule:       "hcl/syntax",
			Severity:   severity,
			Message:    message,
			Path:       path,
			ColumnUnit: CoordinateBytes,
		}
		if diagnostic.Subject != nil {
			finding.Line = diagnostic.Subject.Start.Line
			finding.Column = positions.column(diagnostic.Subject.Start)
			finding.EndLine = diagnostic.Subject.End.Line
			finding.EndColumn = positions.column(diagnostic.Subject.End)
		}
		var added bool
		findings, added = appendTerraformFinding(findings, finding)
		if !added {
			capped = true
			break
		}
	}
	return findings, capped
}

func appendTerraformFinding(findings []Finding, finding Finding) ([]Finding, bool) {
	if len(findings) >= maxTerraformFindings {
		return findings, false
	}
	return append(findings, finding), true
}

// HCL counts grapheme clusters. Index only lines that actually produce findings.
type terraformPositions struct {
	source []byte
	starts map[int]int
}

func (p terraformPositions) column(pos hcl.Pos) int {
	if pos.Byte < 0 || pos.Byte > len(p.source) {
		return 0
	}
	start, ok := p.starts[pos.Line]
	if !ok {
		start = bytes.LastIndexByte(p.source[:pos.Byte], '\n') + 1
		p.starts[pos.Line] = start
	}
	return pos.Byte - start + 1
}

func isTerraformOverrideFile(path string) bool {
	name := filepath.Base(path)
	return name == "override.tf" || name == "override.tf.json" ||
		strings.HasSuffix(name, "_override.tf") || strings.HasSuffix(name, "_override.tf.json")
}

func failedTerraform(result ProviderResult, findings []Finding, message string) (ProviderResult, []Finding, *ProviderFailure) {
	result.Completed = false
	result.Findings = len(findings)
	return result, findings, &ProviderFailure{Provider: ProviderTerraform, Message: message}
}

var terraformDeclarationSchema = &hcl.BodySchema{
	Blocks: []hcl.BlockHeaderSchema{{Type: "variable", LabelNames: []string{"name"}}, {Type: "output", LabelNames: []string{"name"}}},
}
