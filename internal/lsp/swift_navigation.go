package lsp

import (
	"context"
	"fmt"
	"slices"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/swift"
)

const (
	maxSwiftBindingNodes = 250_000
	maxSwiftBindingDepth = 512
	maxSwiftBindingRows  = 131_072
)

type swiftBindingNamespace uint8

const (
	swiftValueNamespace swiftBindingNamespace = 1 << iota
	swiftTypeNamespace
	swiftCallableOrTypeNamespace = swiftValueNamespace | swiftTypeNamespace
)

type swiftBindingScopeKind uint8

const (
	swiftModuleScope swiftBindingScopeKind = iota
	swiftTypeScope
	swiftFunctionScope
	swiftBlockScope
)

type swiftBindingScope struct {
	kind          swiftBindingScopeKind
	parent        *swiftBindingScope
	values        map[string]*swiftLexicalBinding
	types         map[string]*swiftLexicalBinding
	blockedValues map[string]struct{}
	blockedTypes  map[string]struct{}
}

type swiftLexicalBinding struct {
	target       outlineSpan
	visibleAfter int
	ambiguous    bool
}

type swiftBindingUse struct {
	scope     *swiftBindingScope
	name      string
	span      outlineSpan
	namespace swiftBindingNamespace
}

type swiftBindingBuilder struct {
	ctx          context.Context
	source       string
	grammar      *ts.Language
	nodes        int
	declarations []outlineSpan
	uses         []swiftBindingUse
	roles        map[outlineSpan]struct{}
}

