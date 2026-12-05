package terraformnav

import (
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"prettiest/internal/terraformdocs"
)

// DocumentationAt resolves provider declarations from the same module snapshot
// as navigation, including unsaved siblings and restricted-workspace overlays.
func (idx *Index) DocumentationAt(file, source string, offset int, resolvers ...terraformdocs.Resolver) (int, int, string) {
	body, target, ok := parseHoverTarget(file, []byte(source), offset)
	if !ok {
		return 0, 0, ""
	}
	requirement := providerForTarget(target, idx.requirementsAt(file, source, body))
	var lockfile []byte
	if len(resolvers) == 0 && requirement.source != "" {
		lockfile = idx.moduleLockfile(file)
	}
	return target.documentation(requirement, lockfile, resolvers)
}

func (idx *Index) requirementsAt(file, source string, body *hclsyntax.Body) map[string]providerRequirement {
	module := filepath.Dir(file)
	if entry := idx.files[file].file; entry != nil && entry.source == source {
		return idx.providerRequirements[module]
	}
	requirements := collectProviderRequirements(body)
	for path, entry := range idx.files {
		if path != file && filepath.Dir(path) == module {
			requirements = mergeProviderRequirements(requirements, entry.file.symbols.providers)
		}
	}
	return requirements
}

func (idx *Index) moduleLockfile(file string) []byte {
	if idx.root == "" || idx.files[file].file == nil || !pathWithin(idx.root, file) {
		return nil
	}
	dir, err := openWorkspaceRoot(idx.root)
	if err != nil {
		return nil
	}
	rel, err := filepath.Rel(idx.root, filepath.Dir(file))
	if err != nil {
		_ = dir.Close()
		return nil
	}
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			child, err := openDirectory(dir, part)
			_ = dir.Close()
			if err != nil {
				return nil
			}
			dir = child
		}
	}
	defer func() { _ = dir.Close() }()
	const name = ".terraform.lock.hcl"
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return nil
	}
	content, err := readRegular(dir, name, info)
	if err != nil {
		return nil
	}
	return []byte(content)
}
