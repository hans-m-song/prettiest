// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/{rules,prepare_grammar,build_tables/{item,build_parse_table}}.rs.
// Copyright (c) 2018 Max Brunsfeld. MIT; see third_party/tree-sitter/LICENSE.
package generate

import (
	"cmp"
	"fmt"

	"prettiest/internal/grammar"
	"prettiest/internal/table"
)

type precedenceKind uint8

const (
	noPrecedence precedenceKind = iota
	integerPrecedence
	namedPrecedence
)

type precedence struct {
	kind    precedenceKind
	integer int
	name    string
}

type precedenceEntry struct {
	symbol bool
	name   string
}

func rulePrecedence(r *grammar.Rule) precedence {
	if r.PrecedenceName != "" {
		return precedence{kind: namedPrecedence, name: r.PrecedenceName}
	}
	return precedence{kind: integerPrecedence, integer: r.Precedence}
}

func (c *compiler) preparePrecedenceOrder(g *grammar.Grammar) error {
	type pair struct{ first, second precedenceEntry }
	seen := make(map[pair]bool)
	for groupIndex, group := range g.Precedences {
		if err := c.entry(1 + len(group)); err != nil {
			return err
		}
		entries := make([]precedenceEntry, len(group))
		for i, r := range group {
			if err := c.step(1); err != nil {
				return err
			}
			entry := precedenceEntry{name: r.Value}
			if r.Type == "SYMBOL" {
				entry = precedenceEntry{symbol: true, name: r.Name}
			}
			entries[i] = entry
		}
		for i, first := range entries {
			for j := i + 1; j < len(entries); j++ {
				if err := c.step(1); err != nil {
					return err
				}
				second := entries[j]
				if first == second {
					continue
				}
				// Canonicalize fresh copies for every pair. The pin swaps its
				// loop variable in place, missing z>b in [z,a,b], [b,z].
				key, forward := pair{first, second}, true
				if precedenceEntryLess(second, first) {
					key, forward = pair{second, first}, false
				}
				if previous, ok := seen[key]; ok {
					if previous != forward {
						return fmt.Errorf("grammar.precedences[%d]: conflicting orderings for %s and %s", groupIndex, displayPrecedenceEntry(first), displayPrecedenceEntry(second))
					}
				} else {
					if err := c.entry(1); err != nil {
						return err
					}
					seen[key] = forward
				}
			}
		}
		c.precedenceOrder = append(c.precedenceOrder, entries)
	}
	return nil
}

func precedenceEntryLess(a, b precedenceEntry) bool {
	if a.symbol != b.symbol {
		return !a.symbol
	}
	return a.name < b.name
}

func displayPrecedenceEntry(entry precedenceEntry) string {
	if entry.symbol {
		return "$." + entry.name
	}
	return fmt.Sprintf("%q", entry.name)
}

func (c *compiler) comparePrecedence(left precedence, leftSymbols []int, right precedence, rightSymbols []int) (int, error) {
	if err := c.step(1); err != nil {
		return 0, err
	}
	// Only integers and None participate in the numeric comparison. In
	// particular, an integer must not become a global rank for a named value.
	switch {
	case left.kind == integerPrecedence && right.kind == integerPrecedence && (left.integer != 0 || right.integer != 0):
		return cmp.Compare(left.integer, right.integer), nil
	case left.kind == integerPrecedence && right.kind == noPrecedence && left.integer != 0:
		return cmp.Compare(left.integer, 0), nil
	case left.kind == noPrecedence && right.kind == integerPrecedence && right.integer != 0:
		return cmp.Compare(0, right.integer), nil
	}
	for _, group := range c.precedenceOrder {
		sawLeft, sawRight := false, false
		for _, entry := range group {
			if err := c.step(1 + len(leftSymbols) + len(rightSymbols)); err != nil {
				return 0, err
			}
			if c.precedenceEntryMatches(entry, left, leftSymbols) {
				sawLeft = true
				if sawRight {
					return -1, nil
				}
			} else if c.precedenceEntryMatches(entry, right, rightSymbols) {
				sawRight = true
				if sawLeft {
					return 1, nil
				}
			}
		}
	}
	return 0, nil
}

func (c *compiler) precedenceEntryMatches(entry precedenceEntry, value precedence, symbols []int) bool {
	if !entry.symbol {
		return value.kind == namedPrecedence && value.name == entry.name
	}
	declared, ok := c.names[entry.name]
	if !ok {
		return false
	}
	for _, symbol := range symbols {
		if symbol == declared {
			return true
		}
	}
	return false
}

