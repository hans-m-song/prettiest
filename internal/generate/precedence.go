// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/{rules,prepare_grammar/flatten_grammar}.rs and
// crates/generate/src/build_tables/{item,build_parse_table}.rs.
// Copyright (c) 2018 Max Brunsfeld. MIT; see third_party/tree-sitter/LICENSE.
package generate

import (
	"context"
	"fmt"
	"slices"

	"prettiest/internal/grammar"
	"prettiest/internal/table"
)

type associativity uint8

const (
	nonAssociative associativity = iota
	leftAssociative
	rightAssociative
)

// A step governs the parse position after its symbol, including the reduction
// when it is the last step. None and integer zero retain distinct identities.
type precedenceStep struct {
	precedence precedence
	assoc      associativity
}

type flattenContext struct {
	precedenceStep
	field string
	alias table.Alias
}

type normalizedProduction struct {
	production table.Production
	steps      []precedenceStep
}

// CompileExtended opts into integer and ordered named/symbol syntactic precedence,
// associativity and production-edge aliases. Other M03 frontend features fail, including
// in unused rules. It does not enable GLR, scanners or TypeScript support.
func CompileExtended(ctx context.Context, source []byte) (*table.Language, error) {
	g, err := grammar.DecodeExtended(ctx, source)
	if err != nil {
		return nil, err
	}
	return compileGrammar(ctx, source, g, true)
}

func (c *compiler) validateExtended(g *grammar.Grammar) error {
	for _, metadata := range []struct {
		name string
		used bool
	}{
		{"externals", len(g.Externals) != 0},
		{"conflicts", len(g.Conflicts) != 0},
		{"inline", len(g.Inline) != 0},
		{"word", g.WordPresent},
	} {
		if metadata.used {
			return fmt.Errorf("grammar.%s: unsupported in extended static-precedence compilation", metadata.name)
		}
	}
	var visit func(*grammar.Rule, bool, bool) error
	visit = func(r *grammar.Rule, token, lexicalPrecedence bool) error {
		if err := c.step(1); err != nil {
			return err
		}
		if r.FlagsPresent {
			return fmt.Errorf("%s.flags: pattern flags unsupported in extended compilation", r.Path)
		}
		if token && r.PrecedenceName != "" {
			return fmt.Errorf("%s.value: named lexical precedence unsupported in extended compilation", r.Path)
		}
		switch r.Type {
		case "PREC_DYNAMIC":
			return fmt.Errorf("%s: %s unsupported in extended compilation", r.Path, r.Type)
		case "ALIAS":
			if token {
				return fmt.Errorf("%s: ALIAS inside lexical token unsupported", r.Path)
			}
		case "PREC_LEFT", "PREC_RIGHT":
			if token {
				return fmt.Errorf("%s: syntactic associativity inside lexical token unsupported", r.Path)
			}
		case "PREC":
			if token && !lexicalPrecedence {
				return fmt.Errorf("%s: nested lexical PREC unsupported", r.Path)
			}
		case "TOKEN", "IMMEDIATE_TOKEN":
			if token {
				return fmt.Errorf("%s: nested lexical token unsupported", r.Path)
			}
			return visit(r.Content, true, true)
		case "FIELD", "SYMBOL":
			if token {
				return fmt.Errorf("%s: %s inside lexical token unsupported", r.Path, r.Type)
			}
		case "BLANK", "STRING", "PATTERN", "CHOICE", "SEQ", "REPEAT", "REPEAT1":
		default:
			return fmt.Errorf("%s: unsupported normalization form %s", r.Path, r.Type)
		}
		if r.Content != nil {
			if err := visit(r.Content, token, false); err != nil {
				return err
			}
		}
		for _, member := range r.Members {
			if err := visit(member, token, false); err != nil {
				return err
			}
		}
		return nil
	}
	for _, rule := range g.Rules {
		if err := visit(rule.Rule, false, false); err != nil {
			return err
		}
	}
	for _, extra := range g.Extras {
		if err := visit(extra, false, false); err != nil {
			return err
		}
		if extra.Type == "ALIAS" {
			return fmt.Errorf("%s: aliased extras unsupported in extended compilation", extra.Path)
		}
	}
	return c.preparePrecedenceOrder(g)
}

func (c *compiler) extendedProductions(head int, r *grammar.Rule, path string) error {
	ps, err := c.flattenExtended(r, flattenContext{}, true)
	if err != nil {
		return err
	}
	for _, p := range ps {
		p.production.Head = head
		if err := c.extendedProduction(p, path); err != nil {
			return err
		}
	}
	return nil
}

func (c *compiler) extendedProduction(p normalizedProduction, path string) error {
	// Upstream emits one production for identical normalized paths. Metadata
	// participates in identity even though it is absent from runtime tables.
	for i, existing := range c.language.Productions {
		if err := c.step(1 + len(p.steps)); err != nil {
			return err
		}
		if existing.Head == p.production.Head && slices.Equal(existing.Body, p.production.Body) && slices.Equal(existing.Fields, p.production.Fields) && slices.Equal(existing.Aliases, p.production.Aliases) && slices.Equal(c.productionSteps[i], p.steps) {
			return nil
		}
	}
	if err := c.production(p.production, path); err != nil {
		return err
	}
	c.productionSteps = append(c.productionSteps, p.steps)
	return nil
}

