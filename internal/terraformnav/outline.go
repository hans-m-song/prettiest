package terraformnav

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// MaxOutlineSymbols bounds the number of document symbols returned for one
// Terraform document. Keep the LSP caller's response limit in sync with it.
const MaxOutlineSymbols = 16384

const (
	lspSymbolKindModule   = 2
	lspSymbolKindClass    = 5
	lspSymbolKindVariable = 13
)

// OutlineSymbol describes one Terraform declaration in a single open
// document. Range covers the declaration; Selection covers its source name.
type OutlineSymbol struct {
	Name      string
	Kind      int
	Range     Span
	Selection Span
}

// Outline extracts scoped Terraform declarations from native HCL recovery
// syntax. It does not resolve declarations across files or consult schemas.
func Outline(ctx context.Context, source string) ([]OutlineSymbol, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxFileBytes {
		return nil, fmt.Errorf("the Terraform outline document exceeds the %d MiB limit", maxFileBytes>>20)
	}

	file, _ := hclsyntax.ParseConfig([]byte(source), "buffer.tf", hcl.InitialPos)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if file == nil || file.Body == nil {
		return nil, errors.New("the Terraform outline could not recover an HCL body")
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return nil, errors.New("the Terraform outline received an unsupported HCL body")
	}

	symbols := make([]OutlineSymbol, 0, min(len(body.Blocks), MaxOutlineSymbols))
	for _, block := range body.Blocks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch block.Type {
		case "locals":
			if len(block.Labels) != 0 {
				continue
			}
			for _, attribute := range block.Body.Attributes {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				selection := byteSpan(attribute.NameRange)
				span := byteSpan(attribute.Range())
				if outlineSpansValid(span, selection, len(source)) {
					if err := appendOutlineSymbol(&symbols, OutlineSymbol{
						Name:      "local." + attribute.Name,
						Kind:      lspSymbolKindVariable,
						Range:     span,
						Selection: selection,
					}); err != nil {
						return nil, err
					}
				}
			}
		case "variable", "output", "module":
			if len(block.Labels) != 1 || len(block.LabelRanges) != 1 || !hclsyntax.ValidIdentifier(block.Labels[0]) {
				continue
			}
			selection, valid := labelContentsSpan(source, block.LabelRanges[0])
			span := byteSpan(block.Range())
			if !valid || !outlineSpansValid(span, selection, len(source)) {
				continue
			}
			prefix := block.Type + "."
			if block.Type == "variable" {
				prefix = "var."
			}
			kind := lspSymbolKindVariable
			if block.Type == "module" {
				kind = lspSymbolKindModule
			}
			if err := appendOutlineSymbol(&symbols, OutlineSymbol{
				Name:      prefix + block.Labels[0],
				Kind:      kind,
				Range:     span,
				Selection: selection,
			}); err != nil {
				return nil, err
			}
		case "resource", "data":
			if len(block.Labels) != 2 || len(block.LabelRanges) != 2 ||
				!hclsyntax.ValidIdentifier(block.Labels[0]) || !hclsyntax.ValidIdentifier(block.Labels[1]) {
				continue
			}
			typeSelection, typeValid := labelContentsSpan(source, block.LabelRanges[0])
			selection, nameValid := labelContentsSpan(source, block.LabelRanges[1])
			span := byteSpan(block.Range())
			if !typeValid || !nameValid || !outlineSpansValid(span, typeSelection, len(source)) ||
				!outlineSpansValid(span, selection, len(source)) {
				continue
			}
			name := block.Labels[0] + "." + block.Labels[1]
			if block.Type == "data" {
				name = "data." + name
			}
			if err := appendOutlineSymbol(&symbols, OutlineSymbol{
				Name:      name,
				Kind:      lspSymbolKindClass,
				Range:     span,
				Selection: selection,
			}); err != nil {
				return nil, err
			}
		}
	}

	slices.SortStableFunc(symbols, func(left, right OutlineSymbol) int {
		if left.Range.Start < right.Range.Start {
			return -1
		}
		if left.Range.Start > right.Range.Start {
			return 1
		}
		return 0
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return symbols, nil
}

func appendOutlineSymbol(symbols *[]OutlineSymbol, symbol OutlineSymbol) error {
	if len(*symbols) >= MaxOutlineSymbols {
		return fmt.Errorf("the Terraform outline exceeds the %d symbol limit", MaxOutlineSymbols)
	}
	*symbols = append(*symbols, symbol)
	return nil
}

func outlineSpansValid(declaration, selection Span, sourceLength int) bool {
	return validSpan(declaration, sourceLength) && validSpan(selection, sourceLength) &&
		declaration.Start <= selection.Start && selection.End <= declaration.End
}
