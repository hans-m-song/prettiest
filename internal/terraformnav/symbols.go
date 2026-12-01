package terraformnav

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

type Kind string

const (
	Variable Kind = "variable"
	Local    Kind = "local"
	Module   Kind = "module"
	Output   Kind = "output"
	Resource Kind = "resource"
	Data     Kind = "data"
)

// Span holds half-open byte offsets within the original source.
type Span struct{ Start, End int }

// VariableFlag records a variable boolean argument without evaluating
// expressions that depend on the Terraform runtime.
type VariableFlag struct {
	Declared bool
	Known    bool
	Value    bool
}

type Declaration struct {
	providerName      string
	multipleInstances bool
	Kind              Kind
	Name              string
	Span              Span
	Source            string // Literal relative module source, when present.
	Description       string // Literal variable description, when supplied.
	Type              string // Source spelling of a variable's type constraint, when supplied.
	TypeHover         string // Type spelling with nested defaults omitted when the value is sensitive.
	Required          bool   // Whether a variable has no default argument.
	Nullable          VariableFlag
	Sensitive         VariableFlag
	Ephemeral         VariableFlag
	Constant          VariableFlag
	Deprecated        string
	HasDeprecated     bool
	DeprecatedKnown   bool
	ValidationCount   int
	SourceSpan        Span // Source contents span for a literal relative module source.
}

type Use struct {
	Kind    Kind
	Name    string
	Module  string // Module call name for an output use.
	Span    Span
	Aliases []Span // Additional clickable identifier spans for the same use.
}

type moduleInput struct {
	module, name string
	span         Span
}

type Symbols struct {
	inputs          []moduleInput
	providers       map[string]providerRequirement
	requiredVersion string
	Declarations    []Declaration
	Uses            []Use
}

