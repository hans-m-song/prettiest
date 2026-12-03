package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"prettiest/internal/languages"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

const (
	maxJSONOutlineDepth       = 64
	maxJSONOutlineDetail      = 4096
	maxJSONOutlineWork        = 250_000
	maxJSONOutlineSymbols     = 32_768
	maxJSONOutlineStringBytes = 4 << 20
)

type jsonOutlineBuilder struct {
	ctx         context.Context
	tree        *syntax.Tree
	source      string
	stringBytes int
	symbols     int
	work        int
}

type jsonOutlineValue struct {
	id   int
	kind string
	span outlineSpan
}

func jsonOutline(ctx context.Context, source string, clean *syntax.Tree, hierarchical bool) ([]outlineSymbol, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("JSON outline source exceeds 4 MiB")
	}
	tree := clean
	if tree == nil || tree.Source() != source {
		language, _ := languages.Lookup("json")
		var err error
		tree, err = parse.Parse(ctx, language, source)
		if err != nil {
			var incomplete *parse.IncompleteError
			if !errors.As(err, &incomplete) {
				return nil, err
			}
			parsed, err := parse.Recover(ctx, language, source)
			if err != nil {
				return nil, err
			}
			if !parsed.Complete || parsed.Tree == nil {
				return nil, fmt.Errorf("JSON outline requires a complete recovery tree")
			}
			tree = parsed.Tree
		}
	}
	b := jsonOutlineBuilder{ctx: ctx, tree: tree, source: source}
	root, err := b.root()
	if err != nil {
		return nil, err
	}
	if !root.container() {
		return nil, nil
	}
	if hierarchical {
		return b.hierarchy(root, 0)
	}
	return b.legacy(root)
}

func (b *jsonOutlineBuilder) root() (jsonOutlineValue, error) {
	document, ok := b.tree.Node(b.tree.Root())
	if !ok || document.Type != "document" {
		return jsonOutlineValue{}, fmt.Errorf("JSON outline requires a document tree")
	}
	for _, child := range document.Children {
		if err := b.step(); err != nil {
			return jsonOutlineValue{}, err
		}
		value, ok := b.value(child.Node)
		if ok {
			return value, nil
		}
		if value.kind == "ERROR" && value.span.Start >= 0 && value.span.Start < len(b.source) {
			// At EOF the recovery parser can leave the first collection as
			// an error node with its complete members under the opening token.
			switch b.source[value.span.Start] {
			case '{':
				value.kind = "object"
				return value, nil
			case '[':
				value.kind = "array"
				return value, nil
			}
		}
	}
	return jsonOutlineValue{}, nil
}

