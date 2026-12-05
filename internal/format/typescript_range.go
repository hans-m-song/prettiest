package format

import (
	"context"
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/odvcencio/gotreesitter"
	typescriptgrammar "github.com/odvcencio/gotreesitter/grammars/typescript"

	"prettiest/internal/nativesyntax"
)

// FormatTypeScriptRange applies the existing typed-scalar declaration layout
// to declarations intersected by a UTF-8 byte range in the full document.
// It returns no edit for malformed input, unsupported declarations, or an
// empty selection.
func FormatTypeScriptRange(ctx context.Context, source string, start, end int) (*RangeEdit, error) {
	return FormatTypeScriptRangeSnapshot(ctx, source, start, end, nil, false)
}

// FormatTypeScriptRangeSnapshot borrows the prior tree for the duration of the
// request. The caller can select it directly when it matches this source version.
func FormatTypeScriptRangeSnapshot(ctx context.Context, source string, start, end int, previous *nativesyntax.Snapshot, current bool) (*RangeEdit, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting TypeScript range requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("TypeScript source exceeds the 64 MiB source limit")
	}
	if start < 0 || end < start || end > len(source) ||
		start < len(source) && !utf8.RuneStart(source[start]) ||
		end < len(source) && !utf8.RuneStart(source[end]) {
		return nil, fmt.Errorf("invalid TypeScript range")
	}
	if start == end || end-start > maxSelectionBytes {
		return nil, nil
	}

	document := previous
	if document == nil || !current {
		var err error
		document, _, err = nativesyntax.Reparse(ctx, nativesyntax.TypeScript, previous, []byte(source))
		if err != nil {
			return nil, fmt.Errorf("parsing TypeScript range source: %w", err)
		}
		defer document.Release()
	}
	language := typescriptgrammar.Language()
	tree := document.Tree()
	if tree == nil || tree.Language() != language || tree.RootNode() == nil {
		return nil, fmt.Errorf("formatting TypeScript range requires a live TypeScript syntax tree")
	}
	root := tree.RootNode()
	if root.HasErrorOrMissing() {
		return nil, nil
	}

	selected, err := typescriptRangeDeclarations(ctx, document.Source(), root, language, start, end)
	if err != nil || len(selected) == 0 {
		return nil, err
	}
	from, to := selected[0].start, selected[0].end
	allEdits := make([]typescriptWhitespaceEdit, 0)
	for _, declaration := range selected {
		from = min(from, declaration.start)
		to = max(to, declaration.end)
		allEdits = append(allEdits, declaration.edits...)
	}
	if to-from > maxSelectionBytes {
		return nil, nil
	}
	sort.Slice(allEdits, func(i, j int) bool { return allEdits[i].start < allEdits[j].start })
	if len(allEdits) == 0 {
		return nil, nil
	}
	writer := &formatOutputWriter{ctx: ctx}
	cursor := from
	for _, edit := range allEdits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if edit.start < cursor || edit.end < edit.start || edit.end > to {
			return nil, fmt.Errorf("TypeScript range formatter produced overlapping or invalid edits")
		}
		if _, err := writer.Write([]byte(source[cursor:edit.start])); err != nil {
			return nil, err
		}
		if _, err := writer.Write([]byte(edit.text)); err != nil {
			return nil, err
		}
		cursor = edit.end
	}
	if _, err := writer.Write([]byte(source[cursor:to])); err != nil {
		return nil, err
	}
	return &RangeEdit{Start: from, End: to, Text: writer.buffer.String()}, nil
}

type typescriptRangeDeclaration struct {
	start int
	end   int
	edits []typescriptWhitespaceEdit
}

func typescriptRangeDeclarations(ctx context.Context, source []byte, root *gotreesitter.Node, language *gotreesitter.Language, start, end int) ([]typescriptRangeDeclaration, error) {
	declarations := make([]typescriptRangeDeclaration, 0)
	stack := []*gotreesitter.Node{root}
	for visited := 0; len(stack) > 0; visited++ {
		if visited&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if visited >= maxTypeScriptFormatNodes {
				return nil, fmt.Errorf("TypeScript range formatting exceeds the %d-node work limit", maxTypeScriptFormatNodes)
			}
		}
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node == nil {
			return nil, fmt.Errorf("TypeScript syntax tree contains a nil child")
		}
		if node.Type(language) == "lexical_declaration" || node.Type(language) == "variable_declaration" {
			declarator, ok, err := typescriptSingleDeclarator(ctx, node, language)
			if err != nil {
				return nil, err
			}
			if ok {
				declarationStart, declarationEnd := int(declarator.StartByte()), int(declarator.EndByte())
				if start < declarationEnd && end > declarationStart && declarationEnd-declarationStart <= maxSelectionBytes {
					edits, supported, err := typescriptScalarDeclaratorEdits(ctx, source, declarator, language)
					if err != nil {
						return nil, err
					}
					if supported {
						declarations = append(declarations, typescriptRangeDeclaration{
							start: declarationStart,
							end:   declarationEnd,
							edits: edits,
						})
					}
				}
			}
		}
		if len(stack)+node.ChildCount() > maxTypeScriptFormatNodes {
			return nil, fmt.Errorf("TypeScript range formatting exceeds the %d-node work limit", maxTypeScriptFormatNodes)
		}
		for i := node.ChildCount() - 1; i >= 0; i-- {
			stack = append(stack, node.Child(i))
		}
	}
	return declarations, nil
}