// Parse extracts navigation symbols from native HCL, including symbols
// available in the recovered syntax of an incomplete editor document.
func Parse(ctx context.Context, source, filename string) (Symbols, error) {
	if err := ctx.Err(); err != nil {
		return Symbols{}, err
	}
	file, diagnostics := hclsyntax.ParseConfig([]byte(source), filename, hcl.Pos{Line: 1, Column: 1})
	if err := ctx.Err(); err != nil {
		return Symbols{}, err
	}
	body := file.Body.(*hclsyntax.Body)
	result := Symbols{
		providers:       collectProviderRequirements(body),
		requiredVersion: coreVersionConstraint(body),
	}
	for _, block := range body.Blocks {
		if err := ctx.Err(); err != nil {
			return Symbols{}, err
		}
		switch block.Type {
		case "locals":
			if len(block.Labels) == 0 {
				for _, attr := range block.Body.Attributes {
					if err := ctx.Err(); err != nil {
						return Symbols{}, err
					}
					result.Declarations = append(result.Declarations, Declaration{
						Kind: Local, Name: attr.Name, Span: byteSpan(attr.NameRange),
					})
				}
			}
		case string(Variable), string(Module), string(Output):
			if len(block.Labels) != 1 || !hclsyntax.ValidIdentifier(block.Labels[0]) {
				continue
			}
			span, ok := labelContentsSpan(source, block.LabelRanges[0])
			if !ok {
				continue
			}
			declaration := Declaration{Kind: Kind(block.Type), Name: block.Labels[0], Span: span}
			if declaration.Kind == Module {
				declaration.Source, declaration.SourceSpan = relativeModuleSource(source, block.Body.Attributes["source"])
				if declaration.Source != "" {
					for name, attr := range block.Body.Attributes {
						if err := ctx.Err(); err != nil {
							return Symbols{}, err
						}
						if !moduleMetaArgument(name) {
							result.inputs = append(result.inputs, moduleInput{block.Labels[0], name, byteSpan(attr.NameRange)})
						}
					}
				}
			} else if declaration.Kind == Variable {
				attributes := block.Body.Attributes
				var typeExpression hclsyntax.Expression
				if attr := block.Body.Attributes["description"]; attr != nil {
					declaration.Description, _ = literalString(attr.Expr)
				}
				if attr := block.Body.Attributes["type"]; attr != nil {
					typeExpression = attr.Expr
					declaration.Type = expressionSource(source, attr.Expr)
				}
				declaration.Required = attributes["default"] == nil
				declaration.Nullable = variableFlag(attributes["nullable"], true)
				declaration.Sensitive = variableFlag(attributes["sensitive"], false)
				declaration.Ephemeral = variableFlag(attributes["ephemeral"], false)
				declaration.Constant = variableFlag(attributes["const"], false)
				declaration.TypeHover = declaration.Type
				if typeExpression != nil && redactTypeDefaults(declaration.Sensitive, declaration.Ephemeral) {
					declaration.TypeHover = typeWithoutOptionalDefaults(source, typeExpression)
				}
				if attr := attributes["deprecated"]; attr != nil {
					declaration.HasDeprecated = true
					declaration.Deprecated, declaration.DeprecatedKnown = literalString(attr.Expr)
				}
				for _, nested := range block.Body.Blocks {
					if nested.Type == "validation" {
						declaration.ValidationCount++
					}
				}
			}
			result.Declarations = append(result.Declarations, declaration)
		case string(Resource), string(Data):
			if len(block.Labels) != 2 || !hclsyntax.ValidIdentifier(block.Labels[0]) || !hclsyntax.ValidIdentifier(block.Labels[1]) {
				continue
			}
			span, ok := labelContentsSpan(source, block.LabelRanges[1])
			if !ok {
				continue
			}
			result.Declarations = append(result.Declarations, Declaration{
				Kind: Kind(block.Type), Name: block.Labels[0] + "." + block.Labels[1], Span: span,
				providerName:      targetProviderName(hoverTarget{kind: block.Type, typeName: block.Labels[0], block: block}),
				multipleInstances: block.Body.Attributes["count"] != nil || block.Body.Attributes["for_each"] != nil,
			})
		}
	}

	// HCL retains only the first argument with each name inside a block.
	// Recover redefined local names so they can be reported as ambiguous.
	for _, diagnostic := range diagnostics {
		if err := ctx.Err(); err != nil {
			return Symbols{}, err
		}
		if diagnostic.Summary == "Attribute redefined" && diagnostic.Subject != nil {
			if declaration, ok := redefinedLocal(source, body.Blocks, byteSpan(*diagnostic.Subject)); ok {
				result.Declarations = append(result.Declarations, declaration)
			}
		}
	}

	walker := symbolWalker{
		ctx:                 ctx,
		source:              source,
		shadowed:            make(map[string]int),
		resourceExpressions: make(map[hclsyntax.Expression]resourceExpressionInfo),
		resourceUses:        make(map[resourceUseKey]*resourceUseState),
	}
	// Provider configuration addresses and ignore_changes paths use traversal
	// syntax but are not references to managed resources.
	walker.nonReferences = make(map[*hclsyntax.Attribute]bool)
	for _, block := range body.Blocks {
		switch block.Type {
		case "module":
			walker.nonReferences[block.Body.Attributes["providers"]] = true
		case "resource", "data":
			walker.nonReferences[block.Body.Attributes["provider"]] = true
			for _, nested := range block.Body.Blocks {
				if nested.Type == "lifecycle" {
					walker.nonReferences[nested.Body.Attributes["ignore_changes"]] = true
				}
			}
		}
	}
	walker.collectBody(body, "")
	walker.finishResourceAliases()
	if err := ctx.Err(); err != nil {
		return Symbols{}, err
	}
	result.Uses = walker.uses
	slices.SortFunc(result.Declarations, func(a, b Declaration) int { return cmp.Compare(a.Span.Start, b.Span.Start) })
	slices.SortFunc(result.Uses, func(a, b Use) int { return cmp.Compare(a.Span.Start, b.Span.Start) })
	if err := ctx.Err(); err != nil {
		return Symbols{}, err
	}
	return result, nil
}

func variableFlag(attr *hclsyntax.Attribute, defaultValue bool) VariableFlag {
	flag := VariableFlag{Known: true, Value: defaultValue}
	if attr == nil {
		return flag
	}
	flag.Declared = true
	if attr.Expr == nil {
		flag.Known = false
		return flag
	}
	value, diagnostics := attr.Expr.Value(nil)
	if diagnostics.HasErrors() || !value.IsKnown() || value.IsNull() || value.Type().FriendlyName() != "bool" {
		flag.Known = false
		return flag
	}
	flag.Value = value.True()
	return flag
}

