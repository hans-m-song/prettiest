package format

import (
	"context"
	"fmt"
	"sort"

	"github.com/odvcencio/gotreesitter"

	"prettiest/internal/parse"
	pythonparser "prettiest/internal/python"
)

// formatPython applies a deliberately small, source-preserving Python style.
// It only edits horizontal whitespace between syntax nodes. It does not wrap
// lines, reindent blocks, or rewrite comments, strings, or line endings.
func formatPython(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting Python source requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("formatting Python source exceeds the 64 MiB source limit")
	}

	sourceBytes := []byte(source)
	document, err := pythonparser.Parse(ctx, sourceBytes)
	if err != nil {
		return nil, err
	}
	defer document.Release()
	return FormatPythonDocument(ctx, source, document)
}

// FormatPythonDocument formats the parser snapshot for the supplied source.
func FormatPythonDocument(ctx context.Context, source string, document *pythonparser.Document) (*Result, error) {
	sourceBytes := document.Source
	if document.Tree == nil || document.Language == nil {
		return nil, fmt.Errorf("python parser returned an incomplete document")
	}
	root := document.Tree.RootNode()
	if root == nil {
		return nil, fmt.Errorf("python parser returned no root node")
	}
	if document.HasErrors() || root.HasErrorOrMissing() || len(document.Diagnostics) > 0 {
		return &Result{
			Text:        source,
			Diagnostics: append([]parse.Diagnostic(nil), document.Diagnostics...),
		}, nil
	}

	edits, err := pythonCollectEdits(ctx, sourceBytes, root, document.Language)
	if err != nil {
		return nil, err
	}
	if len(edits) == 0 {
		return &Result{Text: source}, nil
	}
	text, err := pythonApplyEdits(ctx, sourceBytes, edits)
	if err != nil {
		return nil, err
	}
	return &Result{Text: text, Changed: text != source}, nil
}

type pythonEdit struct {
	start int
	end   int
	text  string
}

type pythonProtectedRange struct {
	start int
	end   int
}

type pythonComment struct {
	start     int
	directive string
}

func pythonCollectEdits(ctx context.Context, source []byte, root *gotreesitter.Node, language *gotreesitter.Language) ([]pythonEdit, error) {
	edits := make([]pythonEdit, 0)
	protected := make([]pythonProtectedRange, 0)
	comments := make([]pythonComment, 0)
	var localStack [32]*gotreesitter.Node
	stack := append(localStack[:0], root)

	for visited := 0; len(stack) > 0; visited++ {
		if visited&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node == nil {
			return nil, fmt.Errorf("python syntax tree contains a nil child")
		}

		nodeType := node.Type(language)
		switch nodeType {
		case "comment":
			start, end := pythonNodeBounds(node, len(source))
			protected = append(protected, pythonProtectedRange{start: start, end: end})
			if directive := pythonFormatDirective(source[start:end]); directive != "" {
				comments = append(comments, pythonComment{start: start, directive: directive})
			}
			continue
		case "string":
			start, end := pythonNodeBounds(node, len(source))
			protected = append(protected, pythonProtectedRange{start: start, end: end})
			// A string may contain f-string expressions with ordinary syntax
			// nodes. Keep the entire lexical string token unchanged.
			continue
		}

		if err := pythonOperatorEdits(source, node, nodeType, language, &edits); err != nil {
			return nil, err
		}
		if err := pythonSeparatorEdits(source, node, language, &edits); err != nil {
			return nil, err
		}

		for childIndex := node.ChildCount() - 1; childIndex >= 0; childIndex-- {
			child := node.Child(childIndex)
			if child == nil {
				return nil, fmt.Errorf("python syntax tree contains a nil child")
			}
			stack = append(stack, child)
		}
	}

	if len(edits) == 0 {
		return nil, ctx.Err()
	}
	protected = append(protected, pythonDirectiveRanges(source, comments)...)
	protected = pythonMergeProtectedRanges(protected)
	sort.SliceStable(edits, func(left, right int) bool {
		if edits[left].start != edits[right].start {
			return edits[left].start < edits[right].start
		}
		return edits[left].end < edits[right].end
	})
	edits = pythonFilterProtectedEdits(edits, protected)
	return pythonNormalizeEdits(edits)
}

