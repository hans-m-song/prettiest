// Package parse contains the strict and recovering table-driven parser runtimes.
package parse

import (
	"context"
	"fmt"
	"strconv"

	"prettiest/internal/syntax"
	"prettiest/internal/table"
)

const (
	maxSourceBytes = 64 << 20
	maxNodes       = 4_000_000
	maxTreeDepth   = 1024
	maxWork        = 32_000_000
)

type runtime struct {
	ctx      context.Context
	language *table.Language
	source   string

	position cursor
	skipped  bool
	work     int

	actions  []map[int]table.Action
	gotos    []map[int]int
	extra    []bool
	eligible []uint64
	epoch    uint64

	stack         []stackEntry
	nodes         []syntax.Node
	nodeSlabs     [][]syntax.Node
	blockNodes    bool
	extras        []int
	nodeCount     int
	edgeCount     int
	fragmentCount int
	recoveryMode  bool
	lexFailure    cursor
	reuse         *reuseRequest
}

type stackEntry struct {
	state  int
	symbol int
	value  *semanticValue
}

type semanticValue struct {
	node          int
	hidden        *fragment
	start         cursor
	end           cursor
	depth         int
	errorCost     int
	visibleCount  int
	nodeCount     int
	symbol        int
	childCount    int
	extra         bool
	repeat        bool
	rawError      bool
	external      *fragment
	errorChildren []*semanticValue
	entryState    int
	entrySkipped  bool
}

type fragment struct {
	first *fragmentSegment
	last  *fragmentSegment
}

type fragmentSegment struct {
	next   *fragmentSegment
	value  *semanticValue
	nested *fragment
	field  string
}

type fragmentFrame struct {
	next  *fragmentSegment
	field string
}

// Parse consumes a compiled language table and returns a source-owning tree.
// Its shift/reduce dispatch follows parser.c at
// 3fb7be49145acfb07e33b61ed5689e2b6771b2e9, while B01 uses one deterministic
// Go stack instead of stack.c's shared candidate versions. Candidate stacks,
// recovery paths, subtree reuse and incremental edits remain deferred; syntax
// failure returns IncompleteError rather than a claimed recovery tree.
func Parse(ctx context.Context, language *table.Language, source string) (*syntax.Tree, error) {
	tree, _, err := ParseWithWork(ctx, language, source)
	return tree, err
}

// ParseWithWork reports the logical parser work for callers that share a
// budget across parsing, validation, and rendering.
func ParseWithWork(ctx context.Context, language *table.Language, source string) (*syntax.Tree, int, error) {
	return parseWithWork(ctx, language, source, nil)
}

// Prepared contains read-only parser lookups shared by independent parses.
// The language must remain immutable for the lifetime of the prepared tables.
type Prepared struct {
	language *table.Language
	lookupTables
}

func PrepareLanguage(ctx context.Context, language *table.Language) (*Prepared, error) {
	if ctx == nil {
		return nil, &OperationalError{Message: "parse requires a non-nil context"}
	}
	if err := cancellation(ctx); err != nil {
		return nil, err
	}
	if err := validateLanguage(ctx, language); err != nil {
		return nil, err
	}
	lookups, err := buildLookups(ctx, language)
	if err != nil {
		return nil, err
	}
	return &Prepared{language: language, lookupTables: lookups}, nil
}

// ParseWithWork parses a bounded fragment using the shared language lookups.
func (prepared *Prepared) ParseWithWork(ctx context.Context, source string) (*syntax.Tree, int, error) {
	if prepared == nil || prepared.language == nil {
		return nil, 0, &OperationalError{Message: "parse requires prepared language lookups"}
	}
	return parseWithWork(ctx, prepared.language, source, prepared)
}

func parseWithWork(ctx context.Context, language *table.Language, source string, prepared *Prepared) (*syntax.Tree, int, error) {
	p, err := newRuntime(ctx, language, source, false, prepared)
	if err != nil {
		return nil, 0, err
	}
	tree, err := p.run()
	return tree, p.work, err
}

func newRecoveryRuntime(ctx context.Context, language *table.Language, source string) (*runtime, error) {
	return newRuntime(ctx, language, source, true, nil)
}

