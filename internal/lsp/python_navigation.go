package lsp

import (
	"context"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/odvcencio/gotreesitter"

	pythonparser "prettiest/internal/python"
)

const (
	maxPythonBindingSourceBytes = 4 << 20
	maxPythonBindingNodes       = 250_000
	maxPythonBindingDepth       = 128
	maxPythonBindingRows        = 131_072
)

type pythonBindingScopeKind uint8

const (
	pythonBindingModuleScope pythonBindingScopeKind = iota
	pythonBindingFunctionScope
	pythonBindingClassScope
	pythonBindingComprehensionScope
)

type pythonBindingSiteKind uint8

const (
	pythonBindingAssignment pythonBindingSiteKind = iota
	pythonBindingParameter
	pythonBindingDefinition
)

type pythonBindingScope struct {
	kind         pythonBindingScopeKind
	parent       *pythonBindingScope
	bindings     map[string]*pythonLexicalBinding
	blocked      map[string]struct{}
	globals      map[string]struct{}
	nonlocal     map[string]struct{}
	deletes      map[string]struct{}
	genericNames map[string]struct{}
	wildcard     bool
}

type pythonLexicalBinding struct {
	target         outlineSpan
	sites          []*pythonBindingSite
	definitionSite int
	ambiguous      bool
}

type pythonBindingSite struct {
	scope      *pythonBindingScope
	name       string
	span       outlineSpan
	kind       pythonBindingSiteKind
	member     bool
	definition bool
}

type pythonNameUse struct {
	scope *pythonBindingScope
	name  string
	span  outlineSpan
}

type pythonBindingBuilder struct {
	ctx      context.Context
	source   string
	language *gotreesitter.Language
	visited  int
	sites    []*pythonBindingSite
	uses     []pythonNameUse
	roles    map[outlineSpan]*pythonBindingSite
	skipped  map[outlineSpan]struct{}
}