func pythonOperatorEdits(source []byte, node *gotreesitter.Node, nodeType string, language *gotreesitter.Language, edits *[]pythonEdit) error {
	var field, token string
	switch nodeType {
	case "binary_operator", "boolean_operator", "augmented_assignment":
		field = "operator"
	case "comparison_operator":
		field = "operators"
	case "assignment", "typed_default_parameter":
		token = "="
	case "function_definition":
		token = "->"
	case "named_expression":
		field, token = "operator", ":="
	case "not_operator":
		token = "not"
	default:
		return nil
	}
	for childIndex := 0; childIndex < node.ChildCount(); childIndex++ {
		operator := node.Child(childIndex)
		if operator == nil {
			continue
		}
		fieldMatches := field != "" && node.FieldNameForChild(childIndex, language) == field
		if !fieldMatches && (token == "" || operator.Type(language) != token) {
			continue
		}
		if nodeType == "not_operator" {
			if childIndex+1 >= node.ChildCount() {
				continue
			}
			right := node.Child(childIndex + 1)
			if right == nil {
				return fmt.Errorf("python not operator has a nil operand")
			}
			editsFromGap, err := pythonGapEdit(source, int(operator.EndByte()), int(right.StartByte()), " ")
			if err != nil {
				return err
			}
			if editsFromGap != nil {
				*edits = append(*edits, *editsFromGap)
			}
			continue
		}
		if childIndex == 0 || childIndex+1 >= node.ChildCount() {
			continue
		}
		left := node.Child(childIndex - 1)
		right := node.Child(childIndex + 1)
		if left == nil || right == nil {
			return fmt.Errorf("python operator node has a nil operand")
		}

		before, err := pythonGapEdit(source, int(left.EndByte()), int(operator.StartByte()), " ")
		if err != nil {
			return err
		}
		if before != nil {
			*edits = append(*edits, *before)
		}
		after, err := pythonGapEdit(source, int(operator.EndByte()), int(right.StartByte()), " ")
		if err != nil {
			return err
		}
		if after != nil {
			*edits = append(*edits, *after)
		}
	}
	return nil
}

func pythonSeparatorEdits(source []byte, node *gotreesitter.Node, language *gotreesitter.Language, edits *[]pythonEdit) error {
	nodeType := node.Type(language)
	if closing, ok := pythonCommaContainerClose(nodeType); ok {
		for childIndex := 0; childIndex < node.ChildCount(); childIndex++ {
			comma := node.Child(childIndex)
			if comma == nil || comma.Type(language) != "," {
				continue
			}
			if childIndex > 0 {
				previous := node.Child(childIndex - 1)
				if previous == nil {
					return fmt.Errorf("python comma separator has a nil preceding child")
				}
				edit, err := pythonGapEdit(source, int(previous.EndByte()), int(comma.StartByte()), "")
				if err != nil {
					return err
				}
				if edit != nil {
					*edits = append(*edits, *edit)
				}
			}
			if childIndex+1 >= node.ChildCount() {
				continue
			}
			next := node.Child(childIndex + 1)
			if next == nil {
				return fmt.Errorf("python comma separator has a nil following child")
			}
			spacing := " "
			if next.Type(language) == closing {
				spacing = ""
			}
			edit, err := pythonGapEdit(source, int(comma.EndByte()), int(next.StartByte()), spacing)
			if err != nil {
				return err
			}
			if edit != nil {
				*edits = append(*edits, *edit)
			}
		}
	}

	switch nodeType {
	case "pair", "assignment", "typed_parameter", "typed_default_parameter":
		for childIndex := 0; childIndex < node.ChildCount(); childIndex++ {
			colon := node.Child(childIndex)
			if colon == nil || colon.Type(language) != ":" || childIndex == 0 || childIndex+1 >= node.ChildCount() {
				continue
			}
			key, value := node.Child(childIndex-1), node.Child(childIndex+1)
			if key == nil || value == nil {
				return fmt.Errorf("python colon has a nil preceding or following child")
			}
			before, err := pythonGapEdit(source, int(key.EndByte()), int(colon.StartByte()), "")
			if err != nil {
				return err
			}
			if before != nil {
				*edits = append(*edits, *before)
			}
			after, err := pythonGapEdit(source, int(colon.EndByte()), int(value.StartByte()), " ")
			if err != nil {
				return err
			}
			if after != nil {
				*edits = append(*edits, *after)
			}
		}
	}
	return nil
}

