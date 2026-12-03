package lsp

import (
	"encoding/json"
	"sort"
	"strings"
)

// Keep only the spans of annotations. The open snapshot owns their content.
type jsonSchemaAnnotations struct {
	target                        int32
	title, description, valueType outlineSpan
}

func (b *jsonBindingBuilder) annotations(id int, target outlineSpan) jsonSchemaAnnotations {
	doc := jsonSchemaAnnotations{target: int32(target.Start)}
	object := b.objects[id]
	if object == nil {
		return doc
	}
	for _, field := range []struct {
		key  string
		span *outlineSpan
	}{{"title", &doc.title}, {"description", &doc.description}, {"type", &doc.valueType}} {
		members := object.byName[field.key]
		if len(members) != 1 {
			continue
		}
		v, ok := b.reader.value(members[0].value)
		if ok && (v.kind == "string" || field.key == "type" && v.kind == "array") && v.span.End-v.span.Start <= 16384 {
			*field.span = v.span
		}
	}
	return doc
}

func (r *navigationWork) jsonSchemaHover(b *documentBindings) (any, error) {
	origin, target, ok := b.lookup(r.offset)
	if !ok {
		return nil, nil
	}
	i := sort.Search(len(b.schemaDocs), func(i int) bool { return int(b.schemaDocs[i].target) >= target.Start })
	if i >= len(b.schemaDocs) || int(b.schemaDocs[i].target) != target.Start {
		return nil, nil
	}
	doc := b.schemaDocs[i]
	source := r.snapshot.Text()
	var parts []string
	for i, span := range []outlineSpan{doc.title, doc.valueType, doc.description} {
		if span.End <= span.Start {
			continue
		}
		raw := []byte(source[span.Start:span.End])
		var value string
		if i == 1 && raw[0] == '[' {
			var names []string
			if json.Unmarshal(raw, &names) != nil {
				continue
			}
			value = strings.Join(names, " | ")
		} else if json.Unmarshal(raw, &value) != nil {
			continue
		}
		if value == "" {
			continue
		}
		if i == 1 {
			value = "Type: " + value
		}
		parts = append(parts, value)
	}
	if len(parts) == 0 {
		return nil, nil
	}
	where, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return map[string]any{"range": where, "contents": completionMarkup{Kind: "plaintext", Value: strings.Join(parts, "\n\n")}}, r.ctx.Err()
}