func redactTypeDefaults(sensitive, ephemeral VariableFlag) bool {
	return mayContainSensitiveValue(sensitive) || mayContainSensitiveValue(ephemeral)
}

func mayContainSensitiveValue(flag VariableFlag) bool {
	return flag.Declared && (!flag.Known || flag.Value)
}

func typeWithoutOptionalDefaults(source string, expression hclsyntax.Expression) string {
	original := expressionSource(source, expression)
	expressionSpan := byteSpan(expression.Range())
	if !validSpan(expressionSpan, len(source)) {
		return original
	}
	walker := optionalDefaultRangeWalker{}
	_ = hclsyntax.Walk(expression, &walker)
	if len(walker.spans) == 0 {
		return original
	}

	slices.SortFunc(walker.spans, func(left, right Span) int {
		if order := cmp.Compare(left.Start, right.Start); order != 0 {
			return order
		}
		return cmp.Compare(right.End, left.End)
	})
	var rendered strings.Builder
	position := expressionSpan.Start
	for _, span := range walker.spans {
		if !validSpan(span, len(source)) || span.Start < position || span.End > expressionSpan.End {
			continue
		}
		rendered.WriteString(source[position:span.Start])
		rendered.WriteString("/* default omitted */")
		position = span.End
	}
	rendered.WriteString(source[position:expressionSpan.End])
	return strings.TrimSpace(rendered.String())
}

type optionalDefaultRangeWalker struct {
	spans []Span
}

func (walker *optionalDefaultRangeWalker) Enter(node hclsyntax.Node) hcl.Diagnostics {
	call, ok := node.(*hclsyntax.FunctionCallExpr)
	if ok && call.Name == "optional" && len(call.Args) == 2 {
		walker.spans = append(walker.spans, byteSpan(call.Args[1].Range()))
	}
	return nil
}

func (*optionalDefaultRangeWalker) Exit(hclsyntax.Node) hcl.Diagnostics {
	return nil
}

func moduleMetaArgument(name string) bool {
	switch name {
	case "source", "version", "count", "for_each", "depends_on", "providers", "ignore_nested_deprecations":
		return true
	}
	return false
}

func byteSpan(r hcl.Range) Span {
	return Span{Start: r.Start.Byte, End: r.End.Byte}
}

func expressionSource(source string, expr hclsyntax.Expression) string {
	if expr == nil {
		return ""
	}
	span := byteSpan(expr.Range())
	if !validSpan(span, len(source)) {
		return ""
	}
	return strings.TrimSpace(source[span.Start:span.End])
}

func labelContentsSpan(source string, r hcl.Range) (Span, bool) {
	span := byteSpan(r)
	if span.Start < 0 || span.End > len(source) || span.Start >= span.End {
		return Span{}, false
	}
	if source[span.Start] == '"' {
		if span.End-span.Start < 2 || source[span.End-1] != '"' {
			return Span{}, false
		}
		span.Start++
		span.End--
	}
	return span, span.Start < span.End
}

func redefinedLocal(source string, blocks hclsyntax.Blocks, span Span) (Declaration, bool) {
	blockIndex := sort.Search(len(blocks), func(i int) bool {
		return blocks[i].TypeRange.Start.Byte > span.Start
	}) - 1
	if blockIndex < 0 {
		return Declaration{}, false
	}
	block := blocks[blockIndex]
	if block.Type != "locals" || len(block.Labels) != 0 || span.End > block.Body.EndRange.End.Byte {
		return Declaration{}, false
	}
	for _, child := range block.Body.Blocks {
		if child.TypeRange.Start.Byte <= span.Start && span.End <= child.CloseBraceRange.End.Byte {
			return Declaration{}, false
		}
	}
	original := block.Body.Attributes[source[span.Start:span.End]]
	if original == nil {
		return Declaration{}, false
	}
	return Declaration{Kind: Local, Name: original.Name, Span: span}, true
}

