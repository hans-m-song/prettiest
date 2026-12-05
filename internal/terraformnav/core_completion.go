package terraformnav

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/apparentlymart/go-versions/versions"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

type coreField struct {
	name, detail, labels string
	since, before        int
	maxItems             int
	block, required      bool
}

func coreVersionConstraint(body *hclsyntax.Body) string {
	var constraints []string
	for _, block := range body.Blocks {
		if block.Type != "terraform" || len(block.Labels) != 0 {
			continue
		}
		if attribute := block.Body.Attributes["required_version"]; attribute != nil {
			if value, ok := literalString(attribute.Expr); ok && strings.TrimSpace(value) != "" {
				constraints = append(constraints, strings.TrimSpace(value))
			}
		}
	}
	return strings.Join(constraints, ", ")
}

var parsedCoreReleases = sync.OnceValue(func() []versions.Version {
	releases := strings.Fields(coreReleases)
	parsed := make([]versions.Version, 0, len(releases))
	for _, release := range releases {
		parsed = append(parsed, versions.MustParseVersion(release))
	}
	return parsed
})

func (site *ArgumentCompletionSite) coreVersion(idx *Index, file string) int {
	var constraints []string
	if constraint := coreVersionConstraint(site.rootBody); constraint != "" {
		constraints = append(constraints, constraint)
	}
	if idx != nil {
		dir := filepath.Dir(file)
		for path, entry := range idx.files {
			if path == file || filepath.Dir(path) != dir || entry.file == nil {
				continue
			}
			if constraint := entry.file.symbols.requiredVersion; constraint != "" {
				constraints = append(constraints, constraint)
			}
		}
	}
	slices.Sort(constraints)
	return selectCoreVersion(strings.Join(slices.Compact(constraints), ", "))
}

func selectCoreVersion(constraint string) (version int) {
	version = latestCoreVersion
	if constraint == "" {
		return version
	}
	// go-versions can panic when a malformed numeric component overflows.
	defer func() { _ = recover() }()
	allowed, err := versions.MeetingConstraintsStringRuby(constraint)
	if err != nil {
		return version
	}
	var later int
	for _, release := range parsedCoreReleases() {
		if !allowed.Has(release) {
			continue
		}
		candidate := int(release.Major*1_000_000 + release.Minor*1_000 + release.Patch)
		if candidate <= latestCoreVersion {
			return candidate
		}
		if later == 0 {
			later = candidate
		}
	}
	if later != 0 {
		return later
	}
	return version
}

func (site *ArgumentCompletionSite) coreCandidates(idx *Index, file string) []Candidate {
	version := site.coreVersion(idx, file)
	kind, path := "", ""
	if site.block != nil {
		kind = site.block.Type
		path = kind
		if len(site.path) != 0 {
			path += "." + strings.Join(site.path, ".")
		}
	}

	if site.dynamicBody {
		if coreBlockAvailable(path, "dynamic", version) || site.providerDynamicBody(version) {
			return dynamicMetaCandidates(nil)
		}
		return nil
	}

	if kind != "" && !coreBlockAvailable("", kind, version) {
		return nil
	}
	fields := coreFields()[path]
	if dependent := site.dependentCorePath(kind); dependent != "" {
		fields = slices.Concat(fields, coreFields()[dependent])
	}
	metadata := metaCandidates(kind, site.path, site.block)
	var candidates []Candidate
	for _, field := range fields {
		if !field.availableAt(version) {
			continue
		}
		if kind == "module" && field.name == "version" && !moduleVersionCandidate(site.block) {
			continue
		}
		candidate := field.candidate(path)
		if path == "variable" && candidate.Name == "validation" && len(site.block.Labels) == 1 &&
			hclsyntax.ValidIdentifier(site.block.Labels[0]) {
			candidate.Snippet = strings.Replace(candidate.Snippet, "${1:true}", "${1:var."+site.block.Labels[0]+" != null}", 1)
		}
		for _, override := range metadata {
			if override.Name == candidate.Name && override.Block == candidate.Block {
				candidate.Detail = override.Detail
				candidate.Description = override.Description
				if override.Snippet != "" {
					candidate.Snippet = override.Snippet
				}
				break
			}
		}
		candidates = append(candidates, candidate)
	}
	return candidates
}

