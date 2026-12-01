package terraformnav

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"prettiest/internal/terraformdocs"
)

type hoverTarget struct {
	kind     string
	typeName string
	path     []string
	span     Span
	block    *hclsyntax.Block
}

type providerRequirement struct {
	source     string
	constraint string
	ambiguous  bool
}

var registryComponent = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// An incomplete or computed version expression is not an unconstrained provider.
const invalidProviderConstraint = "\x00"

// DocumentationHover returns documentation for a Terraform resource or data
// source type label, or for an attribute/nested block in that declaration.
// moduleInputs is called only after the cursor identifies one of those targets.
// It returns same-module Terraform files and the trusted dependency lockfile.
func DocumentationHover(filename string, src []byte, offset int, moduleInputs func() (map[string][]byte, []byte), resolvers ...terraformdocs.Resolver) (start, end int, markdown string) {
	body, target, ok := parseHoverTarget(filename, src, offset)
	if !ok {
		return 0, 0, ""
	}

	var siblings map[string][]byte
	var lockfile []byte
	if moduleInputs != nil {
		siblings, lockfile = moduleInputs()
	}
	requirements := collectProviderRequirements(body)
	for siblingName, siblingSource := range siblings {
		if siblingName == filename || !bytes.Contains(siblingSource, []byte("required_providers")) {
			continue
		}
		if siblingBody := parseHoverBody(siblingSource, siblingName); siblingBody != nil {
			requirements = mergeProviderRequirements(requirements, collectProviderRequirements(siblingBody))
		}
	}

	return target.documentation(providerForTarget(target, requirements), lockfile, resolvers)
}

func parseHoverTarget(filename string, source []byte, offset int) (*hclsyntax.Body, hoverTarget, bool) {
	if offset < 0 || offset >= len(source) {
		return nil, hoverTarget{}, false
	}
	body := parseHoverBody(source, filename)
	if body == nil {
		return nil, hoverTarget{}, false
	}
	target, ok := findHoverTarget(body, source, offset)
	return body, target, ok
}

func (target hoverTarget) documentation(requirement providerRequirement, lockfile []byte, resolvers []terraformdocs.Resolver) (int, int, string) {
	if requirement.source == "" {
		return 0, 0, ""
	}
	catalog, version := resolveProvider(requirement, resolvers)
	details := catalog.Lookup(requirement.source, target.kind, target.typeName, target.path)
	provider, public := parsePublicProvider(requirement.source)
	link := ""
	if public {
		if version == "" && len(lockfile) != 0 {
			version = terraformdocs.LockVersions(lockfile)[requirement.source]
		}
		if version == "" {
			version = "latest"
		}
		link = registryURL(provider, target.kind, target.typeName, version)
	}
	if details == "" && (link == "" || len(target.path) != 0) {
		return 0, 0, ""
	}
	if details == "" {
		kind := "resource"
		if target.kind == "data" {
			kind = "data source"
		}
		providerIdentity := strings.TrimPrefix(requirement.source, "registry.terraform.io/")
		details = fmt.Sprintf("**%s `%s`**\n\nNo provider schema description is available. Provider: `%s`.", kind, target.typeName, providerIdentity)
	} else if len(target.path) == 0 {
		if public {
			details = fmt.Sprintf("Registry docs target: `%s`\n\n%s", version, details)
		}
	}
	if link != "" {
		if details != "" {
			details += "\n\n"
		}
		label := target.typeName
		if len(target.path) != 0 {
			label += "." + strings.Join(target.path, ".")
		}
		details += fmt.Sprintf("[Open `%s` in the Terraform Registry](%s)", label, link)
	}
	return target.span.Start, target.span.End, details
}

func resolveProvider(requirement providerRequirement, resolvers []terraformdocs.Resolver) (*terraformdocs.Catalog, string) {
	for _, resolve := range resolvers {
		if resolve != nil {
			return resolve(requirement.source, requirement.constraint)
		}
	}
	return nil, ""
}

func parseHoverBody(src []byte, filename string) *hclsyntax.Body {
	file, _ := hclsyntax.ParseConfig(src, filename, hcl.Pos{Line: 1, Column: 1})
	if file == nil {
		return nil
	}
	body, _ := file.Body.(*hclsyntax.Body)
	return body
}

func findHoverTarget(body *hclsyntax.Body, source []byte, offset int) (hoverTarget, bool) {
	for _, block := range body.Blocks {
		if block.Type != string(Resource) && block.Type != string(Data) || len(block.Labels) == 0 || len(block.LabelRanges) == 0 {
			continue
		}
		if !containsRange(block.Range(), offset) {
			continue
		}
		typeSpan, ok := labelContentsSpan(string(source), block.LabelRanges[0])
		if ok && containsOffset(typeSpan, offset) {
			return hoverTarget{kind: block.Type, typeName: block.Labels[0], span: typeSpan, block: block}, true
		}
		if target, ok := findNestedHoverTarget(block.Body, source, offset, nil); ok {
			target.kind = block.Type
			target.typeName = block.Labels[0]
			target.block = block
			return target, true
		}
	}
	return hoverTarget{}, false
}