// buildSwiftBindings resolves a conservative same-file subset: local values,
// parameters, free functions, and type names. Type members and overload sets
// remain unmapped where the syntax alone cannot identify a unique target.
func buildSwiftBindings(ctx context.Context, source string) (*documentBindings, error) {
	b, err := analyzeSwiftBindings(ctx, source)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return &documentBindings{}, nil
	}

	entries := make([]bindingOccurrence, 0, min(len(b.declarations)+len(b.uses), 16_384))
	appendRow := func(origin, target outlineSpan) error {
		if len(entries) >= maxSwiftBindingRows {
			return fmt.Errorf("the Swift navigation exceeds %d binding rows", maxSwiftBindingRows)
		}
		entries = append(entries, bindingOccurrence{
			originStart: int32(origin.Start), originEnd: int32(origin.End),
			targetStart: int32(target.Start), targetEnd: int32(target.End),
		})
		return nil
	}
	for index, declaration := range b.declarations {
		if index&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if err := appendRow(declaration, declaration); err != nil {
			return nil, err
		}
	}
	for index, use := range b.uses {
		if index&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		target, ok := resolveSwiftBinding(use.scope, use.name, use.namespace, use.span.Start)
		if ok {
			if err := appendRow(use.span, target); err != nil {
				return nil, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(entries, compareSwiftBindingRows)
	entries = deduplicateSwiftBindingRows(entries)
	if len(entries) == 0 {
		return &documentBindings{}, nil
	}
	compact := make([]bindingOccurrence, len(entries))
	copy(compact, entries)
	return &documentBindings{entries: compact}, nil
}

// analyzeSwiftBindings retains the parsed scope/use model for callers that need
// to make a second syntax-backed query before converting it to document rows.
func analyzeSwiftBindings(ctx context.Context, source string) (*swiftBindingBuilder, error) {
	if ctx == nil {
		return nil, fmt.Errorf("the Swift navigation requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("the Swift navigation source exceeds 4 MiB")
	}

	grammar := swift.Language()
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	root := tree.RootNode()
	if root == nil || root.HasErrorOrMissing() {
		return nil, nil
	}

	b := swiftBindingBuilder{
		ctx: ctx, source: source, grammar: grammar,
		roles: make(map[outlineSpan]struct{}),
	}
	module := newSwiftBindingScope(nil, swiftModuleScope)
	if err := b.walk(root, module, 0); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &b, nil
}

func newSwiftBindingScope(parent *swiftBindingScope, kind swiftBindingScopeKind) *swiftBindingScope {
	return &swiftBindingScope{
		parent: parent, kind: kind,
		values:        make(map[string]*swiftLexicalBinding),
		types:         make(map[string]*swiftLexicalBinding),
		blockedValues: make(map[string]struct{}),
		blockedTypes:  make(map[string]struct{}),
	}
}

func (b *swiftBindingBuilder) walk(node *ts.Node, scope *swiftBindingScope, depth int) error {
	if node == nil || node.IsError() || node.IsMissing() {
		return nil
	}
	if depth > maxSwiftBindingDepth {
		return fmt.Errorf("the Swift navigation exceeds syntax depth %d", maxSwiftBindingDepth)
	}
	b.nodes++
	if b.nodes > maxSwiftBindingNodes {
		return fmt.Errorf("the Swift navigation exceeds %d syntax nodes", maxSwiftBindingNodes)
	}
	if b.nodes&127 == 0 {
		if err := b.ctx.Err(); err != nil {
			return err
		}
	}

	typeName := node.Type(b.grammar)
	switch typeName {
	case "function_declaration", "protocol_function_declaration":
		return b.walkFunction(node, scope, depth)
	case "class_declaration", "protocol_declaration":
		return b.walkType(node, scope, depth)
	case "extension_declaration":
		return b.walkExtension(node, scope, depth)
	case "property_declaration", "protocol_property_declaration":
		return b.walkProperty(node, scope, depth)
	case "typealias_declaration", "associatedtype_declaration":
		return b.walkTypeAlias(node, scope, depth)
	case "enum_entry":
		return b.walkEnumEntry(node, scope)
	case "type_parameter":
		return b.walkTypeParameter(node, scope, depth)
	case "import_declaration":
		b.blockImport(node, scope)
		return nil
	case "lambda_literal":
		return b.walkLambda(node, scope, depth)
	case "for_statement":
		return b.walkFor(node, scope, depth)
	case "if_statement":
		return b.walkIf(node, scope, depth)
	case "guard_statement":
		b.blockGuardNames(node, scope)
		return nil
	case "switch_statement", "while_statement", "catch_block":
		// These constructs can introduce pattern bindings whose scope depends on
		// control flow. Leave the branch unmapped rather than capture an outer name.
		return nil
	case "statements":
		block := newSwiftBindingScope(scope, swiftBlockScope)
		return b.walkChildren(node, block, depth)
	case "navigation_expression":
		return b.walkNavigationReceiver(node, scope, depth)
	case "call_expression":
		return b.walkCall(node, scope, depth)
	case "value_argument_label", "self_expression":
		return nil
	case "simple_identifier":
		if span := swiftNodeSpan(node); swiftValidSpan(span, len(b.source)) {
			if _, declaration := b.roles[span]; !declaration {
				name := b.source[span.Start:span.End]
				if name != "_" && name != "self" {
					b.uses = append(b.uses, swiftBindingUse{scope: scope, name: name, span: span, namespace: swiftValueNamespace})
				}
			}
		}
		return nil
	case "type_identifier":
		if span := swiftNodeSpan(node); swiftValidSpan(span, len(b.source)) {
			if _, declaration := b.roles[span]; !declaration {
				name := b.source[span.Start:span.End]
				if name != "Self" {
					b.uses = append(b.uses, swiftBindingUse{scope: scope, name: name, span: span, namespace: swiftTypeNamespace})
				}
			}
		}
		return nil
	}
	return b.walkChildren(node, scope, depth)
}

func (b *swiftBindingBuilder) walkFunction(node *ts.Node, parent *swiftBindingScope, depth int) error {
	name := node.ChildByFieldName("name", b.grammar)
	body := node.ChildByFieldName("body", b.grammar)
	member := parent != nil && parent.kind == swiftTypeScope
	var functionBinding *swiftLexicalBinding
	if member {
		b.blockName(parent, name, swiftValueNamespace)
		b.addDeclarationOnly(name)
	} else {
		visibleAfter := 0
		if parent != nil && (parent.kind == swiftFunctionScope || parent.kind == swiftBlockScope) {
			visibleAfter = swiftVisibleAfterFunctionName(name)
		}
		functionBinding = b.declare(parent, name, swiftValueNamespace, visibleAfter)
	}

	signature := newSwiftBindingScope(parent, swiftBlockScope)
	function := newSwiftBindingScope(signature, swiftFunctionScope)
	if functionBinding != nil && name != nil {
		nameSpan := swiftNodeSpan(name)
		if swiftValidSpan(nameSpan, len(b.source)) {
			function.values[b.source[nameSpan.Start:nameSpan.End]] = functionBinding
		}
	}
	bodyStart := len(b.source)
	if body != nil {
		bodyStart = int(body.StartByte())
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, name) || sameSwiftNode(child, body) {
			continue
		}
		if child.Type(b.grammar) == "parameter" {
			if err := b.walkParameter(child, function, signature, bodyStart, depth+1); err != nil {
				return err
			}
			continue
		}
		if err := b.walk(child, signature, depth+1); err != nil {
			return err
		}
	}
	if body != nil {
		return b.walk(body, function, depth+1)
	}
	return nil
}

func (b *swiftBindingBuilder) walkParameter(node *ts.Node, function, signature *swiftBindingScope, visibleAfter, depth int) error {
	name := node.ChildByFieldName("name", b.grammar)
	b.declare(function, name, swiftValueNamespace, visibleAfter)
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, name) || child.Type(b.grammar) == "simple_identifier" {
			continue
		}
		if err := b.walk(child, signature, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkType(node *ts.Node, parent *swiftBindingScope, depth int) error {
	name := node.ChildByFieldName("name", b.grammar)
	b.declare(parent, name, swiftTypeNamespace, 0)
	typeScope := newSwiftBindingScope(parent, swiftTypeScope)
	body := swiftDeclarationBody(node, b.grammar)
	b.blockTypeMembers(body, typeScope)
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, name) || sameSwiftNode(child, body) {
			continue
		}
		if err := b.walk(child, typeScope, depth+1); err != nil {
			return err
		}
	}
	if body != nil {
		return b.walk(body, typeScope, depth+1)
	}
	return nil
}

func (b *swiftBindingBuilder) walkExtension(node *ts.Node, parent *swiftBindingScope, depth int) error {
	typeScope := newSwiftBindingScope(parent, swiftTypeScope)
	body := swiftDeclarationBody(node, b.grammar)
	b.blockTypeMembers(body, typeScope)
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, body) {
			continue
		}
		if err := b.walk(child, parent, depth+1); err != nil {
			return err
		}
	}
	if body != nil {
		return b.walk(body, typeScope, depth+1)
	}
	return nil
}

