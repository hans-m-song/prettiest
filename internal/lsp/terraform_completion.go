package lsp

import (
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/terraformnav"
)

type moduleCompletionItem struct {
	Label            string            `json:"label"`
	Kind             int               `json:"kind"`
	Detail           string            `json:"detail,omitempty"`
	Documentation    *completionMarkup `json:"documentation,omitempty"`
	Edit             textEdit          `json:"textEdit"`
	InsertTextFormat int               `json:"insertTextFormat,omitempty"`
}

type completionMarkup struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type moduleCompletionList struct {
	Incomplete bool                   `json:"isIncomplete"`
	Items      []moduleCompletionItem `json:"items"`
}

func (r *navigationWork) completeTerraform(workspace *terraformnav.Workspace) (any, error) {
	doc := r.documents[r.file]
	site, err := terraformnav.CompletionAt(r.ctx, r.file, doc.Text(), r.offset)
	if err != nil {
		return nil, err
	}
	var index *terraformnav.Index
	if site.NeedsIndex() {
		index, err = workspace.LoadModule(r.ctx, r.root, r.file, r.overlays)
		if err != nil {
			if ctxErr := r.ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			index = nil
		}
	}
	source := doc.Text()
	labels, incomplete, err := site.Labels(r.ctx, index, r.file)
	if err != nil {
		return nil, err
	}
	var variableAttributes []string
	if variablePath, ok := site.VariableAttributeTarget(); ok && index != nil {
		fieldIncomplete := false
		variableAttributes, fieldIncomplete, err = index.VariableAttributeLabels(r.ctx, r.file, variablePath, site.Prefix())
		if err != nil {
			if ctxErr := r.ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			variableAttributes = nil
		}
		incomplete = incomplete || fieldIncomplete
	}
	suggestions := site.ExpressionSuggestions()
	suggestions = append(suggestions, site.TypeSuggestions()...)
	suggestions = append(suggestions, site.BuiltinReferences(r.ctx, r.file, source, r.offset)...)
	result := moduleCompletionList{Incomplete: incomplete, Items: make([]moduleCompletionItem, 0, len(labels)+len(variableAttributes)+len(suggestions))}
	start, err := doc.Position(r.ctx, site.Span.Start)
	if err != nil {
		return nil, err
	}
	end, err := doc.Position(r.ctx, site.Span.End)
	if err != nil {
		return nil, err
	}
	editRange := textdoc.Range{Start: start, End: end}
	const (
		completionKeyword   = 14
		completionReference = 18
	)
	remainingBytes := maxTerraformCompletionBytes
	appendItem := func(item moduleCompletionItem) {
		size := 128 + len(item.Label)*2 + len(item.Edit.NewText) + len(item.Detail)
		if item.Documentation != nil {
			size += len(item.Documentation.Value)
		}
		if len(result.Items) == maxTerraformCompletionItems || size > remainingBytes {
			result.Incomplete = true
			return
		}
		remainingBytes -= size
		result.Items = append(result.Items, item)
	}
	for _, suggestion := range suggestions {
		if err := r.ctx.Err(); err != nil {
			return nil, err
		}
		newText, format := suggestion.PlainText, 1
		if suggestion.Call && site.FollowedByCall() {
			newText = suggestion.Label
		} else if r.completionSnippets && suggestion.Snippet != "" {
			newText, format = suggestion.Snippet, 2
		} else if suggestion.Call && newText == "" {
			newText = suggestion.Label + "()"
		}
		var documentation *completionMarkup
		if suggestion.Documentation != "" {
			documentation = &completionMarkup{Kind: "markdown", Value: suggestion.Documentation}
		}
		appendItem(moduleCompletionItem{
			Label: suggestion.Label, Kind: completionSuggestionKind(suggestion.Kind),
			Detail: suggestion.Detail, Documentation: documentation,
			Edit: textEdit{Range: editRange, NewText: newText}, InsertTextFormat: format,
		})
	}
	for _, field := range site.ResourceMembers(index, r.file, r.providerCatalog) {
		var description *completionMarkup
		if field.Description != "" {
			description = &completionMarkup{Kind: "plaintext", Value: completionSummary(field.Description, 4096)}
		}
		appendItem(moduleCompletionItem{
			Label: field.Name, Kind: 10, Detail: completionSummary(field.Detail, 512), Documentation: description,
			Edit: textEdit{Range: editRange, NewText: field.Name},
		})
	}
	for _, label := range variableAttributes {
		appendItem(moduleCompletionItem{
			Label: label, Kind: 10,
			Edit: textEdit{Range: editRange, NewText: label},
		})
	}
	for _, label := range labels {
		itemKind := completionReference
		if site.Keywords() {
			itemKind = completionKeyword
		}
		appendItem(moduleCompletionItem{
			Label: label, Kind: itemKind, Edit: textEdit{Range: editRange, NewText: label},
		})
	}
	return result, nil
}

const maxTerraformCompletionItems = 200
const maxTerraformCompletionBytes = 64 << 10

func completionSuggestionKind(kind terraformnav.ExpressionSuggestionKind) int {
	switch kind {
	case terraformnav.ExpressionFunction:
		return 3 // CompletionItemKind.Function
	case terraformnav.ExpressionConstant:
		return 21 // CompletionItemKind.Constant
	case terraformnav.ExpressionType:
		return 25 // CompletionItemKind.TypeParameter
	case terraformnav.ExpressionKeyword:
		return 14 // CompletionItemKind.Keyword
	case terraformnav.ExpressionReference:
		return 18 // CompletionItemKind.Reference
	case terraformnav.ExpressionSnippet:
		return 15 // CompletionItemKind.Snippet
	default:
		return 18
	}
}
