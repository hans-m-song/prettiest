package parse

import (
	"context"
	"errors"

	"prettiest/internal/syntax"
	"prettiest/internal/table"
)

// ReuseStats describes actual incremental work. ReusedBytes sums disjoint
// spans skipped by the parser. Identical snapshots share immutable tree storage;
// edited suffixes clone nodes. LexedBytes includes
// repeated lookahead scans; ParserSteps counts dispatches, including discarded
// attempts when recovery requires a fresh parse.
type ReuseStats struct {
	ChangedStartByte int    `json:"changedStartByte"`
	OldEndByte       int    `json:"oldEndByte"`
	NewEndByte       int    `json:"newEndByte"`
	ReusedSubtrees   int    `json:"reusedSubtrees"`
	ReusedBytes      int    `json:"reusedBytes"`
	ClonedNodes      int    `json:"clonedNodes"`
	LexedBytes       int    `json:"lexedBytes"`
	ParserSteps      int    `json:"parserSteps"`
	FallbackReason   string `json:"fallbackReason,omitempty"`
}

// This slice skips complete JSON object/array/string reductions in an identical
// suffix. It adapts parser.c's entry-state/lex-context checks at Tree-sitter
// 3fb7be49145acfb07e33b61ed5689e2b6771b2e9, but clones Go nodes instead of
// retaining C subtree storage. Tables must remain immutable across snapshots.
const maxReuseEntries = 262144

var errReuseFallback = errors.New("incremental parse requires a fresh recovery parse")

type reuseEntry struct {
	node, symbol, entryState int
	entrySkipped             bool
	start, end               cursor
	depth, visibleCount      int
	nodeCount, childCount    int
}

type reuseCache struct {
	language *table.Language
	tree     *syntax.Tree
	entries  []reuseEntry
}

type reuseRequest struct {
	stats      *ReuseStats
	capture    bool
	attempt    bool
	unchanged  bool
	previous   *syntax.Tree
	candidates map[int][]reuseEntry
	byNode     map[int]reuseEntry
	entries    []reuseEntry
	published  []reuseEntry
}

// Reparse creates a source-owning snapshot. Nil or ineligible previous results
// cause fresh parsing. Parse and Recover do not capture incremental metadata.
// Recovery or named extras discard an attempt before reparsing. The parser-work
// budget includes both attempts and cache work.
func Reparse(ctx context.Context, language *table.Language, previous *Result, source string) (*Result, error) {
	p, err := newRecoveryRuntime(ctx, language, source)
	if err != nil {
		return nil, err
	}
	stats := &ReuseStats{NewEndByte: len(source)}
	if previous != nil && previous.Tree != nil {
		stats.OldEndByte = len(previous.Tree.Source())
	}
	request := &reuseRequest{stats: stats, capture: language.Name == "json" && language.Version == 2}
	p.reuse = request
	if !request.capture {
		stats.FallbackReason = "unsupported-language"
	} else if previous == nil {
		stats.FallbackReason = "no-previous-snapshot"
	} else if previous.Tree == nil || !previous.Complete || len(previous.Diagnostics) != 0 || previous.cache == nil || previous.cache.tree != previous.Tree {
		stats.FallbackReason = "ineligible-previous-snapshot"
	} else if previous.cache.language != language {
		stats.FallbackReason = "different-language-table"
	} else {
		if err := request.prepare(p, previous); err != nil {
			return nil, err
		}
		if request.unchanged {
			if err := cancellation(ctx); err != nil {
				return nil, err
			}
			stats.ReusedSubtrees, stats.ReusedBytes = 1, len(source)
			return &Result{Tree: previous.Tree, Diagnostics: []Diagnostic{}, Complete: true,
				Reuse: stats, cache: previous.cache, work: p.work}, nil
		}
	}
	result, err := recoverRuntime(p)
	if errors.Is(err, errReuseFallback) {
		usedWork := p.work
		p, err = newRecoveryRuntime(ctx, language, source)
		if err != nil {
			return nil, err
		}
		p.work = usedWork
		// Discarded cloning remains work, but is never published as reuse.
		stats.ReusedSubtrees, stats.ReusedBytes = 0, 0
		request = &reuseRequest{stats: stats}
		p.reuse = request
		result, err = recoverRuntime(p)
	}
	if err != nil {
		return nil, err
	}
	if stats.ReusedSubtrees == 0 && stats.FallbackReason == "" {
		stats.FallbackReason = "no-compatible-suffix"
	}
	return result, nil
}