func newRuntime(ctx context.Context, language *table.Language, source string, blockNodes bool, prepared *Prepared) (*runtime, error) {
	if ctx == nil {
		return nil, &OperationalError{Message: "parse requires a non-nil context"}
	}
	if err := cancellation(ctx); err != nil {
		return nil, err
	}
	if len(source) > maxSourceBytes {
		return nil, &BudgetExceededError{Limit: "source bytes", Maximum: maxSourceBytes}
	}
	stackCapacity, nodeCapacity := 256, 256
	var lookups lookupTables
	if prepared == nil {
		if err := validateLanguage(ctx, language); err != nil {
			return nil, err
		}
		var err error
		lookups, err = buildLookups(ctx, language)
		if err != nil {
			return nil, err
		}
	} else {
		lookups = prepared.lookupTables
		stackCapacity, nodeCapacity = 16, 32
	}

	p := &runtime{
		ctx:        ctx,
		language:   language,
		source:     source,
		actions:    lookups.actions,
		gotos:      lookups.gotos,
		extra:      lookups.extra,
		eligible:   make([]uint64, len(language.Symbols)),
		stack:      make([]stackEntry, 1, stackCapacity),
		blockNodes: blockNodes,
	}
	if !blockNodes {
		p.nodes = make([]syntax.Node, 0, nodeCapacity)
	}
	// Canonical LR tables use state zero as the initial state; Language.Start
	// identifies the grammar's start symbol.
	p.stack[0].state = 0
	return p, nil
}

type lookupTables struct {
	actions []map[int]table.Action
	gotos   []map[int]int
	extra   []bool
}

func buildLookups(ctx context.Context, language *table.Language) (lookupTables, error) {
	if err := cancellation(ctx); err != nil {
		return lookupTables{}, err
	}
	lookups := lookupTables{
		actions: make([]map[int]table.Action, len(language.States)),
		gotos:   make([]map[int]int, len(language.States)),
		extra:   make([]bool, len(language.Symbols)),
	}
	setupWork := 0
	setupCheck := func() error {
		setupWork++
		if setupWork%128 == 0 {
			return cancellation(ctx)
		}
		return nil
	}
	for stateIndex, state := range language.States {
		if err := setupCheck(); err != nil {
			return lookupTables{}, err
		}
		lookups.actions[stateIndex] = make(map[int]table.Action, len(state.Actions))
		for _, action := range state.Actions {
			if err := setupCheck(); err != nil {
				return lookupTables{}, err
			}
			lookups.actions[stateIndex][action.Symbol] = action
		}
		lookups.gotos[stateIndex] = make(map[int]int, len(state.Gotos))
		for _, gotoEntry := range state.Gotos {
			if err := setupCheck(); err != nil {
				return lookupTables{}, err
			}
			lookups.gotos[stateIndex][gotoEntry.Symbol] = gotoEntry.State
		}
	}
	for _, symbol := range language.Extras {
		if err := setupCheck(); err != nil {
			return lookupTables{}, err
		}
		lookups.extra[symbol] = true
	}

	return lookups, nil
}

func (p *runtime) run() (*syntax.Tree, error) {
	for {
		if err := p.tick(); err != nil {
			return nil, err
		}
		state := p.stack[len(p.stack)-1].state
		lookahead, err := (lexer{parser: p}).next(state, p.skipped)
		if err != nil {
			return nil, err
		}

		action, hasAction := p.actions[state][lookahead.symbol]
		if lookahead.extra && !hasAction {
			if err := p.recordExtra(lookahead); err != nil {
				return nil, err
			}
			p.position = lookahead.end
			p.skipped = true
			continue
		}
		if !hasAction {
			return nil, p.incomplete(lookahead.start, unexpected(p.source, lookahead.start.byte), p.language.States[state])
		}

		switch action.Kind {
		case table.Shift:
			if lookahead.eof || lookahead.end.byte <= lookahead.start.byte {
				return nil, &OperationalError{Message: fmt.Sprintf("table requested a non-progressing shift for symbol %d", lookahead.symbol)}
			}
			value, err := p.shiftValue(lookahead)
			if err != nil {
				return nil, err
			}
			p.stack = append(p.stack, stackEntry{
				state:  action.Value,
				symbol: lookahead.symbol,
				value:  value,
			})
			p.position = lookahead.end
			p.skipped = false
		case table.Reduce:
			if err := p.reduce(action.Value, lookahead.start); err != nil {
				return nil, err
			}
		case table.Accept:
			if !lookahead.eof {
				return nil, &OperationalError{Message: "table accepted before end of input"}
			}
			return p.finish()
		default:
			return nil, &OperationalError{Message: fmt.Sprintf("table contains unknown action %q", action.Kind)}
		}
	}
}

