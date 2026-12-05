package lsp

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/odvcencio/gotreesitter"

	pythonparser "prettiest/internal/python"
)

const (
	maxPythonOutlineDepth   = 64
	maxPythonOutlineSymbols = 16_384
	maxPythonOutlineWork    = 250_000
	maxPythonOutlineDetail  = 4_096

	pythonSymbolClass    = 5
	pythonSymbolMethod   = 6
	pythonSymbolField    = 8
	pythonSymbolFunction = 12
	pythonSymbolVariable = 13
)

type pythonOutlineScope uint8

const (
	pythonModuleScope pythonOutlineScope = iota
	pythonClassScope
	pythonFunctionScope
)

type pythonOutlineFrame struct {
	node *gotreesitter.Node
	next int
}

type pythonOutlineBuilder struct {
	ctx      context.Context
	source   string
	language *gotreesitter.Language
	symbols  int
	work     int
}

func pythonOutline(ctx context.Context, source string) ([]outlineSymbol, error) {
	if ctx == nil {
		return nil, fmt.Errorf("the Python outline requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("the Python outline source exceeds 4 MiB")
	}

	document, err := pythonparser.Parse(ctx, []byte(source))
	if err != nil {
		return nil, err
	}
	defer document.Release()
	if document.Tree == nil || document.Tree.RootNode() == nil {
		return nil, fmt.Errorf("the Python outline requires a syntax tree")
	}
	if document.Language == nil {
		return nil, fmt.Errorf("the Python outline requires a language")
	}

	b := pythonOutlineBuilder{ctx: ctx, source: source, language: document.Language}
	return b.scope(document.Tree.RootNode(), pythonModuleScope, 0)
}

func (b *pythonOutlineBuilder) scope(root *gotreesitter.Node, scope pythonOutlineScope, depth int) ([]outlineSymbol, error) {
	if depth >= maxPythonOutlineDepth {
		return nil, fmt.Errorf("the Python outline exceeds %d nested declarations", maxPythonOutlineDepth)
	}
	if root == nil {
		return nil, nil
	}
	if err := b.ctx.Err(); err != nil {
		return nil, err
	}

	var result []outlineSymbol
	stack := []pythonOutlineFrame{{node: root}}
	for len(stack) > 0 {
		last := len(stack) - 1
		frame := &stack[last]
		if frame.next >= frame.node.ChildCount() {
			stack = stack[:last]
			continue
		}
		child := frame.node.Child(frame.next)
		frame.next++
		if child == nil {
			continue
		}
		if b.work&255 == 0 {
			if err := b.ctx.Err(); err != nil {
				return nil, err
			}
		}
		b.work++
		if b.work > maxPythonOutlineWork {
			return nil, fmt.Errorf("the Python outline exceeds %d syntax nodes", maxPythonOutlineWork)
		}

		typeName := child.Type(b.language)
		if typeName == "decorated_definition" || typeName == "class_definition" || typeName == "function_definition" {
			symbol, declaration, childScope, ok := b.declaration(child, scope)
			if ok {
				if err := b.add(&result, symbol); err != nil {
					return nil, err
				}
				children, err := b.scope(declaration.ChildByFieldName("body", b.language), childScope, depth+1)
				if err != nil {
					return nil, err
				}
				result[len(result)-1].Children = children
			}
			continue
		}

		if scope != pythonFunctionScope && typeName == "assignment" {
			if err := b.assignment(&result, child, scope); err != nil {
				return nil, err
			}
			continue
		}
		stack = append(stack, pythonOutlineFrame{node: child})
	}
	if err := b.ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (b *pythonOutlineBuilder) declaration(node *gotreesitter.Node, scope pythonOutlineScope) (outlineSymbol, *gotreesitter.Node, pythonOutlineScope, bool) {
	spanNode := node
	declaration := node
	for declaration != nil && declaration.Type(b.language) == "decorated_definition" {
		declaration = declaration.ChildByFieldName("definition", b.language)
	}
	if declaration == nil {
		return outlineSymbol{}, nil, scope, false
	}

	var kind, childScope int
	switch declaration.Type(b.language) {
	case "class_definition":
		kind, childScope = pythonSymbolClass, int(pythonClassScope)
	case "function_definition":
		kind, childScope = pythonSymbolFunction, int(pythonFunctionScope)
		if scope == pythonClassScope {
			kind = pythonSymbolMethod
		}
	default:
		return outlineSymbol{}, nil, scope, false
	}

	name := declaration.ChildByFieldName("name", b.language)
	symbol, ok := b.named(name, spanNode, kind)
	if !ok {
		return outlineSymbol{}, nil, scope, false
	}
	if declaration.Type(b.language) == "function_definition" {
		symbol.Detail = b.functionDetail(declaration)
	}
	return symbol, declaration, pythonOutlineScope(childScope), true
}

func (b *pythonOutlineBuilder) assignment(result *[]outlineSymbol, node *gotreesitter.Node, scope pythonOutlineScope) error {
	left := node.ChildByFieldName("left", b.language)
	if left == nil {
		return nil
	}
	spanNode := node
	if parent := node.Parent(); parent != nil && parent.Type(b.language) == "expression_statement" {
		spanNode = parent
	}
	kind := pythonSymbolVariable
	if scope == pythonClassScope {
		kind = pythonSymbolField
	}
	return b.assignmentTargets(result, left, spanNode, kind)
}

func (b *pythonOutlineBuilder) assignmentTargets(result *[]outlineSymbol, target, spanNode *gotreesitter.Node, kind int) error {
	if target == nil {
		return nil
	}
	switch target.Type(b.language) {
	case "identifier":
		if symbol, ok := b.named(target, spanNode, kind); ok {
			return b.add(result, symbol)
		}
	case "pattern_list", "tuple_pattern", "list_pattern", "list_splat_pattern":
		for i := 0; i < target.ChildCount(); i++ {
			if err := b.assignmentTargets(result, target.Child(i), spanNode, kind); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *pythonOutlineBuilder) named(name, spanNode *gotreesitter.Node, kind int) (outlineSymbol, bool) {
	if name == nil || spanNode == nil || name.Type(b.language) != "identifier" || name.IsError() || name.IsMissing() {
		return outlineSymbol{}, false
	}
	span := pythonOutlineSpan(spanNode)
	selection := pythonOutlineSpan(name)
	if !span.contains(selection, len(b.source)) || selection.Start == selection.End {
		return outlineSymbol{}, false
	}
	text := b.source[selection.Start:selection.End]
	if !utf8.ValidString(text) {
		return outlineSymbol{}, false
	}
	return outlineSymbol{Name: text, Kind: kind, Range: span, Selection: selection}, true
}

func (b *pythonOutlineBuilder) functionDetail(node *gotreesitter.Node) string {
	parameters := node.ChildByFieldName("parameters", b.language)
	if parameters == nil {
		return ""
	}
	detail := b.nodeText(parameters)
	if returnType := node.ChildByFieldName("return_type", b.language); returnType != nil {
		detail += " -> " + b.nodeText(returnType)
	}
	if len(detail) > maxPythonOutlineDetail {
		return ""
	}
	return detail
}

func (b *pythonOutlineBuilder) nodeText(node *gotreesitter.Node) string {
	span := pythonOutlineSpan(node)
	if span.Start < 0 || span.End > len(b.source) || span.Start > span.End {
		return ""
	}
	return b.source[span.Start:span.End]
}

func (b *pythonOutlineBuilder) add(result *[]outlineSymbol, symbol outlineSymbol) error {
	if b.symbols >= maxPythonOutlineSymbols {
		return fmt.Errorf("the Python outline exceeds %d symbols", maxPythonOutlineSymbols)
	}
	b.symbols++
	*result = append(*result, symbol)
	return nil
}

func pythonOutlineSpan(node *gotreesitter.Node) outlineSpan {
	return outlineSpan{Start: int(node.StartByte()), End: int(node.EndByte())}
}
