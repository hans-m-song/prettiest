package lsp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/javascript"
	"github.com/odvcencio/gotreesitter/grammars/typescript"
)

const maxScriptNavigationNodes = 250_000

type scriptScopeKind uint8

const (
	scriptProgramScope scriptScopeKind = iota
	scriptFunctionScope
	scriptLexicalScope
)

type scriptBindingScope struct {
	parent        *scriptBindingScope
	kind          scriptScopeKind
	values        map[string]*scriptBinding
	types         map[string]*scriptBinding
	blockedValues map[string]struct{}
	blockedTypes  map[string]struct{}
}

type scriptNamespace uint8

const (
	scriptValueNamespace scriptNamespace = 1 << iota
	scriptTypeNamespace
)

type scriptBinding struct {
	span      outlineSpan
	ambiguous bool
}

type scriptBindingDeclaration struct {
	tokenKind uint8
	span      outlineSpan
}

type scriptBindingUse struct {
	span      outlineSpan
	scope     *scriptBindingScope
	namespace scriptNamespace
	jsx       bool
}

type scriptBindingBuilder struct {
	ctx          context.Context
	source       string
	grammar      *ts.Language
	nodes        int
	declarations []scriptBindingDeclaration
	uses         []scriptBindingUse
}

func buildScriptBindings(ctx context.Context, source, language string) (*documentBindings, error) {
	builder, valid, err := analyzeScriptBindings(ctx, source, language, "navigation")
	if err != nil {
		return nil, err
	}
	if !valid {
		return &documentBindings{}, nil
	}

	entries := make([]bindingOccurrence, 0, len(builder.declarations)+len(builder.uses))
	for _, declaration := range builder.declarations {
		entries = append(entries, bindingOccurrence{
			originStart: int32(declaration.span.Start), originEnd: int32(declaration.span.End),
			targetStart: int32(declaration.span.Start), targetEnd: int32(declaration.span.End),
		})
	}
	for _, use := range builder.uses {
		if len(entries) >= maxScriptNavigationNodes {
			return nil, fmt.Errorf("script navigation exceeds %d bindings", maxScriptNavigationNodes)
		}
		binding, found := resolveScriptBinding(use.scope, string(source[use.span.Start:use.span.End]), use.namespace)
		if !found || binding.ambiguous {
			continue
		}
		entries = append(entries, bindingOccurrence{
			originStart: int32(use.span.Start), originEnd: int32(use.span.End),
			targetStart: int32(binding.span.Start), targetEnd: int32(binding.span.End),
		})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		if left.originStart != right.originStart {
			return left.originStart < right.originStart
		}
		if left.originEnd != right.originEnd {
			return left.originEnd < right.originEnd
		}
		if left.targetStart != right.targetStart {
			return left.targetStart < right.targetStart
		}
		return left.targetEnd < right.targetEnd
	})
	return &documentBindings{entries: entries, classes: scriptTokenClasses(builder.declarations)}, nil
}

