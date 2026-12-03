package terraformdocs

import (
	"strconv"
	"strings"
)

// MatchingTypeNames reads the name index without decoding individual schemas.
func (catalog *Catalog) MatchingTypeNames(provider, kind, prefix string) []string {
	if catalog == nil {
		return nil
	}
	group := "resource_schemas"
	if kind == "data" {
		group = "data_source_schemas"
	} else if kind != "resource" {
		return nil
	}
	var names []string
	for name := range catalog.providers[normalizeProviderAddress(provider)].types[group] {
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	return names
}

// SchemaCandidate describes a configurable provider argument or nested block
// at one schema path.
type SchemaCandidate struct {
	Name        string
	Detail      string
	Description string
	Block       bool
	Required    bool
	MaxItems    int
}

// SchemaCandidates lists configurable arguments and nested blocks at path in
// this catalog. Attribute values are configurable when the provider schema
// marks them Optional or Required.
func (catalog *Catalog) SchemaCandidates(provider, kind, typeName string, path []string) []SchemaCandidate {
	return catalog.schemaCandidates(provider, kind, typeName, path, false)
}

// ReadableMembers includes computed results and excludes write-only inputs.
func (catalog *Catalog) ReadableMembers(provider, kind, typeName string) []SchemaCandidate {
	return catalog.schemaCandidates(provider, kind, typeName, nil, true)
}

func (catalog *Catalog) schemaCandidates(provider, kind, typeName string, path []string, reading bool) []SchemaCandidate {
	if catalog == nil || typeName == "" {
		return nil
	}
	root, ok := catalog.loadBlock(provider, kind, typeName)
	if !ok {
		return nil
	}
	block := schemaBlockAtPath(root, path)
	if block == nil {
		return nil
	}

	candidates := make([]SchemaCandidate, 0, len(block.Attributes)+len(block.BlockTypes))
	for name, attribute := range block.Attributes {
		if reading && attribute.WriteOnly || !reading && !attribute.Required && !attribute.Optional {
			continue
		}
		detail := formatType(&attribute)
		flags := attributeFlags(&attribute)
		if len(flags) != 0 {
			detail += " · " + strings.Join(flags, " · ")
		}
		description := strings.TrimSpace(attribute.Description)
		candidates = append(candidates, SchemaCandidate{
			Name:        name,
			Detail:      detail,
			Description: description,
			Required:    attribute.Required,
		})
	}
	for name, nested := range block.BlockTypes {
		detail := blockTypeType(nested.NestingMode) + " · " + blockTypeFlag(&nested)
		if nested.MaxItems > 0 {
			detail += " · at most " + strconv.Itoa(nested.MaxItems)
		}
		description := strings.TrimSpace(nested.Block.Description)
		candidates = append(candidates, SchemaCandidate{
			Name:        name,
			Detail:      detail,
			Description: description,
			Block:       true,
			Required:    nested.MinItems > 0,
			MaxItems:    nested.MaxItems,
		})
	}
	return candidates
}

func schemaBlockAtPath(root *schemaBlock, path []string) *schemaBlock {
	block := root
	for _, name := range path {
		nested, ok := block.BlockTypes[name]
		if !ok {
			return nil
		}
		block = &nested.Block
	}
	return block
}

func appendSchemaPath(path []string, name string) []string {
	result := make([]string, len(path)+1)
	copy(result, path)
	result[len(path)] = name
	return result
}
