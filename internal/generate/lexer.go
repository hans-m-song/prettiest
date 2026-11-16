// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/prepare_grammar/expand_tokens.rs, nfa.rs and
// build_tables/build_lex_table.rs. MIT; see third_party/tree-sitter/LICENSE.
// Go regexp/syntax supplies lexical HIR only; generated tables do all matching.
package generate

import (
	"encoding/binary"
	"fmt"
	"regexp/syntax"
	"sort"
	"strings"
	"unicode"

	"prettiest/internal/table"
)

func unicodePattern(pattern, path string) (string, error) {
	var out strings.Builder
	inClass := false
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		if !inClass && ch == '(' && i+1 < len(pattern) && pattern[i+1] == '?' && (i+2 >= len(pattern) || pattern[i+2] != ':') {
			return "", fmt.Errorf("%s: lexical inline flags, lookaround and named captures unsupported in B01", path)
		}
		if ch == '\\' && i+1 < len(pattern) {
			i++
			escaped := pattern[i]
			switch escaped {
			case 'd':
				if inClass {
					out.WriteString(decimalNumber)
				} else {
					out.WriteString("[" + decimalNumber + "]")
				}
			case 'D':
				if inClass {
					return "", fmt.Errorf("%s: Unicode \\D within a character class unsupported in B01", path)
				}
				out.WriteString("[^" + decimalNumber + "]")
			case 's':
				if inClass {
					out.WriteString(whiteSpace)
				} else {
					out.WriteString("[" + whiteSpace + "]")
				}
			case 'S':
				if inClass {
					return "", fmt.Errorf("%s: Unicode \\S within a character class unsupported in B01", path)
				}
				out.WriteString("[^" + whiteSpace + "]")
			case 'w', 'W', 'b', 'B':
				return "", fmt.Errorf("%s: Unicode word classes/boundaries unsupported in B01", path)
			case 'p', 'P':
				return "", fmt.Errorf("%s: Unicode property escapes unsupported in B01; use the supported \\d/\\s classes", path)
			default:
				out.WriteByte('\\')
				out.WriteByte(escaped)
			}
			continue
		}
		if ch == '[' {
			if inClass {
				return "", fmt.Errorf("%s: nested lexical character classes unsupported in B01", path)
			}
			inClass = true
		}
		if inClass && i+1 < len(pattern) && ((ch == '&' && pattern[i+1] == '&') || (ch == '-' && pattern[i+1] == '-') || (ch == '~' && pattern[i+1] == '~')) {
			return "", fmt.Errorf("%s: lexical character class set operations unsupported in B01", path)
		}
		if ch == ']' {
			inClass = false
		}
		out.WriteByte(ch)
	}
	return out.String(), nil
}

type nfaEdge struct {
	lo, hi rune
	target int
}
type nfaState struct {
	epsilon []int
	edges   []nfaEdge
	accept  []table.LexAccept
	token   int
}

