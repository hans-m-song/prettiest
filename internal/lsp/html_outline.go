package lsp

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	htmlgrammar "github.com/odvcencio/gotreesitter/grammars/html"
)

const (
	maxHTMLOutlineDepth   = 128
	maxHTMLOutlineSymbols = 16_384
	maxHTMLOutlineWork    = 250_000
)

var htmlOutlineClassSeparator = regexp.MustCompile(`\s+`)

type htmlOutlineBuilder struct {
	ctx       context.Context
	source    []byte
	language  *gotreesitter.Language
	open      []*htmlOutlineElement
	work      int
	symbols   int
	lastCheck int
}

type htmlOutlineElement struct {
	tag      string
	symbol   outlineSymbol
	children []*htmlOutlineElement
}

var htmlVoidElements = map[string]struct{}{
	"area": {}, "base": {}, "br": {}, "col": {}, "embed": {}, "hr": {}, "img": {},
	"input": {}, "link": {}, "meta": {}, "param": {}, "source": {}, "track": {}, "wbr": {},
}

func htmlOutline(ctx context.Context, source string) ([]outlineSymbol, error) {
	if ctx == nil {
		return nil, fmt.Errorf("HTML outline requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("HTML outline source exceeds 4 MiB")
	}

	language := htmlgrammar.Language()
	parser := gotreesitter.NewParser(language)
	parser.SetMemoryBudgetBytes(512 << 20)
	sourceBytes := []byte(source)
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	parser.SetCancellationFlag(&cancelled)
	tree, err := parser.ParseStrict(sourceBytes)
	stop()
	if tree != nil {
		defer tree.Release()
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("parse HTML outline: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if tree == nil || tree.RootNode() == nil {
		return nil, nil
	}

	builder := htmlOutlineBuilder{ctx: ctx, source: sourceBytes, language: language}
	roots, err := builder.outline(tree.RootNode())
	if err != nil {
		return nil, err
	}
	return builder.symbolsFor(roots)
}

func (b *htmlOutlineBuilder) outline(root *gotreesitter.Node) ([]*htmlOutlineElement, error) {
	if root == nil {
		return nil, nil
	}
	type frame struct {
		node  *gotreesitter.Node
		child int
	}
	frames := []frame{{node: root}}
	var roots []*htmlOutlineElement
	for len(frames) > 0 {
		if err := b.step(); err != nil {
			return nil, err
		}
		last := len(frames) - 1
		current := &frames[last]
		if current.child >= current.node.ChildCount() {
			frames = frames[:last]
			continue
		}
		child := current.node.Child(current.child)
		current.child++
		if child == nil {
			continue
		}
		switch child.Type(b.language) {
		case "start_tag", "self_closing_tag":
			element, err := b.openElement(child)
			if err != nil {
				return nil, err
			}
			if len(b.open) == 0 {
				roots = append(roots, element)
			} else {
				parent := b.open[len(b.open)-1]
				parent.children = append(parent.children, element)
			}
			if htmlOutlineSelfClosing(child, b.source) || htmlOutlineVoidElement(element.tag) {
				element.symbol.Range.End = int(child.EndByte())
				element.symbol.Selection.End = element.symbol.Range.End
				continue
			}
			if len(b.open) >= maxHTMLOutlineDepth {
				return nil, fmt.Errorf("HTML outline exceeds %d nested elements", maxHTMLOutlineDepth)
			}
			b.open = append(b.open, element)
		case "end_tag":
			b.closeElement(child)
		default:
			frames = append(frames, frame{node: child})
		}
	}
	for _, element := range b.open {
		element.symbol.Range.End = len(b.source)
		element.symbol.Selection.End = len(b.source)
	}
	return roots, nil
}

func (b *htmlOutlineBuilder) step() error {
	b.work++
	if b.work > maxHTMLOutlineWork {
		return fmt.Errorf("HTML outline exceeds %d syntax nodes", maxHTMLOutlineWork)
	}
	if b.work-b.lastCheck >= 256 {
		b.lastCheck = b.work
		return b.ctx.Err()
	}
	return nil
}

func (b *htmlOutlineBuilder) openElement(openingTag *gotreesitter.Node) (*htmlOutlineElement, error) {
	start, end := int(openingTag.StartByte()), int(openingTag.EndByte())
	if start < 0 || end < start || end > len(b.source) {
		return nil, fmt.Errorf("HTML outline contains an invalid element range")
	}
	if b.symbols >= maxHTMLOutlineSymbols {
		return nil, fmt.Errorf("HTML outline exceeds %d symbols", maxHTMLOutlineSymbols)
	}
	b.symbols++
	span := outlineSpan{Start: start, End: len(b.source)}
	tag := b.tagName(openingTag)
	name := b.name(openingTag, tag)
	return &htmlOutlineElement{
		tag: tag,
		symbol: outlineSymbol{
			Name: name, Kind: symbolField, Range: span, Selection: span,
		},
	}, nil
}

func (b *htmlOutlineBuilder) name(openingTag *gotreesitter.Node, tag string) string {
	attributes := make(map[string]htmlOutlineAttribute)
	for index := 0; index < openingTag.ChildCount(); index++ {
		child := openingTag.Child(index)
		if child == nil {
			continue
		}
		switch child.Type(b.language) {
		case "attribute":
			if name, attribute, ok := b.attribute(child); ok {
				attributes[name] = attribute
			}
		}
	}
	if tag == "" {
		tag = "?"
	}

	name := tag
	if id, ok := attributes["id"]; ok && id.present {
		name += "#" + htmlOutlineUnquote(id.value)
	}
	if classes, ok := attributes["class"]; ok && classes.present {
		for _, className := range htmlOutlineClassSeparator.Split(htmlOutlineUnquote(classes.value), -1) {
			name += "." + className
		}
	}
	return name
}

func (b *htmlOutlineBuilder) tagName(node *gotreesitter.Node) string {
	for index := 0; index < node.ChildCount(); index++ {
		child := node.Child(index)
		if child != nil && child.Type(b.language) == "tag_name" {
			return child.Text(b.source)
		}
	}
	return ""
}

func (b *htmlOutlineBuilder) closeElement(endTag *gotreesitter.Node) {
	name := b.tagName(endTag)
	if name == "" {
		return
	}
	match := -1
	for index := len(b.open) - 1; index >= 0; index-- {
		if strings.EqualFold(b.open[index].tag, name) {
			match = index
			break
		}
	}
	if match < 0 {
		return
	}
	for index := len(b.open) - 1; index > match; index-- {
		end := int(endTag.StartByte())
		b.open[index].symbol.Range.End = end
		b.open[index].symbol.Selection.End = end
	}
	end := int(endTag.EndByte())
	b.open[match].symbol.Range.End = end
	b.open[match].symbol.Selection.End = end
	b.open = b.open[:match]
}

func (b *htmlOutlineBuilder) symbolsFor(elements []*htmlOutlineElement) ([]outlineSymbol, error) {
	if len(elements) == 0 {
		return nil, nil
	}
	result := make([]outlineSymbol, 0, len(elements))
	for _, element := range elements {
		if err := b.ctx.Err(); err != nil {
			return nil, err
		}
		symbol := element.symbol
		children, err := b.symbolsFor(element.children)
		if err != nil {
			return nil, err
		}
		symbol.Children = children
		result = append(result, symbol)
	}
	return result, nil
}

type htmlOutlineAttribute struct {
	value   string
	present bool
}

func (b *htmlOutlineBuilder) attribute(node *gotreesitter.Node) (string, htmlOutlineAttribute, bool) {
	var name string
	var value string
	var hasValue bool
	for index := 0; index < node.ChildCount(); index++ {
		child := node.Child(index)
		if child == nil {
			continue
		}
		switch child.Type(b.language) {
		case "attribute_name":
			name = child.Text(b.source)
		case "=":
			hasValue = true
		default:
			if child.IsNamed() {
				value = child.Text(b.source)
			}
		}
	}
	if name == "" {
		return "", htmlOutlineAttribute{}, false
	}
	return name, htmlOutlineAttribute{value: value, present: hasValue && value != ""}, true
}

func htmlOutlineSelfClosing(node *gotreesitter.Node, source []byte) bool {
	if int(node.EndByte()) > len(source) {
		return false
	}
	tag := strings.TrimSpace(string(source[int(node.StartByte()):int(node.EndByte())]))
	return strings.HasSuffix(tag, "/>")
}

func htmlOutlineVoidElement(tag string) bool {
	_, ok := htmlVoidElements[strings.ToLower(tag)]
	return ok
}

func htmlOutlineUnquote(value string) string {
	return strings.NewReplacer("\"", "", "'", "").Replace(value)
}
