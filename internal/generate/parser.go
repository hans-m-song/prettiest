// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/build_tables/{item,item_set_builder,build_parse_table}.rs.
// Copyright (c) 2018 Max Brunsfeld. MIT; see third_party/tree-sitter/LICENSE.
package generate

import (
	"encoding/binary"
	"fmt"
	"sort"

	"prettiest/internal/table"
)

type parseItem struct{ production, dot, lookahead int }

type parserBuilder struct {
	c           *compiler
	productions []table.Production
	byHead      [][]int
	first       []map[int]bool
	nullable    []bool
	augmented   int
}

func (c *compiler) buildParser() error {
	b := &parserBuilder{c: c, productions: append([]table.Production{}, c.language.Productions...), byHead: make([][]int, len(c.language.Symbols)), first: make([]map[int]bool, len(c.language.Symbols)), nullable: make([]bool, len(c.language.Symbols))}
	b.augmented = len(b.productions)
	b.productions = append(b.productions, table.Production{Head: -1, Body: []int{c.language.Start}})
	for id, s := range c.language.Symbols {
		b.first[id] = map[int]bool{}
		if s.Terminal {
			b.first[id][id] = true
		}
	}
	for i, p := range c.language.Productions {
		b.byHead[p.Head] = append(b.byHead[p.Head], i)
	}
	for changed := true; changed; {
		changed = false
		for _, p := range c.language.Productions {
			if err := c.step(1); err != nil {
				return err
			}
			allNullable := true
			for _, s := range p.Body {
				if err := c.step(len(b.first[s]) + 1); err != nil {
					return err
				}
				for t := range b.first[s] {
					if !b.first[p.Head][t] {
						b.first[p.Head][t] = true
						changed = true
					}
				}
				if !b.nullable[s] {
					allNullable = false
					break
				}
			}
			if allNullable && !b.nullable[p.Head] {
				b.nullable[p.Head] = true
				changed = true
			}
		}
	}
	for id, s := range c.language.Symbols {
		if s.Terminal {
			continue
		}
		if b.nullable[id] && (c.auxiliary[id] || id != c.language.Start) {
			return fmt.Errorf("grammar.rules.%s: non-start syntactic rule or repetition matches the empty string", s.Name)
		}
		if len(b.byHead[id]) == 0 || len(b.first[id]) == 0 && !b.nullable[id] {
			return fmt.Errorf("grammar.rules.%s: no productive productions", s.Name)
		}
	}
	start, err := b.closure([]parseItem{{b.augmented, 0, 0}})
	if err != nil {
		return err
	}
	sets := [][]parseItem{start}
	ids := map[string]int{itemKey(start): 0}
	c.language.States = append(c.language.States, table.State{})
	for stateID := 0; stateID < len(sets); stateID++ {
		if err := c.step(1); err != nil {
			return err
		}
		items := sets[stateID]
		kernels := map[int][]parseItem{}
		actions := map[int][]table.Action{}
		for _, item := range items {
			if err := c.step(1); err != nil {
				return err
			}
			p := b.productions[item.production]
			if item.dot < len(p.Body) {
				s := p.Body[item.dot]
				kernels[s] = append(kernels[s], parseItem{item.production, item.dot + 1, item.lookahead})
			} else if item.production == b.augmented {
				actions[0] = append(actions[0], table.Action{Symbol: 0, Kind: table.Accept})
			} else {
				actions[item.lookahead] = append(actions[item.lookahead], table.Action{Symbol: item.lookahead, Kind: table.Reduce, Value: item.production})
			}
		}
		var symbols []int
		for s := range kernels {
			symbols = append(symbols, s)
		}
		sort.Ints(symbols)
		var gotos []table.Goto
		for _, s := range symbols {
			next, e := b.closure(kernels[s])
			if e != nil {
				return e
			}
			key := itemKey(next)
			id, ok := ids[key]
			if !ok {
				if len(sets) >= maxStates {
					return fmt.Errorf("grammar generation: parse state limit exceeded (%d)", maxStates)
				}
				id = len(sets)
				ids[key] = id
				sets = append(sets, next)
				c.language.States = append(c.language.States, table.State{})
			}
			if c.language.Symbols[s].Terminal {
				actions[s] = append(actions[s], table.Action{Symbol: s, Kind: table.Shift, Value: id})
			} else {
				gotos = append(gotos, table.Goto{Symbol: s, State: id})
			}
		}
		var tokens []int
		for t := range actions {
			tokens = append(tokens, t)
		}
		sort.Ints(tokens)
		var resolved []table.Action
		for _, t := range tokens {
			a, e := b.resolve(stateID, t, actions[t], items)
			if e != nil {
				return e
			}
			resolved = append(resolved, a)
		}
		if err := c.entry(len(resolved) + len(gotos)); err != nil {
			return err
		}
		c.language.States[stateID] = table.State{Actions: resolved, Gotos: gotos}
	}
	return nil
}

