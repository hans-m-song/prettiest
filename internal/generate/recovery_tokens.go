package generate

import (
	"encoding/binary"
	"fmt"
)

// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/build_tables.rs and build_tables/{coincident_tokens,
// token_conflicts}.rs; separator expansion follows prepare_grammar/expand_tokens.rs.
// Copyright (c) 2018 Max Brunsfeld. MIT; see third_party/tree-sitter/LICENSE.

const (
	recoveryMatchesPrefix uint8 = 1 << iota
	recoveryMatchesContinuation
	recoveryMatchesValidContinuation
	recoveryMatchesSeparators
	recoveryMatchesSameString
	recoveryMatchesDifferentString
)

type recoveryRange struct {
	lo rune
	hi rune
}

type recoveryEdge struct {
	lo         rune
	hi         rune
	target     int
	separator  bool
	precedence int
}

type recoveryCompletion struct {
	token      int
	precedence int
}

type recoveryState struct {
	epsilon []int
	edges   []recoveryEdge
	accepts []recoveryCompletion
	owner   int
}

type recoveryTransition struct {
	characters recoveryRange
	states     []int
	separator  bool
	precedence int
}

func (c *compiler) buildRecoveryTokens(nfa []nfaState, tokenStarts map[int]int) error {
	tokenCount := len(c.tokens)
	if tokenCount > 0 && tokenCount > maxEntries/tokenCount {
		return fmt.Errorf("grammar generation: recovery-token pair limit exceeded (%d)", maxEntries)
	}
	if tokenCount > 0 {
		if tokenCount*tokenCount > maxEntries/2 {
			return fmt.Errorf("grammar generation: recovery-token matrix limit exceeded (%d)", maxEntries)
		}
		if err := c.entry(2 * tokenCount * tokenCount); err != nil {
			return err
		}
	}

	tokenIndex := make(map[int]int, tokenCount)
	for index, token := range c.tokens {
		tokenIndex[token.accept.Symbol] = index
	}

	context, err := c.buildRecoveryContext()
	if err != nil {
		return err
	}
	following := make([]bool, tokenCount*tokenCount)
	for i, row := range context.following {
		for j, present := range row {
			if err := c.step(1); err != nil {
				return err
			}
			following[i*tokenCount+j] = present
		}
	}
	states, starts, err := c.recoveryAutomaton(nfa, tokenStarts, tokenIndex)
	if err != nil {
		return err
	}
	startingChars, err := c.recoveryStartingCharacters(states, starts)
	if err != nil {
		return err
	}
	followingChars, err := c.recoveryFollowingCharacters(following, startingChars, tokenCount)
	if err != nil {
		return err
	}

	conflicts := make([]uint8, tokenCount*tokenCount)
	for i := 0; i < tokenCount; i++ {
		for j := 0; j < i; j++ {
			if err := c.step(1); err != nil {
				return err
			}
			left, right, err := c.recoveryConflictStatus(states, starts, followingChars, i, j)
			if err != nil {
				return err
			}
			conflicts[i*tokenCount+j] = left
			conflicts[j*tokenCount+i] = right
		}
	}

	conflictFree := make([]bool, tokenCount)
	for i := 0; i < tokenCount; i++ {
		conflictsWithOther := false
		for j := 0; j < tokenCount; j++ {
			if err := c.step(1); err != nil {
				return err
			}
			if i == j || context.coincident[i][j] {
				continue
			}
			if recoveryMatchesShorterOrLonger(conflicts, tokenCount, i, j) {
				conflictsWithOther = true
				break
			}
		}
		conflictFree[i] = !conflictsWithOther
	}

	eligible := make(map[int]bool, tokenCount+len(c.language.Extras)+1)
	eligible[0] = true
	for _, extra := range c.language.Extras {
		eligible[extra] = true
	}
	for i, token := range c.tokens {
		if conflictFree[i] {
			eligible[token.accept.Symbol] = true
			continue
		}
		for candidate, isConflictFree := range conflictFree {
			if err := c.step(1); err != nil {
				return err
			}
			if !isConflictFree || context.coincident[i][candidate] ||
				!recoveryDoesConflict(conflicts, tokenCount, i, candidate) {
				continue
			}
			// The pinned generator preserves tokens that are preferred as
			// keywords and the grammar's word token. B01 has neither construct.
			goto excluded
		}
		eligible[token.accept.Symbol] = true
	excluded:
	}

	c.language.RecoveryTokens = c.language.RecoveryTokens[:0]
	for symbol := range c.language.Symbols {
		if err := c.step(1); err != nil {
			return err
		}
		if eligible[symbol] {
			c.language.RecoveryTokens = append(c.language.RecoveryTokens, symbol)
		}
	}
	return c.entry(len(c.language.RecoveryTokens))
}