func findNestedHoverTarget(body *hclsyntax.Body, source []byte, offset int, parentPath []string) (hoverTarget, bool) {
	for name, attr := range body.Attributes {
		span := byteSpan(attr.NameRange)
		if !(len(parentPath) == 0 && name == "provider") && containsOffset(span, offset) {
			path := appendHoverPath(parentPath, name)
			return hoverTarget{path: path, span: span}, true
		}
	}
	for _, block := range body.Blocks {
		blockName := block.Type
		dynamicBlock := block.Type == "dynamic" && len(block.Labels) == 1 && len(block.LabelRanges) == 1
		if dynamicBlock {
			blockName = block.Labels[0]
		}
		if block.Type == "content" {
			blockName = ""
		}
		path := parentPath
		if blockName != "" {
			path = appendHoverPath(parentPath, blockName)
		}
		if !containsRange(block.Range(), offset) || (block.TypeRange.Start.Byte >= 0 && block.TypeRange.End.Byte <= block.TypeRange.Start.Byte) {
			continue
		}
		if dynamicBlock && containsRange(block.LabelRanges[0], offset) {
			span, ok := labelContentsSpan(string(source), block.LabelRanges[0])
			if ok {
				return hoverTarget{path: path, span: span}, true
			}
		}
		if block.Type != "dynamic" && containsRange(block.TypeRange, offset) && blockName != "" {
			span := byteSpan(block.TypeRange)
			return hoverTarget{path: path, span: span}, true
		}
		if target, ok := findNestedHoverTarget(block.Body, source, offset, path); ok {
			return target, true
		}
	}
	return hoverTarget{}, false
}

func containsOffset(span Span, offset int) bool {
	return span.Start >= 0 && span.Start <= offset && offset < span.End
}

func containsRange(r hcl.Range, offset int) bool {
	return r.Start.Byte >= 0 && r.Start.Byte <= offset && offset < r.End.Byte
}

func appendHoverPath(path []string, name string) []string {
	result := make([]string, len(path)+1)
	copy(result, path)
	result[len(path)] = name
	return result
}

func collectProviderRequirements(body *hclsyntax.Body) map[string]providerRequirement {
	var result map[string]providerRequirement
	for _, block := range body.Blocks {
		if block.Type != "terraform" {
			continue
		}
		for _, required := range block.Body.Blocks {
			if required.Type != "required_providers" || len(required.Body.Attributes) == 0 {
				continue
			}
			if result == nil {
				result = make(map[string]providerRequirement)
			}
			for localName, attr := range required.Body.Attributes {
				requirement := parseProviderRequirement(localName, attr.Expr)
				mergeProviderRequirement(result, localName, requirement)
			}
		}
	}
	return result
}

func parseProviderRequirement(localName string, expr hclsyntax.Expression) providerRequirement {
	requirement := providerRequirement{source: implicitProviderSource(localName)}
	pairs, diagnostics := hcl.ExprMap(expr)
	if diagnostics.HasErrors() {
		if isProviderRequirementsObject(expr) {
			return providerRequirement{ambiguous: true}
		}
		// Terraform v0.12-compatible required_providers syntax.
		requirement.constraint = providerConstraint(expr)
		return requirement
	}
	var sourceSeen, versionSeen bool
	for _, pair := range pairs {
		key := hcl.ExprAsKeyword(pair.Key)
		if key == "" {
			value, keyDiagnostics := pair.Key.Value(nil)
			if !keyDiagnostics.HasErrors() && value.IsKnown() && !value.IsNull() && value.Type().Equals(cty.String) {
				key = value.AsString()
			}
		}
		switch key {
		case "source":
			if sourceSeen {
				return providerRequirement{ambiguous: true}
			}
			sourceSeen = true
			source, ok := literalString(pair.Value)
			if !ok {
				return providerRequirement{ambiguous: true}
			}
			requirement.source = terraformdocs.ProviderAddress(source)
		case "version":
			if versionSeen {
				requirement.constraint = invalidProviderConstraint
				continue
			}
			versionSeen = true
			requirement.constraint = providerConstraint(pair.Value)
		}
	}
	return requirement
}

func providerConstraint(expr hcl.Expression) string {
	constraint, ok := literalString(expr)
	if !ok {
		return invalidProviderConstraint
	}
	return strings.TrimSpace(constraint)
}

func isProviderRequirementsObject(expr hclsyntax.Expression) bool {
	switch expr := expr.(type) {
	case *hclsyntax.ObjectConsExpr:
		return true
	case *hclsyntax.ParenthesesExpr:
		return isProviderRequirementsObject(expr.Expression)
	default:
		return false
	}
}

