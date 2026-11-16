package parse

import (
	"sort"
	"strconv"
	"unicode/utf8"

	"prettiest/internal/table"
)

type cursor struct {
	byte  int
	point point
}

type point struct {
	row    int
	column int
}

type token struct {
	symbol int
	start  cursor
	end    cursor
	extra  bool
	eof    bool
	error  bool
}

type lexer struct {
	parser *runtime
}

// next maps parser.c contextual lex dispatch to a generated DFA; cursor
// advancement follows lexer.c's LF row and byte-column accounting. The pinned
// sources are at Tree-sitter commit 3fb7be49145acfb07e33b61ed5689e2b6771b2e9.
// DFAState.Live is a reverse-reachability summary that prunes states which
// cannot accept any token valid for the current parse state.
func (l lexer) next(state int, skippedExtra bool) (token, error) {
	return l.nextMode(state, skippedExtra, false)
}

func (l lexer) nextMode(state int, skippedExtra, recovery bool) (token, error) {
	p := l.parser
	start := p.position
	p.lexFailure = start
	if start.byte == len(p.source) {
		return token{symbol: 0, start: start, end: start, eof: true}, nil
	}

	p.epoch++
	if p.epoch == 0 {
		for index := range p.eligible {
			if err := p.tick(); err != nil {
				return token{}, err
			}
			p.eligible[index] = 0
		}
		p.epoch = 1
	}
	if recovery {
		for _, symbol := range p.language.RecoveryTokens {
			if err := p.tick(); err != nil {
				return token{}, err
			}
			p.eligible[symbol] = p.epoch
		}
	} else {
		for _, action := range p.language.States[state].Actions {
			if err := p.tick(); err != nil {
				return token{}, err
			}
			p.eligible[action.Symbol] = p.epoch
		}
	}
	for _, symbol := range p.language.Extras {
		if err := p.tick(); err != nil {
			return token{}, err
		}
		p.eligible[symbol] = p.epoch
	}
	canMatch, err := p.liveMatches(0, skippedExtra)
	if err != nil {
		return token{}, err
	}
	if !canMatch {
		return token{}, p.incomplete(start, unexpected(p.source, start.byte), p.language.States[state])
	}

	best, found := table.LexAccept{}, false
	bestEnd := cursor{}
	current := start
	dfaState := 0
	for current.byte < len(p.source) {
		if err := p.tick(); err != nil {
			return token{}, err
		}
		r, size := utf8.DecodeRuneInString(p.source[current.byte:])
		if p.reuse != nil {
			p.reuse.stats.LexedBytes += size
		}
		if r == utf8.RuneError && size == 1 {
			if p.recoveryMode && found {
				break
			}
			return token{}, p.incomplete(current, "invalid UTF-8", p.language.States[state])
		}
		next, ok := transition(p.language.Lexer[dfaState].Transitions, r)
		if !ok {
			break
		}
		canMatch, err := p.liveMatches(next, skippedExtra)
		if err != nil {
			return token{}, err
		}
		if !canMatch {
			break
		}
		current = advance(current, r, size)
		p.lexFailure = current
		dfaState = next
		for _, accept := range p.language.Lexer[dfaState].Accept {
			if err := p.tick(); err != nil {
				return token{}, err
			}
			if p.eligible[accept.Symbol] != p.epoch {
				continue
			}
			if skippedExtra && p.language.Symbols[accept.Symbol].Immediate {
				continue
			}
			if !found || better(accept, current, best, bestEnd, start) {
				best = accept
				bestEnd = current
				found = true
			}
		}
	}

	if !found {
		return token{}, p.incomplete(start, unexpected(p.source, start.byte), p.language.States[state])
	}
	return token{
		symbol: best.Symbol,
		start:  start,
		end:    bestEnd,
		extra:  p.extra[best.Symbol],
	}, nil
}

func (p *runtime) liveMatches(state int, skippedExtra bool) (bool, error) {
	for _, symbol := range p.language.Lexer[state].Live {
		if err := p.tick(); err != nil {
			return false, err
		}
		if p.eligible[symbol] != p.epoch {
			continue
		}
		if skippedExtra && p.language.Symbols[symbol].Immediate {
			continue
		}
		return true, nil
	}
	return false, nil
}

func transition(transitions []table.Transition, r rune) (int, bool) {
	index := sort.Search(len(transitions), func(i int) bool {
		return transitions[i].Hi >= r
	})
	if index == len(transitions) || transitions[index].Lo > r {
		return 0, false
	}
	return transitions[index].State, true
}

func better(candidate table.LexAccept, candidateEnd cursor, current table.LexAccept, currentEnd cursor, start cursor) bool {
	if candidate.Precedence != current.Precedence {
		return candidate.Precedence > current.Precedence
	}
	candidateLength := candidateEnd.byte - start.byte
	currentLength := currentEnd.byte - start.byte
	if candidateLength != currentLength {
		return candidateLength > currentLength
	}
	if candidate.Literal != current.Literal {
		return candidate.Literal
	}
	return candidate.Order < current.Order
}

func advance(pos cursor, r rune, size int) cursor {
	pos.byte += size
	if r == '\n' {
		pos.point.row++
		pos.point.column = 0
	} else {
		pos.point.column += size
	}
	return pos
}

func unexpected(source string, offset int) string {
	if offset >= len(source) {
		return "end of input"
	}
	r, size := utf8.DecodeRuneInString(source[offset:])
	if r == utf8.RuneError && size == 1 {
		return "invalid UTF-8"
	}
	return "character " + quoteRune(r)
}

func quoteRune(r rune) string {
	return strconv.QuoteRune(r)
}
