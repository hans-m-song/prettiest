package format

import (
	"context"
	"fmt"

	"github.com/odvcencio/gotreesitter"
	typescriptgrammar "github.com/odvcencio/gotreesitter/grammars/typescript"

	typescriptparser "prettiest/internal/typescript"
)

// formatTypeScript formats a conservative subset of scalar declarations.
// It changes horizontal spacing only and leaves unsupported declarations alone.
func formatTypeScript(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting TypeScript requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("formatting TypeScript source exceeds the 64 MiB source limit")
	}

	document, err := typescriptparser.Parse(ctx, []byte(source))
	if err != nil {
		return nil, fmt.Errorf("parsing TypeScript source: %w", err)
	}
	defer document.Release()
	return FormatTypeScriptTree(ctx, source, document.Tree())
}

// FormatTypeScriptTree formats the source of an already-parsed TypeScript tree.
// The caller retains ownership of the tree through the call.
func FormatTypeScriptTree(ctx context.Context, source string, tree *gotreesitter.Tree) (*Result, error) {
	language := typescriptgrammar.Language()
	if tree == nil || tree.Language() != language || tree.RootNode() == nil {
		return nil, fmt.Errorf("formatting TypeScript requires a live TypeScript syntax tree")
	}
	root := tree.RootNode()
	if root.HasErrorOrMissing() {
		return recoveredSource(ctx, source, root, language, "TypeScript")
	}

	text, changed, err := typescriptFormatSource(ctx, tree.Source(), root, language)
	if err != nil {
		return nil, err
	}
	return &Result{Text: text, Changed: changed}, nil
}

const maxTypeScriptFormatNodes = 4_000_000

func typescriptFormatSource(ctx context.Context, source []byte, root *gotreesitter.Node, language *gotreesitter.Language) (string, bool, error) {
	writer := &formatOutputWriter{ctx: ctx}
	cursor := 0
	stack := []*gotreesitter.Node{root}
	for visited := 0; len(stack) > 0; visited++ {
		if visited&255 == 0 {
			if err := ctx.Err(); err != nil {
				return "", false, err
			}
			if visited >= maxTypeScriptFormatNodes {
				return "", false, fmt.Errorf("TypeScript formatting exceeds the %d-node work limit", maxTypeScriptFormatNodes)
			}
		}
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node == nil {
			return "", false, fmt.Errorf("TypeScript syntax tree contains a nil child")
		}
		if node.Type(language) == "lexical_declaration" || node.Type(language) == "variable_declaration" {
			declarator, ok, err := typescriptSingleDeclarator(ctx, node, language)
			if err != nil {
				return "", false, err
			}
			if ok {
				edits, supported, err := typescriptScalarDeclaratorEdits(ctx, source, declarator, language)
				if err != nil {
					return "", false, err
				}
				if supported {
					for _, edit := range edits {
						if edit.start < cursor || edit.end < edit.start || edit.end > len(source) {
							return "", false, fmt.Errorf("TypeScript formatter produced overlapping or invalid edits")
						}
						if _, err := writer.Write(source[cursor:edit.start]); err != nil {
							return "", false, err
						}
						if _, err := writer.Write([]byte(edit.text)); err != nil {
							return "", false, err
						}
						cursor = edit.end
					}
				}
			}
		}
		if len(stack)+node.ChildCount() > maxTypeScriptFormatNodes {
			return "", false, fmt.Errorf("TypeScript formatting exceeds the %d-node work limit", maxTypeScriptFormatNodes)
		}
		for i := node.ChildCount() - 1; i >= 0; i-- {
			stack = append(stack, node.Child(i))
		}
	}
	if cursor == 0 {
		return string(source), false, nil
	}
	if _, err := writer.Write(source[cursor:]); err != nil {
		return "", false, err
	}
	text := writer.buffer.String()
	return text, true, nil
}

type typescriptWhitespaceEdit struct {
	start int
	end   int
	text  string
}

