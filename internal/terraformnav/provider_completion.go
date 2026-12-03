package terraformnav

import (
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"prettiest/internal/terraformdocs"
)

// NeedsProviderSchema reports whether the site can use cached provider fields.
func (site *ArgumentCompletionSite) NeedsProviderSchema() bool {
	if site.IsTypeLabel() {
		return true
	}
	target, _ := site.providerSite()
	return target != nil
}

func (site *ArgumentCompletionSite) providerSite() (*hclsyntax.Block, []string) {
	if site == nil || site.block == nil || site.dynamicBody {
		return nil, nil
	}
	switch site.block.Type {
	case "provider":
		if len(site.block.Labels) == 1 {
			return site.block, site.path
		}
	case "resource", "data", "ephemeral":
		if len(site.block.Labels) == 2 && !reservedProviderPath(site.block.Type, site.path) {
			return site.block, site.path
		}
	case "check":
		if len(site.nested) != 0 && site.nested[0].Type == "data" &&
			len(site.nested[0].Labels) == 2 {
			return site.nested[0], site.path[1:]
		}
	case "action":
		if len(site.block.Labels) == 2 && len(site.nested) != 0 && site.nested[0].Type == "config" {
			return site.block, site.path[1:]
		}
	}
	return nil, nil
}

func reservedProviderPath(kind string, path []string) bool {
	if len(path) == 0 {
		return false
	}
	switch path[0] {
	case "lifecycle":
		return true
	case "connection", "provisioner":
		return kind == "resource"
	default:
		return false
	}
}

// Provider requirements are module-scoped, so sibling files participate in
// source and alias resolution for these schema fields.
func providerCandidates(block *hclsyntax.Block, path []string, requirements map[string]providerRequirement, resolvers []terraformdocs.Resolver) []Candidate {
	name := block.Labels[0]
	var requirement providerRequirement
	switch {
	case block.Type == "provider":
		requirement = requirementForProvider(name, requirements)
		if attr := block.Body.Attributes["version"]; attr != nil {
			requirement.constraint = combineProviderConstraints(requirement.constraint, providerConstraint(attr.Expr))
		}
	case (block.Type == "ephemeral" || block.Type == "action") &&
		!strings.Contains(name, "_") && block.Body.Attributes["provider"] == nil:
		requirement = requirementForProvider(name, requirements)
	default:
		target := hoverTarget{kind: block.Type, typeName: name, block: block}
		requirement = providerForTarget(target, requirements)
	}
	if requirement.source == "" {
		return nil
	}
	catalog, _ := resolveProvider(requirement, resolvers)
	schemaCandidates := catalog.SchemaCandidates(requirement.source, block.Type, name, path)
	if len(schemaCandidates) == 0 {
		return nil
	}

	candidates := make([]Candidate, 0, len(schemaCandidates))
	for _, schemaCandidate := range schemaCandidates {
		candidates = append(candidates, Candidate{
			Name:        schemaCandidate.Name,
			Detail:      schemaCandidate.Detail,
			Description: schemaCandidate.Description,
			Block:       schemaCandidate.Block,
			Required:    schemaCandidate.Required,
			MaxItems:    schemaCandidate.MaxItems,
		})
	}
	return candidates
}

// metaCandidates lists Terraform's built-in arguments and blocks for module,
// resource, and data blocks. Provider-specific names remain schema-driven.
func metaCandidates(kind string, path []string, block *hclsyntax.Block) []Candidate {
	var candidates []Candidate
	switch kind {
	case "module":
		if len(path) != 0 || (block != nil && block.Type != "module") {
			return nil
		}
		candidates = moduleMetaCandidates(block)
	case "resource":
		if block != nil && block.Type != "resource" {
			return nil
		}
		candidates = resourceMetaCandidates(path)
	case "data":
		if block != nil && block.Type != "data" {
			return nil
		}
		candidates = dataMetaCandidates(path)
	case "dynamic":
		candidates = dynamicMetaCandidates(path)
	default:
		return nil
	}
	return candidates
}

