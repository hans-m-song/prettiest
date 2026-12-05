package terraformdocs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type schemaBlock struct {
	Description     string                     `json:"description"`
	Attributes      map[string]schemaAttribute `json:"attributes"`
	BlockTypes      map[string]schemaBlockType `json:"block_types"`
	DescriptionKind string                     `json:"description_kind"`
}

type schemaAttribute struct {
	Type                  json.RawMessage   `json:"type"`
	Description           string            `json:"description"`
	DescriptionKind       string            `json:"description_kind"`
	Required              bool              `json:"required"`
	Optional              bool              `json:"optional"`
	Computed              bool              `json:"computed"`
	Sensitive             bool              `json:"sensitive"`
	Deprecated            bool              `json:"deprecated"`
	WriteOnly             bool              `json:"write_only"`
	DeprecatedDescription string            `json:"deprecated_description"`
	NestedType            *schemaNestedType `json:"nested_type"`
}

type schemaNestedType struct {
	NestingMode string                     `json:"nesting_mode"`
	Attributes  map[string]schemaAttribute `json:"attributes"`
}

type schemaBlockType struct {
	NestingMode string      `json:"nesting_mode"`
	MinItems    int         `json:"min_items"`
	MaxItems    int         `json:"max_items"`
	Block       schemaBlock `json:"block"`
}

// Lookup returns Markdown documentation from this catalog for a provider
// resource or data source. An empty path returns a type synopsis; a nonempty
// path names an attribute or nested block. Unknown entries return an empty
// string.
func (catalog *Catalog) Lookup(provider, kind, typeName string, path []string) string {
	if catalog == nil || (kind != "resource" && kind != "data") || typeName == "" {
		return ""
	}

	emptyPath := len(path) == 0
	path = cleanPath(path)
	if len(path) == 0 && !emptyPath {
		return ""
	}
	block, ok := catalog.loadBlock(provider, kind, typeName)
	if !ok {
		return ""
	}
	if len(path) == 0 {
		return renderSynopsis(kind, typeName, block)
	}

	detail, ok := findDetail(block, path)
	if !ok {
		return ""
	}
	return renderDetail(kind, typeName, path, detail)
}

type schemaDetail struct {
	attribute *schemaAttribute
	blockType *schemaBlockType
}