func pythonCommaContainerClose(nodeType string) (string, bool) {
	switch nodeType {
	case "argument_list", "parameters", "tuple":
		return ")", true
	case "list":
		return "]", true
	case "dictionary", "set":
		return "}", true
	default:
		return "", false
	}
}

func pythonGapEdit(source []byte, start, end int, replacement string) (*pythonEdit, error) {
	if start < 0 || end < start || end > len(source) {
		return nil, fmt.Errorf("python syntax node has an invalid source range")
	}
	gap := source[start:end]
	for _, character := range gap {
		if character != ' ' && character != '\t' {
			return nil, nil
		}
	}
	if (replacement == "" && len(gap) == 0) || (replacement == " " && len(gap) == 1 && gap[0] == ' ') {
		return nil, nil
	}
	return &pythonEdit{start: start, end: end, text: replacement}, nil
}

func pythonFormatDirective(comment []byte) string {
	if len(comment) == 0 || comment[0] != '#' {
		return ""
	}
	first, next := pythonDirectiveField(comment, 1)
	second, _ := pythonDirectiveField(comment, next)
	if len(first) == 0 || len(second) == 0 {
		return ""
	}
	switch {
	case pythonASCIIEqualFold(first, "fmt:") && (pythonASCIIEqualFold(second, "off") || pythonASCIIEqualFold(second, "on") || pythonASCIIEqualFold(second, "skip")):
		if pythonASCIIEqualFold(second, "off") {
			return "fmt-off"
		}
		if pythonASCIIEqualFold(second, "on") {
			return "fmt-on"
		}
		return "fmt-skip"
	case pythonASCIIEqualFold(first, "yapf:") && (pythonASCIIEqualFold(second, "disable") || pythonASCIIEqualFold(second, "enable")):
		if pythonASCIIEqualFold(second, "disable") {
			return "fmt-off"
		}
		return "fmt-on"
	default:
		return ""
	}
}

func pythonDirectiveField(comment []byte, index int) ([]byte, int) {
	for index < len(comment) && pythonDirectiveSpace(comment[index]) {
		index++
	}
	start := index
	for index < len(comment) && !pythonDirectiveSpace(comment[index]) {
		index++
	}
	return comment[start:index], index
}

func pythonDirectiveSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\r' || character == '\f' || character == '\v'
}

func pythonASCIIEqualFold(value []byte, expected string) bool {
	if len(value) != len(expected) {
		return false
	}
	for index, character := range value {
		if character >= 'A' && character <= 'Z' {
			character += 'a' - 'A'
		}
		if character != expected[index] {
			return false
		}
	}
	return true
}

