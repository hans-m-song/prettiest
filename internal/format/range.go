package format

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"prettiest/internal/doc"
	"prettiest/internal/jsonfmt"
	"prettiest/internal/languages"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
	"prettiest/internal/width"
	"prettiest/internal/work"
)

const (
	maxSelectionBytes  = 256 << 10
	maxSelectionPrefix = 64 << 10
	maxSelectionOutput = 1 << 20
)

type RangeEdit struct {
	Start, End int
	Text       string
}

// FormatJSONRange replaces one complete syntax unit in an immutable snapshot.
// Invalid JSON, empty selections and ranges without a bounded syntax unit
// produce no edit.
// A non-nil tree must already have passed JSON validation for this snapshot.
func FormatJSONRange(ctx context.Context, source string, tree *syntax.Tree, start, end int) (*RangeEdit, error) {
	start, end, err := JSONRangeSelection(source, start, end)
	if err != nil || start == end {
		return nil, err
	}
	budget := work.New(ctx)
	if tree == nil {
		language, _ := languages.Lookup("json")
		parsed, err := parse.Recover(ctx, language, source)
		if err != nil {
			return nil, err
		}
		if !parsed.Complete || parsed.Tree == nil || len(parsed.Diagnostics) > 0 {
			return nil, nil
		}
		tree = parsed.Tree
		if err := budget.Use(parsed.WorkUsed()); err != nil {
			return nil, err
		}
		diagnostics, limited, err := jsonfmt.ValidateLimited(tree, budget, 1)
		if err != nil || limited || len(diagnostics) > 0 {
			return nil, err
		}
	}
	return FormatValidatedJSONRange(ctx, source, tree, 0, start, end, budget)
}

// JSONRangeSelection trims whitespace and reports an empty selection for
// ranges outside the formatter's size limit.
func JSONRangeSelection(source string, start, end int) (int, int, error) {
	if start < 0 || end < start || end > len(source) ||
		start < len(source) && !utf8.RuneStart(source[start]) ||
		end < len(source) && !utf8.RuneStart(source[end]) {
		return 0, 0, fmt.Errorf("invalid JSON range")
	}
	if end-start > maxSelectionBytes {
		return 0, 0, nil
	}
	for start < end && jsonSpace(source[start]) {
		start++
	}
	for end > start && jsonSpace(source[end-1]) {
		end--
	}
	return start, end, nil
}

// FormatValidatedJSONRange renders an already validated selection. treeOffset
// maps tree bytes back to the original source, which supplies layout context.
func FormatValidatedJSONRange(ctx context.Context, source string, tree *syntax.Tree, treeOffset, start, end int, budget *work.Budget) (*RangeEdit, error) {
	node, err := selectionNode(tree, budget, start-treeOffset, end-treeOffset)
	if err != nil || node.Type == "" {
		return nil, err
	}
	from, to := node.StartByte+treeOffset, node.EndByte+treeOffset

	prefixStart := max(0, from-maxSelectionPrefix)
	prefix := source[prefixStart:from]
	if lineBreak := strings.LastIndexAny(prefix, "\r\n"); lineBreak >= 0 {
		prefix = prefix[lineBreak+1:]
	} else if prefixStart != 0 {
		return nil, nil
	}
	if strings.ContainsRune(prefix, '\t') {
		return nil, nil
	}
	indent := len(prefix) - len(strings.TrimLeft(prefix, " "))
	column, err := width.Measure(ctx, prefix, budget)
	if err != nil {
		return nil, err
	}
	layout, err := jsonfmt.PrintSelection(tree, node, budget)
	if err != nil {
		return nil, err
	}
	text, err := doc.Render(ctx, layout, doc.Options{
		Width: LineWidth, Indent: IndentWidth, MaxBytes: maxSelectionOutput,
		InitialColumn: column, InitialIndent: indent,
	}, budget)
	if err != nil || text == source[from:to] {
		return nil, err
	}
	return &RangeEdit{Start: from, End: to, Text: text}, nil
}

func selectionNode(tree *syntax.Tree, budget *work.Budget, start, end int) (syntax.Node, error) {
	selected := -1
	id := tree.Root()
	for {
		if err := budget.Use(1); err != nil {
			return syntax.Node{}, err
		}
		kind, _, _, ok := tree.NodeBounds(id)
		if !ok {
			return syntax.Node{}, fmt.Errorf("invalid JSON range tree")
		}
		switch kind {
		case "object", "array", "pair", "string", "number", "true", "false", "null":
			selected = id
		}
		next, ok := tree.NamedChildCovering(id, start, end)
		if !ok {
			break
		}
		id = next
	}
	_, from, to, ok := tree.NodeBounds(selected)
	if !ok || to-from > maxSelectionBytes {
		return syntax.Node{}, nil
	}
	node, _ := tree.Node(selected)
	return node, nil
}

func jsonSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
