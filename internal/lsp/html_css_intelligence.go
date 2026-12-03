package lsp

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"

	ts "github.com/odvcencio/gotreesitter"
	cssgrammar "github.com/odvcencio/gotreesitter/grammars/css"
	htmlgrammar "github.com/odvcencio/gotreesitter/grammars/html"
)

const (
	maxHTMLCSSCompletionItems = 4096
	maxHTMLCSSCompletionBytes = 1 << 20
	maxHTMLCSSHoverBytes      = 4096
	maxHTMLCSSTraversalNodes  = 250_000
	maxHTMLCSSTraversalDepth  = 512
)

type htmlHrefCompletionContext struct {
	value     outlineSpan
	base      bool
	found     bool
	ambiguous bool
}

func (r *navigationWork) htmlFragmentCompletion() (any, error) {
	empty := []moduleCompletionItem{}
	if r.ctx == nil {
		return nil, fmt.Errorf("HTML fragment completion requires a context")
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if r.snapshot == nil {
		return nil, fmt.Errorf("HTML fragment completion requires a document snapshot")
	}
	source := r.snapshot.Text()
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("HTML fragment completion source exceeds 4 MiB")
	}
	if r.offset < 0 || r.offset > len(source) {
		return empty, nil
	}
	tree, candidateSource, hrefContext, ok, err := htmlFragmentCompletionTree(r.ctx, source, r.offset)
	if err != nil || !ok {
		return empty, err
	}
	defer tree.Release()
	if hrefContext.base || !hrefContext.found {
		return empty, nil
	}
	if hrefContext.value.Start < 0 || hrefContext.value.Start > r.offset || hrefContext.value.End < r.offset || hrefContext.value.End > len(source) {
		return empty, nil
	}
	prefix := html.UnescapeString(source[hrefContext.value.Start:r.offset])
	if !strings.HasPrefix(prefix, "#") {
		return empty, nil
	}
	prefix, err = url.PathUnescape(prefix[1:])
	if err != nil || !utf8.ValidString(prefix) {
		return empty, nil
	}
	bindings, err := buildHTMLBindings(r.ctx, candidateSource)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	labels := make([]string, 0)
	for _, entry := range bindings.entries {
		if entry.originStart != entry.targetStart || entry.originEnd != entry.targetEnd {
			continue
		}
		span := outlineSpan{Start: int(entry.targetStart), End: int(entry.targetEnd)}
		if span.Start < 0 || span.Start >= span.End || span.End > len(candidateSource) {
			continue
		}
		id := html.UnescapeString(candidateSource[span.Start:span.End])
		if id == "" {
			continue
		}
		label := "#" + htmlFragmentPathEscape(id)
		match, err := url.PathUnescape(label[1:])
		if err != nil || !strings.HasPrefix(match, prefix) {
			continue
		}
		if _, duplicate := seen[label]; duplicate {
			continue
		}
		seen[label] = struct{}{}
		labels = append(labels, label)
		if len(labels) > maxHTMLCSSCompletionItems {
			return nil, fmt.Errorf("HTML fragment completion exceeds %d items", maxHTMLCSSCompletionItems)
		}
	}
	sort.Strings(labels)
	editRange, err := bufferNavigationRange(r.ctx, r.snapshot, hrefContext.value)
	if err != nil {
		return nil, err
	}
	items := make([]moduleCompletionItem, 0, len(labels))
	bytes := 0
	for _, label := range labels {
		if err := r.ctx.Err(); err != nil {
			return nil, err
		}
		bytes += len(label)*2 + len(label) + 128
		if bytes > maxHTMLCSSCompletionBytes {
			return nil, fmt.Errorf("HTML fragment completion exceeds 1 MiB")
		}
		items = append(items, moduleCompletionItem{
			Label: label, Kind: 18, Detail: "HTML fragment",
			Edit: textEdit{Range: editRange, NewText: label},
		})
	}
	return items, r.ctx.Err()
}

func htmlFragmentPathEscape(id string) string {
	escaped := url.PathEscape(id)
	return strings.NewReplacer("&", "%26", "'", "%27", `"`, "%22").Replace(escaped)
}

