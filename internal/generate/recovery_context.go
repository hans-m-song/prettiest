package generate

import "fmt"

// recoveryContext contains the grammar-derived token relations used by the
// error-mode conflict analysis. Both matrices are indexed by c.tokens order.
type recoveryContext struct {
	following  [][]bool
	coincident [][]bool
}

// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/build_tables.rs::get_following_tokens and
// crates/generate/src/build_tables/coincident_tokens.rs::CoincidentTokenIndex.
// Copyright (c) 2018 Max Brunsfeld. MIT; see third_party/tree-sitter/LICENSE.
func (c *compiler) buildRecoveryContext() (*recoveryContext, error) {
	tokenCount := len(c.tokens)
	if tokenCount > 0 && tokenCount > maxEntries/2/tokenCount {
		return nil, fmt.Errorf("grammar generation: recovery context matrix limit exceeded (%d)", maxEntries)
	}
	if err := c.entry(2 * tokenCount * tokenCount); err != nil {
		return nil, err
	}

	tokenIndex := make(map[int]int, tokenCount)
	for index, token := range c.tokens {
		if err := c.step(1); err != nil {
			return nil, err
		}
		tokenIndex[token.accept.Symbol] = index
	}

	following, err := c.recoveryFollowingMatrix(tokenIndex, tokenCount)
	if err != nil {
		return nil, err
	}
	coincident, err := c.recoveryCoincidentMatrix(tokenIndex, tokenCount)
	if err != nil {
		return nil, err
	}
	return &recoveryContext{following: following, coincident: coincident}, nil
}

func (c *compiler) recoveryFollowingMatrix(tokenIndex map[int]int, tokenCount int) ([][]bool, error) {
	symbolCount := len(c.language.Symbols)
	first := make([]map[int]struct{}, symbolCount)
	last := make([]map[int]struct{}, symbolCount)
	for id, symbol := range c.language.Symbols {
		if err := c.step(1); err != nil {
			return nil, err
		}
		first[id] = make(map[int]struct{})
		last[id] = make(map[int]struct{})
		if symbol.Terminal && id != 0 {
			if err := c.entry(2); err != nil {
				return nil, err
			}
			first[id][id] = struct{}{}
			last[id][id] = struct{}{}
		}
	}
	nullable := make([]bool, symbolCount)
	add := func(target map[int]struct{}, symbol int) (bool, error) {
		if _, exists := target[symbol]; exists {
			return false, nil
		}
		if err := c.entry(1); err != nil {
			return false, err
		}
		target[symbol] = struct{}{}
		return true, nil
	}

	for changed := true; changed; {
		changed = false
		for _, production := range c.language.Productions {
			if err := c.step(1); err != nil {
				return nil, err
			}
			if production.Head < 0 || production.Head >= symbolCount {
				return nil, fmt.Errorf("grammar generation: production has invalid head %d", production.Head)
			}
			allNullable := true
			for _, symbol := range production.Body {
				if symbol < 0 || symbol >= symbolCount {
					return nil, fmt.Errorf("grammar generation: production has invalid symbol %d", symbol)
				}
				for terminal := range first[symbol] {
					if err := c.step(1); err != nil {
						return nil, err
					}
					added, err := add(first[production.Head], terminal)
					if err != nil {
						return nil, err
					}
					changed = changed || added
				}
				if !nullable[symbol] {
					allNullable = false
					break
				}
			}
			if allNullable && !nullable[production.Head] {
				nullable[production.Head] = true
				changed = true
			}
			for index := len(production.Body) - 1; index >= 0; index-- {
				symbol := production.Body[index]
				for terminal := range last[symbol] {
					if err := c.step(1); err != nil {
						return nil, err
					}
					added, err := add(last[production.Head], terminal)
					if err != nil {
						return nil, err
					}
					changed = changed || added
				}
				if !nullable[symbol] {
					break
				}
			}
		}
	}

	following := make([][]bool, tokenCount)
	for index := range following {
		if err := c.step(1); err != nil {
			return nil, err
		}
		following[index] = make([]bool, tokenCount)
	}
	for _, production := range c.language.Productions {
		if err := c.step(1); err != nil {
			return nil, err
		}
		for index := 0; index+1 < len(production.Body); index++ {
			if err := c.step(1); err != nil {
				return nil, err
			}
			left := last[production.Body[index]]
			right := first[production.Body[index+1]]
			for leftSymbol := range left {
				if err := c.step(1); err != nil {
					return nil, err
				}
				leftIndex, ok := tokenIndex[leftSymbol]
				if !ok {
					continue
				}
				for rightSymbol := range right {
					if err := c.step(1); err != nil {
						return nil, err
					}
					rightIndex, ok := tokenIndex[rightSymbol]
					if ok {
						following[leftIndex][rightIndex] = true
					}
				}
			}
		}
	}

	for _, extra := range c.language.Extras {
		extraIndex, ok := tokenIndex[extra]
		if !ok {
			return nil, fmt.Errorf("grammar generation: terminal extra %d has no lexical variable", extra)
		}
		for token := 0; token < tokenCount; token++ {
			if err := c.step(1); err != nil {
				return nil, err
			}
			following[token][extraIndex] = true
			following[extraIndex][token] = true
		}
	}
	return following, nil
}

func (c *compiler) recoveryCoincidentMatrix(tokenIndex map[int]int, tokenCount int) ([][]bool, error) {
	coincident := make([][]bool, tokenCount)
	for index := range coincident {
		if err := c.step(1); err != nil {
			return nil, err
		}
		coincident[index] = make([]bool, tokenCount)
	}
	for _, state := range c.language.States {
		present := make([]bool, tokenCount)
		for _, action := range state.Actions {
			if err := c.step(1); err != nil {
				return nil, err
			}
			if index, ok := tokenIndex[action.Symbol]; ok {
				present[index] = true
			}
		}
		// Upstream inserts terminal extra actions in every ordinary parser
		// state before computing coincidence. The local table keeps extras in
		// Language.Extras, so include them in each state here.
		for _, symbol := range c.language.Extras {
			if err := c.step(1); err != nil {
				return nil, err
			}
			if index, ok := tokenIndex[symbol]; ok {
				present[index] = true
			}
		}
		var members []int
		for index, exists := range present {
			if err := c.step(1); err != nil {
				return nil, err
			}
			if exists {
				members = append(members, index)
			}
		}
		for index, left := range members {
			for _, right := range members[index:] {
				if err := c.step(1); err != nil {
					return nil, err
				}
				coincident[left][right] = true
				coincident[right][left] = true
			}
		}
	}
	return coincident, nil
}
