package format

import (
	"bytes"
	"context"
	"fmt"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	cssgrammar "github.com/odvcencio/gotreesitter/grammars/css"
)

// formatCSS formats simple flat rulesets with scalar declaration values.
// Comments, custom properties, nested rules, at-rules, and unfamiliar values
// leave the full source unchanged so this initial slice cannot detach or
// reinterpret syntax it does not print.
func formatCSS(ctx context.Context, source string) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting CSS requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("formatting CSS source exceeds the 64 MiB source limit")
	}

	language := cssgrammar.Language()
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
		return nil, fmt.Errorf("parsing CSS source: %w", err)
	}
	if tree == nil || tree.RootNode() == nil {
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("CSS parser returned no syntax tree")
	}
	defer tree.Release()
	return FormatCSSTree(ctx, source, tree)
}

// FormatCSSTree formats a document using its current, caller-owned CSS tree.
func FormatCSSTree(ctx context.Context, source string, tree *gotreesitter.Tree) (*Result, error) {
	language := cssgrammar.Language()
	if tree == nil || tree.RootNode() == nil || tree.Language() != language {
		return nil, fmt.Errorf("formatting CSS requires a live CSS syntax tree")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root := tree.RootNode()
	if root.HasErrorOrMissing() {
		return recoveredSource(ctx, source, root, language, "CSS")
	}

	formatted, supported, err := cssFormatStylesheet(ctx, []byte(source), root, language)
	if err != nil {
		return nil, err
	}
	if !supported || formatted == source {
		return &Result{Text: source}, nil
	}
	return &Result{Text: formatted, Changed: true}, nil
}

func cssFormatStylesheet(ctx context.Context, source []byte, root *gotreesitter.Node, language *gotreesitter.Language) (string, bool, error) {
	if root.Type(language) != "stylesheet" {
		return "", false, nil
	}
	if cssContainsComment(ctx, root, language) {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		return "", false, nil
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	writer := &formatOutputWriter{ctx: ctx}
	ruleCount := 0
	for i := 0; i < root.ChildCount(); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return "", false, err
			}
		}
		node := root.Child(i)
		if node == nil || node.Type(language) != "rule_set" {
			return "", false, nil
		}
		if ruleCount > 0 {
			if _, err := writer.Write([]byte{'\n'}); err != nil {
				return "", false, err
			}
		}
		supported, err := cssWriteRule(ctx, writer, source, node, language)
		if err != nil {
			return "", false, err
		}
		if !supported {
			return "", false, nil
		}
		ruleCount++
	}
	if ruleCount == 0 {
		return "", false, nil
	}
	if _, err := writer.Write([]byte{'\n'}); err != nil {
		return "", false, err
	}
	return writer.buffer.String(), true, nil
}

func cssWriteRule(ctx context.Context, writer *formatOutputWriter, source []byte, rule *gotreesitter.Node, language *gotreesitter.Language) (bool, error) {
	var selectors, block *gotreesitter.Node
	for i := 0; i < rule.ChildCount(); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		child := rule.Child(i)
		if child == nil {
			return false, fmt.Errorf("CSS ruleset contains a nil child")
		}
		switch child.Type(language) {
		case "selectors":
			selectors = child
		case "block":
			block = child
		}
	}
	if selectors == nil || block == nil {
		return false, nil
	}
	selectorSource := source[selectors.StartByte():selectors.EndByte()]
	selectorStart, selectorEnd := cssTrimSpace(selectorSource)
	if selectorStart == selectorEnd {
		return false, nil
	}
	if _, err := writer.Write(selectorSource[selectorStart:selectorEnd]); err != nil {
		return false, err
	}
	if _, err := writer.Write([]byte(" {\n")); err != nil {
		return false, err
	}
	declarationCount := 0
	for i := 0; i < block.ChildCount(); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		child := block.Child(i)
		if child == nil {
			return false, fmt.Errorf("CSS block contains a nil child")
		}
		if child.Type(language) == "{" || child.Type(language) == "}" {
			continue
		}
		if child.Type(language) != "declaration" {
			return false, nil
		}
		name, valueStart, valueEnd, ok, err := cssReadDeclaration(ctx, source, child, language)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
		if _, err := writer.Write([]byte("  ")); err != nil {
			return false, err
		}
		if _, err := writer.Write(name); err != nil {
			return false, err
		}
		if _, err := writer.Write([]byte(": ")); err != nil {
			return false, err
		}
		if _, err := writer.Write(source[valueStart:valueEnd]); err != nil {
			return false, err
		}
		if _, err := writer.Write([]byte(";\n")); err != nil {
			return false, err
		}
		declarationCount++
	}
	if declarationCount == 0 {
		return false, nil
	}
	_, err := writer.Write([]byte("}"))
	return err == nil, err
}

func cssReadDeclaration(ctx context.Context, source []byte, declaration *gotreesitter.Node, language *gotreesitter.Language) ([]byte, int, int, bool, error) {
	var property, colon *gotreesitter.Node
	var firstValue, lastValue *gotreesitter.Node
	for i := 0; i < declaration.ChildCount(); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, 0, 0, false, err
			}
		}
		child := declaration.Child(i)
		if child == nil {
			return nil, 0, 0, false, nil
		}
		switch child.Type(language) {
		case "property_name":
			property = child
		case ":":
			colon = child
		case ";":
		default:
			if child.IsNamed() {
				if !cssScalarValue(child, language) {
					return nil, 0, 0, false, nil
				}
				if firstValue == nil {
					firstValue = child
				}
				lastValue = child
			} else {
				return nil, 0, 0, false, nil
			}
		}
	}
	if property == nil || colon == nil || firstValue == nil || lastValue == nil {
		return nil, 0, 0, false, nil
	}
	name := source[property.StartByte():property.EndByte()]
	if bytes.HasPrefix(name, []byte("--")) {
		return nil, 0, 0, false, nil
	}
	valueStart, valueEnd := int(firstValue.StartByte()), int(lastValue.EndByte())
	valueSource := source[valueStart:valueEnd]
	trimStart, trimEnd := cssTrimSpace(valueSource)
	if trimStart == trimEnd {
		return nil, 0, 0, false, nil
	}
	return name, valueStart + trimStart, valueStart + trimEnd, true, nil
}

func cssTrimSpace(source []byte) (int, int) {
	start, end := 0, len(source)
	for start < end && cssWhitespace(source[start]) {
		start++
	}
	for end > start && cssWhitespace(source[end-1]) {
		end--
	}
	return start, end
}

func cssWhitespace(value byte) bool {
	switch value {
	case ' ', '\t', '\r', '\n', '\f':
		return true
	default:
		return false
	}
}

func cssScalarValue(node *gotreesitter.Node, language *gotreesitter.Language) bool {
	switch node.Type(language) {
	case "plain_value", "color_value", "integer_value", "float_value", "string_value":
		return true
	default:
		return false
	}
}

func cssContainsComment(ctx context.Context, root *gotreesitter.Node, language *gotreesitter.Language) bool {
	for visited, node := 0, root; node != nil; visited++ {
		if visited&255 == 0 && ctx.Err() != nil {
			return false
		}
		if node.Type(language) == "comment" {
			return true
		}
		if node.ChildCount() > 0 {
			node = node.Child(0)
			continue
		}
		for node != root && node.NextSibling() == nil {
			node = node.Parent()
		}
		if node == root {
			break
		}
		node = node.NextSibling()
	}
	return false
}