func relativeModuleSource(source string, attr *hclsyntax.Attribute) (string, Span) {
	if attr == nil {
		return "", Span{}
	}
	expr, ok := attr.Expr.(*hclsyntax.TemplateExpr)
	if !ok || !expr.IsStringLiteral() {
		return "", Span{}
	}
	span := byteSpan(expr.Range())
	if span.Start < 0 || span.End > len(source) || span.End-span.Start < 2 || source[span.Start] != '"' || source[span.End-1] != '"' {
		return "", Span{}
	}
	value, diagnostics := expr.Value(nil)
	if diagnostics.HasErrors() {
		return "", Span{}
	}
	path := value.AsString()
	if strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") {
		return path, Span{Start: span.Start + 1, End: span.End - 1}
	}
	return "", Span{}
}

type symbolWalker struct {
	nonReferences       map[*hclsyntax.Attribute]bool
	ctx                 context.Context
	source              string
	shadowed            map[string]int
	uses                []Use
	resourceExpressions map[hclsyntax.Expression]resourceExpressionInfo
	resourceUses        map[resourceUseKey]*resourceUseState
}

func (w *symbolWalker) collectBody(body *hclsyntax.Body, iterator string) {
	for _, attr := range body.Attributes {
		if w.ctx.Err() != nil {
			return
		}
		if w.nonReferences[attr] || (iterator != "" && attr.Name == "iterator") {
			continue
		}
		if iterator != "" && attr.Name == "labels" {
			w.shadowed[iterator]++
			hclsyntax.Walk(attr.Expr, w)
			w.leaveScope(iterator)
			continue
		}
		hclsyntax.Walk(attr.Expr, w)
	}
	for _, block := range body.Blocks {
		if w.ctx.Err() != nil {
			return
		}
		if iterator != "" && block.Type == "content" {
			w.shadowed[iterator]++
			w.collectBody(block.Body, "")
			w.leaveScope(iterator)
			continue
		}
		w.collectBody(block.Body, dynamicIterator(block))
	}
}

func dynamicIterator(block *hclsyntax.Block) string {
	if block.Type != "dynamic" || len(block.Labels) != 1 {
		return ""
	}
	attr := block.Body.Attributes["iterator"]
	if attr == nil {
		return block.Labels[0]
	}
	traversal, diagnostics := hcl.AbsTraversalForExpr(attr.Expr)
	if diagnostics.HasErrors() || len(traversal) != 1 {
		return ""
	}
	return traversal.RootName()
}

func (w *symbolWalker) Enter(node hclsyntax.Node) hcl.Diagnostics {
	switch node := node.(type) {
	case hclsyntax.ChildScope:
		for name := range node.LocalNames {
			w.shadowed[name]++
		}
	default:
		if w.ctx.Err() == nil {
			w.collectUse(node)
		}
	}
	return nil
}

func (w *symbolWalker) Exit(node hclsyntax.Node) hcl.Diagnostics {
	if scope, ok := node.(hclsyntax.ChildScope); ok {
		for name := range scope.LocalNames {
			w.leaveScope(name)
		}
	}
	return nil
}

func (w *symbolWalker) leaveScope(name string) {
	if w.shadowed[name] == 1 {
		delete(w.shadowed, name)
	} else {
		w.shadowed[name]--
	}
}

func (w *symbolWalker) collectUse(node hclsyntax.Node) {
	if expression, ok := node.(hclsyntax.Expression); ok {
		w.addResourceUse(expression)
	}
	switch node := node.(type) {
	case *hclsyntax.ScopeTraversalExpr:
		traversal := node.Traversal
		if len(traversal) < 2 {
			return
		}
		root := traversal.RootName()
		if w.shadowed[root] != 0 {
			return
		}
		rootStep, ok := traversal[0].(hcl.TraverseRoot)
		if !ok {
			return
		}
		name, ok := traversal[1].(hcl.TraverseAttr)
		if !ok {
			return
		}
		switch root {
		case "var":
			w.addQualifiedUse(Variable, rootStep, name)
		case "local":
			w.addQualifiedUse(Local, rootStep, name)
		case "module":
			w.addQualifiedUse(Module, rootStep, name)
			w.addOutput(name.Name, traversal[2:], true)
		}
	case *hclsyntax.RelativeTraversalExpr:
		// HCL splits the traversal at parentheses and nonliteral indexes.
		if w.shadowed["module"] == 0 {
			if name, indexed := moduleInstance(node.Source); name != "" {
				w.addOutput(name, node.Traversal, !indexed)
			}
		}
	case *hclsyntax.SplatExpr:
		if w.shadowed["module"] == 0 {
			if name, _ := moduleInstance(node.Source); name != "" {
				w.addOutput(name, splatTraversal(node.Each, node.Item), false)
			}
		}
	}
}

