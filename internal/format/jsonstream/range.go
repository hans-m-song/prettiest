package jsonstream

import (
	"context"
	"errors"
	"strings"

	"prettiest/internal/format"
	"prettiest/internal/syntax"
	"prettiest/internal/work"
)

type rangeSelection struct {
	start, end int
	tree       *syntax.Tree
	treeOffset int
	budget     *work.Budget
}

func (selection *rangeSelection) within(start, end int64) bool {
	return selection != nil && int64(selection.start) >= start && int64(selection.end) <= end
}

// FormatRange validates an object snapshot through EOF, retaining only the
// bounded fragment containing the selection. ErrUnsupported lets the LSP use
// its ordinary range formatter for shapes the object scanner cannot split.
func FormatRange(ctx context.Context, source string, start, end int) (*format.RangeEdit, error) {
	if err := checkInput(ctx, int64(len(source))); err != nil {
		return nil, err
	}
	start, end, err := format.JSONRangeSelection(source, start, end)
	if err != nil || start == end {
		return nil, err
	}
	// The entire root can itself be a selectable unit in a padded snapshot.
	if len(strings.Trim(source, " \t\r\n")) <= maxFragmentBytes {
		return nil, ErrUnsupported
	}
	selection := rangeSelection{start: start, end: end}
	f := formatter{
		ctx:       ctx,
		source:    strings.NewReader(source),
		size:      int64(len(source)),
		selection: &selection,
	}
	if err := f.object(0, f.size, 0); err != nil {
		var syntaxErr *SyntaxError
		if errors.As(err, &syntaxErr) {
			return nil, nil
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil || selection.tree == nil {
		return nil, err
	}
	return format.FormatValidatedJSONRange(ctx, source, selection.tree, selection.treeOffset, start, end, selection.budget)
}