// Ordered groups define a partial comparison, so filtering completed items depends
// on their insertion order. Use the pin's completed ParseItem/ItemContent order,
// not the grammar's production ID and not the precedence comparison itself.
func (b *parserBuilder) orderCompletedActions(actions []table.Action) ([]table.Action, error) {
	if len(actions) < 2 {
		return actions, nil
	}
	if err := b.c.step(len(actions)); err != nil {
		return nil, err
	}
	ordered := make([]table.Action, 0, len(actions))
	for _, action := range actions {
		if err := b.c.step(1); err != nil {
			return nil, err
		}
		if action.Kind == table.Reduce || action.Kind == table.Accept {
			ordered = append(ordered, action)
		}
	}
	if len(ordered) < 2 {
		return actions, nil
	}
	if err := b.c.step(len(ordered)); err != nil {
		return nil, err
	}
	scratch := make([]table.Action, len(ordered))
	for width := 1; width < len(ordered); width *= 2 {
		for start := 0; start < len(ordered); start += 2 * width {
			middle, end := min(start+width, len(ordered)), min(start+2*width, len(ordered))
			left, right := start, middle
			for next := start; next < end; next++ {
				if err := b.c.step(1); err != nil {
					return nil, err
				}
				takeLeft := right == end
				if left < middle && right < end {
					order, err := b.compareCompletedItems(ordered[left], ordered[right])
					if err != nil {
						return nil, err
					}
					takeLeft = order <= 0
				}
				if takeLeft {
					scratch[next] = ordered[left]
					left++
				} else {
					scratch[next] = ordered[right]
					right++
				}
			}
		}
		for i := range ordered {
			if err := b.c.step(1); err != nil {
				return nil, err
			}
			ordered[i] = scratch[i]
		}
	}
	for _, action := range actions {
		if err := b.c.step(1); err != nil {
			return nil, err
		}
		if action.Kind != table.Reduce && action.Kind != table.Accept {
			ordered = append(ordered, action)
		}
	}
	return ordered, nil
}

func (b *parserBuilder) completedProduction(action table.Action) int {
	if action.Kind == table.Accept {
		return b.augmented
	}
	return action.Value
}

func (b *parserBuilder) compareCompletedItems(leftAction, rightAction table.Action) (int, error) {
	if err := b.c.step(1); err != nil {
		return 0, err
	}
	left, right := b.completedProduction(leftAction), b.completedProduction(rightAction)
	a, z := b.productions[left], b.productions[right]
	if order := cmp.Compare(len(a.Body), len(z.Body)); order != 0 {
		return order, nil
	}
	// The augmented head has no declared rule identity (-1 here), but the
	// pinned ParseItem ranks its u32::MAX variable index after ordinary heads.
	aHead, zHead := a.Head, z.Head
	if left == b.augmented {
		aHead = len(b.c.language.Symbols)
	}
	if right == b.augmented {
		zHead = len(b.c.language.Symbols)
	}
	if order := cmp.Compare(aHead, zHead); order != 0 {
		return order, nil
	}
	aStep := b.itemPrecedence(parseItem{production: left, dot: len(a.Body)})
	zStep := b.itemPrecedence(parseItem{production: right, dot: len(z.Body)})
	if order := cmp.Compare(aStep.precedence.kind, zStep.precedence.kind); order != 0 {
		return order, nil
	}
	if order := cmp.Compare(aStep.precedence.integer, zStep.precedence.integer); order != 0 {
		return order, nil
	}
	if order := cmp.Compare(aStep.precedence.name, zStep.precedence.name); order != 0 {
		return order, nil
	}
	if order := cmp.Compare(aStep.assoc, zStep.assoc); order != 0 {
		return order, nil
	}
	for i := range a.Body {
		if err := b.c.step(1); err != nil {
			return 0, err
		}
		var aAlias, zAlias table.Alias
		if len(a.Aliases) != 0 {
			aAlias = a.Aliases[i]
		}
		if len(z.Aliases) != 0 {
			zAlias = z.Aliases[i]
		}
		// Empty names encode None, which sorts before every valid Some.
		if order := cmp.Compare(aAlias.Name, zAlias.Name); order != 0 {
			return order, nil
		}
		if aAlias.Named != zAlias.Named {
			if aAlias.Named {
				return 1, nil
			}
			return -1, nil
		}
		if order := cmp.Compare(productionField(a, i), productionField(z, i)); order != 0 {
			return order, nil
		}
	}
	return 0, nil
}

func productionField(production table.Production, index int) string {
	if len(production.Fields) == 0 {
		return ""
	}
	return production.Fields[index]
}