func (c *compiler) recoveryAutomaton(nfa []nfaState, tokenStarts map[int]int, tokenIndex map[int]int) ([]recoveryState, []int, error) {
	states := make([]recoveryState, len(nfa))
	originalStates := make([][]int, len(c.tokens))
	for id := 1; id < len(nfa); id++ {
		if err := c.step(1); err != nil {
			return nil, nil, err
		}
		index, ok := tokenIndex[nfa[id].token]
		if !ok {
			return nil, nil, fmt.Errorf("grammar generation: lexical NFA state %d has no token owner", id)
		}
		originalStates[index] = append(originalStates[index], id)
		state := recoveryState{owner: index, epsilon: append([]int(nil), nfa[id].epsilon...)}
		for _, edge := range nfa[id].edges {
			if err := c.step(1); err != nil {
				return nil, nil, err
			}
			for _, chars := range recoveryScalarRanges(edge.lo, edge.hi) {
				state.edges = append(state.edges, recoveryEdge{lo: chars.lo, hi: chars.hi, target: edge.target, precedence: c.tokens[index].accept.Precedence})
			}
		}
		for _, accept := range nfa[id].accept {
			acceptIndex, ok := tokenIndex[accept.Symbol]
			if !ok {
				return nil, nil, fmt.Errorf("grammar generation: lexical accept %d has no token owner", accept.Symbol)
			}
			state.accepts = append(state.accepts, recoveryCompletion{token: acceptIndex, precedence: accept.Precedence})
		}
		states[id] = state
	}

	starts := make([]int, len(c.tokens))
	for index, token := range c.tokens {
		start, ok := tokenStarts[token.accept.Symbol]
		if !ok || start <= 0 || start >= len(states) {
			return nil, nil, fmt.Errorf("grammar generation: lexical token %d has no NFA start state", token.accept.Symbol)
		}
		starts[index] = start
	}
	for owner, token := range c.tokens {
		if c.language.Symbols[token.accept.Symbol].Immediate {
			continue
		}
		if len(states) >= maxEntries {
			return nil, nil, fmt.Errorf("grammar generation: recovery NFA state limit exceeded (%d)", maxEntries)
		}
		prefix := len(states)
		states = append(states, recoveryState{owner: owner, epsilon: []int{starts[owner]}})
		for _, extra := range c.separators {
			extraIndex, ok := tokenIndex[extra]
			if !ok {
				return nil, nil, fmt.Errorf("grammar generation: terminal extra %d has no lexical variable", extra)
			}
			oldStates := originalStates[extraIndex]
			if len(oldStates) > maxEntries-len(states) {
				return nil, nil, fmt.Errorf("grammar generation: recovery NFA state limit exceeded (%d)", maxEntries)
			}
			cloned := make(map[int]int, len(oldStates))
			for _, old := range oldStates {
				if err := c.step(1); err != nil {
					return nil, nil, err
				}
				cloned[old] = len(states)
				states = append(states, recoveryState{owner: owner})
			}
			for _, old := range oldStates {
				if err := c.step(1); err != nil {
					return nil, nil, err
				}
				copyState := &states[cloned[old]]
				for _, next := range nfa[old].epsilon {
					newNext, ok := cloned[next]
					if !ok {
						return nil, nil, fmt.Errorf("grammar generation: separator NFA leaves its token at state %d", old)
					}
					copyState.epsilon = append(copyState.epsilon, newNext)
				}
				for _, edge := range nfa[old].edges {
					newNext, ok := cloned[edge.target]
					if !ok {
						return nil, nil, fmt.Errorf("grammar generation: separator NFA leaves its token at state %d", old)
					}
					for _, chars := range recoveryScalarRanges(edge.lo, edge.hi) {
						copyState.edges = append(copyState.edges, recoveryEdge{lo: chars.lo, hi: chars.hi, target: newNext, separator: true, precedence: c.tokens[extraIndex].accept.Precedence})
					}
				}
				if len(nfa[old].accept) > 0 {
					copyState.epsilon = append(copyState.epsilon, prefix)
				}
			}
			root, ok := cloned[tokenStarts[extra]]
			if !ok {
				return nil, nil, fmt.Errorf("grammar generation: terminal extra %d has no NFA root", extra)
			}
			states[prefix].epsilon = append(states[prefix].epsilon, root)
		}
		starts[owner] = prefix
	}
	return states, starts, nil
}