func (c *compiler) buildLexer() error {
	nfa := []nfaState{{}}
	tokenStarts := make(map[int]int, len(c.tokens))
	for _, token := range c.tokens {
		if err := c.step(len(token.expression) + 1); err != nil {
			return err
		}
		re, err := syntax.Parse(token.expression, syntax.Perl)
		if err != nil {
			return fmt.Errorf("%s: unsupported or invalid lexical pattern: %w", token.path, err)
		}
		if err := c.validateRegex(re, token.path); err != nil {
			return err
		}
		// Compile allocates its instruction slice without a length guard. Bound
		// that allocation before Simplify/Compile, including the leading fail
		// and trailing match instructions shared by every program.
		if _, err := c.regexInstructions(re, token.path, maxEntries-len(nfa)-2); err != nil {
			return err
		}
		program, err := syntax.Compile(re.Simplify())
		if err != nil {
			return fmt.Errorf("%s: compiling lexical pattern: %w", token.path, err)
		}
		if len(program.Inst) > maxEntries-len(nfa) {
			return fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", token.path, maxEntries)
		}
		base := len(nfa)
		tokenStarts[token.accept.Symbol] = base + program.Start
		nfa = append(nfa, make([]nfaState, len(program.Inst))...)
		nfa[0].epsilon = append(nfa[0].epsilon, base+program.Start)
		for index, inst := range program.Inst {
			if err := c.step(1); err != nil {
				return err
			}
			state := &nfa[base+index]
			state.token = token.accept.Symbol
			switch inst.Op {
			case syntax.InstAlt, syntax.InstAltMatch:
				state.epsilon = []int{base + int(inst.Out), base + int(inst.Arg)}
			case syntax.InstCapture, syntax.InstNop:
				state.epsilon = []int{base + int(inst.Out)}
			case syntax.InstMatch:
				state.accept = []table.LexAccept{token.accept}
			case syntax.InstFail:
			case syntax.InstRune, syntax.InstRune1:
				if len(inst.Rune) == 1 {
					first := inst.Rune[0]
					state.edges = append(state.edges, nfaEdge{first, first, base + int(inst.Out)})
					// regexp/syntax also introduces FoldCase when factoring exact
					// alternatives such as e|E. Materialize that finite rune set.
					if inst.Arg&uint32(syntax.FoldCase) != 0 {
						for ch := unicode.SimpleFold(first); ch != first; ch = unicode.SimpleFold(ch) {
							state.edges = append(state.edges, nfaEdge{ch, ch, base + int(inst.Out)})
						}
					}
				} else {
					for i := 0; i < len(inst.Rune); i += 2 {
						state.edges = append(state.edges, nfaEdge{inst.Rune[i], inst.Rune[i+1], base + int(inst.Out)})
					}
				}
			case syntax.InstRuneAny:
				state.edges = []nfaEdge{{0, unicode.MaxRune, base + int(inst.Out)}}
			case syntax.InstRuneAnyNotNL:
				state.edges = []nfaEdge{{0, '\n' - 1, base + int(inst.Out)}, {'\n' + 1, unicode.MaxRune, base + int(inst.Out)}}
			default:
				return fmt.Errorf("%s: unsupported lexical instruction %s", token.path, inst.Op)
			}
		}
	}
	if err := c.buildRecoveryTokens(nfa, tokenStarts); err != nil {
		return err
	}
	// Each lexical NFA component belongs to exactly one token. Mark only
	// instructions with a path to that token's completion, including through
	// epsilon edges. This gives exact contextual liveness for each DFA subset.
	reverse := make([][]int, len(nfa))
	var queue []int
	productive := make([]bool, len(nfa))
	for id, state := range nfa {
		if err := c.step(1 + len(state.epsilon) + len(state.edges)); err != nil {
			return err
		}
		if len(state.accept) > 0 {
			productive[id] = true
			queue = append(queue, id)
		}
		for _, next := range state.epsilon {
			reverse[next] = append(reverse[next], id)
		}
		for _, edge := range state.edges {
			reverse[edge.target] = append(reverse[edge.target], id)
		}
	}
	for index := 0; index < len(queue); index++ {
		id := queue[index]
		if err := c.step(1 + len(reverse[id])); err != nil {
			return err
		}
		for _, previous := range reverse[id] {
			if !productive[previous] {
				productive[previous] = true
				queue = append(queue, previous)
			}
		}
	}
	closure := func(seed []int) ([]int, error) {
		seen := make(map[int]bool)
		stack := append([]int{}, seed...)
		var result []int
		for len(stack) > 0 {
			if err := c.step(1); err != nil {
				return nil, err
			}
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[id] {
				continue
			}
			seen[id] = true
			result = append(result, id)
			stack = append(stack, nfa[id].epsilon...)
		}
		sort.Ints(result)
		return result, nil
	}
	start, err := closure([]int{0})
	if err != nil {
		return err
	}
	for _, id := range start {
		if len(nfa[id].accept) > 0 {
			symbol := nfa[id].accept[0].Symbol
			return fmt.Errorf("grammar.rules.%s: lexical token matches the empty string", c.language.Symbols[symbol].Name)
		}
	}
	sets := [][]int{start}
	ids := map[string]int{nfaKey(start): 0}
	c.language.Lexer = []table.DFAState{{}}
	for index := 0; index < len(sets); index++ {
		if err := c.step(1); err != nil {
			return err
		}
		var accepts []table.LexAccept
		liveSet := map[int]bool{}
		var edges []nfaEdge
		var boundaries []rune
		for _, id := range sets[index] {
			if err := c.step(1); err != nil {
				return err
			}
			if productive[id] && nfa[id].token != 0 {
				liveSet[nfa[id].token] = true
			}
			accepts = append(accepts, nfa[id].accept...)
			edges = append(edges, nfa[id].edges...)
			for _, e := range nfa[id].edges {
				boundaries = append(boundaries, e.lo, e.hi+1)
			}
		}
		var live []int
		for id := range liveSet {
			live = append(live, id)
		}
		sort.Ints(live)
		sort.Slice(accepts, func(i, j int) bool {
			a, z := accepts[i], accepts[j]
			if a.Precedence != z.Precedence {
				return a.Precedence > z.Precedence
			}
			if a.Literal != z.Literal {
				return a.Literal
			}
			return a.Order < z.Order
		})
		// Keep every completion. The runtime filters by the parser's valid token
		// set before comparing precedence, match length, specificity and order.
		var transitions []table.Transition
		sort.Slice(boundaries, func(i, j int) bool { return boundaries[i] < boundaries[j] })
		for i := 0; i+1 < len(boundaries); i++ {
			lo, hi := boundaries[i], boundaries[i+1]-1
			if lo > hi {
				continue
			}
			var targets []int
			for _, e := range edges {
				if err := c.step(1); err != nil {
					return err
				}
				if e.lo <= lo && e.hi >= lo {
					targets = append(targets, e.target)
				}
			}
			if len(targets) == 0 {
				continue
			}
			next, e := closure(targets)
			if e != nil {
				return e
			}
			key := nfaKey(next)
			state, ok := ids[key]
			if !ok {
				if len(sets) >= maxStates {
					return fmt.Errorf("grammar generation: lexer state limit exceeded (%d)", maxStates)
				}
				state = len(sets)
				ids[key] = state
				sets = append(sets, next)
				c.language.Lexer = append(c.language.Lexer, table.DFAState{})
			}
			if len(transitions) > 0 && transitions[len(transitions)-1].State == state && transitions[len(transitions)-1].Hi+1 == lo {
				transitions[len(transitions)-1].Hi = hi
			} else {
				transitions = append(transitions, table.Transition{Lo: lo, Hi: hi, State: state})
			}
		}
		if err := c.entry(len(accepts) + len(transitions) + len(live)); err != nil {
			return err
		}
		c.language.Lexer[index] = table.DFAState{Accept: accepts, Transitions: transitions, Live: live}
	}
	return nil
}

