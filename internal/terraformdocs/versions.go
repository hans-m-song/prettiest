package terraformdocs

import (
	"strings"

	"github.com/apparentlymart/go-versions/versions"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// Resolver selects a single catalog for a fully qualified provider address and
// its required_providers constraint. The version may still be known when
// the catalog is unavailable.
type Resolver = func(provider, constraint string) (*Catalog, string)

// SelectVersion returns the highest available release satisfying Terraform's
// provider version constraint, or an empty string when none matches.
func SelectVersion(available []string, constraint string) (selected string) {
	// go-versions panics when a numeric constraint component overflows uint64.
	defer func() {
		if recover() != nil {
			selected = ""
		}
	}()
	compatible, err := versions.MeetingConstraintsStringRuby(constraint)
	if err != nil {
		return ""
	}
	var best versions.Version
	for _, release := range available {
		candidate, ok := parseRelease(release)
		if !ok || !compatible.Has(candidate) {
			continue
		}
		if selected == "" || best.LessThan(candidate) || (best.Same(candidate) && release < selected) {
			best, selected = candidate, release
		}
	}
	return selected
}

func parseRelease(release string) (version versions.Version, valid bool) {
	// Skip an overflowing cache or lockfile version without losing other entries.
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	parsed, err := versions.ParseVersion(release)
	return parsed, err == nil && parsed.String() == release
}

// ProviderAddress returns the fully qualified provider address used by the
// schema resolver and lockfile index. A two-part address uses the public registry.
func ProviderAddress(source string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	parts := strings.Split(source, "/")
	for _, part := range parts {
		if part == "" || strings.ContainsAny(part, " \t\r\n") {
			return ""
		}
	}
	switch len(parts) {
	case 2:
		return "registry.terraform.io/" + source
	case 3:
		return source
	}
	return ""
}

// LockVersions indexes exact provider releases from a Terraform dependency lock
// file. Provider keys include the registry host, including for the public
// registry. Malformed lock data returns nil.
func LockVersions(lockfile []byte) map[string]string {
	file, diagnostics := hclsyntax.ParseConfig(lockfile, ".terraform.lock.hcl", hcl.InitialPos)
	if diagnostics.HasErrors() || file == nil {
		return nil
	}
	body, diagnostics := file.Body.Content(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{
			{Type: "provider", LabelNames: []string{"source"}},
			{Type: "module", LabelNames: []string{"path"}},
		},
	})
	if diagnostics.HasErrors() {
		return nil
	}
	locked := make(map[string]string)
	for _, block := range body.Blocks {
		if block.Type != "provider" {
			continue
		}
		provider := ProviderAddress(block.Labels[0])
		if _, exists := locked[provider]; provider == "" || exists {
			return nil
		}
		content, diagnostics := block.Body.Content(&hcl.BodySchema{
			Attributes: []hcl.AttributeSchema{
				{Name: "version", Required: true},
				{Name: "constraints"},
				{Name: "hashes"},
			},
		})
		if diagnostics.HasErrors() {
			return nil
		}
		expr, ok := content.Attributes["version"].Expr.(*hclsyntax.TemplateExpr)
		if !ok || !expr.IsStringLiteral() {
			return nil
		}
		value, diagnostics := expr.Value(nil)
		if diagnostics.HasErrors() {
			return nil
		}
		release := value.AsString()
		if _, valid := parseRelease(release); !valid {
			return nil
		}
		locked[provider] = release
	}
	return locked
}

// HasProvider reports whether this export contains the provider, independently
// of whether a particular resource, data source, or field exists.
func (catalog *Catalog) HasProvider(source string) bool {
	if catalog == nil {
		return false
	}
	_, ok := catalog.providers[normalizeProviderAddress(source)]
	return ok
}
