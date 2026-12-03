package lsp

import (
	"slices"
	"strings"
	"unicode/utf8"

	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/terraformnav"
)

type terraformCompletionItem struct {
	Label            string   `json:"label"`
	Kind             int      `json:"kind"`
	Detail           string   `json:"detail,omitempty"`
	Documentation    string   `json:"documentation,omitempty"`
	SortText         string   `json:"sortText"`
	TextEdit         textEdit `json:"textEdit"`
	InsertTextFormat int      `json:"insertTextFormat"`
}

// Large modules may declare hundreds of inputs. An incomplete LSP list asks
// the editor to request new matches as the user narrows the prefix.
type argumentCompletionList struct {
	Incomplete bool                      `json:"isIncomplete"`
	Items      []terraformCompletionItem `json:"items"`
}

func completionSummary(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for !utf8.RuneStart(value[limit]) {
		limit--
	}
	return value[:limit] + "…"
}

func (r *navigationWork) completions(idx *terraformnav.Index) (any, error) {
	result := argumentCompletionList{Items: []terraformCompletionItem{}}
	doc := r.documents[r.file]
	if doc == nil {
		return result, nil
	}
	source := doc.Text()
	var span terraformnav.Span
	var candidates []terraformnav.Candidate
	if r.argumentSite.IsTypeLabel() {
		var installed []string
		for _, binding := range append(slices.Clone(r.schema.callers), r.schema.direct) {
			if binding != nil {
				for address := range binding.wanted {
					installed = append(installed, address)
				}
			}
		}
		span, candidates = r.argumentSite.TypeLabelCandidates(idx, r.file, installed, r.providerCatalog)
	} else {
		span, candidates = r.argumentSite.Candidates(idx, r.file, r.providerCatalog)
	}
	if len(candidates) == 0 {
		return result, r.ctx.Err()
	}
	start, err := doc.Position(r.ctx, span.Start)
	if err != nil {
		return nil, err
	}
	end, err := doc.Position(r.ctx, span.End)
	if err != nil {
		return nil, err
	}
	target := textdoc.Range{Start: start, End: end}
	// When correcting an existing key, keep its value or block body intact.
	tail := strings.TrimLeft(source[span.End:], " \t")
	lineStart := strings.LastIndexAny(source[:span.Start], "\r\n") + 1
	besideOpener := strings.HasSuffix(strings.TrimRight(source[lineStart:span.Start], " \t"), "{")
	besideCloser := strings.HasPrefix(tail, "}")
	existing := r.argumentSite.NameOnly()
	remaining := 256 << 10
	for _, candidate := range candidates {
		if err := r.ctx.Err(); err != nil {
			return nil, err
		}
		kind := 10 // CompletionItemKind.Property
		if r.argumentSite.IsTypeLabel() {
			kind = 7 // CompletionItemKind.Class
		} else if candidate.Block {
			kind = 15 // CompletionItemKind.Snippet
		}
		text, format := candidate.Name, 1
		if !existing {
			if r.completionSnippets {
				format = 2
				switch {
				case candidate.Snippet != "":
					text = candidate.Snippet
				case candidate.Block:
					text += " {\n\t$0\n}"
				default:
					text += " = $0"
				}
			} else if candidate.PlainText != "" {
				text = candidate.PlainText
			} else if candidate.Block {
				text += " {\n\t\n}"
			} else {
				text += " = "
			}
			if besideOpener {
				text = "\n\t" + strings.ReplaceAll(text, "\n", "\n\t")
			}
			if besideCloser {
				text += "\n"
			}
		}
		sortKey := "1" + candidate.Name
		if candidate.Required {
			sortKey = "0" + candidate.Name
		}
		detail := completionSummary(candidate.Detail, 512)
		description := completionSummary(candidate.Description, 4096)
		size := 128 + len(candidate.Name)*2 + len(text) + len(detail) + len(description)
		if len(result.Items) == 200 || size > remaining {
			result.Incomplete = true
			break
		}
		remaining -= size
		result.Items = append(result.Items, terraformCompletionItem{
			Label: candidate.Name, Kind: kind, Detail: detail,
			Documentation: description, SortText: sortKey,
			TextEdit: textEdit{Range: target, NewText: text}, InsertTextFormat: format,
		})
	}
	return result, nil
}