func (c *compiler) flattenExtended(r *grammar.Rule, ctx flattenContext, atEnd bool) ([]normalizedProduction, error) {
	if err := c.step(1); err != nil {
		return nil, err
	}
	single := func(id int) []normalizedProduction {
		p := table.Production{Body: []int{id}, Fields: []string{ctx.field}}
		if ctx.alias.Name != "" {
			p.Aliases = []table.Alias{ctx.alias}
		}
		return []normalizedProduction{{production: p, steps: []precedenceStep{ctx.precedenceStep}}}
	}
	switch r.Type {
	case "BLANK":
		return []normalizedProduction{{}}, nil
	case "SYMBOL":
		id, ok := c.names[r.Name]
		if !ok {
			return nil, fmt.Errorf("%s: unknown symbol %q", r.Path, r.Name)
		}
		return single(id), nil
	case "STRING", "PATTERN", "TOKEN", "IMMEDIATE_TOKEN":
		id, err := c.token(r)
		if err != nil {
			return nil, err
		}
		return single(id), nil
	case "FIELD", "ALIAS", "PREC", "PREC_LEFT", "PREC_RIGHT":
		inner := ctx
		var hasPrecedence, hasAssoc, hasField, hasAlias bool
		content := r
		// RulePool::metadata_with merges adjacent non-token metadata when
		// decoding: outer wrappers replace the corresponding inner values.
		// A token is a boundary; metadata outside it remains syntactic.
		for content.Type == "FIELD" || content.Type == "ALIAS" || content.Type == "PREC" || content.Type == "PREC_LEFT" || content.Type == "PREC_RIGHT" {
			if err := c.step(1); err != nil {
				return nil, err
			}
			if content.Type == "FIELD" {
				if !hasField {
					inner.field = content.Name
					hasField = true
				}
			} else if content.Type == "ALIAS" {
				if !hasAlias {
					inner.alias = table.Alias{Name: content.Value, Named: content.Named}
					hasAlias = true
				}
			} else {
				if !hasPrecedence {
					inner.precedence = rulePrecedence(content)
					hasPrecedence = true
				}
				if !hasAssoc && content.Type != "PREC" {
					inner.assoc = leftAssociative
					if content.Type == "PREC_RIGHT" {
						inner.assoc = rightAssociative
					}
					hasAssoc = true
				}
			}
			content = content.Content
		}
		ps, err := c.flattenExtended(content, inner, atEnd)
		if err != nil {
			return nil, err
		}
		// Metadata ends at the gap after its last symbol. At a non-tail
		// position that gap belongs to the outer context, even when a
		// later structural sibling is BLANK (upstream's at_end rule).
		if !atEnd && (hasPrecedence || hasAssoc) {
			for i := range ps {
				if len(ps[i].steps) == 0 {
					continue
				}
				last := &ps[i].steps[len(ps[i].steps)-1]
				if hasPrecedence {
					last.precedence = ctx.precedence
				}
				if hasAssoc {
					last.assoc = ctx.assoc
				}
			}
		}
		return ps, nil
	case "CHOICE":
		var out []normalizedProduction
		for _, member := range r.Members {
			ps, err := c.flattenExtended(member, ctx, atEnd)
			if err != nil {
				return nil, err
			}
			if len(ps) > maxEntries-len(out) {
				return nil, fmt.Errorf("%s: production expansion limit exceeded", r.Path)
			}
			out = append(out, ps...)
		}
		return out, nil
	case "SEQ":
		out := []normalizedProduction{{}}
		for i, member := range r.Members {
			ps, err := c.flattenExtended(member, ctx, atEnd && i+1 == len(r.Members))
			if err != nil {
				return nil, err
			}
			if len(ps) == 0 {
				return nil, nil
			}
			if len(out) > maxEntries/len(ps) {
				return nil, fmt.Errorf("%s: production expansion limit exceeded", r.Path)
			}
			var joined []normalizedProduction
			for _, a := range out {
				for _, b := range ps {
					if err := c.step(1 + len(a.steps) + len(b.steps)); err != nil {
						return nil, err
					}
					joined = append(joined, normalizedProduction{
						production: table.Production{Body: append(append([]int{}, a.production.Body...), b.production.Body...), Fields: append(append([]string{}, a.production.Fields...), b.production.Fields...), Aliases: joinAliases(a.production, b.production)},
						steps:      append(append([]precedenceStep{}, a.steps...), b.steps...),
					})
				}
			}
			out = joined
		}
		return out, nil
	case "REPEAT", "REPEAT1":
		id, ok := c.repeats[r]
		if !ok {
			var err error
			id, err = c.symbol(table.Symbol{Name: fmt.Sprintf("_repeat%d", len(c.repeats)+1), Hidden: true})
			if err != nil {
				return nil, err
			}
			c.repeats[r] = id
			c.auxiliary[id] = true
			if err := c.repeatProductions(id, r.Content, r.Path); err != nil {
				return nil, err
			}
		}
		out := single(id)
		if r.Type == "REPEAT" {
			out = append(out, normalizedProduction{})
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s: unsupported normalization form %s", r.Path, r.Type)
}

func (b *parserBuilder) itemPrecedence(item parseItem) precedenceStep {
	if item.dot == 0 || item.production == b.augmented {
		return precedenceStep{}
	}
	return b.c.productionSteps[item.production][item.dot-1]
}

func (b *parserBuilder) resolveStatic(state, token int, actions []table.Action, items []parseItem) (table.Action, error) {
	var err error
	actions, err = b.orderCompletedActions(actions)
	if err != nil {
		return table.Action{}, err
	}
	// add_actions filters completed items, including the augmented Accept item.
	var reductions, others []table.Action
	var reductionPrecedence precedence
	var reductionSymbols []int
	var hasReduction, left, right, nonAssoc bool
	for _, action := range actions {
		if err := b.c.step(1); err != nil {
			return table.Action{}, err
		}
		if action.Kind != table.Reduce && action.Kind != table.Accept {
			if !slices.Contains(others, action) {
				others = append(others, action)
			}
			continue
		}
		production := b.completedProduction(action)
		p := b.productions[production]
		metadata := b.itemPrecedence(parseItem{production: production, dot: len(p.Body)})
		order := 1
		if hasReduction {
			var err error
			order, err = b.c.comparePrecedence(metadata.precedence, []int{p.Head}, reductionPrecedence, reductionSymbols)
			if err != nil {
				return table.Action{}, err
			}
		}
		if order < 0 {
			continue
		}
		if order > 0 {
			reductions = nil
			reductionSymbols = nil
			left, right, nonAssoc = false, false, false
		}
		hasReduction = true
		reductionPrecedence = metadata.precedence
		if !slices.Contains(reductionSymbols, p.Head) {
			reductionSymbols = append(reductionSymbols, p.Head)
		}
		if !slices.Contains(reductions, action) {
			reductions = append(reductions, action)
		}
		switch metadata.assoc {
		case leftAssociative:
			left = true
		case rightAssociative:
			right = true
		default:
			nonAssoc = true
		}
	}

	// Coalesce reductions that perform the same runtime operation. Our runtime
	// obtains inherited fields from actual children, so head, arity, fields and
	// aliases determine the operation; consumed symbol IDs do not. Collect all
	// tied heads and the latest tied precedence before coalescing runtime actions.
	var unique []table.Action
	for _, action := range reductions {
		if action.Kind == table.Accept {
			if !slices.Contains(unique, action) {
				unique = append(unique, action)
			}
			continue
		}
		p := b.productions[action.Value]
		duplicate := false
		for _, existing := range unique {
			if existing.Kind != table.Reduce {
				continue
			}
			q := b.productions[existing.Value]
			if err := b.c.step(1 + len(p.Fields)); err != nil {
				return table.Action{}, err
			}
			if p.Head == q.Head && len(p.Body) == len(q.Body) && slices.Equal(p.Fields, q.Fields) && slices.Equal(p.Aliases, q.Aliases) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			unique = append(unique, action)
		}
	}
	reductions = unique
	candidates := append(append([]table.Action{}, reductions...), others...)
	if len(candidates) == 1 {
		return candidates[0], nil
	}

	// Keep the existing B01 auxiliary-repeat grouping delta. Upstream marks a
	// repeat shift and retains alternatives; these tables use a single action.
	if action, err := b.resolveLegacy(state, token, candidates, items); err == nil {
		return action, nil
	}
	if hasReduction && len(others) == 1 && others[0].Kind == table.Shift {
		var less, equal, more bool
		for _, item := range items {
			if err := b.c.step(1); err != nil {
				return table.Action{}, err
			}
			p := b.productions[item.production]
			if item.dot == 0 || item.dot == len(p.Body) || !b.first[p.Body[item.dot]][token] {
				continue
			}
			order, err := b.c.comparePrecedence(b.itemPrecedence(item).precedence, []int{p.Head}, reductionPrecedence, reductionSymbols)
			if err != nil {
				return table.Action{}, err
			}
			switch {
			case order < 0:
				less = true
			case order > 0:
				more = true
			default:
				equal = true
			}
		}
		pureRight := right && !left && !nonAssoc
		switch {
		case more && !less:
			return others[0], nil
		case less && !more:
			// Upstream preserves a right-associative tie even when another
			// shift interpretation has lower precedence.
			if equal && pureRight {
				return others[0], nil
			}
			candidates = reductions
		case !less && !more:
			if pureRight {
				return others[0], nil
			}
			if left && !right && !nonAssoc {
				candidates = reductions
			}
		}
	}
	return b.resolveLegacy(state, token, candidates, items)
}

func joinAliases(a, b table.Production) []table.Alias {
	if len(a.Aliases) == 0 && len(b.Aliases) == 0 {
		return nil
	}
	aliases := make([]table.Alias, len(a.Body)+len(b.Body))
	copy(aliases, a.Aliases)
	copy(aliases[len(a.Body):], b.Aliases)
	return aliases
}
