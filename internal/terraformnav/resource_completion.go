package terraformnav

import (
	"path/filepath"
	"slices"
	"strings"

	"prettiest/internal/terraformdocs"
)

func (site CompletionSite) resourceAddress() (Kind, string, string, bool) {
	parts := strings.Split(strings.TrimSuffix(site.qualifier, "."), ".")
	kind := Resource
	if len(parts) == 3 && (parts[0] == "resource" || parts[0] == "data") {
		if parts[0] == "data" {
			kind = Data
		}
		parts = parts[1:]
	} else if len(parts) != 2 || reservedTerraformRoot(parts[0]) {
		return "", "", "", false
	}
	return kind, parts[0], parts[1], true
}

// ResourceMembers resolves the declaration first so a provider alias or a
// non-default source address in a sibling file selects the correct schema.
func (site CompletionSite) ResourceMembers(idx *Index, file string, resolve terraformdocs.Resolver) []terraformdocs.SchemaCandidate {
	if idx == nil || site.mode != addressCompletion || site.referenceOnly || resolve == nil {
		return nil
	}
	kind, typeName, name, ok := site.resourceAddress()
	if !ok {
		return nil
	}
	dir := filepath.Dir(file)
	decl, ok := idx.unique(symbol{dir, kind, typeName + "." + name})
	if !ok || decl.multipleInstances != site.indexedInstance {
		return nil
	}
	req := requirementForProvider(decl.providerName, idx.providerRequirements[dir])
	if req.source == "" {
		return nil
	}
	catalog, _ := resolve(req.source, req.constraint)
	fields := catalog.ReadableMembers(req.source, string(kind), typeName)
	fields = slices.DeleteFunc(fields, func(field terraformdocs.SchemaCandidate) bool {
		return !strings.HasPrefix(field.Name, site.prefix)
	})
	slices.SortFunc(fields, func(a, b terraformdocs.SchemaCandidate) int {
		return strings.Compare(a.Name, b.Name)
	})
	return fields
}