func moduleMetaCandidates(block *hclsyntax.Block) []Candidate {
	candidates := []Candidate{
		metaAttribute("count", "number", "Creates the requested number of module instances."),
		metaAttribute("depends_on", "list of references", "Declares dependencies Terraform cannot infer from expressions."),
		metaAttribute("for_each", "map or set of strings", "Creates one module instance for each map key or set member."),
		metaAttribute("ignore_nested_deprecations", "boolean", "Controls whether Terraform reports deprecation warnings from nested modules."),
		metaAttribute("providers", "map of provider references", "Maps provider configurations from this module to the child module."),
		metaAttribute("source", "string · Required", "Location of the child module source code.", true),
	}
	if block != nil && moduleVersionCandidate(block) {
		candidates = append(candidates, metaAttribute("version", "string", "Version constraint for a module source in a Terraform registry."))
	}
	return candidates
}

func moduleVersionCandidate(block *hclsyntax.Block) bool {
	if block.Type != "module" {
		return false
	}
	source, exists := block.Body.Attributes["source"]
	if !exists {
		// Source is commonly added before version in an unfinished module block.
		return true
	}
	value, ok := literalString(source.Expr)
	if !ok {
		return false
	}
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, ":") || strings.HasPrefix(value, "/") ||
		strings.HasPrefix(value, "~") || strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../") {
		return false
	}
	if separator := strings.Index(value, "//"); separator >= 0 {
		value = value[:separator]
	}
	if strings.ContainsAny(value, "?#") {
		return false
	}
	parts := strings.Split(value, "/")
	if len(parts) == 3 {
		// Terraform treats these hosts as version-control source shorthands.
		if parts[0] == "github.com" || parts[0] == "bitbucket.org" {
			return false
		}
		return registryModuleComponent(parts[0]) && registryModuleComponent(parts[1]) && registryModuleComponent(parts[2])
	}
	if len(parts) != 4 || !strings.Contains(parts[0], ".") {
		return false
	}
	return registryModuleComponent(parts[1]) && registryModuleComponent(parts[2]) && registryModuleComponent(parts[3])
}

func registryModuleComponent(value string) bool {
	if value == "" {
		return false
	}
	for i, char := range value {
		valid := char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '_' || char == '-'
		if !valid || (i == 0 && (char == '_' || char == '-')) {
			return false
		}
	}
	return true
}

func resourceMetaCandidates(path []string) []Candidate {
	if len(path) == 0 {
		return []Candidate{
			metaAttribute("count", "number", "Creates the requested number of resource instances."),
			metaBlock("connection", 1, "Shared connection settings for provisioners."),
			metaAttribute("depends_on", "list of references", "Declares dependencies Terraform cannot infer from expressions."),
			metaBlock("dynamic", 0, "Generates provider-specific nested blocks from a collection.", "dynamic \"${1:block_type}\" {\n\tfor_each = ${2:var.items}\n\tcontent {\n\t\t$0\n\t}\n}"),
			metaAttribute("for_each", "map or set of strings", "Creates one resource instance for each map key or set member."),
			metaBlock("lifecycle", 1, "Controls how Terraform creates, updates, and removes the resource."),
			metaBlock("provisioner", 0, "Runs an operation during resource creation or destruction.", "provisioner \"${1:local-exec}\" {\n\tcommand = ${2:\"echo hello\"}\n\t$0\n}"),
			metaAttribute("provider", "provider reference", "Selects a provider configuration, including an alias."),
		}
	}
	if len(path) == 1 && path[0] == "lifecycle" {
		return []Candidate{
			metaBlock("action_trigger", 0, "Invokes provider actions for selected resource lifecycle events.", "action_trigger {\n\tevents  = [${1:after_create}]\n\tactions = [${2:action.type.name}]\n\t$0\n}"),
			metaAttribute("create_before_destroy", "boolean", "Creates a replacement before destroying the existing resource."),
			metaAttribute("destroy", "boolean · Terraform v1.16+", "Set to false to remove the resource from state and retain the remote object."),
			metaAttribute("ignore_changes", "list of attribute references", "Ignores changes to selected resource attributes after creation."),
			metaAttribute("prevent_destroy", "boolean", "Rejects plans that would destroy this resource."),
			metaBlock("precondition", 0, "Checks an expression before Terraform operates on the resource.", conditionSnippet("precondition")),
			metaBlock("postcondition", 0, "Checks an expression after Terraform operates on the resource.", conditionSnippet("postcondition")),
			metaAttribute("replace_triggered_by", "list of resource references", "Replaces this resource when a referenced managed resource changes."),
		}
	}
	if len(path) == 1 && path[0] == "provisioner" {
		return []Candidate{
			metaBlock("connection", 1, "Connection settings for this provisioner."),
			metaAttribute("on_failure", "continue or fail", "Controls whether Terraform continues after this provisioner fails."),
			metaAttribute("when", "create or destroy", "Selects whether this provisioner runs during creation or destruction."),
		}
	}
	if len(path) == 2 && path[0] == "lifecycle" && (path[1] == "precondition" || path[1] == "postcondition") {
		return conditionAttributes()
	}
	if len(path) == 2 && path[0] == "lifecycle" && path[1] == "action_trigger" {
		return []Candidate{
			metaAttribute("actions", "list of action references · Required", "Actions Terraform invokes when the configured events and condition match.", true),
			metaAttribute("condition", "boolean expression", "Optional expression that must evaluate to true to invoke the actions."),
			metaAttribute("events", "list of lifecycle events · Required", "Resource lifecycle events that invoke the actions.", true),
			metaAttribute("on_failure", "halt, continue, or taint", "Controls Terraform's response when an action fails."),
		}
	}
	return nil
}

