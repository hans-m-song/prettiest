package format

import (
	"context"
	"fmt"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"

	"prettiest/internal/parse"
)

const maxTerraformDiagnostics = 256

func formatTerraform(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting Terraform source requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("formatting Terraform source exceeds the 64 MiB source limit")
	}

	file, hclDiagnostics := hclwrite.ParseConfig([]byte(source), "source.tf", hcl.InitialPos)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	diagnostics, err := terraformDiagnostics(ctx, source, hclDiagnostics)
	if err != nil {
		return nil, err
	}
	if len(diagnostics) > 0 {
		return &Result{Text: source, Diagnostics: diagnostics}, nil
	}
	if file == nil {
		return nil, fmt.Errorf("HCL parser returned no file or error diagnostics")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	writer := &formatOutputWriter{ctx: ctx}
	if _, err := file.WriteTo(writer); err != nil {
		return nil, fmt.Errorf("format Terraform source: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	text := writer.buffer.String()
	return &Result{Text: text, Changed: text != source}, nil
}

func terraformDiagnostics(ctx context.Context, source string, hclDiagnostics hcl.Diagnostics) ([]parse.Diagnostic, error) {
	limit := min(len(hclDiagnostics), maxTerraformDiagnostics)
	diagnostics := make([]parse.Diagnostic, 0, limit)
	for _, diagnostic := range hclDiagnostics[:limit] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if diagnostic == nil {
			continue
		}
		message := diagnostic.Summary
		if diagnostic.Detail != "" {
			if message != "" {
				message += ": "
			}
			message += diagnostic.Detail
		}
		mapped := parse.Diagnostic{Code: "terraform-syntax", Message: message}
		if subject := diagnostic.Subject; subject != nil {
			mapped.StartByte = clampTerraformByte(subject.Start.Byte, len(source))
			mapped.EndByte = clampTerraformByte(subject.End.Byte, len(source))
			if mapped.EndByte < mapped.StartByte {
				mapped.EndByte = mapped.StartByte
			}
		}
		diagnostics = append(diagnostics, mapped)
	}
	if len(hclDiagnostics) > limit {
		diagnostics = append(diagnostics, parse.Diagnostic{
			Code:    "terraform-syntax",
			Message: fmt.Sprintf("additional diagnostics omitted after %d entries", limit),
		})
	}
	if err := physicalDiagnosticPoints(ctx, source, diagnostics); err != nil {
		return nil, err
	}
	return diagnostics, nil
}

func clampTerraformByte(offset, sourceBytes int) int {
	if offset < 0 {
		return 0
	}
	if offset > sourceBytes {
		return sourceBytes
	}
	return offset
}
