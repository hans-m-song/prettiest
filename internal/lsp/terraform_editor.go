package lsp

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/terraformdocs"
	"prettiest/internal/terraformnav"
)

func (r *navigationWork) hover(idx *terraformnav.Index) (any, error) {
	doc := r.documents[r.file]
	if doc == nil {
		return nil, nil
	}
	span, content, found := idx.ModuleInputDocumentation(r.file, r.offset)
	kind := "markdown"
	if !found {
		var resolvers []terraformdocs.Resolver
		if r.schema.direct != nil || len(r.schema.pool) != 0 || len(r.schema.callers) != 0 {
			resolvers = append(resolvers, r.providerCatalog)
		}
		span.Start, span.End, content = idx.DocumentationAt(r.file, doc.Text(), r.offset, resolvers...)
	}
	if content == "" {
		return nil, nil
	}
	from, err := doc.Position(r.ctx, span.Start)
	if err != nil {
		return nil, err
	}
	to, err := doc.Position(r.ctx, span.End)
	if err != nil {
		return nil, err
	}
	return map[string]any{"contents": map[string]string{"kind": kind, "value": content}, "range": textdoc.Range{Start: from, End: to}}, nil
}

func (r *navigationWork) semanticTokens() (any, error) {
	source := r.documents[r.file].Text()
	data := make([]int, 0)
	if len(source) > 4<<20 {
		return map[string]any{"data": data}, nil
	}
	spans := terraformnav.IdentitySpans(r.ctx, r.file, source)
	// Token starts are sorted. Advance a single UTF-16 cursor, including on
	// long lines with many references where rescanning each prefix is costly.
	var offset, line, column, lastLine, lastColumn int
	for _, span := range spans {
		if err := r.ctx.Err(); err != nil {
			return nil, err
		}
		if span[0] < offset || span[1] <= span[0] || span[1] > len(source) {
			continue
		}
		for offset < span[0] {
			switch source[offset] {
			case '\r', '\n':
				if source[offset] == '\r' && offset+1 < span[0] && source[offset+1] == '\n' {
					offset++
				}
				offset++
				line++
				column = 0
			default:
				ch, size := utf8.DecodeRuneInString(source[offset:])
				column += utf16.RuneLen(ch)
				offset += size
			}
		}
		token := source[span[0]:span[1]]
		if strings.ContainsAny(token, "\r\n") {
			continue
		}
		length := 0
		for _, ch := range token {
			length += utf16.RuneLen(ch)
		}
		delta := column
		if line == lastLine {
			delta -= lastColumn
		}
		data = append(data, line-lastLine, delta, length, 0, 0)
		lastLine, lastColumn = line, column
		column += length
		offset = span[1]
	}
	return map[string]any{"data": data}, r.ctx.Err()
}
