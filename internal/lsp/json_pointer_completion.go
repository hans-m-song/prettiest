package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"prettiest/internal/languages"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
	"prettiest/internal/table"
)

const (
	maxJSONPointerCompletionItems = 4096
	maxJSONPointerCompletionBytes = 1 << 20
)

func (r *navigationWork) jsonPointerCompletion() (any, error) {
	empty := []moduleCompletionItem{}
	if r.ctx == nil {
		return nil, fmt.Errorf("JSON pointer completion requires a context")
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if r.snapshot == nil {
		return nil, fmt.Errorf("JSON pointer completion requires a document snapshot")
	}
	source := r.snapshot.Text()
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("JSON pointer completion source exceeds 4 MiB")
	}
	if r.offset < 0 || r.offset > len(source) {
		return empty, nil
	}
	language, ok := languages.Lookup("json")
	if !ok {
		return nil, fmt.Errorf("JSON pointer completion requires the built-in JSON grammar")
	}
	tree, candidateSource, ok, err := jsonPointerCompletionTree(r.ctx, language, source, r.offset)
	if err != nil || !ok {
		return empty, err
	}
	reader := jsonOutlineBuilder{ctx: r.ctx, tree: tree, source: candidateSource}
	builder := jsonBindingBuilder{
		ctx: r.ctx, source: candidateSource, tree: tree, reader: reader,
		objects: make(map[int]*jsonBindingObject), schemas: make(map[int]struct{}),
		targets: make(map[int]outlineSpan), ambiguousSchemas: make(map[int]struct{}),
	}
	root, err := builder.reader.root()
	if err != nil {
		return nil, err
	}
	if root.kind != "object" {
		return empty, nil
	}
	rootObject, err := builder.object(root.id)
	if err != nil {
		return nil, err
	}
	rootTarget, isSchema := builder.schemaRootTarget(rootObject)
	if !isSchema {
		return empty, nil
	}
	if err := builder.schema(root.id, rootObject, rootTarget, true, 0); err != nil {
		return nil, err
	}

	var active *jsonBindingReference
	for index := range builder.references {
		if index&255 == 0 {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
		}
		origin := builder.references[index].origin
		if origin.Start < 0 || origin.End > len(candidateSource) || origin.Start >= origin.End {
			continue
		}
		if r.offset >= origin.Start+1 && r.offset <= origin.End-1 {
			if active != nil {
				return empty, nil
			}
			active = &builder.references[index]
		}
	}
	if active == nil {
		return empty, nil
	}
	prefix, ok := jsonPointerCompletionStringPrefix(source, active.origin, r.offset)
	if !ok {
		return empty, nil
	}
	prefix, err = url.PathUnescape(prefix)
	if err != nil || !utf8.ValidString(prefix) {
		return empty, nil
	}
	if !strings.HasPrefix(prefix, "#") || strings.Contains(prefix[1:], "#") {
		return empty, nil
	}

	items := make([]moduleCompletionItem, 0)
	for _, keyword := range []string{"$defs", "definitions"} {
		containers := rootObject.byName[keyword]
		if len(containers) != 1 {
			continue
		}
		kind, _, _, exists := tree.NodeBounds(containers[0].value)
		if !exists || kind != "object" {
			continue
		}
		definitions, err := builder.object(containers[0].value)
		if err != nil {
			return nil, err
		}
		for _, definition := range definitions.members {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
			if len(definitions.byName[definition.name]) != 1 || strings.Contains(definition.name, "#") {
				continue
			}
			if _, schema := builder.schemas[definition.value]; !schema {
				continue
			}
			if _, ambiguous := builder.ambiguousSchemas[definition.value]; ambiguous {
				continue
			}
			label := jsonSchemaPointerLabel(keyword, definition.name)
			match, err := url.PathUnescape(label)
			if err != nil || !strings.HasPrefix(match, prefix) {
				continue
			}
			items = append(items, moduleCompletionItem{Label: label, Kind: 18, Detail: "JSON Schema definition"})
			if len(items) > maxJSONPointerCompletionItems {
				return nil, fmt.Errorf("JSON pointer completion exceeds %d items", maxJSONPointerCompletionItems)
			}
		}
	}
	slices.SortFunc(items, func(left, right moduleCompletionItem) int {
		return strings.Compare(left.Label, right.Label)
	})
	span := outlineSpan{Start: active.origin.Start + 1, End: active.origin.End - 1}
	if span.End > len(source) {
		span.End = len(source)
	}
	editRange, err := bufferNavigationRange(r.ctx, r.snapshot, span)
	if err != nil {
		return nil, err
	}
	result := make([]moduleCompletionItem, 0, len(items))
	bytes := 0
	for _, candidate := range items {
		if err := r.ctx.Err(); err != nil {
			return nil, err
		}
		bytes += len(candidate.Label)*2 + len(candidate.Detail) + 128
		if bytes > maxJSONPointerCompletionBytes {
			return nil, fmt.Errorf("JSON pointer completion exceeds 1 MiB")
		}
		candidate.Edit = textEdit{Range: editRange, NewText: candidate.Label}
		result = append(result, candidate)
	}
	return result, r.ctx.Err()
}

