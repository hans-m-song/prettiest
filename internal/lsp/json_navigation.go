package lsp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"prettiest/internal/languages"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

const maxJSONBindingRows = 100_000

type jsonBindingBuilder struct {
	ctx              context.Context
	source           string
	tree             *syntax.Tree
	reader           jsonOutlineBuilder
	objects          map[int]*jsonBindingObject
	schemas          map[int]struct{}
	targets          map[int]outlineSpan
	ambiguousSchemas map[int]struct{}
	references       []jsonBindingReference
	stringBytes      int
}

type jsonBindingObject struct {
	members []jsonBindingMember
	byName  map[string][]jsonBindingMember
}

type jsonBindingMember struct {
	name  string
	key   outlineSpan
	value int
}

type jsonBindingReference struct {
	origin outlineSpan
	value  string
}

func buildJSONBindings(ctx context.Context, source string) (*documentBindings, error) {
	if ctx == nil {
		return nil, fmt.Errorf("JSON navigation requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("JSON navigation source exceeds 4 MiB")
	}
	language, ok := languages.Lookup("json")
	if !ok {
		return nil, fmt.Errorf("JSON navigation requires the built-in JSON grammar")
	}
	tree, err := parse.Parse(ctx, language, source)
	if err != nil {
		var incomplete *parse.IncompleteError
		if errors.As(err, &incomplete) {
			return &documentBindings{}, nil
		}
		return nil, err
	}

	builder := jsonBindingBuilder{
		ctx: ctx, source: source, tree: tree,
		reader:  jsonOutlineBuilder{ctx: ctx, source: source, tree: tree},
		objects: make(map[int]*jsonBindingObject), schemas: make(map[int]struct{}),
		targets:          make(map[int]outlineSpan),
		ambiguousSchemas: make(map[int]struct{}),
	}
	root, err := builder.reader.root()
	if err != nil {
		return nil, err
	}
	if root.kind != "object" {
		return &documentBindings{}, nil
	}
	rootObject, err := builder.object(root.id)
	if err != nil {
		return nil, err
	}
	rootTarget, isSchema := builder.schemaRootTarget(rootObject)
	if !isSchema {
		return &documentBindings{}, nil
	}
	if err := builder.schema(root.id, rootObject, rootTarget, true, 0); err != nil {
		return nil, err
	}

	rows := make([]bindingOccurrence, 0, min(len(builder.references)*2, maxJSONBindingRows))
	declarations := make(map[outlineSpan]struct{})
	var docs []jsonSchemaAnnotations
	for index, reference := range builder.references {
		if index&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		segments, ok := jsonPointerFragment(reference.value)
		if !ok {
			continue
		}
		targetID, found, ambiguous, err := builder.resolve(root.id, segments)
		if err != nil {
			return nil, err
		}
		if !found || ambiguous {
			continue
		}
		if _, ok := builder.schemas[targetID]; !ok {
			continue
		}
		if _, ok := builder.ambiguousSchemas[targetID]; ok {
			continue
		}
		target, ok := builder.targets[targetID]
		if !ok || target.Start < 0 || target.Start >= target.End || target.End > len(source) {
			continue
		}
		if _, seen := declarations[target]; !seen {
			if len(rows) >= maxJSONBindingRows {
				return nil, fmt.Errorf("JSON navigation exceeds %d binding rows", maxJSONBindingRows)
			}
			rows = append(rows, bindingOccurrence{
				originStart: int32(target.Start), originEnd: int32(target.End),
				targetStart: int32(target.Start), targetEnd: int32(target.End),
			})
			declarations[target] = struct{}{}
			if doc := builder.annotations(targetID, target); doc.title.End > 0 || doc.valueType.End > 0 || doc.description.End > 0 {
				docs = append(docs, doc)
			}
		}
		if len(rows) >= maxJSONBindingRows {
			return nil, fmt.Errorf("JSON navigation exceeds %d binding rows", maxJSONBindingRows)
		}
		rows = append(rows, bindingOccurrence{
			originStart: int32(reference.origin.Start), originEnd: int32(reference.origin.End),
			targetStart: int32(target.Start), targetEnd: int32(target.End),
		})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(rows, compareJSONBindingOccurrence)
	rows = deduplicateJSONBindings(rows)
	slices.SortFunc(docs, func(a, b jsonSchemaAnnotations) int { return int(a.target - b.target) })
	return &documentBindings{entries: rows, schemaDocs: docs}, nil
}

func (b *jsonBindingBuilder) schemaRootTarget(object *jsonBindingObject) (outlineSpan, bool) {
	if members := object.byName["$schema"]; len(members) > 0 {
		if len(members) != 1 {
			return outlineSpan{}, false
		}
		value, ok := b.reader.value(members[0].value)
		if !ok || value.kind != "string" {
			return outlineSpan{}, false
		}
		uri, valid, err := b.decode(value.span)
		if err != nil || !valid || !knownJSONSchemaMetaSchema(uri) {
			// Application manifests commonly use a project-specific "$schema"
			// property. Do not infer that the JSON document is itself a schema.
			return outlineSpan{}, false
		}
		return members[0].key, true
	}
	for _, name := range []string{"$defs", "definitions"} {
		members := object.byName[name]
		if len(members) != 1 {
			continue
		}
		kind, _, _, ok := b.tree.NodeBounds(members[0].value)
		if ok && kind == "object" {
			return members[0].key, true
		}
	}
	return outlineSpan{}, false
}

func knownJSONSchemaMetaSchema(uri string) bool {
	uri = strings.TrimSuffix(uri, "#")
	switch uri {
	case "http://json-schema.org/draft-04/schema",
		"http://json-schema.org/draft-06/schema",
		"http://json-schema.org/draft-07/schema",
		"https://json-schema.org/draft/2019-09/schema",
		"https://json-schema.org/draft/2020-12/schema":
		return true
	default:
		return false
	}
}

func (b *jsonBindingBuilder) schema(id int, object *jsonBindingObject, target outlineSpan, root bool, depth int) error {
	if err := b.reader.step(); err != nil {
		return err
	}
	if depth > maxJSONOutlineDepth {
		return fmt.Errorf("JSON navigation exceeds %d nested schemas", maxJSONOutlineDepth)
	}
	kind, _, _, ok := b.tree.NodeBounds(id)
	if !ok {
		return fmt.Errorf("JSON navigation contains an invalid syntax node")
	}
	if kind == "true" || kind == "false" {
		b.schemas[id] = struct{}{}
		b.targets[id] = target
		return nil
	}
	if kind != "object" {
		return nil
	}
	b.schemas[id] = struct{}{}
	b.targets[id] = target
	if !root && (len(object.byName["$id"]) > 0 || len(object.byName["id"]) > 0) {
		b.ambiguousSchemas[id] = struct{}{}
		return nil
	}

	refs := object.byName["$ref"]
	if len(refs) == 1 {
		value, ok := b.reader.value(refs[0].value)
		if ok && value.kind == "string" {
			if reference, valid, err := b.decode(value.span); err != nil {
				return err
			} else if valid {
				b.references = append(b.references, jsonBindingReference{origin: value.span, value: reference})
			}
		}
	}

	for _, keyword := range jsonSchemaMapKeywords {
		members := object.byName[keyword]
		if len(members) != 1 {
			continue
		}
		mapID := members[0].value
		mapKind, _, _, exists := b.tree.NodeBounds(mapID)
		if !exists || mapKind != "object" {
			continue
		}
		children, err := b.object(mapID)
		if err != nil {
			return err
		}
		for _, child := range children.members {
			if err := b.schemaValue(child.value, child.key, depth+1); err != nil {
				return err
			}
		}
	}
	for _, keyword := range jsonSchemaSingleKeywords {
		members := object.byName[keyword]
		if len(members) != 1 {
			continue
		}
		if err := b.schemaValue(members[0].value, members[0].key, depth+1); err != nil {
			return err
		}
	}
	for _, keyword := range jsonSchemaArrayKeywords {
		members := object.byName[keyword]
		if len(members) != 1 {
			continue
		}
		valueID := members[0].value
		valueKind, _, _, exists := b.tree.NodeBounds(valueID)
		if !exists {
			continue
		}
		if valueKind == "array" {
			array, _ := b.tree.Node(valueID)
			for _, child := range array.Children {
				marker, valid := b.schemaArrayItemTarget(child.Node)
				if !valid {
					continue
				}
				if err := b.schemaValue(child.Node, marker, depth+1); err != nil {
					return err
				}
			}
		} else if keyword == "items" {
			if err := b.schemaValue(valueID, members[0].key, depth+1); err != nil {
				return err
			}
		}
	}
	if dependencies := object.byName["dependencies"]; len(dependencies) == 1 {
		kind, _, _, exists := b.tree.NodeBounds(dependencies[0].value)
		if exists && kind == "object" {
			children, err := b.object(dependencies[0].value)
			if err != nil {
				return err
			}
			for _, child := range children.members {
				if err := b.schemaValue(child.value, child.key, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (b *jsonBindingBuilder) schemaValue(id int, target outlineSpan, depth int) error {
	kind, _, _, ok := b.tree.NodeBounds(id)
	if !ok {
		return nil
	}
	if kind == "object" {
		object, err := b.object(id)
		if err != nil {
			return err
		}
		return b.schema(id, object, target, false, depth)
	}
	if kind == "true" || kind == "false" {
		return b.schema(id, nil, target, false, depth)
	}
	return nil
}

func (b *jsonBindingBuilder) schemaArrayItemTarget(id int) (outlineSpan, bool) {
	value, ok := b.reader.value(id)
	if !ok {
		return outlineSpan{}, false
	}
	if value.kind != "object" {
		return value.span, value.kind == "true" || value.kind == "false"
	}
	node, ok := b.tree.Node(id)
	if !ok {
		return outlineSpan{}, false
	}
	for _, child := range node.Children {
		kind, start, end, ok := b.tree.NodeBounds(child.Node)
		if ok && kind == "{" && start < end && end <= len(b.source) {
			return outlineSpan{Start: start, End: end}, true
		}
	}
	return outlineSpan{}, false
}

func (b *jsonBindingBuilder) object(id int) (*jsonBindingObject, error) {
	if object := b.objects[id]; object != nil {
		return object, nil
	}
	node, ok := b.tree.Node(id)
	if !ok {
		return nil, fmt.Errorf("JSON navigation contains an invalid object")
	}
	object := &jsonBindingObject{byName: make(map[string][]jsonBindingMember)}
	for _, child := range node.Children {
		kind, _, _, exists := b.tree.NodeBounds(child.Node)
		if !exists || kind != "pair" {
			continue
		}
		if err := b.reader.step(); err != nil {
			return nil, err
		}
		pair, ok := b.tree.Node(child.Node)
		if !ok {
			return nil, fmt.Errorf("JSON navigation contains an invalid object member")
		}
		keyID, valueID := -1, -1
		for _, part := range pair.Children {
			switch part.Field {
			case "key":
				keyID = part.Node
			case "value":
				valueID = part.Node
			}
		}
		key, valid := b.reader.value(keyID)
		if !valid || key.kind != "string" || valueID < 0 {
			continue
		}
		name, valid, err := b.decode(key.span)
		if err != nil {
			return nil, err
		}
		if valid {
			member := jsonBindingMember{name: name, key: key.span, value: valueID}
			object.members = append(object.members, member)
			object.byName[name] = append(object.byName[name], member)
		}
	}
	b.objects[id] = object
	return object, nil
}

func (b *jsonBindingBuilder) decode(span outlineSpan) (string, bool, error) {
	if !span.contains(span, len(b.source)) || span.End-span.Start > maxJSONOutlineStringBytes {
		return "", false, nil
	}
	raw := b.source[span.Start:span.End]
	if !utf8.ValidString(raw) {
		return "", false, nil
	}
	_, changed, valid := jsonOutlineEscapeUnpairedSurrogates(raw)
	if !valid || changed {
		return "", false, nil
	}
	value, valid := b.reader.decodeString(span)
	if !valid {
		return "", false, nil
	}
	if len(value) > maxJSONOutlineStringBytes-b.stringBytes {
		return "", false, fmt.Errorf("JSON navigation strings exceed 4 MiB")
	}
	b.stringBytes += len(value)
	return value, true, nil
}

func (b *jsonBindingBuilder) resolve(root int, segments []string) (int, bool, bool, error) {
	current := root
	for _, segment := range segments {
		if err := b.reader.step(); err != nil {
			return 0, false, false, err
		}
		kind, _, _, ok := b.tree.NodeBounds(current)
		if !ok {
			return 0, false, false, nil
		}
		switch kind {
		case "object":
			object, err := b.object(current)
			if err != nil {
				return 0, false, false, err
			}
			members := object.byName[segment]
			if len(members) > 1 {
				return 0, false, true, nil
			}
			if len(members) == 0 {
				return 0, false, false, nil
			}
			current = members[0].value
		case "array":
			index, valid := jsonArrayIndex(segment)
			if !valid {
				return 0, false, false, nil
			}
			array, ok := b.tree.Node(current)
			if !ok {
				return 0, false, false, nil
			}
			found := false
			for _, child := range array.Children {
				_, _, _, exists := b.tree.NodeBounds(child.Node)
				value, valid := b.reader.value(child.Node)
				if !exists || !valid || value.symbolKind() == 0 {
					continue
				}
				if index == 0 {
					current = child.Node
					found = true
					break
				}
				index--
			}
			if !found {
				return 0, false, false, nil
			}
		default:
			return 0, false, false, nil
		}
	}
	return current, true, false, nil
}

func jsonPointerFragment(reference string) ([]string, bool) {
	if !strings.HasPrefix(reference, "#") {
		return nil, false
	}
	fragment, err := url.PathUnescape(reference[1:])
	if err != nil || !utf8.ValidString(fragment) || strings.Contains(fragment, "#") {
		return nil, false
	}
	if fragment == "" {
		return nil, true
	}
	if fragment[0] != '/' {
		return nil, false
	}
	parts := strings.Split(fragment[1:], "/")
	segments := make([]string, len(parts))
	for index, part := range parts {
		segment, ok := decodeJSONPointerSegment(part)
		if !ok {
			return nil, false
		}
		segments[index] = segment
	}
	return segments, true
}

func decodeJSONPointerSegment(segment string) (string, bool) {
	if !strings.Contains(segment, "~") {
		return segment, true
	}
	var decoded strings.Builder
	for index := 0; index < len(segment); index++ {
		if segment[index] != '~' {
			decoded.WriteByte(segment[index])
			continue
		}
		if index+1 >= len(segment) {
			return "", false
		}
		index++
		switch segment[index] {
		case '0':
			decoded.WriteByte('~')
		case '1':
			decoded.WriteByte('/')
		default:
			return "", false
		}
	}
	value := decoded.String()
	return value, utf8.ValidString(value)
}

func jsonArrayIndex(segment string) (int, bool) {
	if segment == "" || (len(segment) > 1 && segment[0] == '0') {
		return 0, false
	}
	for _, digit := range segment {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	index, err := strconv.Atoi(segment)
	return index, err == nil
}

func compareJSONBindingOccurrence(left, right bindingOccurrence) int {
	for _, pair := range [][2]int32{
		{left.originStart, right.originStart}, {left.originEnd, right.originEnd},
		{left.targetStart, right.targetStart}, {left.targetEnd, right.targetEnd},
	} {
		if pair[0] < pair[1] {
			return -1
		}
		if pair[0] > pair[1] {
			return 1
		}
	}
	return 0
}

func deduplicateJSONBindings(rows []bindingOccurrence) []bindingOccurrence {
	if len(rows) < 2 {
		return rows
	}
	write := 1
	for read := 1; read < len(rows); read++ {
		if rows[read] == rows[write-1] {
			continue
		}
		rows[write] = rows[read]
		write++
	}
	return rows[:write]
}

var (
	jsonSchemaMapKeywords    = []string{"$defs", "definitions", "properties", "patternProperties", "dependentSchemas"}
	jsonSchemaSingleKeywords = []string{
		"additionalItems", "additionalProperties", "contains", "contentSchema", "else", "if", "not",
		"propertyNames", "then", "unevaluatedItems", "unevaluatedProperties",
	}
	jsonSchemaArrayKeywords = []string{"allOf", "anyOf", "oneOf", "items", "prefixItems"}
)
