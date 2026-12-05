package lsp

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

func markdownNavigationParser() parser.Parser {
	return goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithInlineParsers(util.Prioritized(markdownNavigationLinkParser{delegate: parser.NewLinkParser()}, 199)))).Parser()
}

func (r *navigationWork) markdownCompletions() (any, error) {
	src := r.snapshot.Text()
	none := []moduleCompletionItem{}
	start := strings.LastIndexByte(src[:r.offset], '#')
	if start < 1 || (src[start-1] != '(' && src[start-1] != '<') {
		return none, nil
	}
	prefix := src[start+1 : r.offset]
	if strings.ContainsAny(prefix, " \t\r\n()<>") {
		return none, nil
	}
	decoded, err := url.PathUnescape(prefix)
	if err != nil {
		return none, nil
	}
	end := r.offset
	for end < len(src) && !strings.ContainsRune(" \t\n\r()<>", rune(src[end])) {
		end++
	}
	// Close the destination temporarily when the user is still typing it.
	candidate := src
	if src[start-1] == '<' {
		if !strings.HasPrefix(src[end:], ">)") {
			candidate = src[:end] + ">)" + src[end:]
		}
	} else if !strings.HasPrefix(src[end:], ")") {
		candidate = src[:end] + ")" + src[end:]
	}
	doc := markdownNavigationParser().Parse(text.NewReader([]byte(candidate)))
	found := false
	err = ast.Walk(doc, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if e := r.ctx.Err(); e != nil {
			return ast.WalkStop, e
		}
		if !enter {
			return ast.WalkContinue, nil
		}
		var dest []byte
		switch l := n.(type) {
		case *ast.Link:
			dest = l.Destination
		case *ast.Image:
			dest = l.Destination
		default:
			return ast.WalkContinue, nil
		}
		if len(dest) > 0 && dest[0] == '#' {
			if sp, ok := markdownLinkDestinationSpan(candidate, n, dest); ok && sp.Start == start && sp.End == end {
				found = true
				return ast.WalkStop, nil
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil || !found {
		return none, err
	}
	outline, err := markdownOutline(r.ctx, src)
	if err != nil {
		return nil, err
	}
	headings := map[string]outlineSpan{}
	var declarations []outlineSpan
	err = addMarkdownHeadingTargets(r.ctx, outline, markdownSourceLines(src), map[string]struct{}{}, map[string]int{}, headings, &declarations, &documentBindings{})
	if err != nil {
		return nil, err
	}
	where, err := bufferNavigationRange(r.ctx, r.snapshot, outlineSpan{start, end})
	if err != nil {
		return nil, err
	}
	items := []moduleCompletionItem{}
	bytes := 0
	for slug, sp := range headings {
		if slug == "" || !strings.HasPrefix(slug, strings.ToLower(decoded)) {
			continue
		}
		label := "#" + slug
		detail := src[sp.Start:sp.End]
		bytes += len(label)*2 + len(detail)
		if len(items) >= 4096 || bytes > 1<<20 {
			return nil, fmt.Errorf("the Markdown completion exceeds response budget")
		}
		items = append(items, moduleCompletionItem{Label: label, Kind: 18, Detail: detail, Edit: textEdit{Range: where, NewText: label}})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Label < items[j].Label })
	return items, r.ctx.Err()
}