func typescriptSingleDeclarator(ctx context.Context, declaration *gotreesitter.Node, language *gotreesitter.Language) (*gotreesitter.Node, bool, error) {
	var declarator *gotreesitter.Node
	for i := 0; i < declaration.ChildCount(); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
		}
		child := declaration.Child(i)
		if child == nil || child.Type(language) != "variable_declarator" {
			continue
		}
		if declarator != nil {
			return nil, false, nil
		}
		declarator = child
	}
	return declarator, declarator != nil, nil
}

func typescriptScalarDeclaratorEdits(ctx context.Context, source []byte, declarator *gotreesitter.Node, language *gotreesitter.Language) ([]typescriptWhitespaceEdit, bool, error) {
	var name, annotation, assignment, value *gotreesitter.Node
	for i := 0; i < declarator.ChildCount(); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
		}
		child := declarator.Child(i)
		if child == nil {
			return nil, false, fmt.Errorf("TypeScript variable declaration contains a nil child")
		}
		switch {
		case child.Type(language) == "identifier":
			name = child
		case child.Type(language) == "type_annotation":
			annotation = child
		case child.Type(language) == "=":
			assignment = child
		case child.IsNamed():
			value = child
		}
	}
	if name == nil || assignment == nil || value == nil || !typescriptScalarLiteral(value, language) {
		return nil, false, nil
	}
	last := name
	gaps := make([][3]int, 0, 4)
	if annotation != nil {
		colon, typeNode, err := typescriptAnnotationParts(ctx, annotation, language)
		if err != nil {
			return nil, false, err
		}
		if colon == nil || typeNode == nil {
			return nil, false, nil
		}
		gaps = append(gaps, [3]int{int(name.EndByte()), int(colon.StartByte()), 0},
			[3]int{int(colon.EndByte()), int(typeNode.StartByte()), 1})
		last = typeNode
	}
	gaps = append(gaps, [3]int{int(last.EndByte()), int(assignment.StartByte()), 1},
		[3]int{int(assignment.EndByte()), int(value.StartByte()), 1})
	edits := make([]typescriptWhitespaceEdit, 0, len(gaps))
	for _, gap := range gaps {
		edit, ok, err := typescriptGapEdit(ctx, source, gap[0], gap[1], gap[2] == 1)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return nil, false, nil
		}
		if edit != nil {
			edits = append(edits, *edit)
		}
	}
	return edits, true, nil
}

func typescriptAnnotationParts(ctx context.Context, annotation *gotreesitter.Node, language *gotreesitter.Language) (*gotreesitter.Node, *gotreesitter.Node, error) {
	var colon, typeNode *gotreesitter.Node
	for i := 0; i < annotation.ChildCount(); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
		}
		child := annotation.Child(i)
		if child == nil {
			continue
		}
		if child.Type(language) == ":" {
			colon = child
		} else if child.IsNamed() {
			typeNode = child
		}
	}
	return colon, typeNode, nil
}

func typescriptScalarLiteral(node *gotreesitter.Node, language *gotreesitter.Language) bool {
	switch node.Type(language) {
	case "number", "string", "true", "false", "null":
		return true
	default:
		return false
	}
}

func typescriptGapEdit(ctx context.Context, source []byte, start, end int, wantSpace bool) (*typescriptWhitespaceEdit, bool, error) {
	if start < 0 || end < start || end > len(source) {
		return nil, false, fmt.Errorf("TypeScript syntax node has an invalid source range")
	}
	gap := source[start:end]
	for index, character := range gap {
		if index&4095 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
		}
		if character != ' ' && character != '\t' {
			return nil, false, nil
		}
	}
	replacement := ""
	if wantSpace {
		replacement = " "
	}
	if string(gap) == replacement {
		return nil, true, nil
	}
	return &typescriptWhitespaceEdit{start: start, end: end, text: replacement}, true, nil
}
