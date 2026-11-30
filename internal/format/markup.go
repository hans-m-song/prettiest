package format

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	htmlgrammar "github.com/odvcencio/gotreesitter/grammars/html"
	javascriptgrammar "github.com/odvcencio/gotreesitter/grammars/javascript"
)

// formatMarkup formats whitespace in HTML's document-level start tag or in
// JSX opening tags. It does not rewrite text, strings, raw content, or values.
func formatMarkup(ctx context.Context, languageName, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting markup requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("markup source exceeds the 64 MiB source limit")
	}

	var language *gotreesitter.Language
	switch languageName {
	case "html":
		language = htmlgrammar.Language()
	case "jsx", "javascript", "javascriptreact":
		language = javascriptgrammar.Language()
	default:
		return nil, fmt.Errorf("unsupported markup language %q", languageName)
	}
	parser := gotreesitter.NewParser(language)
	parser.SetMemoryBudgetBytes(512 << 20)
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	parser.SetCancellationFlag(&cancelled)
	tree, err := parser.ParseStrict([]byte(source))
	stop()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("parsing %s source: %w", languageName, err)
	}
	if tree == nil || tree.RootNode() == nil {
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("%s parser returned no syntax tree", languageName)
	}
	defer tree.Release()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root := tree.RootNode()
	if root.HasErrorOrMissing() {
		return recoveredSource(ctx, source, root, language, languageName)
	}

	sourceBytes := []byte(source)
	var edits []markupWhitespaceEdit
	if languageName == "html" {
		edits, err = htmlDocumentStartTagEdits(ctx, sourceBytes, root, language)
	} else {
		edits, err = jsxOpeningTagEdits(ctx, sourceBytes, root, language)
	}
	if err != nil {
		return nil, err
	}
	if len(edits) == 0 {
		return &Result{Text: source}, nil
	}
	sort.Slice(edits, func(left, right int) bool { return edits[left].start < edits[right].start })
	writer := &formatOutputWriter{ctx: ctx}
	cursor := 0
	for _, edit := range edits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if edit.start < cursor || edit.end < edit.start || edit.end > len(sourceBytes) {
			return nil, fmt.Errorf("markup formatter produced overlapping or invalid edits")
		}
		if _, err := writer.Write(sourceBytes[cursor:edit.start]); err != nil {
			return nil, err
		}
		if _, err := writer.Write([]byte(edit.text)); err != nil {
			return nil, err
		}
		cursor = edit.end
	}
	if _, err := writer.Write(sourceBytes[cursor:]); err != nil {
		return nil, err
	}
	text := writer.buffer.String()
	return &Result{Text: text, Changed: text != source}, nil
}

type markupWhitespaceEdit struct {
	start int
	end   int
	text  string
}

func htmlDocumentStartTagEdits(ctx context.Context, source []byte, root *gotreesitter.Node, language *gotreesitter.Language) ([]markupWhitespaceEdit, error) {
	if root.Type(language) != "document" {
		return nil, nil
	}
	var documentElement *gotreesitter.Node
	for i := 0; i < root.ChildCount(); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		child := root.Child(i)
		if child == nil {
			return nil, fmt.Errorf("HTML document contains a nil child")
		}
		if child.Type(language) == "element" {
			if documentElement != nil {
				return nil, nil
			}
			documentElement = child
		}
		if child.Type(language) == "text" && strings.TrimSpace(markupNodeText(source, child)) != "" {
			return nil, nil
		}
	}
	if documentElement == nil {
		return nil, nil
	}
	var startTag *gotreesitter.Node
	for i := 0; i < documentElement.ChildCount(); i++ {
		child := documentElement.Child(i)
		if child != nil && child.Type(language) == "start_tag" {
			startTag = child
			break
		}
	}
	if startTag == nil || markupNodeContainsType(startTag, language, "comment") {
		return nil, nil
	}
	return htmlStartTagEdits(source, startTag, language)
}