type resourceReference struct {
	kind Kind
	name string
	span Span
}

type resourceExpressionInfo struct {
	reference resourceReference
	aliases   []Span
	found     bool
}

type resourceUseKey struct {
	kind Kind
	span Span
}

type resourceUseState struct {
	index   int
	aliases map[Span]struct{}
}

func (w *symbolWalker) addResourceUse(expr hclsyntax.Expression) {
	info := w.resourceExpression(expr)
	if !info.found {
		return
	}
	key := resourceUseKey{kind: info.reference.kind, span: info.reference.span}
	state := w.resourceUses[key]
	if state == nil {
		state = &resourceUseState{index: len(w.uses)}
		w.resourceUses[key] = state
		w.uses = append(w.uses, Use{
			Kind: info.reference.kind,
			Name: info.reference.name,
			Span: info.reference.span,
		})
	}
	for _, alias := range info.aliases {
		if alias.End <= alias.Start || alias == info.reference.span {
			continue
		}
		if state.aliases == nil {
			state.aliases = make(map[Span]struct{})
		}
		state.aliases[alias] = struct{}{}
	}
}

func (w *symbolWalker) resourceExpression(expr hclsyntax.Expression) resourceExpressionInfo {
	if info, ok := w.resourceExpressions[expr]; ok {
		return info
	}
	info := resourceExpressionInfo{}
	cache := false
	switch expr := expr.(type) {
	case *hclsyntax.ScopeTraversalExpr:
		info.reference, info.aliases, info.found = w.resourceTraversal(expr.Traversal)
	case *hclsyntax.ParenthesesExpr:
		cache = true
		child := w.resourceExpression(expr.Expression)
		info.reference = child.reference
		info.found = child.found
	case *hclsyntax.RelativeTraversalExpr:
		cache = true
		child := w.resourceExpression(expr.Source)
		info.reference = child.reference
		info.found = child.found
		if child.found {
			info.aliases = traversalAliasSpans(expr.Traversal)
		}
	case *hclsyntax.IndexExpr:
		cache = true
		// The key expression is walked separately. It is not an identifier part
		// of the indexed resource traversal.
		child := w.resourceExpression(expr.Collection)
		info.reference = child.reference
		info.found = child.found
	case *hclsyntax.SplatExpr:
		cache = true
		child := w.resourceExpression(expr.Source)
		info.reference = child.reference
		info.found = child.found
		if child.found {
			info.aliases = splatAliasSpans(expr.Each, expr.Item)
		}
	}
	if info.found || cache {
		w.resourceExpressions[expr] = info
	}
	return info
}

func (w *symbolWalker) resourceTraversal(traversal hcl.Traversal) (resourceReference, []Span, bool) {
	if len(traversal) < 2 {
		return resourceReference{}, nil, false
	}
	root, ok := traversal[0].(hcl.TraverseRoot)
	if !ok {
		return resourceReference{}, nil, false
	}
	if w.shadowed[root.Name] != 0 {
		return resourceReference{}, nil, false
	}
	if root.Name == "data" || root.Name == "resource" {
		if len(traversal) < 3 {
			return resourceReference{}, nil, false
		}
		typeName, typeOK := traversal[1].(hcl.TraverseAttr)
		instanceName, instanceOK := traversal[2].(hcl.TraverseAttr)
		if !typeOK || !instanceOK {
			return resourceReference{}, nil, false
		}
		kind := Data
		if root.Name == "resource" {
			kind = Resource
		}
		span, aliases := qualifiedAddressSpan(w.source,
			identifierSpan(root.SrcRange, root.Name),
			identifierSpan(typeName.SrcRange, typeName.Name),
			identifierSpan(instanceName.SrcRange, instanceName.Name),
		)
		aliases = append(aliases, traversalAliasSpans(traversal[3:])...)
		return resourceReference{
			kind: kind,
			name: typeName.Name + "." + instanceName.Name,
			span: span,
		}, aliases, true
	}
	if reservedTerraformRoot(root.Name) {
		return resourceReference{}, nil, false
	}
	instanceName, ok := traversal[1].(hcl.TraverseAttr)
	if !ok {
		return resourceReference{}, nil, false
	}
	span, aliases := qualifiedAddressSpan(w.source,
		identifierSpan(root.SrcRange, root.Name),
		identifierSpan(instanceName.SrcRange, instanceName.Name),
	)
	aliases = append(aliases, traversalAliasSpans(traversal[2:])...)
	return resourceReference{
		kind: Resource,
		name: root.Name + "." + instanceName.Name,
		span: span,
	}, aliases, true
}