func nfaKey(ids []int) string {
	var key []byte
	for _, id := range ids {
		key = binary.AppendUvarint(key, uint64(id))
	}
	return string(key)
}

func (c *compiler) validateRegex(r *syntax.Regexp, path string) error {
	if err := c.step(1); err != nil {
		return err
	}
	switch r.Op {
	case syntax.OpNoMatch, syntax.OpEmptyMatch, syntax.OpLiteral, syntax.OpCharClass, syntax.OpAnyCharNotNL, syntax.OpAnyChar, syntax.OpCapture, syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpConcat, syntax.OpAlternate:
	case syntax.OpRepeat:
		if !c.extended {
			return fmt.Errorf("%s: lexical regex operation %s unsupported in B01", path, r.Op)
		}
	default:
		return fmt.Errorf("%s: lexical regex operation %s unsupported in B01", path, r.Op)
	}
	for _, child := range r.Sub {
		if err := c.validateRegex(child, path); err != nil {
			return err
		}
	}
	return nil
}

// regexInstructions conservatively bounds the Go regexp/syntax program before
// any instruction allocation. Counted repetitions are expanded in the bound
// before Simplify can allocate their copies.
func (c *compiler) regexInstructions(r *syntax.Regexp, path string, limit int) (int, error) {
	if err := c.step(1 + len(r.Rune)); err != nil {
		return 0, err
	}
	count := 0
	switch r.Op {
	case syntax.OpNoMatch:
	case syntax.OpLiteral:
		count = len(r.Rune)
		if count == 0 {
			count = 1
		}
	case syntax.OpEmptyMatch, syntax.OpCharClass, syntax.OpAnyCharNotNL, syntax.OpAnyChar:
		count = 1
	case syntax.OpCapture:
		count = 2
	case syntax.OpStar:
		// A nullable child needs two alternatives: (child+)? instead of one loop.
		count = 2
	case syntax.OpPlus, syntax.OpQuest:
		count = 1
	case syntax.OpConcat:
		if len(r.Sub) == 0 {
			count = 1
		}
	case syntax.OpAlternate:
		if len(r.Sub) > 0 {
			count = len(r.Sub) - 1
		}
	case syntax.OpRepeat:
		if !c.extended {
			return 0, fmt.Errorf("%s: lexical regex operation %s unsupported in B01", path, r.Op)
		}
		if len(r.Sub) != 1 || r.Min < 0 || r.Max < -1 || (r.Max >= 0 && r.Min > r.Max) {
			return 0, fmt.Errorf("%s: invalid counted lexical repetition", path)
		}
		// syntax.Parse already enforces its 1000-count and nested-repeat limits.
		if limit < 0 {
			return 0, fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", path, maxEntries)
		}
		if r.Max == 0 {
			count = 1 // Simplify replaces x{0} with EmptyMatch.
		} else {
			child, err := c.regexInstructions(r.Sub[0], path, limit)
			if err != nil {
				return 0, err
			}
			if r.Max >= 0 {
				if r.Max > 0 && child > limit/r.Max {
					return 0, fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", path, maxEntries)
				}
				count = r.Max * child
				optional := r.Max - r.Min
				if optional > limit-count {
					return 0, fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", path, maxEntries)
				}
				count += optional
			} else {
				copies := r.Min
				if copies < 1 {
					copies = 1
				}
				if child > limit/copies {
					return 0, fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", path, maxEntries)
				}
				count = copies * child
				if 2 > limit-count {
					return 0, fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", path, maxEntries)
				}
				count += 2 // Covers the loop and a nullable-child alternative.
			}
		}
		if count > limit {
			return 0, fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", path, maxEntries)
		}
		if err := c.step(count); err != nil {
			return 0, err
		}
		return count, nil
	default:
		return 0, fmt.Errorf("%s: lexical regex operation %s unsupported in B01", path, r.Op)
	}
	if count > limit {
		return 0, fmt.Errorf("%s: lexical NFA state limit exceeded (%d)", path, maxEntries)
	}
	for _, child := range r.Sub {
		n, err := c.regexInstructions(child, path, limit-count)
		if err != nil {
			return 0, err
		}
		// The recursive limit guarantees this addition stays within the bound.
		count += n
	}
	return count, nil
}