func (p *runtime) shiftValue(lookahead token) (*semanticValue, error) {
	symbol := p.language.Symbols[lookahead.symbol]
	value := &semanticValue{
		node:   -1,
		symbol: lookahead.symbol,
		start:  lookahead.start,
		end:    lookahead.end,
	}
	if symbol.Hidden {
		value.hidden = &fragment{}
		return value, nil
	}
	index, err := p.addNode(syntax.Node{
		Type:       symbolName(p.language, lookahead.symbol),
		Named:      symbol.Named,
		StartByte:  lookahead.start.byte,
		EndByte:    lookahead.end.byte,
		StartPoint: toSyntaxPoint(lookahead.start.point),
		EndPoint:   toSyntaxPoint(lookahead.end.point),
		Children:   []syntax.Child{},
	})
	if err != nil {
		return nil, err
	}
	value.node = index
	value.depth = 1
	value.visibleCount = 1
	value.nodeCount = 1
	return value, nil
}

func (p *runtime) reduce(productionIndex int, at cursor) error {
	if productionIndex < 0 || productionIndex >= len(p.language.Productions) {
		return &OperationalError{Message: "table reduce action refers to an invalid production"}
	}
	production := p.language.Productions[productionIndex]
	count := len(production.Body)
	if count >= len(p.stack) {
		return &OperationalError{Message: "table reduction would pop the parser's initial state"}
	}
	values := make([]*semanticValue, count)
	first := len(p.stack) - count
	for index := range values {
		if err := p.tick(); err != nil {
			return err
		}
		values[index] = p.stack[first+index].value
		if values[index] == nil {
			return &OperationalError{Message: "parser stack contains an empty semantic value"}
		}
	}
	p.stack = p.stack[:first]

	value, err := p.buildReduction(production, values, at)
	if err != nil {
		return err
	}
	state := p.stack[len(p.stack)-1].state
	nextState, ok := p.gotos[state][production.Head]
	if !ok {
		return &OperationalError{Message: fmt.Sprintf("table has no goto from state %d for symbol %d", state, production.Head)}
	}
	p.stack = append(p.stack, stackEntry{state: nextState, symbol: production.Head, value: value})
	return nil
}

