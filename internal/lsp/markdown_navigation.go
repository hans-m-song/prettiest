package lsp

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const (
	maxMarkdownNavigationSourceBytes = 4 << 20
	maxMarkdownNavigationLinks       = 100_000
	markdownLinkStartAttr            = "prettiest-link-start"
	markdownLinkEndAttr              = "prettiest-link-end"
)

func buildMarkdownBindings(ctx context.Context, source string) (*documentBindings, error) {
	if ctx == nil {
		return nil, fmt.Errorf("Markdown navigation requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxMarkdownNavigationSourceBytes {
		return nil, fmt.Errorf("Markdown navigation source exceeds 4 MiB")
	}

	outline, err := markdownOutline(ctx, source)
	if err != nil {
		return nil, err
	}
	lines := markdownSourceLines(source)
	table := &documentBindings{entries: make([]bindingOccurrence, 0)}
	headingTargets := make(map[string]outlineSpan)
	usedSlugs := make(map[string]struct{})
	nextSlugSuffix := make(map[string]int)
	var headingDeclarations []outlineSpan
	if err := addMarkdownHeadingTargets(ctx, outline, lines, usedSlugs, nextSlugSuffix, headingTargets, &headingDeclarations, table); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(headingTargets) == 0 {
		return table, nil
	}

	links := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithInlineParsers(
			util.Prioritized(markdownNavigationLinkParser{delegate: parser.NewLinkParser()}, 199),
		)),
	).Parser().Parse(text.NewReader([]byte(source)))
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	linkCount := 0
	err = ast.Walk(links, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if err := ctx.Err(); err != nil {
			return ast.WalkStop, err
		}
		var destination []byte
		switch link := node.(type) {
		case *ast.Link:
			destination = link.Destination
		case *ast.Image:
			destination = link.Destination
		default:
			return ast.WalkContinue, nil
		}
		if len(destination) < 2 || destination[0] != '#' {
			return ast.WalkSkipChildren, nil
		}

		fragment, err := url.PathUnescape(html.UnescapeString(string(destination[1:])))
		if err != nil {
			return ast.WalkSkipChildren, nil
		}
		fragment = strings.ToLower(fragment)
		target, found := headingTargets[fragment]
		if !found {
			return ast.WalkSkipChildren, nil
		}
		origin, ok := markdownLinkDestinationSpan(source, node, destination)
		if !ok {
			return ast.WalkSkipChildren, nil
		}
		if markdownLinkOverlapsHeading(origin, headingDeclarations) {
			return ast.WalkSkipChildren, nil
		}
		if origin.Start < 0 || origin.Start >= origin.End || origin.End > len(source) ||
			target.Start < 0 || target.Start >= target.End || target.End > len(source) {
			return ast.WalkSkipChildren, nil
		}
		if linkCount >= maxMarkdownNavigationLinks {
			return ast.WalkStop, fmt.Errorf("Markdown navigation exceeds %d links", maxMarkdownNavigationLinks)
		}
		linkCount++
		table.entries = append(table.entries, bindingOccurrence{
			originStart: int32(origin.Start), originEnd: int32(origin.End),
			targetStart: int32(target.Start), targetEnd: int32(target.End),
		})
		return ast.WalkSkipChildren, nil
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sort.Slice(table.entries, func(i, j int) bool {
		left, right := table.entries[i], table.entries[j]
		if left.originStart != right.originStart {
			return left.originStart < right.originStart
		}
		if left.originEnd != right.originEnd {
			return left.originEnd < right.originEnd
		}
		if left.targetStart != right.targetStart {
			return left.targetStart < right.targetStart
		}
		return left.targetEnd < right.targetEnd
	})
	return table, nil
}

func addMarkdownHeadingTargets(
	ctx context.Context,
	symbols []outlineSymbol,
	lines []markdownSourceLine,
	used map[string]struct{},
	nextSuffix map[string]int,
	targets map[string]outlineSpan,
	declarations *[]outlineSpan,
	bindings *documentBindings,
) error {
	for _, symbol := range symbols {
		if err := ctx.Err(); err != nil {
			return err
		}
		title, ok := markdownOutlineTitle(symbol.Name)
		if ok {
			line := markdownLineAt(lines, symbol.Range.Start)
			if line >= 0 {
				slug := uniqueMarkdownSlug(markdownGitHubSlug(title), used, nextSuffix)
				span := outlineSpan{Start: lines[line].start, End: lines[line].contentEnd}
				*declarations = append(*declarations, span)
				bindings.entries = append(bindings.entries, bindingOccurrence{
					originStart: int32(span.Start), originEnd: int32(span.End),
					targetStart: int32(span.Start), targetEnd: int32(span.End),
				})
				if _, exists := targets[slug]; !exists {
					targets[slug] = span
				}
			}
		}
		if err := addMarkdownHeadingTargets(ctx, symbol.Children, lines, used, nextSuffix, targets, declarations, bindings); err != nil {
			return err
		}
	}
	return nil
}