func (b *jsonOutlineBuilder) hierarchy(root jsonOutlineValue, depth int) ([]outlineSymbol, error) {
	var symbols []outlineSymbol
	err := b.members(root, true, depth, func(symbol outlineSymbol, value jsonOutlineValue, _ string) error {
		if err := b.charge(symbol, ""); err != nil {
			return err
		}
		if value.container() {
			children, err := b.hierarchy(value, depth+1)
			if err != nil {
				return err
			}
			symbol.Children = children
		}
		symbols = append(symbols, symbol)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return symbols, nil
}

func (b *jsonOutlineBuilder) legacy(root jsonOutlineValue) ([]outlineSymbol, error) {
	type branch struct {
		value jsonOutlineValue
		path  string
		depth int
	}
	queue := []branch{{value: root}}
	var symbols []outlineSymbol
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		err := b.members(current.value, false, current.depth, func(symbol outlineSymbol, value jsonOutlineValue, key string) error {
			if symbol.Name != "" {
				if err := b.charge(symbol, current.path); err != nil {
					return err
				}
				symbol.ContainerName = &current.path
				symbols = append(symbols, symbol)
			}
			if value.container() {
				path := current.path
				if symbol.Name != "" {
					if path == "" {
						path = key
					} else {
						path += "." + key
					}
				}
				queue = append(queue, branch{value: value, path: path, depth: current.depth + 1})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return symbols, nil
}

func (b *jsonOutlineBuilder) members(container jsonOutlineValue, hierarchical bool, depth int, emit func(outlineSymbol, jsonOutlineValue, string) error) error {
	if depth >= maxJSONOutlineDepth {
		return fmt.Errorf("JSON outline exceeds %d nested containers", maxJSONOutlineDepth)
	}
	node, ok := b.tree.Node(container.id)
	if !ok {
		return fmt.Errorf("JSON outline contains an invalid container")
	}
	index := 0
	for _, child := range node.Children {
		if err := b.step(); err != nil {
			return err
		}
		value, isValue := b.value(child.Node)
		if node.Error && value.span.Start > container.span.Start && (value.kind == "{" || value.kind == "[") {
			// A loose opening token begins an unfinished nested collection.
			// Its children cannot be attributed to the outer collection.
			break
		}
		if container.kind == "object" {
			if value.kind != "pair" {
				continue
			}
			symbol, childValue, key, ok, err := b.property(child.Node, hierarchical)
			if err != nil {
				return err
			}
			if ok {
				if err := emit(symbol, childValue, key); err != nil {
					return err
				}
			}
		} else if isValue {
			var symbol outlineSymbol
			if hierarchical {
				symbol = outlineSymbol{
					Name: strconv.Itoa(index), Kind: value.symbolKind(), Range: value.span, Selection: value.span,
				}
				index++
			}
			if err := emit(symbol, value, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *jsonOutlineBuilder) property(id int, detail bool) (outlineSymbol, jsonOutlineValue, string, bool, error) {
	node, ok := b.tree.Node(id)
	if !ok {
		return outlineSymbol{}, jsonOutlineValue{}, "", false, nil
	}
	var (
		key   jsonOutlineValue
		value jsonOutlineValue
	)
	for _, child := range node.Children {
		switch child.Field {
		case "key":
			key, _ = b.value(child.Node)
		case "value":
			value, _ = b.value(child.Node)
		}
	}
	span := outlineSpan{Start: key.span.Start, End: value.span.End}
	if key.kind != "string" || value.symbolKind() == 0 || key.span.End > value.span.Start ||
		!span.contains(key.span, len(b.source)) || value.span.Start >= value.span.End {
		return outlineSymbol{}, jsonOutlineValue{}, "", false, nil
	}
	name, ok := b.decodeString(key.span)
	if !ok {
		return outlineSymbol{}, jsonOutlineValue{}, "", false, nil
	}
	label := strings.ReplaceAll(name, "\n", "↵")
	if strings.TrimFunc(label, jsonOutlineSpace) == "" {
		label = "\"" + label + "\""
	}
	symbol := outlineSymbol{Name: label, Kind: value.symbolKind(), Range: span, Selection: key.span}
	if detail {
		var err error
		symbol.Detail, err = b.detail(value)
		if err != nil {
			return outlineSymbol{}, jsonOutlineValue{}, "", false, err
		}
	}
	return symbol, value, name, true, nil
}

func (b *jsonOutlineBuilder) value(id int) (jsonOutlineValue, bool) {
	kind, start, end, ok := b.tree.NodeBounds(id)
	value := jsonOutlineValue{id: id, kind: kind, span: outlineSpan{Start: start, End: end}}
	if !ok || start < 0 || start >= end || end > len(b.source) {
		return value, false
	}
	return value, value.symbolKind() != 0
}

func (value jsonOutlineValue) container() bool {
	return value.kind == "object" || value.kind == "array"
}

func (value jsonOutlineValue) symbolKind() int {
	switch value.kind {
	case "object":
		return 2 // Module
	case "string":
		return 15 // String
	case "number":
		return 16 // Number
	case "true", "false":
		return 17 // Boolean
	case "array":
		return 18 // Array
	case "null":
		return 13 // Variable
	default:
		return 0
	}
}

func (b *jsonOutlineBuilder) detail(value jsonOutlineValue) (string, error) {
	start, end := value.span.Start, value.span.End
	switch value.kind {
	case "array", "object":
		if err := b.ctx.Err(); err != nil {
			return "", err
		}
		node, _ := b.tree.Node(value.id)
		// Compare actual children to delimiters without scanning large
		// collection text or recursively counting its descendants.
		empty := true
		for _, child := range node.Children {
			if err := b.step(); err != nil {
				return "", err
			}
			kind, _, _, _ := b.tree.NodeBounds(child.Node)
			if kind != "[" && kind != "]" && kind != "{" && kind != "}" && kind != "comment" {
				empty = false
				break
			}
		}
		if empty {
			if value.kind == "array" {
				return "[]", nil
			}
			return "{}", nil
		}
	case "string":
		if end-start <= maxJSONOutlineDetail {
			detail, _ := b.decodeString(value.span)
			return detail, nil
		}
	case "number", "true", "false", "null":
		if end-start <= maxJSONOutlineDetail {
			return b.source[start:end], nil
		}
	}
	return "", nil
}

func (b *jsonOutlineBuilder) decodeString(span outlineSpan) (string, bool) {
	if !span.contains(span, len(b.source)) || span.End-span.Start < 2 {
		return "", false
	}
	raw := b.source[span.Start:span.End]
	if raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", false
	}
	var decoded string
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return "", false
	}
	transformed, changed, valid := jsonOutlineEscapeUnpairedSurrogates(raw)
	if !valid {
		return "", false
	}
	if changed {
		if err := json.Unmarshal([]byte(transformed), &decoded); err != nil {
			return "", false
		}
	}
	return decoded, true
}

// jsonOutlineEscapeUnpairedSurrogates preserves lone UTF-16 code units as
// visible source escapes. Paired surrogates remain untouched for json.Unmarshal
// to decode into their ordinary Unicode scalar value.
func jsonOutlineEscapeUnpairedSurrogates(raw string) (transformed string, changed, valid bool) {
	var builder strings.Builder
	last := 0
	for index := 1; index < len(raw)-1; {
		if raw[index] != '\\' {
			index++
			continue
		}
		if index+1 >= len(raw)-1 {
			return "", false, false
		}
		if raw[index+1] != 'u' {
			index += 2
			continue
		}
		unit, ok := jsonOutlineUnicodeEscape(raw, index)
		if !ok {
			return "", false, false
		}
		if unit >= 0xD800 && unit <= 0xDBFF {
			next, paired := jsonOutlineUnicodeEscape(raw, index+6)
			if paired && next >= 0xDC00 && next <= 0xDFFF {
				index += 12
				continue
			}
		} else if unit < 0xDC00 || unit > 0xDFFF {
			index += 6
			continue
		}

		builder.WriteString(raw[last:index])
		builder.WriteString(`\\`)
		builder.WriteString(raw[index+1 : index+6])
		last = index + 6
		changed = true
		index += 6
	}
	if !changed {
		return "", false, true
	}
	builder.WriteString(raw[last:])
	return builder.String(), true, true
}

func jsonOutlineUnicodeEscape(raw string, index int) (uint16, bool) {
	if index < 0 || index+6 > len(raw)-1 || raw[index] != '\\' || raw[index+1] != 'u' {
		return 0, false
	}
	value, err := strconv.ParseUint(raw[index+2:index+6], 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(value), true
}

func jsonOutlineSpace(r rune) bool {
	// Match JavaScript's trim for deciding whether to quote a key label.
	return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r))
}

func (b *jsonOutlineBuilder) step() error {
	if err := b.ctx.Err(); err != nil {
		return err
	}
	if b.work >= maxJSONOutlineWork {
		return fmt.Errorf("JSON outline exceeds %d source nodes", maxJSONOutlineWork)
	}
	b.work++
	return nil
}

func (b *jsonOutlineBuilder) charge(symbol outlineSymbol, container string) error {
	if b.symbols >= maxJSONOutlineSymbols {
		return fmt.Errorf("JSON outline exceeds %d symbols", maxJSONOutlineSymbols)
	}
	strings := len(symbol.Name) + len(symbol.Detail) + len(container)
	if strings > maxJSONOutlineStringBytes-b.stringBytes {
		return fmt.Errorf("JSON outline strings exceed 4 MiB")
	}
	b.symbols++
	b.stringBytes += strings
	return nil
}
