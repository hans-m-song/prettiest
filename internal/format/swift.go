package format

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	swiftgrammar "github.com/odvcencio/gotreesitter/grammars/swift"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

const (
	swiftParseMemoryBytes = 512 << 20
	swiftParseIterations  = 32_000_000
	swiftParseStackDepth  = 4_096
	swiftParseNodes       = 4_000_000
)

type swiftWhitespaceEdit struct {
	start int
	end   int
	text  string
}

func formatSwift(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting Swift source requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("formatting Swift source exceeds the 64 MiB source limit")
	}

	language := swiftgrammar.Language()
	parser := gotreesitter.NewParser(language)
	parser.SetMemoryBudgetBytes(swiftParseMemoryBytes)
	parser.SetParseWorkLimits(gotreesitter.ParseWorkLimits{
		IterationLimit:  swiftParseIterations,
		StackDepthLimit: swiftParseStackDepth,
		NodeLimit:       swiftParseNodes,
	})
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	parser.SetCancellationFlag(&cancelled)
	tree, err := parser.ParseStrict([]byte(source))
	stop()
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	if err != nil {
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("parse Swift: %w", err)
	}
	if tree == nil || tree.RootNode() == nil {
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("swift parser returned no syntax tree")
	}
	defer tree.Release()

	return FormatSwiftTree(ctx, source, tree)
}

// FormatSwiftTree formats the current source using its already-parsed Swift tree.
// The caller retains ownership through the call.
func FormatSwiftTree(ctx context.Context, source string, tree *gotreesitter.Tree) (*Result, error) {
	language := swiftgrammar.Language()
	if tree == nil || tree.RootNode() == nil || tree.Language() != language {
		return nil, fmt.Errorf("formatting Swift requires a live Swift syntax tree")
	}
	root := tree.RootNode()
	if root.HasErrorOrMissing() {
		return recoveredSource(ctx, source, root, language, "Swift")
	}
	declaration, ok := swiftSingleTopLevelProperty(root, language)
	if !ok {
		return &Result{Text: source}, nil
	}
	if diagnostic, invalid := swiftMultilineDiagnostic([]byte(source), declaration, language); invalid {
		return &Result{Text: source, Diagnostics: []parse.Diagnostic{diagnostic}}, nil
	}
	edits, supported := swiftPropertyEdits([]byte(source), declaration, language)
	if !supported || len(edits) == 0 {
		return &Result{Text: source}, nil
	}

	sort.Slice(edits, func(left, right int) bool { return edits[left].start < edits[right].start })
	writer := &formatOutputWriter{ctx: ctx}
	cursor := 0
	for _, edit := range edits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if edit.start < cursor || edit.end < edit.start || edit.end > len(source) {
			return nil, fmt.Errorf("swift formatter produced overlapping source edits")
		}
		if _, err := writer.Write([]byte(source[cursor:edit.start])); err != nil {
			return nil, err
		}
		if _, err := writer.Write([]byte(edit.text)); err != nil {
			return nil, err
		}
		cursor = edit.end
	}
	if _, err := writer.Write([]byte(source[cursor:])); err != nil {
		return nil, err
	}
	formatted := writer.buffer.String()
	return &Result{Text: formatted, Changed: formatted != source}, nil
}

func swiftSingleTopLevelProperty(root *gotreesitter.Node, language *gotreesitter.Language) (*gotreesitter.Node, bool) {
	var declaration *gotreesitter.Node
	for index := 0; index < root.ChildCount(); index++ {
		child := root.Child(index)
		if child == nil {
			return nil, false
		}
		if child.Type(language) == "comment" {
			continue
		}
		if child.Type(language) != "property_declaration" || declaration != nil {
			return nil, false
		}
		declaration = child
	}
	return declaration, declaration != nil
}

func swiftPropertyEdits(source []byte, declaration *gotreesitter.Node, language *gotreesitter.Language) ([]swiftWhitespaceEdit, bool) {
	var binding, pattern, annotation, assignment, literal *gotreesitter.Node
	for index := 0; index < declaration.ChildCount(); index++ {
		child := declaration.Child(index)
		if child == nil {
			return nil, false
		}
		switch child.Type(language) {
		case "value_binding_pattern":
			if binding != nil {
				return nil, false
			}
			binding = child
		case "pattern":
			if pattern != nil {
				return nil, false
			}
			pattern = child
		case "type_annotation":
			if annotation != nil {
				return nil, false
			}
			annotation = child
		case "=":
			if assignment != nil {
				return nil, false
			}
			assignment = child
		case "comment":
			return nil, false
		default:
			if !child.IsNamed() || !swiftScalarLiteral(source, child, language) || literal != nil {
				return nil, false
			}
			literal = child
		}
	}
	if binding == nil || pattern == nil || annotation == nil || assignment == nil || literal == nil || !swiftSimpleBinding(binding, language) || !swiftSimplePattern(pattern, language) || !swiftSimpleTypeAnnotation(annotation, language) {
		return nil, false
	}

	colon := swiftDirectChild(annotation, ":", language)
	typeNode := swiftNamedChild(annotation, language, "user_type")
	if colon == nil || typeNode == nil {
		return nil, false
	}
	name := swiftNamedChild(pattern, language, "simple_identifier")
	if name == nil {
		return nil, false
	}

	gaps := []struct {
		start       int
		end         int
		replacement string
	}{
		{int(name.EndByte()), int(colon.StartByte()), ""},
		{int(colon.EndByte()), int(typeNode.StartByte()), " "},
		{int(typeNode.EndByte()), int(assignment.StartByte()), " "},
		{int(assignment.EndByte()), int(literal.StartByte()), " "},
	}
	edits := make([]swiftWhitespaceEdit, 0, len(gaps))
	for _, gap := range gaps {
		edit, supported := swiftGapEdit(source, gap.start, gap.end, gap.replacement)
		if !supported {
			return nil, false
		}
		if edit != nil {
			edits = append(edits, *edit)
		}
	}
	return edits, true
}