func markdownLinkOverlapsHeading(link outlineSpan, declarations []outlineSpan) bool {
	index := sort.Search(len(declarations), func(i int) bool {
		return declarations[i].Start > link.Start
	})
	if index == 0 {
		return false
	}
	heading := declarations[index-1]
	return link.Start < heading.End && heading.Start < link.End
}

func markdownOutlineTitle(name string) (string, bool) {
	level := 0
	for level < len(name) && name[level] == '#' {
		level++
	}
	if level == 0 || level >= len(name) || name[level] != ' ' {
		return "", false
	}
	return name[level+1:], true
}

func markdownGitHubSlug(heading string) string {
	var slug strings.Builder
	for _, r := range strings.TrimSpace(heading) {
		switch {
		case unicode.IsSpace(r):
			slug.WriteByte('-')
		case r == '-' || r == '_':
			slug.WriteRune(r)
		case unicode.IsControl(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
			continue
		default:
			slug.WriteRune(unicode.ToLower(r))
		}
	}
	return slug.String()
}

func uniqueMarkdownSlug(base string, used map[string]struct{}, nextSuffix map[string]int) string {
	if _, exists := used[base]; !exists {
		used[base] = struct{}{}
		if nextSuffix[base] == 0 {
			nextSuffix[base] = 1
		}
		return base
	}
	suffix := nextSuffix[base]
	if suffix < 1 {
		suffix = 1
	}
	for {
		candidate := base + "-" + strconv.Itoa(suffix)
		suffix++
		if _, exists := used[candidate]; exists {
			continue
		}
		used[candidate] = struct{}{}
		nextSuffix[base] = suffix
		return candidate
	}
}

func markdownLinkDestinationSpan(source string, node ast.Node, destination []byte) (outlineSpan, bool) {
	start, startOK := markdownLinkOffset(node, markdownLinkStartAttr)
	end, endOK := markdownLinkOffset(node, markdownLinkEndAttr)
	if !startOK || !endOK || start < 0 || start >= end || end > len(source) {
		return outlineSpan{}, false
	}
	segment := []byte(source[start:end])
	for search := 0; search < len(segment); {
		relative := bytes.Index(segment[search:], destination)
		if relative < 0 {
			return outlineSpan{}, false
		}
		candidate := search + relative
		absolute := start + candidate
		if candidate > 0 && segment[candidate-1] == '<' {
			return outlineSpan{Start: absolute, End: absolute + len(destination)}, true
		}
		prefix := candidate - 1
		for prefix >= 0 && isMarkdownInlineSpace(segment[prefix]) {
			prefix--
		}
		if prefix >= 0 && segment[prefix] == '(' {
			return outlineSpan{Start: absolute, End: absolute + len(destination)}, true
		}
		search = candidate + 1
	}
	return outlineSpan{}, false
}

func markdownLinkOffset(node ast.Node, attribute string) (int, bool) {
	value, ok := node.AttributeString(attribute)
	if !ok {
		return 0, false
	}
	offset, ok := value.(int)
	return offset, ok
}

func isMarkdownInlineSpace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\r' || value == '\n'
}

type markdownNavigationLinkParser struct {
	delegate parser.InlineParser
}

func (p markdownNavigationLinkParser) Trigger() []byte {
	return p.delegate.Trigger()
}

func (p markdownNavigationLinkParser) Parse(parent ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	_, before := reader.Position()
	start := before.Start
	node := p.delegate.Parse(parent, reader, pc)
	if node == nil {
		return nil
	}
	switch node.(type) {
	case *ast.Link, *ast.Image:
		_, after := reader.Position()
		end := after.Start
		if end < start && after.Stop >= start {
			end = after.Stop
		}
		node.SetAttributeString(markdownLinkStartAttr, start)
		node.SetAttributeString(markdownLinkEndAttr, end)
	}
	return node
}