func analyzeScriptBindings(ctx context.Context, source, language, mode string) (*scriptBindingBuilder, bool, error) {
	if ctx == nil {
		return nil, false, fmt.Errorf("script %s requires a context", mode)
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, false, fmt.Errorf("script %s source exceeds 4 MiB", mode)
	}
	var grammar *ts.Language
	switch language {
	case "javascript", "javascriptreact", "jsx":
		grammar = javascript.Language()
	case "typescript":
		grammar = typescript.Language()
	default:
		return nil, false, fmt.Errorf("unsupported script %s language %q", mode, language)
	}
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err != nil {
		return nil, false, err
	}
	defer tree.Release()
	root := tree.RootNode()
	if root == nil || root.HasErrorOrMissing() {
		return nil, false, nil
	}

	builder := &scriptBindingBuilder{ctx: ctx, source: source, grammar: grammar}
	rootScope := newScriptBindingScope(nil, scriptProgramScope)
	if err := builder.walk(root, rootScope, nil, "", 0); err != nil {
		return nil, false, err
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	return builder, true, nil
}

func newScriptBindingScope(parent *scriptBindingScope, kind scriptScopeKind) *scriptBindingScope {
	return &scriptBindingScope{
		parent: parent, kind: kind,
		values: make(map[string]*scriptBinding), types: make(map[string]*scriptBinding),
		blockedValues: make(map[string]struct{}), blockedTypes: make(map[string]struct{}),
	}
}

func (b *scriptBindingBuilder) walk(node *ts.Node, scope *scriptBindingScope, parent *ts.Node, field string, depth int) error {
	if node == nil {
		return nil
	}
	if err := b.visitNode(node, depth); err != nil {
		return err
	}
	if node.HasErrorOrMissing() {
		return nil
	}
	typeName := node.Type(b.grammar)
	switch typeName {
	case "program":
		scope = newScriptBindingScope(nil, scriptProgramScope)
	case "statement_block", "for_statement", "for_in_statement", "switch_statement", "catch_clause":
		scope = newScriptBindingScope(scope, scriptLexicalScope)
	}

	switch typeName {
	case "with_statement":
		// `with` makes unqualified name resolution dynamic.
		return nil
	case "import_statement", "import_alias":
		b.blockScriptImports(node, scope)
		return nil
	case "function_declaration", "generator_function_declaration":
		name := node.ChildByFieldName("name", b.grammar)
		binding := b.declare(scope, name)
		return b.walkFunction(node, scope, name, binding, depth)
	case "function_expression", "generator_function", "arrow_function", "method_definition", "method_signature", "abstract_method_signature", "function_signature":
		var internalName *ts.Node
		var binding *scriptBinding
		if typeName == "function_expression" || typeName == "generator_function" {
			internalName = node.ChildByFieldName("name", b.grammar)
		}
		return b.walkFunction(node, scope, internalName, binding, depth)
	case "class_declaration", "abstract_class_declaration":
		name := node.ChildByFieldName("name", b.grammar)
		binding := b.declareName(scope, name, scriptValueNamespace|scriptTypeNamespace)
		return b.walkClass(node, scope, name, binding, depth)
	case "class_expression":
		name := node.ChildByFieldName("name", b.grammar)
		return b.walkClass(node, scope, name, nil, depth)
	case "variable_declarator":
		declarationScope := scope
		if parent != nil && parent.Type(b.grammar) == "variable_declaration" {
			declarationScope = nearestScriptFunctionScope(scope)
		}
		name := node.ChildByFieldName("name", b.grammar)
		if err := b.walkPattern(name, declarationScope, depth+1); err != nil {
			return err
		}
		return b.walkChildrenExcept(node, scope, depth, name)
	case "type_alias_declaration", "interface_declaration":
		name := node.ChildByFieldName("name", b.grammar)
		b.declare(scope, name)
		typeScope := newScriptBindingScope(scope, scriptLexicalScope)
		return b.walkChildrenExcept(node, typeScope, depth, name)
	case "internal_module":
		name := node.ChildByFieldName("name", b.grammar)
		b.declareName(scope, name, scriptValueNamespace|scriptTypeNamespace)
		moduleScope := newScriptBindingScope(scope, scriptLexicalScope)
		return b.walkChildrenExcept(node, moduleScope, depth, name)
	case "enum_declaration":
		name := node.ChildByFieldName("name", b.grammar)
		b.declareName(scope, name, scriptValueNamespace|scriptTypeNamespace)
		return b.walkChildrenExcept(node, scope, depth, name)
	case "type_parameter":
		name := node.ChildByFieldName("name", b.grammar)
		b.declare(scope, name)
		return b.walkChildrenExcept(node, scope, depth, name)
	case "formal_parameters":
		for i := 0; i < node.NamedChildCount(); i++ {
			if err := b.walkPattern(node.NamedChild(i), scope, depth+1); err != nil {
				return err
			}
		}
		return nil
	case "required_parameter", "optional_parameter", "rest_parameter":
		return b.walkPattern(node, scope, depth)
	case "catch_clause":
		parameter := node.ChildByFieldName("parameter", b.grammar)
		if err := b.walkPattern(parameter, scope, depth+1); err != nil {
			return err
		}
		return b.walkChildrenExcept(node, scope, depth, parameter)
	case "export_statement":
		if node.ChildByFieldName("source", b.grammar) != nil {
			return nil
		}
		return b.walkChildrenExcept(node, scope, depth)
	case "export_specifier":
		name := node.ChildByFieldName("name", b.grammar)
		if name != nil {
			b.use(name, scope)
		}
		return nil
	case "jsx_opening_element", "jsx_closing_element", "jsx_self_closing_element":
		name := node.ChildByFieldName("name", b.grammar)
		b.useJSXComponent(name, scope)
		return b.walkChildrenExcept(node, scope, depth, name)
	case "pair":
		key := node.ChildByFieldName("key", b.grammar)
		if key != nil && key.Type(b.grammar) == "computed_property_name" {
			if err := b.walk(key, scope, node, "key", depth+1); err != nil {
				return err
			}
		}
		value := node.ChildByFieldName("value", b.grammar)
		return b.walk(value, scope, node, "value", depth+1)
	case "property_signature", "field_definition", "public_field_definition":
		name := node.ChildByFieldName("name", b.grammar)
		if name == nil {
			name = node.ChildByFieldName("property", b.grammar)
		}
		return b.walkChildrenExcept(node, scope, depth, name)
	}

	if node.ChildCount() == 0 {
		if scriptReferenceNode(typeName) {
			b.use(node, scope)
		}
		return nil
	}
	return b.walkChildrenExcept(node, scope, depth)
}

func (b *scriptBindingBuilder) walkFunction(node *ts.Node, parent *scriptBindingScope, name *ts.Node, binding *scriptBinding, depth int) error {
	scope := newScriptBindingScope(parent, scriptFunctionScope)
	if name != nil {
		if binding == nil {
			binding = b.declare(scope, name)
		} else {
			b.addScriptAlias(scope, scriptNodeText(name, b.source), binding, scriptValueNamespace)
		}
	}
	parameters := node.ChildByFieldName("parameters", b.grammar)
	if parameters == nil {
		parameters = node.ChildByFieldName("parameter", b.grammar)
	}
	if parameters != nil {
		if parameters.Type(b.grammar) == "formal_parameters" {
			for i := 0; i < parameters.NamedChildCount(); i++ {
				if err := b.walkPattern(parameters.NamedChild(i), scope, depth+1); err != nil {
					return err
				}
			}
		} else if err := b.walkPattern(parameters, scope, depth+1); err != nil {
			return err
		}
	}
	return b.walkChildrenExcept(node, scope, depth, name, parameters)
}

func (b *scriptBindingBuilder) walkClass(node *ts.Node, parent *scriptBindingScope, name *ts.Node, binding *scriptBinding, depth int) error {
	scope := newScriptBindingScope(parent, scriptLexicalScope)
	if name != nil {
		if binding == nil {
			b.declareName(scope, name, scriptValueNamespace|scriptTypeNamespace)
		} else {
			b.addScriptAlias(scope, scriptNodeText(name, b.source), binding, scriptValueNamespace|scriptTypeNamespace)
		}
	}
	return b.walkChildrenExcept(node, scope, depth, name)
}

func (b *scriptBindingBuilder) walkPattern(node *ts.Node, scope *scriptBindingScope, depth int) error {
	if node == nil {
		return nil
	}
	if err := b.visitNode(node, depth); err != nil {
		return err
	}
	if node.HasErrorOrMissing() {
		return nil
	}
	typeName := node.Type(b.grammar)
	switch typeName {
	case "identifier", "type_identifier", "shorthand_property_identifier_pattern":
		if scriptNodeText(node, b.source) != "this" {
			b.declare(scope, node)
		}
		return nil
	case "pair_pattern":
		value := node.ChildByFieldName("value", b.grammar)
		return b.walkPattern(value, scope, depth+1)
	case "assignment_pattern":
		left := node.ChildByFieldName("left", b.grammar)
		right := node.ChildByFieldName("right", b.grammar)
		if err := b.walkPattern(left, scope, depth+1); err != nil {
			return err
		}
		return b.walk(right, scope, node, "right", depth+1)
	case "required_parameter", "optional_parameter", "rest_parameter":
		pattern := node.ChildByFieldName("pattern", b.grammar)
		if pattern == nil {
			pattern = node.ChildByFieldName("name", b.grammar)
		}
		if err := b.walkPattern(pattern, scope, depth+1); err != nil {
			return err
		}
		return b.walkChildrenExcept(node, scope, depth, pattern)
	case "object_pattern", "array_pattern", "rest_pattern":
		for i := 0; i < node.ChildCount(); i++ {
			child := node.Child(i)
			if child == nil || !child.IsNamed() {
				continue
			}
			if child.Type(b.grammar) == "type_annotation" {
				if err := b.walk(child, scope, node, "type", depth+1); err != nil {
					return err
				}
			} else if err := b.walkPattern(child, scope, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return nil
}

func (b *scriptBindingBuilder) walkChildrenExcept(node *ts.Node, scope *scriptBindingScope, depth int, excluded ...*ts.Node) error {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || scriptNodeIn(child, excluded) {
			continue
		}
		if err := b.walk(child, scope, node, node.FieldNameForChild(i, b.grammar), depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *scriptBindingBuilder) declare(scope *scriptBindingScope, node *ts.Node) *scriptBinding {
	if node == nil {
		return nil
	}
	return b.declareName(scope, node, scriptDeclarationNamespaces(node.Type(b.grammar)))
}

func (b *scriptBindingBuilder) declareName(scope *scriptBindingScope, node *ts.Node, namespace scriptNamespace) *scriptBinding {
	if scope == nil || node == nil || !scriptBindingNameNode(node.Type(b.grammar)) || node.HasErrorOrMissing() {
		return nil
	}
	span := outlineSpan{Start: int(node.StartByte()), End: int(node.EndByte())}
	if span.Start < 0 || span.Start >= span.End || span.End > len(b.source) {
		return nil
	}
	name := b.source[span.Start:span.End]
	binding := &scriptBinding{span: span}
	if namespace&scriptValueNamespace != 0 {
		registerScriptBinding(scope.values, name, binding)
	}
	if namespace&scriptTypeNamespace != 0 {
		registerScriptBinding(scope.types, name, binding)
	}
	b.declarations = append(b.declarations, scriptBindingDeclaration{span: span, tokenKind: scriptTokenClass(node, b.grammar)})
	return binding
}

func registerScriptBinding(bindings map[string]*scriptBinding, name string, binding *scriptBinding) {
	if previous := bindings[name]; previous != nil {
		previous.ambiguous = true
		binding.ambiguous = true
	}
	bindings[name] = binding
}

func (b *scriptBindingBuilder) addScriptAlias(scope *scriptBindingScope, name string, binding *scriptBinding, namespace scriptNamespace) {
	if scope == nil || name == "" || binding == nil {
		return
	}
	if namespace&scriptValueNamespace != 0 {
		scope.values[name] = binding
	}
	if namespace&scriptTypeNamespace != 0 {
		scope.types[name] = binding
	}
}

func (b *scriptBindingBuilder) use(node *ts.Node, scope *scriptBindingScope) {
	if node == nil || !scriptReferenceNode(node.Type(b.grammar)) || node.HasErrorOrMissing() {
		return
	}
	span := outlineSpan{Start: int(node.StartByte()), End: int(node.EndByte())}
	if span.Start < 0 || span.Start >= span.End || span.End > len(b.source) {
		return
	}
	b.uses = append(b.uses, scriptBindingUse{
		span: span, scope: scope, namespace: scriptReferenceNamespace(node.Type(b.grammar)),
	})
}

func (b *scriptBindingBuilder) useJSXComponent(node *ts.Node, scope *scriptBindingScope) {
	if node == nil || node.Type(b.grammar) != "identifier" {
		return
	}
	name := scriptNodeText(node, b.source)
	if scriptJSXComponentName(name) {
		before := len(b.uses)
		b.use(node, scope)
		if len(b.uses) > before {
			b.uses[len(b.uses)-1].jsx = true
		}
	}
}

func (b *scriptBindingBuilder) blockScriptImports(node *ts.Node, scope *scriptBindingScope) {
	if scope == nil {
		return
	}
	if node.Type(b.grammar) == "import_alias" {
		b.blockScriptName(scope, node.ChildByFieldName("name", b.grammar))
		return
	}
	clause := node.ChildByFieldName("import_clause", b.grammar)
	if clause != nil {
		b.collectScriptImportNames(clause, nil, scope)
	}
}

func (b *scriptBindingBuilder) collectScriptImportNames(node, parent *ts.Node, scope *scriptBindingScope) {
	if node == nil {
		return
	}
	typeName := node.Type(b.grammar)
	switch typeName {
	case "import_specifier":
		name := node.ChildByFieldName("alias", b.grammar)
		if name == nil {
			name = node.ChildByFieldName("name", b.grammar)
		}
		b.blockScriptName(scope, name)
		return
	case "namespace_import":
		var name *ts.Node
		for i := 0; i < node.NamedChildCount(); i++ {
			child := node.NamedChild(i)
			if child.Type(b.grammar) == "identifier" {
				name = child
			}
		}
		b.blockScriptName(scope, name)
		return
	case "identifier":
		if parent != nil && parent.Type(b.grammar) == "import_clause" {
			b.blockScriptName(scope, node)
		}
		return
	}
	for i := 0; i < node.NamedChildCount(); i++ {
		b.collectScriptImportNames(node.NamedChild(i), node, scope)
	}
}

func (b *scriptBindingBuilder) blockScriptName(scope *scriptBindingScope, node *ts.Node) {
	if scope == nil || node == nil || !scriptBindingNameNode(node.Type(b.grammar)) {
		return
	}
	name := scriptNodeText(node, b.source)
	if name != "" {
		scope.blockedValues[name] = struct{}{}
		scope.blockedTypes[name] = struct{}{}
	}
}

func (b *scriptBindingBuilder) visitNode(node *ts.Node, depth int) error {
	b.nodes++
	if depth > 512 || b.nodes > maxScriptNavigationNodes {
		return fmt.Errorf("script navigation exceeds syntax limit")
	}
	if b.nodes&127 == 0 {
		return b.ctx.Err()
	}
	return nil
}

func nearestScriptFunctionScope(scope *scriptBindingScope) *scriptBindingScope {
	for scope != nil && scope.kind != scriptProgramScope && scope.kind != scriptFunctionScope {
		scope = scope.parent
	}
	return scope
}

func resolveScriptBinding(scope *scriptBindingScope, name string, namespace scriptNamespace) (*scriptBinding, bool) {
	for current := scope; current != nil; current = current.parent {
		if namespace == scriptTypeNamespace {
			if binding, found := current.types[name]; found {
				return binding, true
			}
			if _, blocked := current.blockedTypes[name]; blocked {
				return nil, false
			}
			continue
		}
		if binding, found := current.values[name]; found {
			return binding, true
		}
		if _, blocked := current.blockedValues[name]; blocked {
			return nil, false
		}
	}
	return nil, false
}

func scriptBindingNameNode(typeName string) bool {
	switch typeName {
	case "identifier", "type_identifier", "shorthand_property_identifier_pattern":
		return true
	default:
		return false
	}
}

func scriptDeclarationNamespaces(typeName string) scriptNamespace {
	switch typeName {
	case "type_identifier":
		return scriptTypeNamespace
	default:
		return scriptValueNamespace
	}
}

func scriptReferenceNamespace(typeName string) scriptNamespace {
	if typeName == "type_identifier" {
		return scriptTypeNamespace
	}
	return scriptValueNamespace
}

func scriptReferenceNode(typeName string) bool {
	switch typeName {
	case "identifier", "type_identifier", "shorthand_property_identifier":
		return true
	default:
		return false
	}
}

func scriptNodeIn(node *ts.Node, excluded []*ts.Node) bool {
	for _, candidate := range excluded {
		if node == candidate {
			return true
		}
	}
	return false
}

func scriptNodeText(node *ts.Node, source string) string {
	if node == nil {
		return ""
	}
	start, end := int(node.StartByte()), int(node.EndByte())
	if start < 0 || start >= end || end > len(source) {
		return ""
	}
	return strings.TrimSpace(source[start:end])
}