func htmlStartTagEdits(source []byte, startTag *gotreesitter.Node, language *gotreesitter.Language) ([]markupWhitespaceEdit, error) {
	children := make([]*gotreesitter.Node, 0, startTag.ChildCount())
	hasUnquotedValue := false
	hasSelfClosingDelimiter := false
	for i := 0; i < startTag.ChildCount(); i++ {
		child := startTag.Child(i)
		if child == nil {
			return nil, fmt.Errorf("HTML start tag contains a nil child")
		}
		children = append(children, child)
		if child.Type(language) == "attribute" && markupNodeContainsType(child, language, "unquoted_attribute_value") {
			hasUnquotedValue = true
		}
		if child.Type(language) == "/>" || child.Type(language) == "/" {
			hasSelfClosingDelimiter = true
		}
	}
	if hasUnquotedValue && hasSelfClosingDelimiter {
		return nil, nil
	}
	var name *gotreesitter.Node
	for _, child := range children {
		if child.Type(language) == "tag_name" {
			name = child
			break
		}
	}
	if name == nil {
		return nil, nil
	}
	previousEnd := int(name.EndByte())
	seenAttribute := false
	local := make([]markupWhitespaceEdit, 0)
	for _, child := range children {
		if child.Type(language) == "attribute" {
			replacement := " "
			edit, supported, err := markupGap(source, previousEnd, int(child.StartByte()), replacement)
			if err != nil {
				return nil, err
			}
			if !supported {
				return nil, nil
			}
			if edit != nil {
				local = append(local, *edit)
			}
			attributeEdits, supported := htmlAttributeEdits(source, child, language)
			if !supported {
				return nil, nil
			}
			local = append(local, attributeEdits...)
			previousEnd = int(child.EndByte())
			seenAttribute = true
		}
	}
	for _, child := range children {
		if child.Type(language) == ">" || child.Type(language) == "/>" {
			replacement := ""
			if child.Type(language) == "/>" && seenAttribute {
				replacement = " "
			}
			if child.Type(language) == "/>" && !seenAttribute {
				replacement = " "
			}
			edit, supported, err := markupGap(source, previousEnd, int(child.StartByte()), replacement)
			if err != nil {
				return nil, err
			}
			if !supported {
				return nil, nil
			}
			if edit != nil {
				local = append(local, *edit)
			}
			break
		}
	}
	return local, nil
}

func htmlAttributeEdits(source []byte, attribute *gotreesitter.Node, language *gotreesitter.Language) ([]markupWhitespaceEdit, bool) {
	var name, equal, value *gotreesitter.Node
	for i := 0; i < attribute.ChildCount(); i++ {
		child := attribute.Child(i)
		if child == nil {
			return nil, false
		}
		switch child.Type(language) {
		case "attribute_name":
			name = child
		case "=":
			equal = child
		default:
			if child.IsNamed() && child.Type(language) != "attribute_name" {
				value = child
			}
		}
	}
	if name == nil || equal == nil || value == nil {
		return nil, true
	}
	before, supported, err := markupGap(source, int(name.EndByte()), int(equal.StartByte()), "")
	if err != nil || !supported {
		return nil, false
	}
	after, supported, err := markupGap(source, int(equal.EndByte()), int(value.StartByte()), "")
	if err != nil || !supported {
		return nil, false
	}
	edits := make([]markupWhitespaceEdit, 0, 2)
	if before != nil {
		edits = append(edits, *before)
	}
	if after != nil {
		edits = append(edits, *after)
	}
	return edits, true
}

func jsxOpeningTagEdits(ctx context.Context, source []byte, root *gotreesitter.Node, language *gotreesitter.Language) ([]markupWhitespaceEdit, error) {
	edits := make([]markupWhitespaceEdit, 0)
	stack := []*gotreesitter.Node{root}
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
			return nil, fmt.Errorf("JavaScript syntax tree contains a nil child")
		}
		switch node.Type(language) {
		case "jsx_opening_element", "jsx_self_closing_element":
			tagEdits, supported, err := jsxTagEdits(source, node, language)
			if err != nil {
				return nil, err
			}
			if supported {
				edits = append(edits, tagEdits...)
			}
		}
		for i := node.ChildCount() - 1; i >= 0; i-- {
			stack = append(stack, node.Child(i))
		}
	}
	return edits, nil
}