func swiftSimpleBinding(binding *gotreesitter.Node, language *gotreesitter.Language) bool {
	if binding.ChildCount() != 1 {
		return false
	}
	child := binding.Child(0)
	return child != nil && (child.Type(language) == "let" || child.Type(language) == "var")
}

func swiftSimplePattern(pattern *gotreesitter.Node, language *gotreesitter.Language) bool {
	return pattern.ChildCount() == 1 && swiftNamedChild(pattern, language, "simple_identifier") != nil
}

func swiftSimpleTypeAnnotation(annotation *gotreesitter.Node, language *gotreesitter.Language) bool {
	if annotation.ChildCount() != 2 || swiftDirectChild(annotation, ":", language) == nil {
		return false
	}
	typeNode := swiftNamedChild(annotation, language, "user_type")
	if typeNode == nil || typeNode.ChildCount() != 1 {
		return false
	}
	return swiftNamedChild(typeNode, language, "type_identifier") != nil
}

func swiftScalarLiteral(source []byte, node *gotreesitter.Node, language *gotreesitter.Language) bool {
	switch node.Type(language) {
	case "integer_literal", "real_literal", "boolean_literal", "nil_literal", "line_string_literal":
		return true
	case "multi_line_string_literal", "raw_string_literal":
		return swiftMultilineStringIsValid(source, int(node.StartByte()), int(node.EndByte()))
	default:
		return false
	}
}

func swiftMultilineStringIsValid(source []byte, start, end int) bool {
	delimiterLength, multiline, valid := swiftMultilineStringOpening(source, start, end)
	return !multiline || delimiterLength > 0 && valid
}

func swiftMultilineDiagnostic(source []byte, declaration *gotreesitter.Node, language *gotreesitter.Language) (parse.Diagnostic, bool) {
	for index := 0; index < declaration.ChildCount(); index++ {
		node := declaration.Child(index)
		if node == nil || node.Type(language) != "multi_line_string_literal" && node.Type(language) != "raw_string_literal" {
			continue
		}
		start, end := int(node.StartByte()), int(node.EndByte())
		delimiterLength, multiline, valid := swiftMultilineStringOpening(source, start, end)
		if !multiline || valid {
			continue
		}
		point := node.StartPoint()
		return parse.Diagnostic{
			Code: "syntax-error", Message: "multiline string content must begin on a new line",
			StartByte: start, EndByte: start + delimiterLength,
			StartPoint: syntax.Point{Row: int(point.Row), Column: int(point.Column)},
			EndPoint:   syntax.Point{Row: int(point.Row), Column: int(point.Column) + delimiterLength},
		}, true
	}
	return parse.Diagnostic{}, false
}

func swiftMultilineStringOpening(source []byte, start, end int) (int, bool, bool) {
	if start < 0 || end < start || end > len(source) {
		return 0, false, false
	}
	index := start
	for index < end && source[index] == '#' {
		index++
	}
	if index+3 > end || !bytes.Equal(source[index:index+3], []byte("\"\"\"")) {
		return 0, false, true
	}
	delimiterLength := index + 3 - start
	index += 3
	valid := index < end && (source[index] == '\n' || source[index] == '\r' && index+1 < end && source[index+1] == '\n')
	return delimiterLength, true, valid
}

func swiftDirectChild(node *gotreesitter.Node, childType string, language *gotreesitter.Language) *gotreesitter.Node {
	for index := 0; index < node.ChildCount(); index++ {
		child := node.Child(index)
		if child != nil && child.Type(language) == childType {
			return child
		}
	}
	return nil
}

func swiftNamedChild(node *gotreesitter.Node, language *gotreesitter.Language, childType string) *gotreesitter.Node {
	for index := 0; index < node.ChildCount(); index++ {
		child := node.Child(index)
		if child != nil && child.Type(language) == childType {
			return child
		}
	}
	return nil
}

func swiftGapEdit(source []byte, start, end int, replacement string) (*swiftWhitespaceEdit, bool) {
	if start < 0 || end < start || end > len(source) {
		return nil, false
	}
	gap := source[start:end]
	for _, character := range gap {
		if character != ' ' && character != '\t' {
			return nil, false
		}
	}
	if string(gap) == replacement {
		return nil, true
	}
	return &swiftWhitespaceEdit{start: start, end: end, text: replacement}, true
}