func (p *runtime) buildReduction(production table.Production, values []*semanticValue, at cursor) (*semanticValue, error) {
	if len(production.Aliases) != 0 {
		aliased := make([]*semanticValue, len(values))
		for i, child := range values {
			var err error
			aliased[i], err = p.aliasValue(child, production.Aliases[i])
			if err != nil {
				return nil, err
			}
		}
		values = aliased
	}
	start, end := at, at
	if len(values) > 0 {
		start = values[0].start
		end = values[len(values)-1].end
	}
	head := p.language.Symbols[production.Head]
	var value *semanticValue
	if head.Hidden {
		parts := &fragment{}
		depth := 0
		for index, child := range values {
			if err := p.tick(); err != nil {
				return nil, err
			}
			field := productionField(production, index)
			if child.depth > depth {
				depth = child.depth
			}
			if child.node >= 0 {
				segment := &fragmentSegment{value: child, field: field}
				if err := p.addFragmentSegment(); err != nil {
					return nil, err
				}
				appendSegment(parts, segment)
				continue
			}
			if child.hidden.first == nil {
				continue
			}
			segment := &fragmentSegment{nested: child.hidden, field: field}
			if err := p.addFragmentSegment(); err != nil {
				return nil, err
			}
			appendSegment(parts, segment)
		}
		value = &semanticValue{
			node:   -1,
			hidden: parts,
			start:  start,
			end:    end,
			depth:  depth,
		}
	} else {
		children := make([]syntax.Child, 0, len(values))
		depth := 1
		for index, child := range values {
			if err := p.tick(); err != nil {
				return nil, err
			}
			field := productionField(production, index)
			if child.depth+1 > depth {
				depth = child.depth + 1
			}
			if child.node >= 0 {
				children = append(children, syntax.Child{Node: child.node, Field: field})
				continue
			}
			if err := p.appendFragmentChildren(&children, child.hidden, field); err != nil {
				return nil, err
			}
		}
		if depth > maxTreeDepth {
			return nil, &BudgetExceededError{Limit: "visible tree depth", Maximum: maxTreeDepth}
		}
		if err := p.addEdges(len(children)); err != nil {
			return nil, err
		}
		index, err := p.addNode(syntax.Node{
			Type:       symbolName(p.language, production.Head),
			Named:      head.Named,
			StartByte:  start.byte,
			EndByte:    end.byte,
			StartPoint: toSyntaxPoint(start.point),
			EndPoint:   toSyntaxPoint(end.point),
			Children:   children,
		})
		if err != nil {
			return nil, err
		}
		value = &semanticValue{node: index, start: start, end: end, depth: depth}
	}

	for _, child := range values {
		if err := p.tick(); err != nil {
			return nil, err
		}
		value.errorCost += child.errorCost
		value.nodeCount += child.nodeCount
		if head.Hidden {
			value.visibleCount += child.visibleCount
		}
	}
	if !head.Hidden {
		value.visibleCount = 1
		value.nodeCount++
	}
	value.symbol = production.Head
	value.childCount = len(values)
	if p.reuse != nil && len(values) > 0 {
		value.entryState = values[0].entryState
		value.entrySkipped = values[0].entrySkipped
	}
	return value, nil
}

// Aliases change a structural child's visible root, not its grammar symbol or
// descendants. Copy the view because recovery candidates can share the value.
// Source map: subtree.c::ts_subtree_summarize_children at the pinned revision.
func (p *runtime) aliasValue(child *semanticValue, alias table.Alias) (*semanticValue, error) {
	if err := p.tick(); err != nil {
		return nil, err
	}
	if alias.Name == "" || child.extra {
		return child, nil
	}
	value := *child
	var node syntax.Node
	if child.node >= 0 {
		node = *p.nodeAt(child.node)
	} else {
		children := []syntax.Child{}
		if err := p.appendFragmentChildren(&children, child.hidden, ""); err != nil {
			return nil, err
		}
		value.depth++
		if value.depth > maxTreeDepth {
			return nil, &BudgetExceededError{Limit: "visible tree depth", Maximum: maxTreeDepth}
		}
		if err := p.addEdges(len(children)); err != nil {
			return nil, err
		}
		node = syntax.Node{StartByte: child.start.byte, EndByte: child.end.byte,
			StartPoint: toSyntaxPoint(child.start.point), EndPoint: toSyntaxPoint(child.end.point), Children: children}
		value.nodeCount++
	}
	node.Type, node.Named = alias.Name, alias.Named
	index, err := p.addNode(node)
	if err != nil {
		return nil, err
	}
	value.node, value.hidden, value.visibleCount = index, nil, 1
	return &value, nil
}

func appendSegment(target *fragment, segment *fragmentSegment) {
	if target.last == nil {
		target.first = segment
	} else {
		target.last.next = segment
	}
	target.last = segment
}

func (p *runtime) appendFragmentChildren(children *[]syntax.Child, value *fragment, inheritedField string) error {
	stack := []fragmentFrame{{next: value.first, field: inheritedField}}
	for len(stack) > 0 {
		if err := p.tick(); err != nil {
			return err
		}
		frameIndex := len(stack) - 1
		frame := &stack[frameIndex]
		segment := frame.next
		if segment == nil {
			stack = stack[:frameIndex]
			continue
		}
		frame.next = segment.next
		field := frame.field
		if field == "" {
			field = segment.field
		}
		if segment.value != nil {
			*children = append(*children, syntax.Child{Node: segment.value.node, Field: field})
			continue
		}
		if segment.nested != nil && segment.nested.first != nil {
			nested := segment.nested.first
			stack = append(stack, fragmentFrame{next: nested, field: field})
		}
	}
	return nil
}