func jsxTagEdits(source []byte, tag *gotreesitter.Node, language *gotreesitter.Language) ([]markupWhitespaceEdit, bool, error) {
	var previousEnd int
	seenTagName := false
	local := make([]markupWhitespaceEdit, 0)
	for i := 0; i < tag.ChildCount(); i++ {
		child := tag.Child(i)
		if child == nil {
			return nil, false, fmt.Errorf("JSX opening tag contains a nil child")
		}
		typeName := child.Type(language)
		if typeName == "<" {
			continue
		}
		if typeName == "jsx_attribute" || typeName == "jsx_expression" {
			if !seenTagName {
				return nil, false, nil
			}
			edit, supported, err := markupGap(source, previousEnd, int(child.StartByte()), " ")
			if err != nil {
				return nil, false, err
			}
			if !supported {
				return nil, false, nil
			}
			if edit != nil {
				local = append(local, *edit)
			}
			attributeEdits, supported := jsxAttributeEdits(source, child, language)
			if !supported {
				return nil, false, nil
			}
			local = append(local, attributeEdits...)
			previousEnd = int(child.EndByte())
			continue
		}
		if typeName == "/" || typeName == "/>" || typeName == ">" {
			replacement := ""
			if typeName == "/" || typeName == "/>" {
				replacement = " "
			}
			edit, supported, err := markupGap(source, previousEnd, int(child.StartByte()), replacement)
			if err != nil {
				return nil, false, err
			}
			if !supported {
				return nil, false, nil
			}
			if edit != nil {
				local = append(local, *edit)
			}
			previousEnd = int(child.EndByte())
			continue
		}
		if !seenTagName {
			if !child.IsNamed() {
				return nil, false, nil
			}
			seenTagName = true
			previousEnd = int(child.EndByte())
		}
	}
	if !seenTagName {
		return nil, false, nil
	}
	return local, true, nil
}

func jsxAttributeEdits(source []byte, attribute *gotreesitter.Node, language *gotreesitter.Language) ([]markupWhitespaceEdit, bool) {
	if attribute.Type(language) != "jsx_attribute" {
		return nil, true
	}
	var name, equal, value *gotreesitter.Node
	for i := 0; i < attribute.ChildCount(); i++ {
		child := attribute.Child(i)
		if child == nil {
			return nil, false
		}
		switch child.Type(language) {
		case "=":
			equal = child
		default:
			if child.IsNamed() {
				if name == nil {
					name = child
				} else {
					value = child
				}
			}
		}
	}
	if equal == nil || name == nil || value == nil {
		return nil, true
	}
	before, supported, err := markupGap(source, int(name.EndByte()), int(equal.StartByte()), "")
	if err != nil || !supported {
		return nil, false
	}
	after, supported, err := markupGap(source, int(equal.EndByte()), int(value.StartByte()), "")
	if err != nil || !supported {
		return nil, false
	}
	edits := make([]markupWhitespaceEdit, 0, 2)
	if before != nil {
		edits = append(edits, *before)
	}
	if after != nil {
		edits = append(edits, *after)
	}
	return edits, true
}

func markupGap(source []byte, start, end int, replacement string) (*markupWhitespaceEdit, bool, error) {
	if start < 0 || end < start || end > len(source) {
		return nil, false, fmt.Errorf("markup syntax node has an invalid source range")
	}
	gap := source[start:end]
	for _, character := range gap {
		if character != ' ' && character != '\t' {
			return nil, false, nil
		}
	}
	if string(gap) == replacement {
		return nil, true, nil
	}
	return &markupWhitespaceEdit{start: start, end: end, text: replacement}, true, nil
}

func markupNodeText(source []byte, node *gotreesitter.Node) string {
	start, end := int(node.StartByte()), int(node.EndByte())
	if start < 0 || end < start || end > len(source) {
		return ""
	}
	return string(source[start:end])
}

func markupNodeContainsType(root *gotreesitter.Node, language *gotreesitter.Language, typeName string) bool {
	stack := []*gotreesitter.Node{root}
	for len(stack) > 0 {
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node == nil {
			continue
		}
		if node.Type(language) == typeName {
			return true
		}
		for i := node.ChildCount() - 1; i >= 0; i-- {
			stack = append(stack, node.Child(i))
		}
	}
	return false
}
