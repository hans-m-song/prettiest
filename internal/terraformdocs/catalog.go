package terraformdocs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxCatalogBytes        = 128 << 20
	maxCatalogBlockBytes   = 8 << 20
	maxCatalogProviders    = 4096
	maxCatalogTypeSchemas  = 100_000
	maxCatalogObjectFields = 1024
	maxCatalogJSONDepth    = 128
)

// Catalog indexes one terraform providers schema -json file. It stores byte
// ranges rather than decoded provider schemas; each lookup reads and decodes
// only the requested type. Catalog values have no mutable shared state.
type Catalog struct {
	path      string
	fileInfo  os.FileInfo
	providers map[string]providerSchemas
	versions  map[string]string
}

type providerSchemas struct {
	config schemaRange
	types  map[string]map[string]schemaRange
}

type schemaRange struct {
	offset int64
	length int64
}

// Open reads and indexes a Terraform provider schema JSON file. The file must
// be a regular, nonsymlink file no larger than 128 MiB and contain provider_schemas.
func Open(path string) (*Catalog, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve provider schema path: %w", err)
	}
	lstat, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("stat provider schema path: %w", err)
	}
	if !lstat.Mode().IsRegular() || lstat.Size() < 1 || lstat.Size() > maxCatalogBytes {
		return nil, errors.New("provider schema must be a nonempty regular file no larger than 128 MiB")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open provider schema: %w", err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat provider schema: %w", err)
	}
	if !info.Mode().IsRegular() || !os.SameFile(lstat, info) || info.Size() < 1 || info.Size() > maxCatalogBytes {
		return nil, errors.New("provider schema path must refer to a nonempty regular file no larger than 128 MiB")
	}
	catalog := &Catalog{
		path:      path,
		fileInfo:  info,
		providers: make(map[string]providerSchemas),
	}
	decoder := json.NewDecoder(file)
	if err := catalog.index(decoder); err != nil {
		return nil, fmt.Errorf("index provider schema: %w", err)
	}
	after, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("restat provider schema: %w", err)
	}
	if !sameFileSnapshot(info, after) {
		return nil, errors.New("provider schema changed while it was being indexed")
	}
	return catalog, nil
}

func sameFileSnapshot(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (catalog *Catalog) index(decoder *json.Decoder) error {
	opening, err := decoder.Token()
	if err != nil || !isJSONDelimiter(opening, '{') {
		return errors.New("expected a JSON object")
	}
	seen := make(map[string]struct{})
	providerSchemasFound := false
	for decoder.More() {
		key, value, err := nextObjectEntry(decoder)
		if err != nil {
			return err
		}
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("duplicate top-level field %q", key)
		}
		if len(seen) == maxCatalogObjectFields {
			return errors.New("provider schema has too many top-level fields")
		}
		seen[key] = struct{}{}
		if key == "prettiest_provider_versions" {
			if !isJSONDelimiter(value, '{') {
				return errors.New("invalid cached provider versions")
			}
			catalog.versions = make(map[string]string)
			for decoder.More() {
				address, token, err := nextObjectEntry(decoder)
				version, ok := token.(string)
				if err != nil || !ok || len(catalog.versions) >= maxCatalogProviders {
					return errors.New("invalid cached provider version entry")
				}
				catalog.versions[address] = version
			}
			if err := consumeJSONDelimiter(decoder, '}'); err != nil {
				return err
			}
			continue
		}
		if key == "provider_schemas" {
			providerSchemasFound = true
			if !isJSONDelimiter(value, '{') {
				return errors.New("provider_schemas must be an object")
			}
			if err := catalog.indexProviders(decoder); err != nil {
				return err
			}
			continue
		}
		if err := skipJSONValue(decoder, value, 0); err != nil {
			return err
		}
	}
	if err := consumeJSONDelimiter(decoder, '}'); err != nil {
		return err
	}
	if !providerSchemasFound {
		return errors.New("missing provider_schemas object")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("unexpected data after provider schema")
		}
		return err
	}
	return nil
}

// ExportedVersion returns the lockfile selection recorded with this schema export.
func (catalog *Catalog) ExportedVersion(address string) string {
	if catalog == nil {
		return ""
	}
	return catalog.versions[address]
}

// Current reports whether offsets in this catalog still refer to the on-disk export.
func (catalog *Catalog) Current() bool {
	if catalog == nil {
		return false
	}
	info, err := os.Lstat(catalog.path)
	return err == nil && info.Mode().IsRegular() && sameFileSnapshot(catalog.fileInfo, info)
}

func (catalog *Catalog) indexProviders(decoder *json.Decoder) error {
	seen := make(map[string]struct{})
	providerCount := 0
	typeCount := 0
	for decoder.More() {
		address, value, err := nextObjectEntry(decoder)
		if err != nil {
			return err
		}
		if !isJSONDelimiter(value, '{') {
			return fmt.Errorf("provider schema %q must be an object", address)
		}
		key := normalizeProviderAddress(address)
		if key == "" {
			return errors.New("provider schema address is empty")
		}
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("duplicate provider schema address %q", address)
		}
		seen[key] = struct{}{}
		providerCount++
		if providerCount > maxCatalogProviders {
			return errors.New("provider schema contains too many provider addresses")
		}
		indexed, err := indexProvider(decoder, &typeCount)
		if err != nil {
			return fmt.Errorf("provider %q: %w", address, err)
		}
		catalog.providers[key] = indexed
	}
	return consumeJSONDelimiter(decoder, '}')
}