func (p *runtime) finish() (*syntax.Tree, error) {
	if len(p.stack) < 2 {
		return nil, &OperationalError{Message: "table accepted without producing a start node"}
	}
	rootValue := p.stack[len(p.stack)-1].value
	if rootValue == nil || rootValue.node < 0 {
		return nil, &OperationalError{Message: "table accepted without a visible start node"}
	}
	if p.stack[len(p.stack)-1].symbol != p.language.Start {
		return nil, &OperationalError{Message: "table accepted without reducing the start symbol"}
	}
	root := rootValue.node
	p.nodes[root].StartByte = 0
	p.nodes[root].EndByte = len(p.source)
	p.nodes[root].StartPoint = syntax.Point{}
	p.nodes[root].EndPoint = toSyntaxPoint(p.position.point)

	if err := p.attachExtras(root); err != nil {
		return nil, err
	}
	nodes := p.nodes
	if p.language.Version == table.AliasFormatVersion {
		// Aliased views replace roots immutably, leaving their original views
		// unreachable. Publish only the selected nodes, as recovery already does.
		var err error
		nodes, root, _, err = (&recovery{p: p}).compact(root, rootValue.nodeCount+len(p.extras))
		if err != nil {
			return nil, err
		}
	}
	if err := cancellation(p.ctx); err != nil {
		return nil, err
	}
	tree, err := syntax.TakeTree(p.source, nodes, root)
	if err != nil {
		return nil, &OperationalError{Message: err.Error()}
	}
	return tree, nil
}

func (p *runtime) recordExtra(lookahead token) error {
	symbol := p.language.Symbols[lookahead.symbol]
	if symbol.Named && !symbol.Hidden {
		index, err := p.addNode(syntax.Node{
			Type:       symbolName(p.language, lookahead.symbol),
			Named:      true,
			StartByte:  lookahead.start.byte,
			EndByte:    lookahead.end.byte,
			StartPoint: toSyntaxPoint(lookahead.start.point),
			EndPoint:   toSyntaxPoint(lookahead.end.point),
			Children:   []syntax.Child{},
			Extra:      true,
		})
		if err != nil {
			return err
		}
		p.extras = append(p.extras, index)
	}
	return nil
}

func (p *runtime) attachExtras(root int) error {
	if len(p.extras) == 0 {
		return nil
	}
	byParent := make(map[int][]syntax.Child)
	parents := make([]int, 0)
	for _, extraIndex := range p.extras {
		if err := p.tick(); err != nil {
			return err
		}
		extra := *p.nodeAt(extraIndex)
		parent, depth, err := p.deepestContaining(root, extra)
		if err != nil {
			return err
		}
		if depth+1 > maxTreeDepth {
			return &BudgetExceededError{Limit: "visible tree depth", Maximum: maxTreeDepth}
		}
		if _, exists := byParent[parent]; !exists {
			parents = append(parents, parent)
		}
		byParent[parent] = append(byParent[parent], syntax.Child{Node: extraIndex})
	}
	for _, parentIndex := range parents {
		if err := p.tick(); err != nil {
			return err
		}
		extras := byParent[parentIndex]
		original := p.nodeAt(parentIndex).Children
		if err := p.addEdges(len(extras)); err != nil {
			return err
		}
		merged := make([]syntax.Child, 0, len(original)+len(extras))
		left, right := 0, 0
		for left < len(original) && right < len(extras) {
			if err := p.tick(); err != nil {
				return err
			}
			if p.nodeAt(extras[right].Node).StartByte < p.nodeAt(original[left].Node).StartByte {
				merged = append(merged, extras[right])
				right++
			} else {
				merged = append(merged, original[left])
				left++
			}
		}
		for left < len(original) {
			if err := p.tick(); err != nil {
				return err
			}
			merged = append(merged, original[left])
			left++
		}
		for right < len(extras) {
			if err := p.tick(); err != nil {
				return err
			}
			merged = append(merged, extras[right])
			right++
		}
		p.nodeAt(parentIndex).Children = merged
	}
	return nil
}