func (site *ArgumentCompletionSite) providerDynamicBody(version int) bool {
	if len(site.path) == 0 || reservedProviderPath(site.block.Type, site.path) {
		return false
	}
	switch site.block.Type {
	case "resource", "data", "provider", "ephemeral":
		return coreBlockAvailable("", site.block.Type, version)
	default:
		return false
	}
}

func coreBlockAvailable(path, name string, version int) bool {
	for _, field := range coreFields()[path] {
		if field.block && field.name == name && field.availableAt(version) {
			return true
		}
	}
	return false
}

func (site *ArgumentCompletionSite) dependentCorePath(kind string) string {
	if len(site.nested) == 0 || len(site.nested[0].Labels) != 1 {
		return ""
	}
	child := site.nested[0]
	isBackend := kind == "terraform" && child.Type == "backend"
	isProvisioner := (kind == "resource" || kind == "removed") && child.Type == "provisioner"
	if !isBackend && !isProvisioner {
		return ""
	}
	path := kind + "." + child.Type + ":" + child.Labels[0]
	if len(site.path) > 1 {
		path += "." + strings.Join(site.path[1:], ".")
	}
	return path
}

func (field coreField) availableAt(version int) bool {
	return version >= field.since && (field.before == 0 || version < field.before)
}

func (field coreField) candidate(path string) Candidate {
	candidate := Candidate{
		Name:     field.name,
		Detail:   field.detail,
		Block:    field.block,
		Required: field.required,
		MaxItems: field.maxItems,
	}
	if field.block {
		candidate.Detail = "Terraform block"
		switch field.name {
		case "assert", "postcondition", "precondition", "validation":
			candidate.Snippet = conditionSnippet(field.name)
		default:
			if field.labels != "" {
				candidate.Snippet, candidate.PlainText = labeledBlockSkeleton(field.name, field.labels)
			}
		}
	} else if field.required {
		if candidate.Detail == "" {
			candidate.Detail = "Required"
		} else {
			candidate.Detail += " · Required"
		}
	}
	candidate.Description = coreDescriptions[path+"."+field.name]
	return candidate
}

func labeledBlockSkeleton(name, labels string) (string, string) {
	var snippet, plain strings.Builder
	snippet.WriteString(name)
	plain.WriteString(name)
	for i, label := range strings.Fields(labels) {
		fmt.Fprintf(&snippet, " \"${%d:%s}\"", i+1, label)
		fmt.Fprintf(&plain, " %q", label)
	}
	snippet.WriteString(" {\n\t$0\n}")
	plain.WriteString(" {\n\t\n}")
	return snippet.String(), plain.String()
}

var coreDescriptions = map[string]string{
	"check.assert":                      "Evaluates a condition and reports a warning if it fails.",
	"output.depends_on":                 "Declares dependencies Terraform cannot infer from the output value.",
	"output.precondition":               "Checks a condition before Terraform exposes the output.",
	"output.value":                      "Expression whose result the module exposes as an output.",
	"terraform.backend":                 "Selects the backend that manages Terraform state.",
	"terraform.cloud":                   "Connects this configuration to HCP Terraform.",
	"terraform.required_providers":      "Declares the providers this module needs and their source and version constraints.",
	"terraform.required_version":        "Constrains which Terraform versions can use this module.",
	"variable.default":                  "Value to use when the caller omits this input.",
	"variable.description":              "Documents the purpose of this input.",
	"variable.nullable":                 "Controls whether the caller can set this input to null.",
	"variable.type":                     "Constrains the type of the input value.",
	"variable.validation":               "Checks whether the input value meets an additional constraint.",
	"variable.validation.condition":     "Expression that must be true for the input to be valid.",
	"variable.validation.error_message": "Message shown when the input fails validation.",
	"output.precondition.condition":     "Expression that must be true before Terraform exposes the output.",
	"output.precondition.error_message": "Message shown when the precondition fails.",
}