// buildPythonBindings resolves unambiguous Python lexical names in one source
// snapshot. Imports, attributes and unsupported binding forms remain unmapped.
func analyzePythonBindings(ctx context.Context, source string) (*pythonBindingBuilder, error) {
	if ctx == nil {
		return nil, fmt.Errorf("Python navigation requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxPythonBindingSourceBytes {
		return nil, fmt.Errorf("Python navigation source exceeds 4 MiB")
	}

	document, err := pythonparser.Parse(ctx, []byte(source))
	if err != nil {
		return nil, err
	}
	defer document.Release()
	if document.Tree == nil || document.Tree.RootNode() == nil || document.Language == nil {
		return nil, fmt.Errorf("Python navigation requires a syntax tree")
	}

	b := pythonBindingBuilder{
		ctx:      ctx,
		source:   source,
		language: document.Language,
		roles:    make(map[outlineSpan]*pythonBindingSite),
		skipped:  make(map[outlineSpan]struct{}),
	}
	module := b.newScope(pythonBindingModuleScope, nil)
	if err := b.visit(document.Tree.RootNode(), module, 0); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return &b, nil
}

func buildPythonBindings(ctx context.Context, source string) (*documentBindings, error) {
	b, err := analyzePythonBindings(ctx, source)
	if err != nil {
		return nil, err
	}
	entries := make([]bindingOccurrence, 0, min(len(b.sites)+len(b.uses), 16_384))
	appendRow := func(origin, target outlineSpan) error {
		if len(entries) >= maxPythonBindingRows {
			return fmt.Errorf("Python navigation exceeds %d binding rows", maxPythonBindingRows)
		}
		entries = append(entries, pythonBindingRow(origin, target))
		return nil
	}
	for index, site := range b.sites {
		if index&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if site.member && !site.scope.hasDirective(site.name) {
			if err := appendRow(site.span, site.span); err != nil {
				return nil, err
			}
			continue
		}
		target, ok := b.resolve(site.scope, site.name)
		if ok {
			if err := appendRow(site.span, target); err != nil {
				return nil, err
			}
			continue
		}
		if site.definition {
			if err := appendRow(site.span, site.span); err != nil {
				return nil, err
			}
		} else if !site.scope.hasDirective(site.name) {
			if binding := site.scope.bindings[site.name]; binding != nil && !site.scope.isBlocked(site.name) && (binding.ambiguous || binding.target == site.span) {
				if err := appendRow(site.span, site.span); err != nil {
					return nil, err
				}
			}
		}
	}
	for index, use := range b.uses {
		if index&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		target, ok := b.resolve(use.scope, use.name)
		if ok {
			if err := appendRow(use.span, target); err != nil {
				return nil, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(entries, comparePythonBindingRows)
	entries = deduplicatePythonBindingRows(entries)
	if len(entries) == 0 {
		return &documentBindings{}, nil
	}
	compact := make([]bindingOccurrence, len(entries))
	copy(compact, entries)
	bindings := &documentBindings{entries: compact}
	for _, row := range compact {
		if row.originStart != row.targetStart {
			continue
		}
		kind := b.tokenClass(outlineSpan{int(row.originStart), int(row.originEnd)})
		if kind != tokenVariable {
			bindings.classes = append(bindings.classes, bindingClass{row.targetStart, uint8(kind)})
		}
	}
	return bindings, nil
}

func (b *pythonBindingBuilder) newScope(kind pythonBindingScopeKind, parent *pythonBindingScope) *pythonBindingScope {
	return &pythonBindingScope{
		kind: kind, parent: parent,
		bindings:     make(map[string]*pythonLexicalBinding),
		blocked:      make(map[string]struct{}),
		globals:      make(map[string]struct{}),
		nonlocal:     make(map[string]struct{}),
		deletes:      make(map[string]struct{}),
		genericNames: make(map[string]struct{}),
	}
}

func (b *pythonBindingBuilder) visit(node *gotreesitter.Node, scope *pythonBindingScope, depth int) error {
	if node == nil || node.IsError() || node.IsMissing() {
		return nil
	}
	if depth > maxPythonBindingDepth {
		return fmt.Errorf("Python navigation exceeds syntax depth %d", maxPythonBindingDepth)
	}
	b.visited++
	if b.visited > maxPythonBindingNodes {
		return fmt.Errorf("Python navigation exceeds %d syntax nodes", maxPythonBindingNodes)
	}
	if b.visited&255 == 0 {
		if err := b.ctx.Err(); err != nil {
			return err
		}
	}

	switch node.Type(b.language) {
	case "decorated_definition":
		for i := 0; i < node.ChildCount(); i++ {
			child := node.Child(i)
			if child == nil || !child.IsNamed() {
				continue
			}
			if child == node.ChildByFieldName("definition", b.language) {
				if err := b.visit(child, scope, depth+1); err != nil {
					return err
				}
				continue
			}
			if err := b.visit(child, scope, depth+1); err != nil {
				return err
			}
		}
		return nil
	case "function_definition":
		return b.visitFunction(node, scope, depth)
	case "class_definition":
		return b.visitClass(node, scope, depth)
	case "lambda":
		// Lambda parameters and locals have their own scope. Keep the whole
		// lambda opaque rather than resolving its names in the outer scope.
		return nil
	case "import_statement", "import_from_statement":
		b.importBindings(node, scope)
		return nil
	case "global_statement":
		b.directiveNames(node, scope.globals)
		return nil
	case "nonlocal_statement":
		b.directiveNames(node, scope.nonlocal)
		return nil
	case "list_comprehension", "set_comprehension", "dictionary_comprehension", "generator_expression":
		return b.visitComprehension(node, scope, depth)
	case "assignment", "augmented_assignment":
		return b.visitAssignment(node, scope, depth)
	case "type_alias_statement":
		return b.visitTypeAlias(node, scope, depth)
	case "for_statement":
		b.bindingTarget(scope, node.ChildByFieldName("left", b.language), pythonBindingAssignment)
		return b.visitNamedChildren(node, scope, depth)
	case "for_in_clause":
		// For clauses outside a comprehension are invalid in Python, but
		// treating their target as a local is still the conservative recovery.
		b.bindingTarget(scope, node.ChildByFieldName("left", b.language), pythonBindingAssignment)
		return b.visitNamedChildren(node, scope, depth)
	case "with_item", "except_clause":
		return b.visitAliasScopeNode(node, scope, depth)
	case "named_expression":
		name := node.ChildByFieldName("name", b.language)
		if name != nil {
			b.bindingTarget(b.assignmentExpressionScope(scope), name, pythonBindingAssignment)
		}
		return b.visitNamedChildrenExcept(node, scope, depth, name)
	case "delete_statement":
		for i := 0; i < node.ChildCount(); i++ {
			child := node.Child(i)
			if child != nil && child.IsNamed() {
				b.deleteTarget(scope, child)
			}
		}
		return b.visitNamedChildren(node, scope, depth)
	case "case_clause":
		b.blockPatternNames(node.ChildByFieldName("pattern", b.language), scope)
		return nil
	case "type_parameter", "type_parameter_list":
		// Generic type parameters have their own binding rules and are not
		// resolved by this same-file lexical subset.
		return nil
	case "attribute":
		return b.visitAttribute(node, scope, depth)
	case "keyword_argument":
		return b.visitNamedChildrenExcept(node, scope, depth, node.ChildByFieldName("name", b.language))
	case "identifier":
		span := pythonOutlineSpan(node)
		if _, ok := b.roles[span]; ok {
			return nil
		}
		if _, ok := b.skipped[span]; ok {
			return nil
		}
		name := b.sourceName(span)
		if name != "" {
			b.uses = append(b.uses, pythonNameUse{scope: scope, name: name, span: span})
		}
		return nil
	}
	return b.visitNamedChildren(node, scope, depth)
}

func (b *pythonBindingBuilder) visitFunction(node *gotreesitter.Node, parent *pythonBindingScope, depth int) error {
	name := node.ChildByFieldName("name", b.language)
	b.addBinding(parent, name, pythonBindingDefinition)

	bodyParent := parent
	if bodyParent != nil && bodyParent.kind == pythonBindingClassScope {
		bodyParent = bodyParent.parent
	}
	function := b.newScope(pythonBindingFunctionScope, bodyParent)
	signature := parent
	if parent != nil && parent.kind == pythonBindingClassScope {
		for genericName := range parent.genericNames {
			function.blocked[genericName] = struct{}{}
		}
	}
	typeParameters := pythonTypeParameters(node, b.language)
	if len(typeParameters) > 0 {
		for _, parameter := range typeParameters {
			b.blockTypeParameters(parameter, function)
		}
		signature = b.newScope(pythonBindingComprehensionScope, parent)
		for _, parameter := range typeParameters {
			b.blockTypeParameters(parameter, signature)
		}
	}
	parameters := node.ChildByFieldName("parameters", b.language)
	if parameters != nil {
		if err := b.visitParameters(parameters, function, signature, depth+1); err != nil {
			return err
		}
	}
	body := node.ChildByFieldName("body", b.language)
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || samePythonNode(child, name) || samePythonNode(child, parameters) || samePythonNode(child, body) {
			continue
		}
		if isPythonTypeParameterNode(child, b.language) {
			continue
		}
		if err := b.visit(child, signature, depth+1); err != nil {
			return err
		}
	}
	return b.visit(body, function, depth+1)
}

func (b *pythonBindingBuilder) visitClass(node *gotreesitter.Node, parent *pythonBindingScope, depth int) error {
	name := node.ChildByFieldName("name", b.language)
	b.addBinding(parent, name, pythonBindingDefinition)
	class := b.newScope(pythonBindingClassScope, parent)
	signature := parent
	typeParameters := pythonTypeParameters(node, b.language)
	if len(typeParameters) > 0 {
		for _, parameter := range typeParameters {
			b.blockTypeParameters(parameter, class)
		}
		signature = b.newScope(pythonBindingComprehensionScope, parent)
		for _, parameter := range typeParameters {
			b.blockTypeParameters(parameter, signature)
		}
	}
	body := node.ChildByFieldName("body", b.language)
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || samePythonNode(child, name) || samePythonNode(child, body) {
			continue
		}
		if isPythonTypeParameterNode(child, b.language) {
			continue
		}
		if err := b.visit(child, signature, depth+1); err != nil {
			return err
		}
	}
	return b.visit(body, class, depth+1)
}

func (b *pythonBindingBuilder) visitParameters(parameters *gotreesitter.Node, scope, outer *pythonBindingScope, depth int) error {
	for i := 0; i < parameters.ChildCount(); i++ {
		parameter := parameters.Child(i)
		if parameter == nil || !parameter.IsNamed() {
			continue
		}
		if parameter.Type(b.language) == "type_parameter" {
			continue
		}
		name := pythonParameterName(parameter, b.language)
		b.addBinding(scope, name, pythonBindingParameter)
		if err := b.visit(parameter, outer, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func pythonTypeParameters(node *gotreesitter.Node, language *gotreesitter.Language) []*gotreesitter.Node {
	if node == nil {
		return nil
	}
	var parameters []*gotreesitter.Node
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && isPythonTypeParameterNode(child, language) {
			if child.Type(language) == "type_parameter_list" {
				for childIndex := 0; childIndex < child.ChildCount(); childIndex++ {
					parameter := child.Child(childIndex)
					if parameter != nil && parameter.Type(language) == "type_parameter" {
						parameters = append(parameters, parameter)
					}
				}
			} else {
				parameters = append(parameters, child)
			}
		}
	}
	return parameters
}

func isPythonTypeParameterNode(node *gotreesitter.Node, language *gotreesitter.Language) bool {
	if node == nil {
		return false
	}
	typ := node.Type(language)
	return typ == "type_parameter" || typ == "type_parameter_list"
}

func (b *pythonBindingBuilder) visitTypeAlias(node *gotreesitter.Node, scope *pythonBindingScope, depth int) error {
	name := node.ChildByFieldName("name", b.language)
	b.addBinding(scope, name, pythonBindingDefinition)
	valueScope := scope
	typeParameters := pythonTypeParameters(node, b.language)
	if len(typeParameters) > 0 {
		valueScope = b.newScope(pythonBindingComprehensionScope, scope)
		for _, parameter := range typeParameters {
			b.blockTypeParameters(parameter, valueScope)
		}
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || samePythonNode(child, name) || isPythonTypeParameterNode(child, b.language) {
			continue
		}
		if err := b.visit(child, valueScope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *pythonBindingBuilder) blockTypeParameters(node *gotreesitter.Node, scope *pythonBindingScope) {
	if node == nil || scope == nil {
		return
	}
	stack := []*gotreesitter.Node{node}
	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		if current.Type(b.language) == "identifier" {
			name := b.sourceName(pythonOutlineSpan(current))
			if name != "" {
				scope.blocked[name] = struct{}{}
				scope.genericNames[name] = struct{}{}
				b.skipped[pythonOutlineSpan(current)] = struct{}{}
			}
			continue
		}
		for i := current.ChildCount() - 1; i >= 0; i-- {
			if child := current.Child(i); child != nil && child.IsNamed() {
				stack = append(stack, child)
			}
		}
	}
}

func pythonParameterName(parameter *gotreesitter.Node, language *gotreesitter.Language) *gotreesitter.Node {
	if parameter == nil {
		return nil
	}
	switch parameter.Type(language) {
	case "identifier":
		return parameter
	case "default_parameter", "typed_default_parameter":
		return parameter.ChildByFieldName("name", language)
	case "typed_parameter":
		if name := parameter.ChildByFieldName("name", language); name != nil {
			return name
		}
		for i := 0; i < parameter.ChildCount(); i++ {
			child := parameter.Child(i)
			if child == nil || !child.IsNamed() {
				continue
			}
			if child.Type(language) == "type" {
				continue
			}
			return pythonPatternName(child, language)
		}
	case "list_splat_pattern", "dictionary_splat_pattern":
		return pythonPatternName(parameter, language)
	}
	return nil
}

func pythonPatternName(node *gotreesitter.Node, language *gotreesitter.Language) *gotreesitter.Node {
	if node == nil {
		return nil
	}
	if node.Type(language) == "identifier" {
		return node
	}
	switch node.Type(language) {
	case "list_splat_pattern", "dictionary_splat_pattern", "as_pattern_target":
		for i := 0; i < node.ChildCount(); i++ {
			if name := pythonPatternName(node.Child(i), language); name != nil {
				return name
			}
		}
	}
	return nil
}

func (b *pythonBindingBuilder) visitComprehension(node *gotreesitter.Node, outer *pythonBindingScope, depth int) error {
	parent := outer
	if parent != nil && parent.kind == pythonBindingClassScope {
		parent = parent.parent
	}
	comprehension := b.newScope(pythonBindingComprehensionScope, parent)
	firstFor := true
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() {
			continue
		}
		if child.Type(b.language) != "for_in_clause" {
			if err := b.visit(child, comprehension, depth+1); err != nil {
				return err
			}
			continue
		}
		iterableScope := comprehension
		if firstFor {
			iterableScope = outer
			firstFor = false
		}
		left := child.ChildByFieldName("left", b.language)
		right := child.ChildByFieldName("right", b.language)
		b.bindingTarget(comprehension, left, pythonBindingAssignment)
		for childIndex := 0; childIndex < child.ChildCount(); childIndex++ {
			part := child.Child(childIndex)
			if part == nil || !part.IsNamed() || samePythonNode(part, left) {
				continue
			}
			if samePythonNode(part, right) {
				if err := b.visit(part, iterableScope, depth+1); err != nil {
					return err
				}
				continue
			}
			if err := b.visit(part, comprehension, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *pythonBindingBuilder) visitAssignment(node *gotreesitter.Node, scope *pythonBindingScope, depth int) error {
	b.bindingTarget(scope, node.ChildByFieldName("left", b.language), pythonBindingAssignment)
	return b.visitNamedChildren(node, scope, depth)
}

func (b *pythonBindingBuilder) visitAliasScopeNode(node *gotreesitter.Node, scope *pythonBindingScope, depth int) error {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() {
			continue
		}
		if child.Type(b.language) == "as_pattern" {
			alias := child.ChildByFieldName("alias", b.language)
			b.bindingTarget(scope, alias, pythonBindingAssignment)
			value := child.ChildByFieldName("value", b.language)
			if err := b.visit(value, scope, depth+1); err != nil {
				return err
			}
			continue
		}
		if err := b.visit(child, scope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *pythonBindingBuilder) visitAttribute(node *gotreesitter.Node, scope *pythonBindingScope, depth int) error {
	object := node.ChildByFieldName("object", b.language)
	if object != nil {
		return b.visit(object, scope, depth+1)
	}
	attribute := node.ChildByFieldName("attribute", b.language)
	return b.visitNamedChildrenExcept(node, scope, depth, attribute)
}

func (b *pythonBindingBuilder) visitNamedChildren(node *gotreesitter.Node, scope *pythonBindingScope, depth int) error {
	return b.visitNamedChildrenExcept(node, scope, depth)
}

func (b *pythonBindingBuilder) visitNamedChildrenExcept(node *gotreesitter.Node, scope *pythonBindingScope, depth int, excluded ...*gotreesitter.Node) error {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || pythonNodeIn(child, excluded) {
			continue
		}
		if err := b.visit(child, scope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *pythonBindingBuilder) bindingTarget(scope *pythonBindingScope, target *gotreesitter.Node, kind pythonBindingSiteKind) {
	if target == nil || scope == nil {
		return
	}
	if scope.kind == pythonBindingClassScope {
		for _, name := range pythonTargetNames(target, b.language) {
			b.addBinding(scope, name, kind)
		}
		return
	}
	for _, name := range pythonTargetNames(target, b.language) {
		b.addBinding(scope, name, kind)
	}
}

func (b *pythonBindingBuilder) deleteTarget(scope *pythonBindingScope, target *gotreesitter.Node) {
	if scope == nil {
		return
	}
	for _, name := range pythonTargetNames(target, b.language) {
		span := pythonOutlineSpan(name)
		identifier := b.sourceName(span)
		if identifier == "" {
			continue
		}
		b.skipped[span] = struct{}{}
		if scope.kind == pythonBindingFunctionScope {
			scope.deletes[identifier] = struct{}{}
		} else if scope.kind == pythonBindingClassScope {
			// Class locals are deliberately unsupported, and a deletion in a
			// class body must not fall through to a same-named module binding.
			scope.blocked[identifier] = struct{}{}
		}
	}
}

func (b *pythonBindingBuilder) blockTarget(scope *pythonBindingScope, target *gotreesitter.Node) {
	for _, name := range pythonTargetNames(target, b.language) {
		span := pythonOutlineSpan(name)
		if text := b.sourceName(span); text != "" {
			scope.blocked[text] = struct{}{}
			b.skipped[span] = struct{}{}
		}
	}
}

func pythonTargetNames(target *gotreesitter.Node, language *gotreesitter.Language) []*gotreesitter.Node {
	if target == nil {
		return nil
	}
	if target.Type(language) == "identifier" {
		return []*gotreesitter.Node{target}
	}
	switch target.Type(language) {
	case "pattern_list", "tuple_pattern", "list_pattern", "list_splat_pattern", "dictionary_splat_pattern", "as_pattern_target":
		var names []*gotreesitter.Node
		for i := 0; i < target.ChildCount(); i++ {
			names = append(names, pythonTargetNames(target.Child(i), language)...)
		}
		return names
	}
	return nil
}

func (b *pythonBindingBuilder) addBinding(scope *pythonBindingScope, node *gotreesitter.Node, kind pythonBindingSiteKind) {
	if scope == nil || node == nil || node.Type(b.language) != "identifier" || node.IsError() || node.IsMissing() {
		return
	}
	span := pythonOutlineSpan(node)
	name := b.sourceName(span)
	if name == "" {
		return
	}
	if scope.kind == pythonBindingClassScope {
		if kind == pythonBindingDefinition {
			site := &pythonBindingSite{scope: scope, name: name, span: span, kind: kind, member: true, definition: true}
			b.sites = append(b.sites, site)
			b.roles[span] = site
		} else {
			site := &pythonBindingSite{scope: scope, name: name, span: span, kind: kind}
			b.sites = append(b.sites, site)
			b.roles[span] = site
		}
		scope.blocked[name] = struct{}{}
		return
	}

	binding := scope.bindings[name]
	if binding == nil {
		binding = &pythonLexicalBinding{target: span}
		scope.bindings[name] = binding
	} else if kind == pythonBindingDefinition {
		binding.ambiguous = true
	} else if kind == pythonBindingAssignment && binding.definitionSite > 0 {
		binding.ambiguous = true
	}
	if kind == pythonBindingDefinition {
		binding.definitionSite++
	}
	site := &pythonBindingSite{scope: scope, name: name, span: span, kind: kind, definition: kind == pythonBindingDefinition}
	binding.sites = append(binding.sites, site)
	b.sites = append(b.sites, site)
	b.roles[span] = site
}

func (b *pythonBindingBuilder) importBindings(node *gotreesitter.Node, scope *pythonBindingScope) {
	if scope == nil {
		return
	}
	fromImport := node.Type(b.language) == "import_from_statement"
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() {
			continue
		}
		if fromImport && node.FieldNameForChild(i, b.language) == "module_name" {
			continue
		}
		b.blockImportName(child, scope, fromImport)
	}
}

func (b *pythonBindingBuilder) blockImportName(node *gotreesitter.Node, scope *pythonBindingScope, fromImport bool) {
	if node == nil {
		return
	}
	switch node.Type(b.language) {
	case "wildcard_import":
		scope.wildcard = true
		return
	case "aliased_import":
		if alias := node.ChildByFieldName("alias", b.language); alias != nil {
			b.blockName(scope, alias)
			return
		}
		if name := node.ChildByFieldName("name", b.language); name != nil {
			if fromImport {
				b.blockName(scope, lastPythonIdentifier(name, b.language))
			} else {
				b.blockName(scope, firstPythonIdentifier(name, b.language))
			}
		}
		return
	case "dotted_name":
		if fromImport {
			b.blockName(scope, lastPythonIdentifier(node, b.language))
		} else {
			b.blockName(scope, firstPythonIdentifier(node, b.language))
		}
		return
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.IsNamed() {
			b.blockImportName(child, scope, fromImport)
		}
	}
}

func (b *pythonBindingBuilder) blockName(scope *pythonBindingScope, node *gotreesitter.Node) {
	if scope == nil || node == nil || node.Type(b.language) != "identifier" {
		return
	}
	if name := b.sourceName(pythonOutlineSpan(node)); name != "" {
		scope.blocked[name] = struct{}{}
	}
}

func (b *pythonBindingBuilder) directiveNames(node *gotreesitter.Node, target map[string]struct{}) {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.Type(b.language) == "identifier" {
			if name := b.sourceName(pythonOutlineSpan(child)); name != "" {
				target[name] = struct{}{}
				b.skipped[pythonOutlineSpan(child)] = struct{}{}
			}
		}
	}
}

func (b *pythonBindingBuilder) blockPatternNames(pattern *gotreesitter.Node, scope *pythonBindingScope) {
	if pattern == nil || scope == nil {
		return
	}
	stack := []*gotreesitter.Node{pattern}
	for len(stack) > 0 {
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node.Type(b.language) == "identifier" {
			b.blockName(scope, node)
			b.skipped[pythonOutlineSpan(node)] = struct{}{}
			continue
		}
		for i := node.ChildCount() - 1; i >= 0; i-- {
			if child := node.Child(i); child != nil && child.IsNamed() {
				stack = append(stack, child)
			}
		}
	}
}

func (b *pythonBindingBuilder) assignmentExpressionScope(scope *pythonBindingScope) *pythonBindingScope {
	for scope != nil && scope.kind == pythonBindingComprehensionScope {
		scope = scope.parent
	}
	if scope != nil && scope.kind == pythonBindingClassScope {
		scope = scope.parent
	}
	return scope
}

func (b *pythonBindingBuilder) resolve(scope *pythonBindingScope, name string) (outlineSpan, bool) {
	for current := scope; current != nil; current = current.parent {
		if current.kind == pythonBindingFunctionScope || current.kind == pythonBindingClassScope {
			if _, ok := current.globals[name]; ok {
				return b.moduleBinding(current, name)
			}
			if _, ok := current.nonlocal[name]; ok {
				return b.nonlocalBinding(current.parent, name)
			}
		}
		if current.wildcard {
			return outlineSpan{}, false
		}
		if current.isBlocked(name) {
			return outlineSpan{}, false
		}
		if current.kind == pythonBindingClassScope {
			continue
		}
		if binding := current.bindings[name]; binding != nil {
			if binding.ambiguous {
				return outlineSpan{}, false
			}
			return binding.target, true
		}
		if current.kind == pythonBindingFunctionScope {
			if _, deleted := current.deletes[name]; deleted {
				return outlineSpan{}, false
			}
		}
	}
	return outlineSpan{}, false
}

func (b *pythonBindingBuilder) moduleBinding(scope *pythonBindingScope, name string) (outlineSpan, bool) {
	for scope != nil && scope.kind != pythonBindingModuleScope {
		scope = scope.parent
	}
	if scope == nil || scope.wildcard || scope.isBlocked(name) {
		return outlineSpan{}, false
	}
	binding := scope.bindings[name]
	if binding == nil || binding.ambiguous {
		return outlineSpan{}, false
	}
	return binding.target, true
}

func (b *pythonBindingBuilder) nonlocalBinding(scope *pythonBindingScope, name string) (outlineSpan, bool) {
	for current := scope; current != nil; current = current.parent {
		if current.kind != pythonBindingFunctionScope {
			continue
		}
		if _, global := current.globals[name]; global {
			return outlineSpan{}, false
		}
		if _, nonlocal := current.nonlocal[name]; nonlocal {
			continue
		}
		if current.isBlocked(name) {
			return outlineSpan{}, false
		}
		binding := current.bindings[name]
		if binding == nil {
			if _, deleted := current.deletes[name]; deleted {
				return outlineSpan{}, false
			}
			continue
		}
		if binding.ambiguous {
			return outlineSpan{}, false
		}
		return binding.target, true
	}
	return outlineSpan{}, false
}

func (scope *pythonBindingScope) isBlocked(name string) bool {
	if scope == nil {
		return false
	}
	_, ok := scope.blocked[name]
	return ok
}

func (scope *pythonBindingScope) hasDirective(name string) bool {
	if scope == nil {
		return false
	}
	_, global := scope.globals[name]
	_, nonlocal := scope.nonlocal[name]
	return global || nonlocal
}

func (b *pythonBindingBuilder) sourceName(span outlineSpan) string {
	if span.Start < 0 || span.Start >= span.End || span.End > len(b.source) {
		return ""
	}
	name := b.source[span.Start:span.End]
	if !utf8.ValidString(name) {
		return ""
	}
	return name
}

func firstPythonIdentifier(node *gotreesitter.Node, language *gotreesitter.Language) *gotreesitter.Node {
	if node == nil {
		return nil
	}
	if node.Type(language) == "identifier" {
		return node
	}
	for i := 0; i < node.ChildCount(); i++ {
		if name := firstPythonIdentifier(node.Child(i), language); name != nil {
			return name
		}
	}
	return nil
}

func lastPythonIdentifier(node *gotreesitter.Node, language *gotreesitter.Language) *gotreesitter.Node {
	if node == nil {
		return nil
	}
	if node.Type(language) == "identifier" {
		return node
	}
	for i := node.ChildCount() - 1; i >= 0; i-- {
		if name := lastPythonIdentifier(node.Child(i), language); name != nil {
			return name
		}
	}
	return nil
}

func pythonBindingRow(origin, target outlineSpan) bindingOccurrence {
	return bindingOccurrence{
		originStart: int32(origin.Start), originEnd: int32(origin.End),
		targetStart: int32(target.Start), targetEnd: int32(target.End),
	}
}

func comparePythonBindingRows(left, right bindingOccurrence) int {
	if left.originStart < right.originStart {
		return -1
	}
	if left.originStart > right.originStart {
		return 1
	}
	if left.originEnd < right.originEnd {
		return -1
	}
	if left.originEnd > right.originEnd {
		return 1
	}
	if left.targetStart < right.targetStart {
		return -1
	}
	if left.targetStart > right.targetStart {
		return 1
	}
	if left.targetEnd < right.targetEnd {
		return -1
	}
	if left.targetEnd > right.targetEnd {
		return 1
	}
	return 0
}

func deduplicatePythonBindingRows(entries []bindingOccurrence) []bindingOccurrence {
	if len(entries) < 2 {
		return entries
	}
	write := 1
	for read := 1; read < len(entries); read++ {
		if comparePythonBindingRows(entries[write-1], entries[read]) == 0 {
			continue
		}
		entries[write] = entries[read]
		write++
	}
	return entries[:write]
}

func samePythonNode(left, right *gotreesitter.Node) bool {
	return left != nil && right != nil && left.StartByte() == right.StartByte() && left.EndByte() == right.EndByte()
}

func pythonNodeIn(node *gotreesitter.Node, nodes []*gotreesitter.Node) bool {
	for _, candidate := range nodes {
		if samePythonNode(node, candidate) {
			return true
		}
	}
	return false
}