func indexProvider(decoder *json.Decoder, typeCount *int) (providerSchemas, error) {
	indexed := providerSchemas{types: make(map[string]map[string]schemaRange)}
	seen := make(map[string]struct{})
	for decoder.More() {
		key, value, err := nextObjectEntry(decoder)
		if err != nil {
			return providerSchemas{}, err
		}
		if _, duplicate := seen[key]; duplicate {
			return providerSchemas{}, fmt.Errorf("duplicate field %q", key)
		}
		if len(seen) == maxCatalogObjectFields {
			return providerSchemas{}, errors.New("provider schema has too many fields")
		}
		seen[key] = struct{}{}
		switch key {
		case "provider":
			if value == nil {
				continue
			}
			if !isJSONDelimiter(value, '{') {
				return providerSchemas{}, errors.New("provider configuration schema must be an object")
			}
			location, _, err := indexTypeSchema(decoder)
			if err != nil {
				return providerSchemas{}, err
			}
			indexed.config = location
		case "resource_schemas", "data_source_schemas", "ephemeral_resource_schemas", "action_schemas":
			if value == nil && (key == "ephemeral_resource_schemas" || key == "action_schemas") {
				continue
			}
			if !isJSONDelimiter(value, '{') {
				return providerSchemas{}, fmt.Errorf("%s must be an object", key)
			}
			group := make(map[string]schemaRange)
			if err := indexTypeSchemas(decoder, group, typeCount); err != nil {
				return providerSchemas{}, err
			}
			indexed.types[key] = group
		default:
			if err := skipJSONValue(decoder, value, 0); err != nil {
				return providerSchemas{}, err
			}
		}
	}
	return indexed, consumeJSONDelimiter(decoder, '}')
}

func indexTypeSchemas(decoder *json.Decoder, destination map[string]schemaRange, typeCount *int) error {
	seen := make(map[string]struct{})
	for decoder.More() {
		typeName, value, err := nextObjectEntry(decoder)
		if err != nil {
			return err
		}
		if typeName == "" || len(typeName) > 512 {
			return errors.New("provider schema contains an invalid type name")
		}
		if _, duplicate := seen[typeName]; duplicate {
			return fmt.Errorf("duplicate type schema %q", typeName)
		}
		*typeCount = *typeCount + 1
		if *typeCount > maxCatalogTypeSchemas {
			return errors.New("provider schema contains too many provider-defined types")
		}
		seen[typeName] = struct{}{}
		if !isJSONDelimiter(value, '{') {
			return fmt.Errorf("type schema %q must be an object", typeName)
		}
		location, found, err := indexTypeSchema(decoder)
		if err != nil {
			return fmt.Errorf("type schema %q: %w", typeName, err)
		}
		if found {
			destination[typeName] = location
		}
	}
	return consumeJSONDelimiter(decoder, '}')
}

func indexTypeSchema(decoder *json.Decoder) (schemaRange, bool, error) {
	seen := make(map[string]struct{})
	var location schemaRange
	found := false
	for decoder.More() {
		key, value, err := nextObjectEntry(decoder)
		if err != nil {
			return schemaRange{}, false, err
		}
		if _, duplicate := seen[key]; duplicate {
			return schemaRange{}, false, fmt.Errorf("duplicate field %q", key)
		}
		if len(seen) == maxCatalogObjectFields {
			return schemaRange{}, false, errors.New("type schema has too many fields")
		}
		seen[key] = struct{}{}
		if key == "block" && isJSONDelimiter(value, '{') {
			start := decoder.InputOffset() - 1
			if err := skipJSONValue(decoder, value, 0); err != nil {
				return schemaRange{}, false, err
			}
			length := decoder.InputOffset() - start
			if length > 0 && length <= maxCatalogBlockBytes {
				location = schemaRange{offset: start, length: length}
				found = true
			}
			continue
		}
		if err := skipJSONValue(decoder, value, 0); err != nil {
			return schemaRange{}, false, err
		}
	}
	return location, found, consumeJSONDelimiter(decoder, '}')
}

func nextObjectEntry(decoder *json.Decoder) (string, json.Token, error) {
	keyToken, err := decoder.Token()
	if err != nil {
		return "", nil, err
	}
	key, ok := keyToken.(string)
	if !ok {
		return "", nil, errors.New("expected an object field name")
	}
	value, err := decoder.Token()
	if err != nil {
		return "", nil, err
	}
	return key, value, nil
}

func skipJSONValue(decoder *json.Decoder, value json.Token, depth int) error {
	if depth > maxCatalogJSONDepth {
		return errors.New("provider schema JSON is nested too deeply")
	}
	delim, ok := value.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		for decoder.More() {
			_, nested, err := nextObjectEntry(decoder)
			if err != nil {
				return err
			}
			if err := skipJSONValue(decoder, nested, depth+1); err != nil {
				return err
			}
		}
		return consumeJSONDelimiter(decoder, '}')
	case '[':
		for decoder.More() {
			nested, err := decoder.Token()
			if err != nil {
				return err
			}
			if err := skipJSONValue(decoder, nested, depth+1); err != nil {
				return err
			}
		}
		return consumeJSONDelimiter(decoder, ']')
	default:
		return errors.New("unexpected closing JSON delimiter")
	}
}

func consumeJSONDelimiter(decoder *json.Decoder, want json.Delim) error {
	closing, err := decoder.Token()
	if err != nil {
		return err
	}
	if !isJSONDelimiter(closing, want) {
		return fmt.Errorf("expected JSON delimiter %q", want)
	}
	return nil
}

func isJSONDelimiter(token json.Token, want json.Delim) bool {
	delim, ok := token.(json.Delim)
	return ok && delim == want
}

func normalizeProviderAddress(address string) string {
	address = strings.ToLower(strings.TrimSpace(address))
	return strings.TrimPrefix(address, "registry.terraform.io/")
}