func dataMetaCandidates(path []string) []Candidate {
	if len(path) == 0 {
		return []Candidate{
			metaAttribute("count", "number", "Creates the requested number of data-source instances."),
			metaAttribute("depends_on", "list of references", "Declares dependencies Terraform cannot infer from expressions."),
			metaAttribute("for_each", "map or set of strings", "Creates one data-source instance for each map key or set member."),
			metaBlock("lifecycle", 1, "Checks conditions before or after reading the data source."),
			metaAttribute("provider", "provider reference", "Selects a provider configuration, including an alias."),
			metaBlock("dynamic", 0, "Generates provider-specific nested blocks from a collection.", "dynamic \"${1:block_type}\" {\n\tfor_each = ${2:var.items}\n\tcontent {\n\t\t$0\n\t}\n}"),
		}
	}
	if len(path) == 1 && path[0] == "lifecycle" {
		return []Candidate{
			metaBlock("precondition", 0, "Checks an expression before Terraform reads the data source.", conditionSnippet("precondition")),
			metaBlock("postcondition", 0, "Checks an expression after Terraform reads the data source.", conditionSnippet("postcondition")),
		}
	}
	if len(path) == 2 && path[0] == "lifecycle" && (path[1] == "precondition" || path[1] == "postcondition") {
		return conditionAttributes()
	}
	return nil
}

func dynamicMetaCandidates(path []string) []Candidate {
	if len(path) != 0 {
		return nil
	}
	return []Candidate{
		metaBlock("content", 1, "Defines the generated provider-specific nested block.", "content {\n\t$0\n}"),
		metaAttribute("for_each", "collection · Required", "Generates one nested block for each element in this collection.", true),
		metaAttribute("iterator", "identifier", "Names the temporary object that represents the current element."),
		metaAttribute("labels", "list of strings", "Sets the labels for each generated nested block."),
	}
}

func conditionAttributes() []Candidate {
	return []Candidate{
		metaAttribute("condition", "boolean expression · Required", "Expression that must evaluate to true for Terraform to proceed.", true),
		metaAttribute("error_message", "string · Required", "Message Terraform displays when the condition evaluates to false.", true),
	}
}

func conditionSnippet(name string) string {
	return name + " {\n\tcondition     = ${1:true}\n\terror_message = ${2:\"condition failed\"}\n\t$0\n}"
}

func metaAttribute(name, detail, description string, required ...bool) Candidate {
	return Candidate{
		Name:        name,
		Detail:      detail,
		Description: description,
		Required:    len(required) != 0 && required[0],
	}
}

func metaBlock(name string, maxItems int, description string, snippet ...string) Candidate {
	candidate := Candidate{
		Name:        name,
		Detail:      "Terraform block",
		Description: description,
		Block:       true,
		MaxItems:    maxItems,
	}
	if len(snippet) != 0 {
		candidate.Snippet = snippet[0]
	}
	return candidate
}
