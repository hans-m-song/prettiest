// Package width translates Prettier's pinned get-string-width utility, including
// its ASCII shortcut, emoji replacement and nonspacing/enclosing mark handling.
package width

import (
	"context"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"

	"prettiest/internal/work"
)

type emojiOpcode uint8

const (
	emojiFail emojiOpcode = iota
	emojiRune
	emojiAlt
	emojiNop
	emojiMatch
)

type emojiInstruction struct {
	op       emojiOpcode
	out, arg uint32
	runes    []rune
}

type meter struct {
	ctx    context.Context
	budget *work.Budget
}

func (m meter) use(n int) error {
	if err := m.ctx.Err(); err != nil {
		return err
	}
	return m.budget.Use(n)
}

func (m meter) inRanges(r rune, ranges []rune) (bool, error) {
	lo, hi := 0, len(ranges)/2
	for lo < hi {
		if err := m.use(1); err != nil {
			return false, err
		}
		mid := lo + (hi-lo)/2
		if r < ranges[mid*2] {
			hi = mid
		} else if r > ranges[mid*2+1] {
			lo = mid + 1
		} else {
			return true, nil
		}
	}
	return false, nil
}

// unitCursor consumes UTF-16 code units directly from valid UTF-8, preserving
// emoji-regex's non-u JavaScript regexp semantics without surrogate strings.
type unitCursor struct {
	offset int
	low    rune
}

func (c unitCursor) next(text string) (rune, unitCursor, bool) {
	if c.low != 0 {
		r := c.low
		c.low = 0
		return r, c, true
	}
	if c.offset == len(text) {
		return 0, c, false
	}
	r, n := utf8.DecodeRuneInString(text[c.offset:])
	c.offset += n
	if r > 0xffff {
		high, low := utf16.EncodeRune(r)
		c.low = low
		return high, c, true
	}
	return r, c, true
}

// matchEmoji is an ordered finite VM. Out is tried before Arg, retaining
// ECMAScript's alternative order and greedy optional branches. Unlike a generic
// regexp call, every transition and range search checks the request's budget.
func (m meter) matchEmoji(text string, start int) (int, error) {
	type state struct {
		pc     uint32
		cursor unitCursor
	}
	pending := []state{{pc: emojiStart, cursor: unitCursor{offset: start}}}
	for len(pending) > 0 {
		if err := m.use(1); err != nil {
			return 0, err
		}
		s := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		i := emojiProgram[s.pc]
		switch i.op {
		case emojiMatch:
			if s.cursor.low != 0 {
				return 0, fmt.Errorf("emoji matcher ended inside surrogate pair")
			}
			return s.cursor.offset, nil
		case emojiAlt:
			pending = append(pending, state{pc: i.arg, cursor: s.cursor}, state{pc: i.out, cursor: s.cursor})
		case emojiNop:
			pending = append(pending, state{pc: i.out, cursor: s.cursor})
		case emojiRune:
			r, next, ok := s.cursor.next(text)
			if !ok {
				continue
			}
			if len(i.runes) == 1 {
				if r == i.runes[0] {
					pending = append(pending, state{pc: i.out, cursor: next})
				}
			} else {
				matches, err := m.inRanges(r, i.runes)
				if err != nil {
					return 0, err
				}
				if matches {
					pending = append(pending, state{pc: i.out, cursor: next})
				}
			}
		case emojiFail:
		default:
			return 0, fmt.Errorf("unsupported generated emoji instruction %d", i.op)
		}
	}
	return start, nil
}

func (m meter) narrow(r rune) (bool, error) {
	lo, hi := 0, len(narrowEmoji)
	for lo < hi {
		if err := m.use(1); err != nil {
			return false, err
		}
		mid := lo + (hi-lo)/2
		if r < narrowEmoji[mid] {
			hi = mid
		} else if r > narrowEmoji[mid] {
			lo = mid + 1
		} else {
			return true, nil
		}
	}
	return false, nil
}

// Measure returns the pinned utility's display width. Invalid UTF-8 is an
// operational error; JSON callers validate source before document construction.
// Combining-mark tables are explicitly frozen to Unicode17.0; see provenance.
func Measure(ctx context.Context, text string, budget *work.Budget) (int, error) {
	if ctx == nil {
		return 0, fmt.Errorf("width requires a context")
	}
	if budget == nil {
		budget = work.New(ctx)
	}
	m := meter{ctx: ctx, budget: budget}
	if err := m.use(0); err != nil {
		return 0, err
	}
	ascii := true
	for i := 0; i < len(text); i++ {
		if err := m.use(1); err != nil {
			return 0, err
		}
		// DEL is intentionally included: the upstream fast path covers
		// U+0020..U+007F, even though its slow path ignores DEL.
		if text[i] < 0x20 || text[i] > 0x7f {
			ascii = false
			break
		}
	}
	if ascii {
		return len(text), nil
	}
	result := 0
	for offset := 0; offset < len(text); {
		if err := m.use(1); err != nil {
			return 0, err
		}
		r, n := utf8.DecodeRuneInString(text[offset:])
		if r == utf8.RuneError && n == 1 {
			return 0, fmt.Errorf("display width requires valid UTF-8")
		}
		first := r
		if r > 0xffff {
			first, _ = utf16.EncodeRune(r)
		}
		canStart, err := m.inRanges(first, emojiFirstRanges[:])
		if err != nil {
			return 0, err
		}
		if canStart {
			end, err := m.matchEmoji(text, offset)
			if err != nil {
				return 0, err
			}
			if end > offset {
				w := 2
				if end == offset+n {
					narrow, err := m.narrow(r)
					if err != nil {
						return 0, err
					}
					if narrow {
						w = 1
					}
				}
				result += w
				offset = end
				continue
			}
		}
		offset += n
		if r <= 0x1f || r >= 0x7f && r <= 0x9f {
			continue
		}
		mark, err := m.inRanges(r, zeroWidthMarkRanges[:])
		if err != nil {
			return 0, err
		}
		if mark {
			continue
		}
		full, err := m.inRanges(r, fullwidthRanges[:])
		if err != nil {
			return 0, err
		}
		wide := false
		if !full {
			wide, err = m.inRanges(r, wideRanges[:])
			if err != nil {
				return 0, err
			}
		}
		if full || wide {
			result += 2
		} else {
			result++
		}
	}
	return result, nil
}