func htmlFragmentCompletionTree(ctx context.Context, source string, offset int) (*ts.Tree, string, htmlHrefCompletionContext, bool, error) {
	grammar := htmlgrammar.Language()
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err == nil {
		active, err := findHTMLHrefCompletionContext(ctx, tree, source, offset)
		if err != nil {
			tree.Release()
			return nil, "", htmlHrefCompletionContext{}, false, err
		}
		if active.found || active.base || offset != len(source) {
			return tree, source, active, true, nil
		}
		tree.Release()
	}
	if ctx.Err() != nil {
		return nil, "", htmlHrefCompletionContext{}, false, ctx.Err()
	}
	if offset != len(source) {
		return nil, "", htmlHrefCompletionContext{}, false, nil
	}
	for _, suffix := range []string{`"></a>`, `'></a>`, `></a>`, `"/>`, `'>`, `">`, `'`, `"`, `>`} {
		candidate := source + suffix
		if len(candidate) > maxOutlineSourceBytes {
			continue
		}
		tree, err := documentSyntaxTree(ctx, candidate, grammar)
		if err == nil {
			active, err := findHTMLHrefCompletionContext(ctx, tree, candidate, offset)
			if err != nil {
				tree.Release()
				return nil, "", htmlHrefCompletionContext{}, false, err
			}
			if active.found || active.base {
				return tree, candidate, active, true, nil
			}
			tree.Release()
		}
		if ctx.Err() != nil {
			return nil, "", htmlHrefCompletionContext{}, false, ctx.Err()
		}
	}
	return nil, "", htmlHrefCompletionContext{}, false, nil
}