func (u *reuseRequest) prepare(p *runtime, previous *Result) error {
	old, source := previous.Tree.Source(), p.source
	prefix := 0
	for prefix < len(old) && prefix < len(source) && old[prefix] == source[prefix] {
		if prefix%256 == 0 {
			if err := p.tick(); err != nil {
				return err
			}
		}
		prefix++
	}
	oldEnd, newEnd := len(old), len(source)
	for oldEnd > prefix && newEnd > prefix && old[oldEnd-1] == source[newEnd-1] {
		if (len(old)-oldEnd)%256 == 0 {
			if err := p.tick(); err != nil {
				return err
			}
		}
		oldEnd--
		newEnd--
	}
	u.stats.ChangedStartByte, u.stats.OldEndByte, u.stats.NewEndByte = prefix, oldEnd, newEnd
	if prefix == len(old) && prefix == len(source) {
		u.unchanged = true
		return nil
	}
	u.previous = previous.Tree
	u.candidates = make(map[int][]reuseEntry)
	u.byNode = make(map[int]reuseEntry)
	for _, entry := range previous.cache.entries {
		if err := p.tick(); err != nil {
			return err
		}
		if entry.start.byte < oldEnd || entry.end.byte <= entry.start.byte {
			continue
		}
		start := entry.start.byte + newEnd - oldEnd
		u.candidates[start] = append(u.candidates[start], entry)
		u.byNode[entry.node] = entry
	}
	u.attempt = len(u.candidates) > 0
	if !u.attempt {
		u.stats.FallbackReason = "no-eligible-suffix"
	}
	return nil
}

func (p *runtime) invalidateReuse(reason string) error {
	if p.reuse == nil {
		return nil
	}
	if p.reuse.capture || p.reuse.attempt {
		p.reuse.stats.FallbackReason = reason
	}
	p.reuse.capture = false
	if p.reuse.attempt {
		return errReuseFallback
	}
	return nil
}

func (p *runtime) captureReuse(value *semanticValue) error {
	u := p.reuse
	if u == nil || !u.capture || value.node < 0 || value.symbol == p.language.Start || len(u.entries) == maxReuseEntries {
		return nil
	}
	if err := p.tick(); err != nil {
		return err
	}
	name := p.language.Symbols[value.symbol].Name
	if name != "object" && name != "array" && name != "string" {
		return nil
	}
	if value.errorCost != 0 || value.extra || value.rawError || value.repeat || value.end.byte <= value.start.byte {
		return nil
	}
	u.entries = append(u.entries, reuseEntry{node: value.node, symbol: value.symbol,
		entryState: value.entryState, entrySkipped: value.entrySkipped, start: value.start, end: value.end,
		depth: value.depth, visibleCount: value.visibleCount, nodeCount: value.nodeCount, childCount: value.childCount})
	return nil
}

func (p *runtime) remapReuse(ids map[int]int, remap []int, root int) error {
	u := p.reuse
	if u == nil || !u.capture {
		return nil
	}
	for _, entry := range u.entries {
		if err := p.tick(); err != nil {
			return err
		}
		if entry.node == root {
			continue
		}
		if id, ok := ids[entry.node]; ok {
			entry.node = remap[id]
			u.published = append(u.published, entry)
		}
	}
	return nil
}

