package lsp

import (
	"path/filepath"
	"slices"
	"strings"

	"prettiest/internal/terraformdocs"
)

// Bindings are immutable snapshots. Only the serial navigation worker loads
// catalogs; the server loop publishes a new binding on a cache replacement.
type schemaBinding struct {
	root, path       string
	callers          []string
	wanted, exported map[string]string
	canExport        bool
}

type schemaSelection struct {
	direct  *schemaBinding
	callers []*schemaBinding
	pool    []*schemaBinding
}

type catalogEntry struct {
	binding *schemaBinding
	catalog *terraformdocs.Catalog
}

type schemaReader struct{ recent []catalogEntry }

type providerUse struct {
	binding           *schemaBinding
	provider, version string
	needsExport       bool
}

func (r *schemaReader) get(binding *schemaBinding) *terraformdocs.Catalog {
	if r == nil || binding == nil || binding.path == "" {
		return nil
	}
	for i, entry := range r.recent {
		if entry.binding != binding {
			continue
		}
		copy(r.recent[1:i+1], r.recent[:i])
		r.recent[0] = entry
		if entry.catalog.Current() {
			return entry.catalog
		}
		r.recent = r.recent[1:]
		break
	}
	catalog, err := terraformdocs.Open(binding.path)
	if err != nil {
		return nil
	}
	if len(r.recent) < 4 {
		r.recent = append(r.recent, catalogEntry{})
	}
	copy(r.recent[1:], r.recent[:len(r.recent)-1])
	r.recent[0] = catalogEntry{binding, catalog}
	return catalog
}

func (n *navigationSession) updateSchema(m message) {
	var p struct {
		RootURI, CacheURI string
		Removed           bool
		CanExport         bool
		Callers           []string
		Wanted, Exported  map[string]string
	}
	if params(m.params, &p) != nil {
		return
	}
	root := localFilePath(p.RootURI)
	workspace := n.rootFor(root)
	if root == "" || workspace == "" || n.schemaDirectory == "" {
		return
	}
	delete(n.schemaPools, workspace)
	if p.Removed {
		delete(n.schemas, root)
		return
	}
	b := &schemaBinding{root: root, wanted: p.Wanted, exported: p.Exported, canExport: p.CanExport}
	if p.Callers != nil {
		b.callers = make([]string, 0, len(p.Callers))
		for _, uri := range p.Callers {
			caller := localFilePath(uri)
			if caller == "" || n.rootFor(caller) != workspace {
				return
			}
			b.callers = append(b.callers, caller)
		}
	} else if p.CacheURI != "" {
		path := localFilePath(p.CacheURI)
		name := filepath.Base(path)
		if filepath.Dir(path) != n.schemaDirectory || len(name) != 69 || !strings.HasSuffix(name, ".json") ||
			strings.Trim(name[:64], "0123456789abcdef") != "" {
			return
		}
		b.path = path
	}
	n.schemas[root] = b
}

func (n *navigationSession) schemaFor(file string) schemaSelection {
	var selection schemaSelection
	workspace := n.rootFor(file)
	if workspace == "" {
		return selection
	}
	// Terraform files in each directory form a separate module.
	scope := n.schemas[filepath.Dir(file)]
	if scope == nil {
		return selection
	}
	switch {
	case scope.callers == nil:
		selection.direct = scope
	case len(scope.callers) == 1:
		selection.direct = n.schemas[scope.callers[0]]
		if selection.direct == nil {
			return selection
		}
	default:
		for _, caller := range scope.callers {
			selection.callers = append(selection.callers, n.schemas[caller])
		}
	}
	if pool, ok := n.schemaPools[workspace]; ok {
		selection.pool = pool
		return selection
	}
	for root, binding := range n.schemas {
		if (binding.path != "" || binding.canExport) && n.workspaceRoot(root) == workspace {
			selection.pool = append(selection.pool, binding)
		}
	}
	slices.SortFunc(selection.pool, func(a, b *schemaBinding) int {
		return strings.Compare(a.root, b.root)
	})
	if n.schemaPools != nil {
		n.schemaPools[workspace] = selection.pool
	}
	return selection
}

func (r *navigationWork) providerCatalog(provider, constraint string) (*terraformdocs.Catalog, string) {
	var exact string
	direct := r.schema.direct
	if direct != nil {
		if provider == "terraform.io/builtin/terraform" && direct.path != "" {
			return r.schemaReader.get(direct), ""
		}
		if direct.wanted == nil {
			return nil, ""
		}
		exact = direct.wanted[provider]
	} else if callers := r.schema.callers; len(callers) > 0 {
		for _, b := range callers {
			if b == nil || b.wanted == nil {
				return nil, ""
			}
		}
		exact = callers[0].wanted[provider]
		for _, b := range callers[1:] {
			if b.wanted[provider] != exact {
				exact = ""
				break
			}
		}
	}
	byVersion := make(map[string][]*schemaBinding)
	for _, b := range r.schema.pool {
		version := b.wanted[provider]
		if version == "" || (!b.canExport && b.exported[provider] != version) || (exact != "" && version != exact) {
			continue
		}
		byVersion[version] = append(byVersion[version], b)
	}
	versions := make([]string, 0, len(byVersion))
	for version := range byVersion {
		versions = append(versions, version)
	}
	for len(versions) > 0 {
		version := exact
		if version == "" {
			version = terraformdocs.SelectVersion(versions, constraint)
		}
		if version == "" {
			break
		}
		options := byVersion[version]
		if i := slices.Index(options, direct); i > 0 {
			options[0], options[i] = options[i], options[0]
		}
		for _, b := range options {
			if r.ctx != nil && r.ctx.Err() != nil {
				return nil, exact
			}
			if b.exported[provider] != version || b.path == "" {
				continue
			}
			catalog := r.schemaReader.get(b)
			if catalog != nil && catalog.ExportedVersion(provider) == version && catalog.HasProvider(provider) {
				r.schemaUse = providerUse{b, provider, version, false}
				return catalog, version
			}
		}
		for _, b := range options {
			if b.canExport {
				if !r.bufferOnly {
					r.schemaUse = providerUse{b, provider, version, true}
				}
				return nil, version
			}
		}
		versions = slices.DeleteFunc(versions, func(v string) bool { return v == version })
	}
	return nil, exact
}