func (p *runtime) deepestContaining(root int, extra syntax.Node) (int, int, error) {
	parent, depth := root, 1
	for {
		if err := p.tick(); err != nil {
			return 0, 0, err
		}
		children := p.nodeAt(parent).Children
		low, high := 0, len(children)
		for low < high {
			if err := p.tick(); err != nil {
				return 0, 0, err
			}
			middle := low + (high-low)/2
			if p.nodeAt(children[middle].Node).EndByte < extra.EndByte {
				low = middle + 1
			} else {
				high = middle
			}
		}
		if low == len(children) {
			return parent, depth, nil
		}
		candidate := children[low].Node
		node := *p.nodeAt(candidate)
		if node.StartByte > extra.StartByte || node.EndByte < extra.EndByte {
			return parent, depth, nil
		}
		parent = candidate
		depth++
	}
}

func (p *runtime) addNode(node syntax.Node) (int, error) {
	if p.nodeCount >= maxNodes {
		return 0, &BudgetExceededError{Limit: "syntax nodes", Maximum: maxNodes}
	}
	index := p.nodeCount
	if p.blockNodes {
		if index%nodeBlock == 0 {
			p.nodeSlabs = append(p.nodeSlabs, make([]syntax.Node, nodeBlock))
		}
		p.nodeSlabs[index/nodeBlock][index%nodeBlock] = node
	} else {
		p.nodes = append(p.nodes, node)
	}
	p.nodeCount++
	return index, nil
}

const nodeBlock = 256

// Recovery scratch stays in bounded blocks; compaction publishes only the
// selected nodes as a flat immutable tree. Strict Parse keeps its flat slice.
func (p *runtime) nodeAt(index int) *syntax.Node {
	if p.blockNodes {
		return &p.nodeSlabs[index/nodeBlock][index%nodeBlock]
	}
	return &p.nodes[index]
}

func (p *runtime) addEdges(count int) error {
	if count < 0 || p.edgeCount > maxNodes-count {
		return &BudgetExceededError{Limit: "tree child edges", Maximum: maxNodes}
	}
	p.edgeCount += count
	return nil
}

func (p *runtime) addFragmentSegment() error {
	if p.fragmentCount >= maxNodes {
		return &BudgetExceededError{Limit: "hidden syntax fragments", Maximum: maxNodes}
	}
	p.fragmentCount++
	return nil
}

func (p *runtime) tick() error {
	if p.work >= maxWork {
		return &BudgetExceededError{Limit: "parser work", Maximum: maxWork}
	}
	p.work++
	if p.work%100 == 0 {
		return cancellation(p.ctx)
	}
	return nil
}

func (p *runtime) incomplete(at cursor, found string, state table.State) error {
	expected := make([]string, 0, len(state.Actions))
	seen := make(map[string]bool, len(state.Actions))
	for index, action := range state.Actions {
		if index%128 == 0 {
			if err := cancellation(p.ctx); err != nil {
				return err
			}
		}
		name := symbolName(p.language, action.Symbol)
		if action.Symbol == 0 {
			name = "end of input"
		} else if !p.language.Symbols[action.Symbol].Named {
			name = strconv.Quote(name)
		}
		if !seen[name] {
			seen[name] = true
			expected = append(expected, name)
		}
	}
	if err := sortWithWork(p, expected, func(left, right string) bool { return left < right }); err != nil {
		return err
	}
	return &IncompleteError{
		Byte:       at.byte,
		Point:      toSyntaxPoint(at.point),
		Unexpected: found,
		Expected:   expected,
	}
}

func productionField(production table.Production, index int) string {
	if len(production.Fields) == 0 {
		return ""
	}
	return production.Fields[index]
}

func symbolName(language *table.Language, symbol int) string {
	if symbol < 0 || symbol >= len(language.Symbols) {
		return fmt.Sprintf("symbol %d", symbol)
	}
	if language.Symbols[symbol].Name == "" {
		return fmt.Sprintf("symbol %d", symbol)
	}
	return language.Symbols[symbol].Name
}

func toSyntaxPoint(value point) syntax.Point {
	return syntax.Point{Row: value.row, Column: value.column}
}