func reservedTerraformRoot(name string) bool {
	switch name {
	case "var", "local", "module", "data", "resource", "path", "terraform", "count", "each", "self", "ephemeral", "list", "template", "lazy", "arg", "action":
		return true
	default:
		return false
	}
}

func identifierSpan(r hcl.Range, name string) Span {
	span := byteSpan(r)
	start := span.End - len(name)
	if start < span.Start || span.Start < 0 || span.End < start {
		return Span{}
	}
	return Span{Start: start, End: span.End}
}

// qualifiedAddressSpan covers the full single-line address when it contains no
// comments. If trivia would be highlighted across, keep the final identifier as
// the primary span and expose earlier address tokens as separate aliases.
func qualifiedAddressSpan(source string, parts ...Span) (Span, []Span) {
	if len(parts) == 0 {
		return Span{}, nil
	}
	leaf := parts[len(parts)-1]
	if !validSpan(leaf, len(source)) {
		return Span{}, nil
	}
	full := Span{Start: parts[0].Start, End: leaf.End}
	ordered := validSpan(full, len(source))
	for i, part := range parts {
		if !validSpan(part, len(source)) || (i > 0 && parts[i-1].End > part.Start) {
			ordered = false
			break
		}
		if i > 0 && !addressSeparator(source, parts[i-1].End, part.Start) {
			ordered = false
			break
		}
	}
	if ordered {
		return full, nil
	}
	var aliases []Span
	for _, part := range parts[:len(parts)-1] {
		if validSpan(part, len(source)) {
			aliases = append(aliases, part)
		}
	}
	return leaf, aliases
}

func addressSeparator(source string, start, end int) bool {
	if start < 0 || end > len(source) || start > end {
		return false
	}
	return strings.Trim(source[start:end], " \t") == "."
}

func (w *symbolWalker) addQualifiedUse(kind Kind, root hcl.TraverseRoot, attr hcl.TraverseAttr) {
	span, aliases := qualifiedAddressSpan(w.source,
		identifierSpan(root.SrcRange, root.Name),
		identifierSpan(attr.SrcRange, attr.Name),
	)
	w.uses = append(w.uses, Use{
		Kind: kind, Name: attr.Name, Span: span, Aliases: aliases,
	})
}

func traversalAliasSpans(traversal hcl.Traversal) []Span {
	return appendTraversalAliasSpans(nil, traversal)
}

func appendTraversalAliasSpans(spans []Span, traversal hcl.Traversal) []Span {
	for _, step := range traversal {
		switch step := step.(type) {
		case hcl.TraverseAttr:
			spans = append(spans, identifierSpan(step.SrcRange, step.Name))
		case hcl.TraverseSplat:
			spans = appendTraversalAliasSpans(spans, step.Each)
		}
	}
	return spans
}

func (w *symbolWalker) finishResourceAliases() {
	for _, state := range w.resourceUses {
		if len(state.aliases) == 0 {
			continue
		}
		aliases := make([]Span, 0, len(state.aliases))
		for alias := range state.aliases {
			aliases = append(aliases, alias)
		}
		slices.SortFunc(aliases, func(a, b Span) int {
			if c := cmp.Compare(a.Start, b.Start); c != 0 {
				return c
			}
			return cmp.Compare(a.End, b.End)
		})
		w.uses[state.index].Aliases = aliases
	}
}