func (r *recovery) reuseSubtree(v *recoveryVersion) (bool, error) {
	u := r.p.reuse
	if u == nil || !u.attempt {
		return false, nil
	}
	var chosen *reuseEntry
	for _, entry := range u.candidates[v.position.byte] {
		if err := r.p.tick(); err != nil {
			return false, err
		}
		if entry.entryState != v.top.state || entry.entrySkipped != v.skipped {
			continue
		}
		if _, ok := r.p.gotos[v.top.state][entry.symbol]; !ok {
			continue
		}
		if chosen == nil || entry.end.byte > chosen.end.byte {
			copy := entry
			chosen = &copy
		}
	}
	if chosen == nil {
		return false, nil
	}
	value, err := r.cloneReuse(*chosen, v.position)
	if err != nil {
		return false, err
	}
	state := r.p.gotos[v.top.state][value.symbol]
	v.top, err = r.push(v.top, value, state, value.end)
	if err != nil {
		return false, err
	}
	v.position, v.skipped = value.end, false
	u.stats.ReusedSubtrees++
	u.stats.ReusedBytes += value.end.byte - value.start.byte
	if err := r.p.captureReuse(value); err != nil {
		return false, err
	}
	return true, nil
}

func (r *recovery) cloneReuse(entry reuseEntry, anchor cursor) (*semanticValue, error) {
	u := r.p.reuse
	mapPoint := func(old syntax.Point) syntax.Point {
		column := old.Column
		if old.Row == entry.start.point.row {
			column += anchor.point.column - entry.start.point.column
		}
		return syntax.Point{Row: old.Row + anchor.point.row - entry.start.point.row, Column: column}
	}
	mapCursor := func(old cursor) cursor {
		p := mapPoint(toSyntaxPoint(old.point))
		return cursor{byte: old.byte + anchor.byte - entry.start.byte, point: point{row: p.Row, column: p.Column}}
	}
	type frame struct {
		id   int
		exit bool
	}
	stack := []frame{{id: entry.node}}
	ids := make(map[int]int)
	for len(stack) > 0 {
		if err := r.p.tick(); err != nil {
			return nil, err
		}
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node, ok := u.previous.Node(current.id)
		if !ok {
			return nil, &OperationalError{Message: "incremental cache refers to an invalid node"}
		}
		if !current.exit {
			if _, exists := ids[current.id]; exists {
				continue
			}
			stack = append(stack, frame{id: current.id, exit: true})
			for i := len(node.Children) - 1; i >= 0; i-- {
				if err := r.p.tick(); err != nil {
					return nil, err
				}
				stack = append(stack, frame{id: node.Children[i].Node})
			}
			continue
		}
		for i := range node.Children {
			if err := r.p.tick(); err != nil {
				return nil, err
			}
			id, exists := ids[node.Children[i].Node]
			if !exists {
				return nil, &OperationalError{Message: "incremental subtree has an invalid child path"}
			}
			node.Children[i].Node = id
		}
		node.StartByte += anchor.byte - entry.start.byte
		node.EndByte += anchor.byte - entry.start.byte
		node.StartPoint, node.EndPoint = mapPoint(node.StartPoint), mapPoint(node.EndPoint)
		if err := r.p.addEdges(len(node.Children)); err != nil {
			return nil, err
		}
		id, err := r.p.addNode(node)
		if err != nil {
			return nil, err
		}
		ids[current.id] = id
		u.stats.ClonedNodes++
		// Preserve descendants' entry context while their immutable nodes are
		// copied. A later edit inside this reused root can then reuse its tail.
		// The root itself is captured by reuseSubtree after the graph push.
		if cached, ok := u.byNode[current.id]; ok && current.id != entry.node && len(u.entries) < maxReuseEntries {
			cached.node = id
			cached.start, cached.end = mapCursor(cached.start), mapCursor(cached.end)
			u.entries = append(u.entries, cached)
		}
	}
	return &semanticValue{node: ids[entry.node], symbol: entry.symbol, start: mapCursor(entry.start), end: mapCursor(entry.end),
		depth: entry.depth, visibleCount: entry.visibleCount, nodeCount: entry.nodeCount, childCount: entry.childCount,
		entryState: entry.entryState, entrySkipped: entry.entrySkipped}, nil
}