func (b *swiftBindingBuilder) walkProperty(node *ts.Node, scope *swiftBindingScope, depth int) error {
	pattern := node.ChildByFieldName("name", b.grammar)
	names, supported := swiftPatternNames(pattern, b.grammar, b.source)
	member := scope != nil && scope.kind == swiftTypeScope
	if !supported {
		b.blockPatternNames(scope, pattern)
	} else {
		for _, name := range names {
			if member {
				b.blockName(scope, name, swiftValueNamespace)
				b.addDeclarationOnly(name)
			} else {
				b.declare(scope, name, swiftValueNamespace, int(node.EndByte()))
			}
		}
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, pattern) {
			continue
		}
		if swiftPropertyAccessor(child.Type(b.grammar)) {
			continue
		}
		if err := b.walk(child, scope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkTypeAlias(node *ts.Node, scope *swiftBindingScope, depth int) error {
	name := node.ChildByFieldName("name", b.grammar)
	b.declare(scope, name, swiftTypeNamespace, 0)
	return b.walkChildrenExcept(node, scope, depth, name)
}

func (b *swiftBindingBuilder) walkEnumEntry(node *ts.Node, scope *swiftBindingScope) error {
	name := node.ChildByFieldName("name", b.grammar)
	if scope != nil && scope.kind == swiftTypeScope {
		b.blockName(scope, name, swiftValueNamespace)
		b.addDeclarationOnly(name)
	} else {
		b.declare(scope, name, swiftValueNamespace, 0)
	}
	return nil
}

func (b *swiftBindingBuilder) walkTypeParameter(node *ts.Node, scope *swiftBindingScope, depth int) error {
	name := swiftTypeParameterName(node, b.grammar)
	b.declare(scope, name, swiftTypeNamespace, 0)
	return b.walkChildrenExcept(node, scope, depth, name)
}

func swiftTypeParameterName(node *ts.Node, grammar *ts.Language) *ts.Node {
	if node == nil {
		return nil
	}
	if name := node.ChildByFieldName("name", grammar); name != nil {
		return name
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.Type(grammar) == "type_identifier" {
			return child
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkLambda(node *ts.Node, parent *swiftBindingScope, depth int) error {
	closure := newSwiftBindingScope(parent, swiftFunctionScope)
	functionType := node.ChildByFieldName("type", b.grammar)
	body := node.ChildByFieldName("body", b.grammar)
	var captureList *ts.Node
	if functionType == nil || body == nil {
		// Grammar versions expose lambda children without fields. Use the node
		// kinds to keep parameter declarations separate from the closure body.
		for i := 0; i < node.ChildCount(); i++ {
			child := node.Child(i)
			if child == nil || !child.IsNamed() {
				continue
			}
			switch child.Type(b.grammar) {
			case "lambda_function_type":
				functionType = child
			case "statements":
				body = child
			}
		}
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.Type(b.grammar) == "capture_list" {
			captureList = child
			break
		}
	}
	visibleAfter := len(b.source)
	if body != nil {
		visibleAfter = int(body.StartByte())
	}
	if captureList != nil {
		if err := b.walkCaptureList(captureList, closure, parent, visibleAfter, depth+1); err != nil {
			return err
		}
	}
	if functionType != nil {
		if err := b.walkLambdaType(functionType, closure, parent, visibleAfter, depth+1); err != nil {
			return err
		}
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, functionType) || sameSwiftNode(child, body) || sameSwiftNode(child, captureList) {
			continue
		}
		if err := b.walk(child, parent, depth+1); err != nil {
			return err
		}
	}
	if body != nil {
		return b.walk(body, closure, depth+1)
	}
	return nil
}

func (b *swiftBindingBuilder) walkCaptureList(node *ts.Node, closure, outer *swiftBindingScope, visibleAfter, depth int) error {
	for i := 0; i < node.ChildCount(); i++ {
		item := node.Child(i)
		if item == nil || !item.IsNamed() {
			continue
		}
		name := item.ChildByFieldName("name", b.grammar)
		value := item.ChildByFieldName("value", b.grammar)
		if name != nil && value != nil {
			b.declare(closure, name, swiftValueNamespace, visibleAfter)
			if err := b.walk(value, outer, depth+1); err != nil {
				return err
			}
			continue
		}
		if name != nil {
			b.use(name, outer, swiftValueNamespace)
			continue
		}
		if err := b.walk(item, outer, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkLambdaType(node *ts.Node, closure, outer *swiftBindingScope, visibleAfter, depth int) error {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() {
			continue
		}
		if child.Type(b.grammar) == "lambda_function_type_parameters" {
			for j := 0; j < child.ChildCount(); j++ {
				parameter := child.Child(j)
				if parameter != nil && parameter.IsNamed() && parameter.Type(b.grammar) == "lambda_parameter" {
					name := parameter.ChildByFieldName("name", b.grammar)
					b.declare(closure, name, swiftValueNamespace, visibleAfter)
					for k := 0; k < parameter.ChildCount(); k++ {
						part := parameter.Child(k)
						if part == nil || !part.IsNamed() || sameSwiftNode(part, name) || part.Type(b.grammar) == "simple_identifier" {
							continue
						}
						if err := b.walk(part, outer, depth+1); err != nil {
							return err
						}
					}
				}
			}
			continue
		}
		if err := b.walk(child, outer, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkFor(node *ts.Node, scope *swiftBindingScope, depth int) error {
	pattern := node.ChildByFieldName("pattern", b.grammar)
	if pattern == nil {
		for i := 0; i < node.ChildCount(); i++ {
			child := node.Child(i)
			if child != nil && child.Type(b.grammar) == "pattern" {
				pattern = child
				break
			}
		}
	}
	names, supported := swiftPatternNames(pattern, b.grammar, b.source)
	if !supported || len(names) == 0 {
		return nil
	}
	loop := newSwiftBindingScope(scope, swiftBlockScope)
	bodyStart := int(node.EndByte())
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.Type(b.grammar) == "statements" {
			bodyStart = int(child.StartByte())
			break
		}
	}
	for _, name := range names {
		b.declare(loop, name, swiftValueNamespace, bodyStart)
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, pattern) {
			continue
		}
		childScope := scope
		if child.Type(b.grammar) == "statements" {
			childScope = loop
		}
		if err := b.walk(child, childScope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkIf(node *ts.Node, scope *swiftBindingScope, depth int) error {
	var targets []*ts.Node
	unsupportedBinding := false
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || child.Type(b.grammar) != "value_binding_pattern" {
			continue
		}
		next := nextSwiftNamedChild(node, i+1)
		names, supported := swiftPatternNames(next, b.grammar, b.source)
		if !supported || len(names) == 0 {
			unsupportedBinding = true
			break
		}
		targets = append(targets, names...)
	}
	if unsupportedBinding {
		return nil
	}
	if len(targets) == 0 {
		return b.walkChildren(node, scope, depth)
	}

	thenScope := newSwiftBindingScope(scope, swiftBlockScope)
	var thenBody *ts.Node
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.Type(b.grammar) == "statements" {
			thenBody = child
			break
		}
	}
	visibleAfter := int(node.EndByte())
	if thenBody != nil {
		visibleAfter = int(thenBody.StartByte())
	}
	for _, target := range targets {
		b.declare(thenScope, target, swiftValueNamespace, visibleAfter)
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || child.Type(b.grammar) == "value_binding_pattern" {
			continue
		}
		childScope := scope
		if sameSwiftNode(child, thenBody) {
			childScope = thenScope
		}
		if err := b.walk(child, childScope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkNavigationReceiver(node *ts.Node, scope *swiftBindingScope, depth int) error {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.IsNamed() {
			return b.walk(child, scope, depth+1)
		}
	}
	return nil
}

func (b *swiftBindingBuilder) walkCall(node *ts.Node, scope *swiftBindingScope, depth int) error {
	var callee *ts.Node
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.IsNamed() {
			callee = child
			break
		}
	}
	if callee != nil && (callee.Type(b.grammar) == "simple_identifier" || callee.Type(b.grammar) == "type_identifier") {
		b.use(callee, scope, swiftCallableOrTypeNamespace)
	} else if callee != nil {
		if err := b.walk(callee, scope, depth+1); err != nil {
			return err
		}
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || sameSwiftNode(child, callee) {
			continue
		}
		if err := b.walk(child, scope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *swiftBindingBuilder) blockTypeMembers(body *ts.Node, scope *swiftBindingScope) {
	if body == nil || scope == nil {
		return
	}
	for i := 0; i < body.ChildCount(); i++ {
		child := body.Child(i)
		if child == nil || !child.IsNamed() {
			continue
		}
		switch child.Type(b.grammar) {
		case "function_declaration", "protocol_function_declaration", "property_declaration", "protocol_property_declaration":
			name := child.ChildByFieldName("name", b.grammar)
			names, ok := swiftPatternNames(name, b.grammar, b.source)
			if ok {
				for _, member := range names {
					b.blockName(scope, member, swiftValueNamespace)
				}
			} else {
				b.blockPatternNames(scope, name)
			}
		case "enum_entry":
			b.blockName(scope, child.ChildByFieldName("name", b.grammar), swiftValueNamespace)
		}
	}
}

func (b *swiftBindingBuilder) blockImport(node *ts.Node, scope *swiftBindingScope) {
	if scope == nil {
		return
	}
	stack := []*ts.Node{node}
	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		switch current.Type(b.grammar) {
		case "simple_identifier":
			b.blockName(scope, current, swiftValueNamespace)
		case "type_identifier":
			b.blockName(scope, current, swiftTypeNamespace)
		}
		for i := 0; i < current.ChildCount(); i++ {
			if child := current.Child(i); child != nil && child.IsNamed() {
				stack = append(stack, child)
			}
		}
	}
}

func (b *swiftBindingBuilder) blockPatternNames(scope *swiftBindingScope, pattern *ts.Node) {
	if scope == nil || pattern == nil {
		return
	}
	stack := []*ts.Node{pattern}
	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		if current.Type(b.grammar) == "simple_identifier" {
			b.blockName(scope, current, swiftValueNamespace)
			continue
		}
		for i := 0; i < current.ChildCount(); i++ {
			if child := current.Child(i); child != nil && child.IsNamed() {
				stack = append(stack, child)
			}
		}
	}
}

func (b *swiftBindingBuilder) blockGuardNames(node *ts.Node, scope *swiftBindingScope) {
	if node == nil || scope == nil {
		return
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || child.Type(b.grammar) != "value_binding_pattern" {
			continue
		}
		pattern := nextSwiftNamedChild(node, i+1)
		names, ok := swiftPatternNames(pattern, b.grammar, b.source)
		if !ok {
			continue
		}
		for _, name := range names {
			span := swiftNodeSpan(name)
			if !swiftValidSpan(span, len(b.source)) {
				continue
			}
			text := b.source[span.Start:span.End]
			if scope.values[text] != nil {
				scope.values[text].ambiguous = true
			} else {
				scope.blockedValues[text] = struct{}{}
			}
		}
	}
}

func (b *swiftBindingBuilder) blockName(scope *swiftBindingScope, node *ts.Node, namespace swiftBindingNamespace) {
	if scope == nil || node == nil {
		return
	}
	span := swiftNodeSpan(node)
	if !swiftValidSpan(span, len(b.source)) {
		return
	}
	name := b.source[span.Start:span.End]
	if namespace&swiftValueNamespace != 0 {
		scope.blockedValues[name] = struct{}{}
	}
	if namespace&swiftTypeNamespace != 0 {
		scope.blockedTypes[name] = struct{}{}
	}
}

func (b *swiftBindingBuilder) declare(scope *swiftBindingScope, node *ts.Node, namespace swiftBindingNamespace, visibleAfter int) *swiftLexicalBinding {
	if scope == nil || node == nil {
		return nil
	}
	span := swiftNodeSpan(node)
	if !swiftValidSpan(span, len(b.source)) || (node.Type(b.grammar) != "simple_identifier" && node.Type(b.grammar) != "type_identifier") {
		return nil
	}
	name := b.source[span.Start:span.End]
	b.roles[span] = struct{}{}
	b.declarations = append(b.declarations, span)
	bindings := scope.values
	if namespace == swiftTypeNamespace {
		bindings = scope.types
	}
	binding := bindings[name]
	if binding == nil {
		binding = &swiftLexicalBinding{target: span, visibleAfter: visibleAfter}
		bindings[name] = binding
	} else {
		binding.ambiguous = true
	}
	return binding
}

func (b *swiftBindingBuilder) addDeclarationOnly(node *ts.Node) {
	if node == nil {
		return
	}
	span := swiftNodeSpan(node)
	if !swiftValidSpan(span, len(b.source)) || (node.Type(b.grammar) != "simple_identifier" && node.Type(b.grammar) != "type_identifier") {
		return
	}
	b.roles[span] = struct{}{}
	b.declarations = append(b.declarations, span)
}

func (b *swiftBindingBuilder) use(node *ts.Node, scope *swiftBindingScope, namespace swiftBindingNamespace) {
	if node == nil || scope == nil {
		return
	}
	span := swiftNodeSpan(node)
	if !swiftValidSpan(span, len(b.source)) {
		return
	}
	if _, declaration := b.roles[span]; declaration {
		return
	}
	name := b.source[span.Start:span.End]
	if name == "_" || name == "self" || name == "Self" {
		return
	}
	b.uses = append(b.uses, swiftBindingUse{scope: scope, name: name, span: span, namespace: namespace})
}

func (b *swiftBindingBuilder) walkChildren(node *ts.Node, scope *swiftBindingScope, depth int) error {
	return b.walkChildrenExcept(node, scope, depth)
}

func (b *swiftBindingBuilder) walkChildrenExcept(node *ts.Node, scope *swiftBindingScope, depth int, excluded ...*ts.Node) error {
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil || !child.IsNamed() || swiftNodeIn(child, excluded) {
			continue
		}
		if err := b.walk(child, scope, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func swiftPatternNames(pattern *ts.Node, grammar *ts.Language, source string) ([]*ts.Node, bool) {
	if pattern == nil {
		return nil, false
	}
	var names []*ts.Node
	stack := []*ts.Node{pattern}
	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		typeName := current.Type(grammar)
		if typeName == "simple_identifier" {
			span := swiftNodeSpan(current)
			if swiftValidSpan(span, len(source)) && source[span.Start:span.End] != "_" {
				names = append(names, current)
			}
			continue
		}
		if typeName == "type_annotation" || typeName == "user_type" || typeName == "type_identifier" {
			continue
		}
		if typeName != "pattern" && typeName != "tuple_pattern" && typeName != "tuple_pattern_element" &&
			typeName != "optional_pattern" && typeName != "value_binding_pattern" && typeName != "wildcard_pattern" {
			return nil, false
		}
		for i := current.ChildCount() - 1; i >= 0; i-- {
			if child := current.Child(i); child != nil && child.IsNamed() {
				stack = append(stack, child)
			}
		}
	}
	return names, len(names) > 0
}

func swiftPropertyAccessor(typeName string) bool {
	switch typeName {
	case "computed_property", "willset_didset_block", "property_observer":
		return true
	default:
		return false
	}
}

func resolveSwiftBinding(scope *swiftBindingScope, name string, namespace swiftBindingNamespace, offset int) (outlineSpan, bool) {
	if namespace == swiftCallableOrTypeNamespace {
		value, valueFound, valueStopped := resolveSwiftNamespace(scope, name, swiftValueNamespace, offset)
		typ, typeFound, typeStopped := resolveSwiftNamespace(scope, name, swiftTypeNamespace, offset)
		if valueStopped && !valueFound || typeStopped && !typeFound || valueFound && typeFound {
			return outlineSpan{}, false
		}
		if valueFound {
			return value, true
		}
		return typ, typeFound
	}
	target, found, _ := resolveSwiftNamespace(scope, name, namespace, offset)
	return target, found
}

func resolveSwiftNamespace(scope *swiftBindingScope, name string, namespace swiftBindingNamespace, offset int) (outlineSpan, bool, bool) {
	for current := scope; current != nil; current = current.parent {
		bindings, blocked := current.values, current.blockedValues
		if namespace == swiftTypeNamespace {
			bindings, blocked = current.types, current.blockedTypes
		}
		if binding := bindings[name]; binding != nil {
			if binding.visibleAfter > offset {
				continue
			}
			if binding.ambiguous {
				return outlineSpan{}, false, true
			}
			return binding.target, true, true
		}
		if _, found := blocked[name]; found {
			return outlineSpan{}, false, true
		}
	}
	return outlineSpan{}, false, false
}

func swiftNodeSpan(node *ts.Node) outlineSpan {
	return outlineSpan{Start: int(node.StartByte()), End: int(node.EndByte())}
}

func swiftValidSpan(span outlineSpan, sourceLength int) bool {
	return span.Start >= 0 && span.Start < span.End && span.End <= sourceLength
}

func sameSwiftNode(left, right *ts.Node) bool {
	return left != nil && right != nil && left.StartByte() == right.StartByte() && left.EndByte() == right.EndByte()
}

func swiftNodeIn(node *ts.Node, nodes []*ts.Node) bool {
	for _, candidate := range nodes {
		if sameSwiftNode(node, candidate) {
			return true
		}
	}
	return false
}

func nextSwiftNamedChild(node *ts.Node, start int) *ts.Node {
	for i := start; i < node.ChildCount(); i++ {
		if child := node.Child(i); child != nil && child.IsNamed() {
			return child
		}
	}
	return nil
}

func swiftDeclarationBody(node *ts.Node, grammar *ts.Language) *ts.Node {
	if node == nil {
		return nil
	}
	if body := node.ChildByFieldName("body", grammar); body != nil {
		return body
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		switch child.Type(grammar) {
		case "class_body", "protocol_body", "extension_body":
			return child
		}
	}
	return nil
}

func swiftVisibleAfterFunctionName(name *ts.Node) int {
	if name == nil {
		return 0
	}
	return int(name.EndByte())
}

func compareSwiftBindingRows(left, right bindingOccurrence) int {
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

func deduplicateSwiftBindingRows(entries []bindingOccurrence) []bindingOccurrence {
	if len(entries) < 2 {
		return entries
	}
	write := 1
	for read := 1; read < len(entries); read++ {
		if compareSwiftBindingRows(entries[write-1], entries[read]) == 0 {
			continue
		}
		entries[write] = entries[read]
		write++
	}
	return entries[:write]
}