func findHTMLHrefCompletionContext(ctx context.Context, tree *ts.Tree, source string, offset int) (htmlHrefCompletionContext, error) {
	grammar := htmlgrammar.Language()
	result := htmlHrefCompletionContext{}
	visited := 0
	var visit func(*ts.Node, int) error
	visit = func(node *ts.Node, depth int) error {
		if node == nil {
			return nil
		}
		visited++
		if depth > maxHTMLCSSTraversalDepth || visited > maxHTMLCSSTraversalNodes {
			return fmt.Errorf("HTML fragment completion exceeds syntax traversal limit")
		}
		if visited&127 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		typ := node.Type(grammar)
		if typ == "element" || typ == "script_element" || typ == "style_element" {
			opening := node.NamedChild(0)
			if opening != nil && opening.Type(grammar) == "start_tag" {
				tag := htmlTagName(source, opening, grammar)
				if strings.EqualFold(tag, "template") {
					return visit(opening, depth+1)
				}
			}
		}
		if typ == "start_tag" || typ == "self_closing_tag" {
			tag := strings.ToLower(htmlTagName(source, node, grammar))
			seen := make(map[string]bool)
			for index := 0; index < node.NamedChildCount(); index++ {
				child := node.NamedChild(index)
				if child == nil || child.Type(grammar) != "attribute" || child.NamedChildCount() == 0 {
					continue
				}
				nameNode := child.NamedChild(0)
				name := strings.ToLower(source[nameNode.StartByte():nameNode.EndByte()])
				if seen[name] {
					continue
				}
				seen[name] = true
				if tag == "base" && name == "href" {
					result.base = true
				}
				if name != "href" || (tag != "a" && tag != "area") || child.HasErrorOrMissing() || child.NamedChildCount() != 2 {
					continue
				}
				value := child.NamedChild(1)
				if value.Type(grammar) == "quoted_attribute_value" {
					if value.NamedChildCount() != 1 {
						continue
					}
					value = value.NamedChild(0)
				}
				if value.Type(grammar) != "attribute_value" {
					continue
				}
				span := outlineSpan{Start: int(value.StartByte()), End: int(value.EndByte())}
				if offset >= span.Start && offset <= span.End {
					if result.found {
						result.ambiguous = true
						return nil
					}
					result.value = span
					result.found = true
				}
			}
			return nil
		}
		for index := 0; index < node.NamedChildCount(); index++ {
			if err := visit(node.NamedChild(index), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(tree.RootNode(), 0); err != nil {
		return htmlHrefCompletionContext{}, err
	}
	if result.ambiguous {
		result.found = false
	}
	return result, ctx.Err()
}

func htmlTagName(source string, node *ts.Node, grammar *ts.Language) string {
	for index := 0; index < node.NamedChildCount(); index++ {
		child := node.NamedChild(index)
		if child != nil && child.Type(grammar) == "tag_name" && child.EndByte() <= uint32(len(source)) {
			return source[child.StartByte():child.EndByte()]
		}
	}
	return ""
}

func (r *navigationWork) cssVariableCompletion() (any, error) {
	empty := []moduleCompletionItem{}
	if r.ctx == nil {
		return nil, fmt.Errorf("CSS variable completion requires a context")
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if r.snapshot == nil {
		return nil, fmt.Errorf("CSS variable completion requires a document snapshot")
	}
	source := r.snapshot.Text()
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("CSS variable completion source exceeds 4 MiB")
	}
	if r.offset < 0 || r.offset > len(source) {
		return empty, nil
	}
	tree, candidateSource, ok, err := cssCompletionTree(r.ctx, source, r.offset)
	if err != nil || !ok {
		return empty, err
	}
	span, prefix, found, err := findCSSVariableCompletionContext(r.ctx, tree, candidateSource, r.offset)
	if err == nil && !found && candidateSource == source && r.offset == len(source) {
		tree.Release()
		tree, candidateSource, ok, err = cssCompletionCandidateTree(r.ctx, source)
		if err != nil || !ok {
			return empty, err
		}
		span, prefix, found, err = findCSSVariableCompletionContext(r.ctx, tree, candidateSource, r.offset)
	}
	defer tree.Release()
	if err != nil || !found || span.Start < 0 || span.Start > r.offset || span.End < r.offset || span.End > len(source) {
		return empty, err
	}
	bindings, err := buildCSSBindings(r.ctx, candidateSource)
	if err != nil {
		return nil, err
	}
	labels := make([]string, 0)
	seen := make(map[string]struct{})
	for _, entry := range bindings.entries {
		if entry.originStart != entry.targetStart || entry.originEnd != entry.targetEnd {
			continue
		}
		start, end := int(entry.targetStart), int(entry.targetEnd)
		if start < 0 || start >= end || end > len(candidateSource) {
			continue
		}
		name := candidateSource[start:end]
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		labels = append(labels, name)
		if len(labels) > maxHTMLCSSCompletionItems {
			return nil, fmt.Errorf("CSS variable completion exceeds %d items", maxHTMLCSSCompletionItems)
		}
	}
	sort.Strings(labels)
	editRange, err := bufferNavigationRange(r.ctx, r.snapshot, span)
	if err != nil {
		return nil, err
	}
	items := make([]moduleCompletionItem, 0, len(labels))
	bytes := 0
	for _, label := range labels {
		if err := r.ctx.Err(); err != nil {
			return nil, err
		}
		bytes += len(label)*3 + 128
		if bytes > maxHTMLCSSCompletionBytes {
			return nil, fmt.Errorf("CSS variable completion exceeds 1 MiB")
		}
		items = append(items, moduleCompletionItem{
			Label: label, Kind: 6, Detail: "CSS custom property",
			Edit: textEdit{Range: editRange, NewText: label},
		})
	}
	return items, r.ctx.Err()
}

func cssCompletionTree(ctx context.Context, source string, offset int) (*ts.Tree, string, bool, error) {
	grammar := cssgrammar.Language()
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err == nil {
		return tree, source, true, nil
	}
	if ctx.Err() != nil {
		return nil, "", false, ctx.Err()
	}
	if offset != len(source) {
		return nil, "", false, nil
	}
	return cssCompletionCandidateTree(ctx, source)
}

func cssCompletionCandidateTree(ctx context.Context, source string) (*ts.Tree, string, bool, error) {
	grammar := cssgrammar.Language()
	candidate := source + ")"
	closers, ok := cssCompletionClosers(candidate)
	if !ok || len(candidate)+len(closers) > maxOutlineSourceBytes {
		return nil, "", false, nil
	}
	candidate += closers
	tree, err := documentSyntaxTree(ctx, candidate, grammar)
	if err == nil {
		return tree, candidate, true, nil
	}
	if ctx.Err() != nil {
		return nil, "", false, ctx.Err()
	}
	return nil, "", false, nil
}

func cssCompletionClosers(source string) (string, bool) {
	stack := make([]byte, 0, 32)
	inString := byte(0)
	escaped, comment := false, false
	for index := 0; index < len(source); index++ {
		char := source[index]
		if comment {
			if char == '*' && index+1 < len(source) && source[index+1] == '/' {
				comment = false
				index++
			}
			continue
		}
		if inString != 0 {
			if escaped {
				escaped = false
				continue
			}
			switch char {
			case '\\':
				escaped = true
			case inString:
				inString = 0
			}
			continue
		}
		if char == '/' && index+1 < len(source) && source[index+1] == '*' {
			comment = true
			index++
			continue
		}
		switch char {
		case '\'', '"':
			inString = char
		case '(', '[', '{':
			stack = append(stack, char)
		case ')', ']', '}':
			if len(stack) == 0 || (char == ')' && stack[len(stack)-1] != '(') || (char == ']' && stack[len(stack)-1] != '[') || (char == '}' && stack[len(stack)-1] != '{') {
				return "", false
			}
			stack = stack[:len(stack)-1]
		}
	}
	if inString != 0 || comment {
		return "", false
	}
	var closers strings.Builder
	for index := len(stack) - 1; index >= 0; index-- {
		switch stack[index] {
		case '(':
			closers.WriteByte(')')
		case '[':
			closers.WriteByte(']')
		case '{':
			closers.WriteByte('}')
		}
	}
	return closers.String(), true
}

func findCSSVariableCompletionContext(ctx context.Context, tree *ts.Tree, source string, offset int) (outlineSpan, string, bool, error) {
	grammar := cssgrammar.Language()
	var span outlineSpan
	var prefix string
	found := false
	visited := 0
	var visit func(*ts.Node, int) error
	visit = func(node *ts.Node, depth int) error {
		if node == nil || found {
			return nil
		}
		visited++
		if depth > maxHTMLCSSTraversalDepth || visited > maxHTMLCSSTraversalNodes {
			return fmt.Errorf("CSS variable completion exceeds syntax traversal limit")
		}
		if visited&127 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if node.Type(grammar) == "call_expression" {
			fn, args := node.NamedChild(0), node.NamedChild(1)
			if fn != nil && args != nil && strings.EqualFold(source[fn.StartByte():fn.EndByte()], "var") && args.Type(grammar) == "arguments" && !args.HasErrorOrMissing() {
				for index := 0; index < args.NamedChildCount(); index++ {
					argument := args.NamedChild(index)
					if argument.Type(grammar) == "comment" {
						continue
					}
					if argument.Type(grammar) == "plain_value" {
						candidate := outlineSpan{Start: int(argument.StartByte()), End: int(argument.EndByte())}
						if offset >= candidate.Start && offset <= candidate.End {
							name := source[candidate.Start:candidate.End]
							if strings.HasPrefix(name, "--") && !strings.Contains(name, "\\") && offset >= candidate.Start {
								span, prefix, found = candidate, source[candidate.Start:offset], true
							}
						}
					}
					break
				}
			}
		}
		for index := 0; index < node.NamedChildCount() && !found; index++ {
			if err := visit(node.NamedChild(index), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(tree.RootNode(), 0); err != nil {
		return outlineSpan{}, "", false, err
	}
	return span, prefix, found, ctx.Err()
}

func (r *navigationWork) htmlCSSHover(bindings *documentBindings) (any, error) {
	if r.ctx == nil {
		return nil, fmt.Errorf("HTML/CSS hover requires a context")
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if r.snapshot == nil || bindings == nil {
		return nil, nil
	}
	origin, target, ok := bindings.lookup(r.offset)
	if !ok {
		return nil, nil
	}
	source := r.snapshot.Text()
	if len(source) > maxOutlineSourceBytes || target.Start < 0 || target.Start >= target.End || target.End > len(source) {
		return nil, nil
	}
	var grammar *ts.Language
	switch r.snapshot.LanguageID() {
	case "html":
		grammar = htmlgrammar.Language()
	case "css":
		grammar = cssgrammar.Language()
	default:
		return nil, nil
	}
	tree, err := documentSyntaxTree(r.ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	node := tree.RootNode().NamedDescendantForByteRange(uint32(target.Start), uint32(target.End))
	for node != nil && !htmlCSSHoverTarget(node.Type(grammar), r.snapshot.LanguageID()) {
		node = node.Parent()
	}
	if node == nil || node.StartByte() >= node.EndByte() || node.EndByte() > uint32(len(source)) {
		return nil, nil
	}
	preview := strings.TrimSpace(source[node.StartByte():node.EndByte()])
	if preview == "" {
		return nil, nil
	}
	if len(preview) > maxHTMLCSSHoverBytes {
		preview = boundedHoverPreview(preview)
	}
	where, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return map[string]any{"range": where, "contents": completionMarkup{Kind: "plaintext", Value: preview}}, r.ctx.Err()
}

func htmlCSSHoverTarget(nodeType, languageID string) bool {
	switch languageID {
	case "html":
		return nodeType == "start_tag" || nodeType == "self_closing_tag"
	case "css":
		return nodeType == "declaration"
	default:
		return false
	}
}