func jsonPointerCompletionTree(ctx context.Context, language *table.Language, source string, offset int) (*syntax.Tree, string, bool, error) {
	tree, err := parse.Parse(ctx, language, source)
	if err == nil {
		return tree, source, true, nil
	}
	var incomplete *parse.IncompleteError
	if !errors.As(err, &incomplete) {
		return nil, "", false, err
	}
	candidate, _, ok := closeJSONPointerCompletionSource(source, offset)
	if !ok {
		return nil, "", false, nil
	}
	tree, err = parse.Parse(ctx, language, candidate)
	if err == nil {
		return tree, candidate, true, nil
	}
	if errors.As(err, &incomplete) {
		return nil, "", false, nil
	}
	return nil, "", false, err
}

func jsonPointerCompletionStringPrefix(source string, span outlineSpan, offset int) (string, bool) {
	if span.Start < 0 || offset < span.Start+1 || offset > span.End-1 || offset > len(source) {
		return "", false
	}
	raw := source[span.Start:offset] + `"`
	var decoded string
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return "", false
	}
	return decoded, true
}

func jsonSchemaPointerLabel(keyword, name string) string {
	name = strings.ReplaceAll(name, "~", "~0")
	name = strings.ReplaceAll(name, "/", "~1")
	return "#/" + keyword + "/" + url.PathEscape(name)
}

func closeJSONPointerCompletionSource(source string, offset int) (string, outlineSpan, bool) {
	stack := make([]byte, 0, 64)
	stringStart := -1
	var cursorString outlineSpan
	inString := false
	escaped := false
	for index := 0; index < len(source); index++ {
		char := source[index]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch char {
			case '\\':
				escaped = true
			case '"':
				inString = false
				if offset >= stringStart+1 && offset <= index {
					cursorString = outlineSpan{Start: stringStart, End: index + 1}
				}
			}
			continue
		}
		switch char {
		case '"':
			inString = true
			stringStart = index
		case '{', '[':
			stack = append(stack, char)
		case '}', ']':
			if len(stack) == 0 || (char == '}' && stack[len(stack)-1] != '{') || (char == ']' && stack[len(stack)-1] != '[') {
				return "", outlineSpan{}, false
			}
			stack = stack[:len(stack)-1]
		}
	}
	if inString {
		if escaped || offset < stringStart+1 || offset > len(source) {
			return "", outlineSpan{}, false
		}
		cursorString = outlineSpan{Start: stringStart, End: len(source) + 1}
	}
	if cursorString.End == 0 {
		return "", outlineSpan{}, false
	}
	candidate := source
	if inString {
		candidate += `"`
	}
	for index := len(stack) - 1; index >= 0; index-- {
		if stack[index] == '{' {
			candidate += "}"
		} else {
			candidate += "]"
		}
	}
	if len(candidate) > maxOutlineSourceBytes {
		return "", outlineSpan{}, false
	}
	return candidate, cursorString, true
}