func (catalog *Catalog) loadBlock(provider, kind, typeName string) (*schemaBlock, bool) {
	providerSchema, ok := catalog.providers[normalizeProviderAddress(provider)]
	if !ok {
		return nil, false
	}
	var location schemaRange
	switch kind {
	case "provider":
		location = providerSchema.config
	case "resource":
		location = providerSchema.types["resource_schemas"][typeName]
	case "data":
		location = providerSchema.types["data_source_schemas"][typeName]
	case "ephemeral":
		location = providerSchema.types["ephemeral_resource_schemas"][typeName]
	case "action":
		location = providerSchema.types["action_schemas"][typeName]
	}
	if location.length <= 0 || location.length > maxCatalogBlockBytes {
		return nil, false
	}
	file, err := os.Open(catalog.path)
	if err != nil {
		return nil, false
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !sameFileSnapshot(catalog.fileInfo, info) {
		return nil, false
	}
	encoded := make([]byte, int(location.length))
	read, err := file.ReadAt(encoded, location.offset)
	if err != nil && !errors.Is(err, io.EOF) || read != len(encoded) {
		return nil, false
	}
	after, err := file.Stat()
	if err != nil || !sameFileSnapshot(catalog.fileInfo, after) {
		return nil, false
	}
	var block schemaBlock
	if err := json.Unmarshal(encoded, &block); err != nil {
		return nil, false
	}
	return &block, true
}

func cleanPath(path []string) []string {
	cleaned := make([]string, 0, len(path))
	for _, part := range path {
		if part == "" || part == "*" || isIndex(part) {
			continue
		}
		cleaned = append(cleaned, part)
	}
	return cleaned
}

func isIndex(part string) bool {
	if part == "0" {
		return true
	}
	if part == "" || part[0] < '1' || part[0] > '9' {
		return false
	}
	for i := 1; i < len(part); i++ {
		if part[i] < '0' || part[i] > '9' {
			return false
		}
	}
	return true
}

func findDetail(block *schemaBlock, path []string) (schemaDetail, bool) {
	if len(path) == 0 || block == nil {
		return schemaDetail{}, false
	}
	name := path[0]
	if attribute, ok := block.Attributes[name]; ok {
		if len(path) == 1 {
			return schemaDetail{attribute: &attribute}, true
		}
		if attribute.NestedType != nil {
			return findAttributeDetail(attribute.NestedType.Attributes, path[1:])
		}
		return findCtyDetail(attribute.Type, path[1:])
	}
	if blockType, ok := block.BlockTypes[name]; ok {
		if len(path) == 1 {
			return schemaDetail{blockType: &blockType}, true
		}
		return findDetail(&blockType.Block, path[1:])
	}
	return schemaDetail{}, false
}

func findAttributeDetail(attributes map[string]schemaAttribute, path []string) (schemaDetail, bool) {
	if len(path) == 0 {
		return schemaDetail{}, false
	}
	attribute, ok := attributes[path[0]]
	if !ok {
		return schemaDetail{}, false
	}
	if len(path) == 1 {
		return schemaDetail{attribute: &attribute}, true
	}
	if attribute.NestedType != nil {
		return findAttributeDetail(attribute.NestedType.Attributes, path[1:])
	}
	return findCtyDetail(attribute.Type, path[1:])
}

func findCtyDetail(raw json.RawMessage, path []string) (schemaDetail, bool) {
	if len(path) == 0 {
		return schemaDetail{}, false
	}
	nested, ok := nestedCtyType(raw, path[0])
	if !ok {
		return schemaDetail{}, false
	}
	if len(path) == 1 {
		attribute := schemaAttribute{Type: nested}
		return schemaDetail{attribute: &attribute}, true
	}
	return findCtyDetail(nested, path[1:])
}

func nestedCtyType(raw json.RawMessage, name string) (json.RawMessage, bool) {
	var encoded []json.RawMessage
	if json.Unmarshal(raw, &encoded) != nil || len(encoded) != 2 {
		return nil, false
	}
	var typeName string
	if json.Unmarshal(encoded[0], &typeName) != nil {
		return nil, false
	}
	if typeName == "list" || typeName == "set" || typeName == "map" {
		return nestedCtyType(encoded[1], name)
	}
	if typeName != "object" {
		return nil, false
	}
	var attributes map[string]json.RawMessage
	if json.Unmarshal(encoded[1], &attributes) != nil {
		return nil, false
	}
	typeValue, ok := attributes[name]
	return typeValue, ok
}

func renderSynopsis(kind, typeName string, block *schemaBlock) string {
	description := strings.TrimSpace(block.Description)
	attributes := len(block.Attributes)
	blocks := len(block.BlockTypes)
	lines := []string{"`" + typeName + "`"}
	if description != "" {
		lines = append(lines, "", description)
	}
	lines = append(lines, "", fmt.Sprintf("`%s` · Provider schema · %d attributes · %d nested blocks",
		kindLabel(kind), attributes, blocks))
	return strings.Join(lines, "\n")
}

func renderDetail(kind, typeName string, path []string, detail schemaDetail) string {
	pathLabel := typeName + "." + strings.Join(path, ".")
	var lines []string
	if detail.attribute != nil {
		attribute := detail.attribute
		metadata := []string{formatType(attribute)}
		metadata = append(metadata, attributeFlags(attribute)...)
		lines = append(lines, "`"+pathLabel+"`", "", strings.Join(metadata, " · "))
		description := strings.TrimSpace(attribute.Description)
		if attribute.DeprecatedDescription != "" {
			deprecation := strings.TrimSpace(attribute.DeprecatedDescription)
			if description != "" {
				description += "\n\nDeprecated: " + deprecation
			} else {
				description = "Deprecated: " + deprecation
			}
		}
		if description != "" {
			lines = append(lines, "", description)
		}
	} else if detail.blockType != nil {
		blockType := detail.blockType
		metadata := []string{blockTypeType(blockType.NestingMode), blockTypeFlag(blockType)}
		if blockType.MaxItems > 0 {
			metadata = append(metadata, fmt.Sprintf("at most %d", blockType.MaxItems))
		}
		lines = append(lines, "`"+pathLabel+"`", "", strings.Join(metadata, " · "))
		description := strings.TrimSpace(blockType.Block.Description)
		if description != "" {
			lines = append(lines, "", description)
		}
	} else {
		return ""
	}

	lines = append(lines, "", fmt.Sprintf("`%s` · Provider schema", kindLabel(kind)))
	return strings.Join(lines, "\n")
}

func attributeFlags(attribute *schemaAttribute) []string {
	flags := make([]string, 0, 6)
	if attribute.Required {
		flags = append(flags, "Required")
	}
	if attribute.Optional {
		flags = append(flags, "Optional")
	}
	if attribute.Computed {
		flags = append(flags, "Computed")
	}
	if attribute.Sensitive {
		flags = append(flags, "Sensitive")
	}
	if attribute.Deprecated {
		flags = append(flags, "Deprecated")
	}
	if attribute.WriteOnly {
		flags = append(flags, "Write-only")
	}
	return flags
}

func formatType(attribute *schemaAttribute) string {
	if attribute.NestedType != nil {
		return blockTypeType(attribute.NestedType.NestingMode)
	}
	var encoded any
	if len(attribute.Type) == 0 || json.Unmarshal(attribute.Type, &encoded) != nil {
		return "dynamic"
	}
	return formatCtyType(encoded, 0)
}

func formatCtyType(encoded any, depth int) string {
	if depth > 5 {
		return "…"
	}
	switch value := encoded.(type) {
	case string:
		return value
	case []any:
		if len(value) != 2 {
			return "dynamic"
		}
		name, ok := value[0].(string)
		if !ok {
			return "dynamic"
		}
		switch name {
		case "list", "set", "map":
			return name + "(" + formatCtyType(value[1], depth+1) + ")"
		case "tuple":
			elements, ok := value[1].([]any)
			if !ok {
				return "tuple"
			}
			parts := make([]string, 0, len(elements))
			for _, element := range elements {
				parts = append(parts, formatCtyType(element, depth+1))
			}
			return "tuple(" + strings.Join(parts, ", ") + ")"
		case "object":
			attributes, ok := value[1].(map[string]any)
			if !ok {
				return "object"
			}
			keys := make([]string, 0, len(attributes))
			for key := range attributes {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			if len(keys) > 4 {
				return "object({…})"
			}
			parts := make([]string, 0, len(keys))
			for _, key := range keys {
				parts = append(parts, key+" = "+formatCtyType(attributes[key], depth+1))
			}
			return "object({" + strings.Join(parts, ", ") + "})"
		default:
			return name
		}
	default:
		return "dynamic"
	}
}

func blockTypeType(mode string) string {
	switch mode {
	case "list", "set", "map":
		return mode + "(object)"
	default:
		return "object"
	}
}

func blockTypeFlag(blockType *schemaBlockType) string {
	if blockType.MinItems > 0 {
		return "Required block"
	}
	return "Optional block"
}

func kindLabel(kind string) string {
	if kind == "data" {
		return "data source"
	}
	return "resource"
}