func itemKey(items []parseItem) string {
	var key []byte
	for _, i := range items {
		key = binary.AppendUvarint(key, uint64(i.production))
		key = binary.AppendUvarint(key, uint64(i.dot))
		key = binary.AppendUvarint(key, uint64(i.lookahead))
	}
	return string(key)
}

func (b *parserBuilder) closure(kernel []parseItem) ([]parseItem, error) {
	seen := make(map[parseItem]bool)
	var items []parseItem
	add := func(i parseItem) {
		if !seen[i] {
			seen[i] = true
			items = append(items, i)
		}
	}
	for _, i := range kernel {
		add(i)
	}
	for index := 0; index < len(items); index++ {
		if err := b.c.step(1); err != nil {
			return nil, err
		}
		i := items[index]
		p := b.productions[i.production]
		if i.dot == len(p.Body) {
			continue
		}
		next := p.Body[i.dot]
		if b.c.language.Symbols[next].Terminal {
			continue
		}
		look := map[int]bool{}
		nullable := true
		for _, s := range p.Body[i.dot+1:] {
			if err := b.c.step(len(b.first[s]) + 1); err != nil {
				return nil, err
			}
			for t := range b.first[s] {
				look[t] = true
			}
			if !b.nullable[s] {
				nullable = false
				break
			}
		}
		if nullable {
			look[i.lookahead] = true
		}
		for _, prod := range b.byHead[next] {
			for t := range look {
				if err := b.c.step(1); err != nil {
					return nil, err
				}
				add(parseItem{prod, 0, t})
				if len(items) > maxEntries {
					return nil, fmt.Errorf("grammar generation: parse item limit exceeded (%d)", maxEntries)
				}
			}
		}
	}
	sort.Slice(items, func(i, j int) bool {
		a, z := items[i], items[j]
		if a.production != z.production {
			return a.production < z.production
		}
		if a.dot != z.dot {
			return a.dot < z.dot
		}
		return a.lookahead < z.lookahead
	})
	return items, nil
}

func (b *parserBuilder) resolve(state, token int, actions []table.Action, items []parseItem) (table.Action, error) {
	if b.c.extended {
		return b.resolveStatic(state, token, actions, items)
	}
	return b.resolveLegacy(state, token, actions, items)
}

func (b *parserBuilder) resolveLegacy(state, token int, actions []table.Action, items []parseItem) (table.Action, error) {
	unique := make([]table.Action, 0, len(actions))
	for _, a := range actions {
		found := false
		for _, u := range unique {
			found = found || u == a
		}
		if !found {
			unique = append(unique, a)
		}
	}
	if len(unique) == 1 {
		return unique[0], nil
	}
	// Upstream retains auxiliary-repeat shift/reduce alternatives and tags the
	// shift as is_repetition. B01 has no GLR stack: reduce this binary grouping
	// ambiguity deterministically; hidden flattening yields the same children.
	aux := -1
	onlyRepeat := true
	for _, i := range items {
		p := b.productions[i.production]
		conflicts := i.dot == len(p.Body) && i.lookahead == token
		if i.dot > 0 && i.dot < len(p.Body) && b.first[p.Body[i.dot]][token] {
			conflicts = true
		}
		if !conflicts {
			continue
		}
		if p.Head < 0 || !b.c.auxiliary[p.Head] || aux >= 0 && aux != p.Head {
			onlyRepeat = false
			break
		}
		aux = p.Head
	}
	var reductions []table.Action
	var shifts int
	for _, a := range unique {
		if a.Kind == table.Shift {
			shifts++
		}
		if a.Kind == table.Reduce {
			reductions = append(reductions, a)
		}
	}
	if onlyRepeat && aux >= 0 && len(unique) == 2 && shifts == 1 && len(reductions) == 1 {
		p := b.productions[reductions[0].Value]
		if p.Head == aux && len(p.Body) == 2 && p.Body[0] == aux && p.Body[1] == aux {
			return reductions[0], nil
		}
	}
	var paths []string
	for _, a := range reductions {
		paths = append(paths, b.c.productionPaths[a.Value])
	}
	return table.Action{}, fmt.Errorf("grammar generation: unresolved conflict in state %d on %q (rules %v); conflict/GLR support deferred", state, b.c.language.Symbols[token].Name, paths)
}