func pythonDirectiveRanges(source []byte, comments []pythonComment) []pythonProtectedRange {
	if len(comments) == 0 {
		return nil
	}
	sort.SliceStable(comments, func(left, right int) bool { return comments[left].start < comments[right].start })
	ranges := make([]pythonProtectedRange, 0)
	lineStart, lineEnd, lineReady := 0, 0, false
	disabledStart := -1
	for _, comment := range comments {
		for !lineReady || comment.start >= lineEnd {
			if lineReady {
				lineStart = lineEnd
			} else {
				lineStart = 0
			}
			lineEnd = lineStart
			for lineEnd < len(source) && source[lineEnd] != '\n' {
				lineEnd++
			}
			if lineEnd < len(source) {
				lineEnd++
			}
			lineReady = true
		}
		switch comment.directive {
		case "fmt-skip":
			ranges = append(ranges, pythonProtectedRange{start: lineStart, end: lineEnd})
		case "fmt-off":
			if disabledStart < 0 {
				disabledStart = lineStart
			}
		case "fmt-on":
			if disabledStart >= 0 {
				ranges = append(ranges, pythonProtectedRange{start: disabledStart, end: lineEnd})
				disabledStart = -1
			}
		}
	}
	if disabledStart >= 0 {
		ranges = append(ranges, pythonProtectedRange{start: disabledStart, end: len(source)})
	}
	return ranges
}

func pythonNodeBounds(node *gotreesitter.Node, sourceLength int) (int, int) {
	start, end := int(node.StartByte()), int(node.EndByte())
	start = max(0, min(start, sourceLength))
	end = max(start, min(end, sourceLength))
	return start, end
}

func pythonMergeProtectedRanges(ranges []pythonProtectedRange) []pythonProtectedRange {
	if len(ranges) == 0 {
		return nil
	}
	sort.Slice(ranges, func(left, right int) bool {
		if ranges[left].start != ranges[right].start {
			return ranges[left].start < ranges[right].start
		}
		return ranges[left].end < ranges[right].end
	})
	merged := ranges[:0]
	for _, current := range ranges {
		if current.end <= current.start {
			continue
		}
		last := len(merged) - 1
		if last >= 0 && current.start <= merged[last].end {
			if current.end > merged[last].end {
				merged[last].end = current.end
			}
			continue
		}
		merged = append(merged, current)
	}
	return merged
}

func pythonFilterProtectedEdits(edits []pythonEdit, protected []pythonProtectedRange) []pythonEdit {
	if len(protected) == 0 || len(edits) == 0 {
		return edits
	}
	filtered := edits[:0]
	rangeIndex := 0
	for _, edit := range edits {
		for rangeIndex < len(protected) && protected[rangeIndex].end <= edit.start {
			rangeIndex++
		}
		if rangeIndex < len(protected) {
			span := protected[rangeIndex]
			if edit.start == edit.end {
				if edit.start > span.start && edit.start < span.end {
					continue
				}
			} else if edit.start < span.end && edit.end > span.start {
				continue
			}
		}
		filtered = append(filtered, edit)
	}
	return filtered
}

func pythonNormalizeEdits(edits []pythonEdit) ([]pythonEdit, error) {
	if len(edits) == 0 {
		return nil, nil
	}
	normalized := edits[:0]
	for _, edit := range edits {
		if len(normalized) > 0 {
			previous := normalized[len(normalized)-1]
			if edit.start == previous.start && edit.end == previous.end {
				if edit.text == previous.text {
					continue
				}
				return nil, fmt.Errorf("python formatter produced conflicting source edits")
			}
			if edit.start < previous.end {
				return nil, fmt.Errorf("python formatter produced overlapping source edits")
			}
		}
		normalized = append(normalized, edit)
	}
	return normalized, nil
}

func pythonApplyEdits(ctx context.Context, source []byte, edits []pythonEdit) (string, error) {
	writer := &formatOutputWriter{ctx: ctx}
	cursor := 0
	for _, edit := range edits {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if edit.start < cursor || edit.end < edit.start || edit.end > len(source) {
			return "", fmt.Errorf("python formatter edit is out of source order")
		}
		if _, err := writer.Write(source[cursor:edit.start]); err != nil {
			return "", err
		}
		if _, err := writer.Write([]byte(edit.text)); err != nil {
			return "", err
		}
		cursor = edit.end
	}
	if _, err := writer.Write(source[cursor:]); err != nil {
		return "", err
	}
	return writer.buffer.String(), nil
}
