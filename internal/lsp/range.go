package lsp

import (
	"errors"

	formatting "prettiest/internal/format"
	"prettiest/internal/format/jsonstream"
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/syntax"
)

func rangeEdits(t task) ([]textEdit, *protocolError) {
	ctx, selection := t.job.ctx, *t.job.selection
	start, err := t.document.Offset(ctx, selection.Start)
	if err != nil {
		return nil, &protocolError{invalidParams, "invalid range start: " + err.Error()}
	}
	end, err := t.document.Offset(ctx, selection.End)
	if err != nil {
		return nil, &protocolError{invalidParams, "invalid range end: " + err.Error()}
	}
	edit, err := formatRange(t, start, end)
	if err != nil {
		return nil, &protocolError{requestFailed, "range formatting failed or exceeded resource limits"}
	}
	if edit == nil {
		return nil, nil
	}
	from, err := t.document.Position(ctx, edit.Start)
	if err != nil {
		return nil, &protocolError{requestFailed, "cannot map the formatted range"}
	}
	to, err := t.document.Position(ctx, edit.End)
	if err != nil {
		return nil, &protocolError{requestFailed, "cannot map the formatted range"}
	}
	return []textEdit{{Range: textdoc.Range{Start: from, End: to}, NewText: edit.Text}}, nil
}

func formatRange(t task, start, end int) (*formatting.RangeEdit, error) {
	ctx, source := t.job.ctx, t.document.Text()
	if t.language == "typescript" {
		previous, current := t.nativeInput()
		return formatting.FormatTypeScriptRangeSnapshot(ctx, source, start, end, previous, current)
	}
	if t.language != "json" {
		return nil, nil
	}
	var tree *syntax.Tree
	if t.validated {
		tree = t.previous.Tree
	} else if len(source) >= largeJSONThreshold {
		edit, err := jsonstream.FormatRange(ctx, source, start, end)
		if !errors.Is(err, jsonstream.ErrUnsupported) {
			return edit, err
		}
	}
	return formatting.FormatJSONRange(ctx, source, tree, start, end)
}