func literalString(expr hcl.Expression) (string, bool) {
	for parens, ok := expr.(*hclsyntax.ParenthesesExpr); ok; parens, ok = expr.(*hclsyntax.ParenthesesExpr) {
		expr = parens.Expression
	}
	template, ok := expr.(*hclsyntax.TemplateExpr)
	if !ok || !template.IsStringLiteral() {
		return "", false
	}
	value, diagnostics := template.Value(nil)
	if diagnostics.HasErrors() || !value.IsKnown() || value.IsNull() {
		return "", false
	}
	return value.AsString(), true
}

func mergeProviderRequirements(into, from map[string]providerRequirement) map[string]providerRequirement {
	if into == nil && len(from) != 0 {
		into = make(map[string]providerRequirement, len(from))
	}
	for name, requirement := range from {
		mergeProviderRequirement(into, name, requirement)
	}
	return into
}

func mergeProviderRequirement(into map[string]providerRequirement, name string, requirement providerRequirement) {
	if previous, exists := into[name]; exists {
		if previous.source != requirement.source || previous.ambiguous || requirement.ambiguous {
			into[name] = providerRequirement{ambiguous: true}
			return
		}
		requirement.constraint = combineProviderConstraints(previous.constraint, requirement.constraint)
	}
	into[name] = requirement
}

func combineProviderConstraints(first, second string) string {
	switch {
	case first == "":
		return second
	case second == "" || first == second:
		return first
	case strings.HasSuffix(first, ","):
		return first + " " + second
	default:
		return first + ", " + second
	}
}

func providerForTarget(target hoverTarget, requirements map[string]providerRequirement) providerRequirement {
	return requirementForProvider(targetProviderName(target), requirements)
}

func targetProviderName(target hoverTarget) string {
	if target.block != nil {
		if attr := target.block.Body.Attributes["provider"]; attr != nil {
			return providerLocalName(attr.Expr)
		}
	}
	localName, _, ok := strings.Cut(target.typeName, "_")
	if !ok {
		if target.kind != "data" || !registryComponent.MatchString(strings.ToLower(target.typeName)) {
			return ""
		}
		localName = target.typeName
	}
	return localName
}

func requirementForProvider(localName string, requirements map[string]providerRequirement) providerRequirement {
	if localName == "" {
		return providerRequirement{}
	}
	requirement, exists := requirements[localName]
	if !exists {
		requirement.source = implicitProviderSource(localName)
	}
	if requirement.source == "" || requirement.ambiguous {
		return providerRequirement{}
	}

	// Version constraints apply to every local name for the same provider.
	var constraints []string
	for _, other := range requirements {
		if other.source == requirement.source && other.constraint != "" {
			constraints = append(constraints, other.constraint)
		}
	}
	slices.Sort(constraints)
	requirement.constraint = ""
	for _, constraint := range slices.Compact(constraints) {
		requirement.constraint = combineProviderConstraints(requirement.constraint, constraint)
	}
	return requirement
}

func implicitProviderSource(localName string) string {
	if localName == "terraform" {
		return "terraform.io/builtin/terraform"
	}
	return terraformdocs.ProviderAddress("hashicorp/" + localName)
}

func providerLocalName(expr hclsyntax.Expression) string {
	traversal, diagnostics := hcl.AbsTraversalForExpr(expr)
	if diagnostics.HasErrors() || len(traversal) == 0 {
		return ""
	}
	root, ok := traversal[0].(hcl.TraverseRoot)
	if !ok {
		return ""
	}
	return root.Name
}

type registryProvider struct {
	namespace string
	typeName  string
}

func parsePublicProvider(source string) (registryProvider, bool) {
	parts := strings.Split(strings.ToLower(source), "/")
	switch len(parts) {
	case 2:
	case 3:
		if parts[0] != "registry.terraform.io" {
			return registryProvider{}, false
		}
		parts = parts[1:]
	default:
		return registryProvider{}, false
	}
	if !registryComponent.MatchString(parts[0]) || !registryComponent.MatchString(parts[1]) {
		return registryProvider{}, false
	}
	return registryProvider{namespace: parts[0], typeName: parts[1]}, true
}

func registryURL(provider registryProvider, kind, typeName, version string) string {
	_, suffix, ok := strings.Cut(typeName, "_")
	if !ok && kind == "data" {
		suffix, ok = typeName, true
	}
	if !ok || suffix == "" || !registryComponent.MatchString(strings.ToLower(suffix)) {
		return ""
	}
	resourceKind := "resources"
	if kind == "data" {
		resourceKind = "data-sources"
	}
	if version == "" {
		version = "latest"
	}
	return "https://registry.terraform.io/providers/" +
		url.PathEscape(provider.namespace) + "/" +
		url.PathEscape(provider.typeName) + "/" +
		url.PathEscape(version) + "/docs/" + resourceKind + "/" +
		url.PathEscape(strings.ToLower(suffix))
}