func (w *symbolWalker) addUse(kind Kind, attr hcl.TraverseAttr, module string) {
	// The HCL attribute range also includes the leading dot and any trivia.
	end := attr.SrcRange.End.Byte
	w.uses = append(w.uses, Use{
		Kind: kind, Name: attr.Name, Module: module, Span: Span{Start: end - len(attr.Name), End: end},
	})
}

func (w *symbolWalker) addOutput(module string, tail hcl.Traversal, allowIndex bool) {
	if allowIndex && len(tail) > 0 {
		if _, indexed := tail[0].(hcl.TraverseIndex); indexed {
			tail = tail[1:]
		}
	}
	if len(tail) > 0 {
		if attr, ok := tail[0].(hcl.TraverseAttr); ok {
			w.addUse(Output, attr, module)
		}
	}
}

// moduleInstance recognizes a module call followed by at most one instance
// index, stopping before output or other attribute access.
func moduleInstance(expr hclsyntax.Expression) (name string, indexed bool) {
	switch expr := expr.(type) {
	case *hclsyntax.ScopeTraversalExpr:
		traversal := expr.Traversal
		if len(traversal) < 2 || len(traversal) > 3 || traversal.RootName() != "module" {
			return "", false
		}
		attr, ok := traversal[1].(hcl.TraverseAttr)
		if !ok {
			return "", false
		}
		if len(traversal) == 3 {
			if _, ok := traversal[2].(hcl.TraverseIndex); !ok {
				return "", false
			}
			return attr.Name, true
		}
		return attr.Name, false
	case *hclsyntax.ParenthesesExpr:
		return moduleInstance(expr.Expression)
	case *hclsyntax.IndexExpr:
		if name, indexed := moduleInstance(expr.Collection); name != "" && !indexed {
			return name, true
		}
	case *hclsyntax.RelativeTraversalExpr:
		if len(expr.Traversal) == 1 {
			if _, ok := expr.Traversal[0].(hcl.TraverseIndex); ok {
				if name, indexed := moduleInstance(expr.Source); name != "" && !indexed {
					return name, true
				}
			}
		}
	}
	return "", false
}

// Full splats can wrap the first attribute in further indexes and splats.
// Follow their operands back to the anonymous item before reading the name.
func splatTraversal(expr hclsyntax.Expression, item *hclsyntax.AnonSymbolExpr) hcl.Traversal {
	switch expr := expr.(type) {
	case *hclsyntax.RelativeTraversalExpr:
		if expr.Source == item {
			return expr.Traversal
		}
		return splatTraversal(expr.Source, item)
	case *hclsyntax.IndexExpr:
		return splatTraversal(expr.Collection, item)
	case *hclsyntax.SplatExpr:
		return splatTraversal(expr.Source, item)
	default:
		return nil
	}
}

func splatAliasSpans(expr hclsyntax.Expression, item *hclsyntax.AnonSymbolExpr) []Span {
	var spans []Span
	if !appendSplatAliasSpans(&spans, expr, item) {
		return nil
	}
	return spans
}

func appendSplatAliasSpans(spans *[]Span, expr hclsyntax.Expression, item *hclsyntax.AnonSymbolExpr) bool {
	switch expr := expr.(type) {
	case *hclsyntax.AnonSymbolExpr:
		return expr == item
	case *hclsyntax.RelativeTraversalExpr:
		if !appendSplatAliasSpans(spans, expr.Source, item) {
			return false
		}
		*spans = appendTraversalAliasSpans(*spans, expr.Traversal)
		return true
	case *hclsyntax.IndexExpr:
		// Index keys contain independent references, not aliases of the splatted value.
		return appendSplatAliasSpans(spans, expr.Collection, item)
	case *hclsyntax.SplatExpr:
		if !appendSplatAliasSpans(spans, expr.Source, item) {
			return false
		}
		checkpoint := len(*spans)
		if !appendSplatAliasSpans(spans, expr.Each, expr.Item) {
			*spans = (*spans)[:checkpoint]
		}
		return true
	default:
		return false
	}
}