func (c *compiler) recoveryStartingCharacters(states []recoveryState, starts []int) ([]recoveryCharacters, error) {
	result := make([]recoveryCharacters, len(starts))
	for index, start := range starts {
		closure, err := c.recoveryClosure(states, []int{start})
		if err != nil {
			return nil, err
		}
		var chars recoveryCharacters
		for _, stateID := range closure {
			for _, edge := range states[stateID].edges {
				if err := c.step(1); err != nil {
					return nil, err
				}
				chars = append(chars, recoveryRange{lo: edge.lo, hi: edge.hi})
			}
		}
		result[index], err = c.normalizeRecoveryCharacters(chars)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (c *compiler) recoveryFollowingCharacters(following []bool, starting []recoveryCharacters, tokenCount int) ([]recoveryCharacters, error) {
	result := make([]recoveryCharacters, tokenCount)
	for token := 0; token < tokenCount; token++ {
		var chars recoveryCharacters
		for next := 0; next < tokenCount; next++ {
			if !following[token*tokenCount+next] {
				continue
			}
			if err := c.step(1 + len(starting[next])); err != nil {
				return nil, err
			}
			chars = append(chars, starting[next]...)
		}
		var err error
		result[token], err = c.normalizeRecoveryCharacters(chars)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (c *compiler) recoveryConflictStatus(states []recoveryState, starts []int, following []recoveryCharacters, i, j int) (uint8, uint8, error) {
	initial, err := c.recoveryClosure(states, []int{starts[i], starts[j]})
	if err != nil {
		return 0, 0, err
	}
	queue := [][]int{initial}
	initialKey, err := c.recoveryStateKey(initial)
	if err != nil {
		return 0, 0, err
	}
	visited := map[string]struct{}{initialKey: {}}
	var status [2]uint8
	for len(queue) > 0 {
		if err := c.step(1); err != nil {
			return 0, 0, err
		}
		current := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		firstOwner := states[current[0]].owner
		oneOwner := true
		for _, stateID := range current[1:] {
			if err := c.step(1); err != nil {
				return 0, 0, err
			}
			if states[stateID].owner != firstOwner {
				oneOwner = false
				break
			}
		}
		if oneOwner {
			if firstOwner == i {
				status[0] |= recoveryMatchesDifferentString
			} else if firstOwner == j {
				status[1] |= recoveryMatchesDifferentString
			} else {
				return 0, 0, fmt.Errorf("grammar generation: recovery NFA has an unrelated token state")
			}
			continue
		}

		withinSeparator := false
		for _, stateID := range current {
			for _, edge := range states[stateID].edges {
				if err := c.step(1); err != nil {
					return 0, 0, err
				}
				withinSeparator = withinSeparator || edge.separator
			}
		}
		var completion recoveryCompletion
		completion.token = -1
		seenCompletions := make(map[int]bool, 2)
		for _, stateID := range current {
			for _, candidate := range states[stateID].accepts {
				if seenCompletions[candidate.token] {
					continue
				}
				seenCompletions[candidate.token] = true
				if withinSeparator {
					if candidate.token == i {
						status[0] |= recoveryMatchesSeparators
					} else {
						status[1] |= recoveryMatchesSeparators
					}
				}
				if completion.token < 0 {
					completion = candidate
					continue
				}
				if completion.token == candidate.token {
					continue
				}
				if c.recoveryPrefers(completion.token, candidate.token) {
					if completion.token == i {
						status[0] |= recoveryMatchesSameString
					} else {
						status[1] |= recoveryMatchesSameString
					}
				} else {
					completion = candidate
					if completion.token == i {
						status[0] |= recoveryMatchesSameString
					} else {
						status[1] |= recoveryMatchesSameString
					}
				}
			}
		}

		transitions, err := c.recoveryTransitions(states, current)
		if err != nil {
			return 0, 0, err
		}
		for _, transition := range transitions {
			if completion.token >= 0 {
				advanced := -1
				containsCompleted := false
				for _, stateID := range transition.states {
					if err := c.step(1); err != nil {
						return 0, 0, err
					}
					owner := states[stateID].owner
					if owner == completion.token {
						containsCompleted = true
					} else {
						advanced = owner
					}
				}
				if advanced >= 0 && !containsCompleted {
					preferred, err := c.recoveryPrefersTransition(transition, completion, withinSeparator, states)
					if err != nil {
						return 0, 0, err
					}
					if preferred {
						entry, other := 0, j
						if advanced != i {
							entry, other = 1, i
						}
						status[entry] |= recoveryMatchesContinuation
						overlaps, err := c.recoveryIntersects(transition.characters, following[other])
						if err != nil {
							return 0, 0, err
						}
						if overlaps {
							status[entry] |= recoveryMatchesValidContinuation
						}
					} else {
						if completion.token == i {
							status[0] |= recoveryMatchesPrefix
						} else {
							status[1] |= recoveryMatchesPrefix
						}
					}
				}
			}
			key, err := c.recoveryStateKey(transition.states)
			if err != nil {
				return 0, 0, err
			}
			if _, seen := visited[key]; seen {
				continue
			}
			if len(visited) >= maxEntries {
				return 0, 0, fmt.Errorf("grammar generation: recovery conflict-state limit exceeded (%d)", maxEntries)
			}
			if err := c.step(1); err != nil {
				return 0, 0, err
			}
			visited[key] = struct{}{}
			queue = append(queue, transition.states)
		}
	}
	return status[0], status[1], nil
}

func (c *compiler) recoveryPrefers(left, right int) bool {
	a, b := c.tokens[left], c.tokens[right]
	if a.accept.Precedence != b.accept.Precedence {
		return a.accept.Precedence > b.accept.Precedence
	}
	if a.implicitPrecedence != b.implicitPrecedence {
		return a.implicitPrecedence > b.implicitPrecedence
	}
	return a.accept.Order < b.accept.Order
}

func (c *compiler) recoveryPrefersTransition(transition recoveryTransition, completed recoveryCompletion, withinSeparator bool, states []recoveryState) (bool, error) {
	if transition.precedence < completed.precedence {
		return false, nil
	}
	if transition.precedence != completed.precedence {
		return true, nil
	}
	if transition.separator {
		return false, nil
	}
	if withinSeparator {
		for _, stateID := range transition.states {
			if err := c.step(1); err != nil {
				return false, err
			}
			if states[stateID].owner == completed.token {
				return true, nil
			}
		}
		return false, nil
	}
	return true, nil
}

func (c *compiler) recoveryTransitions(states []recoveryState, stateSet []int) ([]recoveryTransition, error) {
	var boundaries []int
	for _, stateID := range stateSet {
		for _, edge := range states[stateID].edges {
			if err := c.step(1); err != nil {
				return nil, err
			}
			if len(boundaries) > maxEntries-2 {
				return nil, fmt.Errorf("grammar generation: recovery transition boundary limit exceeded")
			}
			boundaries = append(boundaries, int(edge.lo), int(edge.hi)+1)
		}
	}
	if len(boundaries) == 0 {
		return nil, nil
	}
	if err := c.step(len(boundaries)); err != nil {
		return nil, err
	}
	if err := sortRecovery(c, boundaries, func(a, b int) bool { return a < b }); err != nil {
		return nil, err
	}
	unique := boundaries[:0]
	for _, boundary := range boundaries {
		if err := c.step(1); err != nil {
			return nil, err
		}
		if len(unique) == 0 || unique[len(unique)-1] != boundary {
			unique = append(unique, boundary)
		}
	}
	var result []recoveryTransition
	for index := 0; index+1 < len(unique); index++ {
		lo, hi := rune(unique[index]), rune(unique[index+1]-1)
		if lo > hi {
			continue
		}
		var targets []int
		separator, hasEdge := true, false
		precedence := -int(^uint(0)>>1) - 1
		for _, stateID := range stateSet {
			for _, edge := range states[stateID].edges {
				if err := c.step(1); err != nil {
					return nil, err
				}
				if edge.lo > lo || edge.hi < lo {
					continue
				}
				hasEdge = true
				separator = separator && edge.separator
				if edge.precedence > precedence {
					precedence = edge.precedence
				}
				targets = append(targets, edge.target)
			}
		}
		if !hasEdge {
			continue
		}
		next, err := c.recoveryClosure(states, targets)
		if err != nil {
			return nil, err
		}
		if len(next) == 0 {
			continue
		}
		result = append(result, recoveryTransition{characters: recoveryRange{lo: lo, hi: hi}, states: next, separator: separator, precedence: precedence})
	}
	return result, nil
}

func (c *compiler) recoveryClosure(states []recoveryState, seeds []int) ([]int, error) {
	seen := make(map[int]bool, len(seeds))
	stack := append([]int(nil), seeds...)
	var result []int
	for len(stack) > 0 {
		if err := c.step(1); err != nil {
			return nil, err
		}
		last := len(stack) - 1
		stateID := stack[last]
		stack = stack[:last]
		if seen[stateID] {
			continue
		}
		if stateID < 0 || stateID >= len(states) {
			return nil, fmt.Errorf("grammar generation: recovery NFA transition is out of range")
		}
		seen[stateID] = true
		result = append(result, stateID)
		stack = append(stack, states[stateID].epsilon...)
	}
	if err := sortRecovery(c, result, func(a, b int) bool { return a < b }); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *compiler) recoveryStateKey(states []int) (string, error) {
	var key []byte
	for _, state := range states {
		if err := c.step(1); err != nil {
			return "", err
		}
		key = binary.AppendUvarint(key, uint64(state))
	}
	return string(key), nil
}

func recoveryDoesConflict(status []uint8, n, i, j int) bool {
	return status[i*n+j]&(recoveryMatchesValidContinuation|recoveryMatchesSeparators|recoveryMatchesSameString) != 0
}

func recoveryMatchesShorterOrLonger(status []uint8, n, i, j int) bool {
	forward := status[i*n+j]
	reverse := status[j*n+i]
	return forward&(recoveryMatchesValidContinuation|recoveryMatchesSeparators) != 0 && reverse&recoveryMatchesSeparators == 0
}

type recoveryCharacters []recoveryRange

func (c *compiler) recoveryIntersects(characters recoveryRange, other recoveryCharacters) (bool, error) {
	for _, candidate := range other {
		if err := c.step(1); err != nil {
			return false, err
		}
		if candidate.lo > characters.hi {
			break
		}
		if candidate.hi >= characters.lo {
			return true, nil
		}
	}
	return false, nil
}

func (c *compiler) normalizeRecoveryCharacters(characters recoveryCharacters) (recoveryCharacters, error) {
	if len(characters) < 2 {
		return characters, nil
	}
	if err := sortRecovery(c, characters, func(a, b recoveryRange) bool {
		if a.lo != b.lo {
			return a.lo < b.lo
		}
		return a.hi < b.hi
	}); err != nil {
		return nil, err
	}
	result := characters[:1]
	for _, next := range characters[1:] {
		if err := c.step(1); err != nil {
			return nil, err
		}
		last := &result[len(result)-1]
		if next.lo <= last.hi+1 {
			if next.hi > last.hi {
				last.hi = next.hi
			}
			continue
		}
		result = append(result, next)
	}
	return result, nil
}

// Bottom-up merging keeps source-sized generator sorts cancellable and charged.
func sortRecovery[T any](c *compiler, values []T, less func(T, T) bool) error {
	if len(values) < 2 {
		return c.step(1)
	}
	if len(values) > maxEntries {
		return fmt.Errorf("grammar generation: recovery sort limit exceeded")
	}
	if err := c.step(len(values)); err != nil {
		return err
	}
	buffer := make([]T, len(values))
	for width := 1; width < len(values); width *= 2 {
		for start := 0; start < len(values); start += 2 * width {
			middle, end := min(start+width, len(values)), min(start+2*width, len(values))
			left, right := start, middle
			for at := start; at < end; at++ {
				if err := c.step(1); err != nil {
					return err
				}
				if left < middle && (right == end || !less(values[right], values[left])) {
					buffer[at] = values[left]
					left++
				} else {
					buffer[at] = values[right]
					right++
				}
			}
		}
		for i := range values {
			if err := c.step(1); err != nil {
				return err
			}
			values[i] = buffer[i]
		}
	}
	return nil
}

func recoveryScalarRanges(lo, hi rune) []recoveryRange {
	if hi < lo || hi < 0 || lo > 0x10ffff {
		return nil
	}
	if lo < 0 {
		lo = 0
	}
	if hi > 0x10ffff {
		hi = 0x10ffff
	}
	var result []recoveryRange
	if lo < 0xd800 {
		end := hi
		if end > 0xd7ff {
			end = 0xd7ff
		}
		if lo <= end {
			result = append(result, recoveryRange{lo: lo, hi: end})
		}
	}
	if hi > 0xdfff {
		start := lo
		if start < 0xe000 {
			start = 0xe000
		}
		if start <= hi {
			result = append(result, recoveryRange{lo: start, hi: hi})
		}
	}
	return result
}
