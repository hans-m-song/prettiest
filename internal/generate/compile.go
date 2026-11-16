// Package generate translates the B01 Tree-sitter grammar subset into Go tables.
// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/prepare_grammar.rs and
// prepare_grammar/{extract_tokens,expand_repeats,flatten_grammar}.rs.
// Copyright (c) 2018 Max Brunsfeld. MIT; see third_party/tree-sitter/LICENSE.
package generate

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"

	"prettiest/internal/grammar"
	"prettiest/internal/table"
)

const (
	maxSymbols = 4096
	maxStates  = 4096
	maxEntries = 1000000
	maxWork    = grammar.MaxWork
)

type compiler struct {
	ctx             context.Context
	work            int
	entries         int
	language        table.Language
	names           map[string]int
	tokens          []lexicalRule
	lexicalIDs      map[*grammar.Rule]int
	literals        map[string]int
	repeats         map[*grammar.Rule]int
	auxiliary       map[int]bool
	productionPaths []string
	separators      []int // Inline extras become lexical separator prefixes; named extras do not.
	extended        bool
	productionSteps [][]precedenceStep // Generator-only parse-position metadata.
	precedenceOrder [][]precedenceEntry
}

func (c *compiler) step(n int) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if n > maxWork-c.work {
		return fmt.Errorf("grammar generation: work limit exceeded (%d)", maxWork)
	}
	c.work += n
	return nil
}

func (c *compiler) entry(n int) error {
	if n > maxEntries-c.entries {
		return fmt.Errorf("grammar generation: table entry limit exceeded (%d)", maxEntries)
	}
	c.entries += n
	return c.step(n)
}

func (c *compiler) symbol(s table.Symbol) (int, error) {
	if len(c.language.Symbols) >= maxSymbols {
		return 0, fmt.Errorf("grammar generation: symbol limit exceeded (%d)", maxSymbols)
	}
	id := len(c.language.Symbols)
	c.language.Symbols = append(c.language.Symbols, s)
	return id, nil
}

func lexical(r *grammar.Rule) bool {
	switch r.Type {
	case "STRING", "PATTERN", "TOKEN", "IMMEDIATE_TOKEN":
		return true
	}
	return false
}

// Compile is build-time only. It never loads grammars at application runtime.
func Compile(ctx context.Context, source []byte) (*table.Language, error) {
	g, err := grammar.Decode(ctx, source)
	if err != nil {
		return nil, err
	}
	return compileGrammar(ctx, source, g, false)
}

func compileGrammar(ctx context.Context, source []byte, g *grammar.Grammar, extended bool) (*table.Language, error) {
	c := &compiler{ctx: ctx, work: g.DecodeWork, names: map[string]int{}, lexicalIDs: map[*grammar.Rule]int{}, literals: map[string]int{}, repeats: map[*grammar.Rule]int{}, auxiliary: map[int]bool{}}
	c.extended = extended
	if extended {
		if err := c.validateExtended(g); err != nil {
			return nil, err
		}
	}
	c.language = table.Language{Version: table.FormatVersion, Name: g.Name, GrammarSHA256: fmt.Sprintf("%x", sha256.Sum256(source)), Symbols: []table.Symbol{{Name: "end", Terminal: true, Hidden: true}}}
	for _, v := range g.Rules {
		id, e := c.symbol(table.Symbol{Name: v.Name, Named: true, Hidden: strings.HasPrefix(v.Name, "_"), Terminal: lexical(v.Rule)})
		if e != nil {
			return nil, e
		}
		c.names[v.Name] = id
	}
	c.language.Start = c.names[g.Rules[0].Name]
	for _, name := range g.Supertypes {
		id, ok := c.names[name]
		if !ok {
			return nil, fmt.Errorf("grammar.supertypes: unknown rule %q", name)
		}
		if c.language.Symbols[id].Terminal {
			return nil, fmt.Errorf("grammar.supertypes: terminal %q cannot be a supertype", name)
		}
		c.language.Symbols[id].Supertype = true
		c.language.Symbols[id].Hidden = true
	}
	// Named lexical variables retain their names instead of becoming wrappers
	// around anonymous terminals, as in upstream extract_tokens.
	for _, v := range g.Rules {
		if lexical(v.Rule) {
			id := c.names[v.Name]
			if e := c.addToken(id, v.Rule); e != nil {
				return nil, e
			}
			c.lexicalIDs[v.Rule] = id
		}
	}
	for _, v := range g.Rules {
		if lexical(v.Rule) {
			continue
		}
		id := c.names[v.Name]
		// Hidden top-level REPEAT1 becomes its own binary auxiliary rule.
		if v.Rule.Type == "REPEAT1" && c.language.Symbols[id].Hidden {
			c.auxiliary[id] = true
			if e := c.repeatProductions(id, v.Rule.Content, v.Rule.Path); e != nil {
				return nil, e
			}
			continue
		}
		if extended {
			if e := c.extendedProductions(id, v.Rule, v.Rule.Path); e != nil {
				return nil, e
			}
			continue
		}
		ps, e := c.flatten(v.Rule, "", 0)
		if e != nil {
			return nil, e
		}
		for _, p := range ps {
			p.Head = id
			if e := c.production(p, v.Rule.Path); e != nil {
				return nil, e
			}
		}
	}
	for _, r := range g.Extras {
		var id int
		if r.Type == "SYMBOL" {
			var ok bool
			id, ok = c.names[r.Name]
			if !ok {
				return nil, fmt.Errorf("%s: unknown symbol %q", r.Path, r.Name)
			}
			if !c.language.Symbols[id].Terminal {
				return nil, fmt.Errorf("%s: nonterminal extras unsupported in B01", r.Path)
			}
		} else {
			if !lexical(r) {
				return nil, fmt.Errorf("%s: nonterminal extras unsupported in B01", r.Path)
			}
			var e error
			id, e = c.token(r)
			if e != nil {
				return nil, e
			}
			c.separators = append(c.separators, id)
		}
		duplicate := false
		for _, s := range c.language.Extras {
			duplicate = duplicate || s == id
		}
		if !duplicate {
			c.language.Extras = append(c.language.Extras, id)
		}
	}
	if extended {
		if err := c.validateIndirectRecursion(); err != nil {
			return nil, err
		}
	}
	if err := c.buildParser(); err != nil {
		return nil, err
	}
	if err := c.buildLexer(); err != nil {
		return nil, err
	}
	return &c.language, nil
}

func (c *compiler) production(p table.Production, path string) error {
	if err := c.entry(1 + len(p.Body) + len(p.Aliases)); err != nil {
		return err
	}
	if len(p.Aliases) != 0 {
		c.language.Version = table.AliasFormatVersion
	}
	c.language.Productions = append(c.language.Productions, p)
	c.productionPaths = append(c.productionPaths, path)
	return nil
}

func (c *compiler) token(r *grammar.Rule) (int, error) {
	if id, ok := c.lexicalIDs[r]; ok {
		return id, nil
	}
	if r.Type == "STRING" {
		if id, ok := c.literals[r.Value]; ok {
			return id, nil
		}
	}
	name := r.Value
	if r.Type != "STRING" {
		name = fmt.Sprintf("_token%d", len(c.tokens))
	}
	id, err := c.symbol(table.Symbol{Name: name, Terminal: true, Hidden: r.Type != "STRING"})
	if err != nil {
		return 0, err
	}
	if err = c.addToken(id, r); err != nil {
		return 0, err
	}
	c.lexicalIDs[r] = id
	if r.Type == "STRING" {
		c.literals[r.Value] = id
	}
	return id, nil
}

func (c *compiler) flatten(r *grammar.Rule, field string, prec int) ([]table.Production, error) {
	if err := c.step(1); err != nil {
		return nil, err
	}
	single := func(id int) []table.Production {
		return []table.Production{{Body: []int{id}, Fields: []string{field}, Precedence: prec}}
	}
	switch r.Type {
	case "BLANK":
		return []table.Production{{Precedence: prec}}, nil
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
	case "FIELD":
		return c.flatten(r.Content, r.Name, prec)
	case "PREC":
		return nil, fmt.Errorf("%s: syntactic PREC unsupported in B01; lexical PREC is supported", r.Path)
	case "CHOICE":
		var out []table.Production
		for _, m := range r.Members {
			ps, e := c.flatten(m, field, prec)
			if e != nil {
				return nil, e
			}
			if len(ps) > maxEntries-len(out) {
				return nil, fmt.Errorf("%s: production expansion limit exceeded", r.Path)
			}
			out = append(out, ps...)
		}
		return out, nil
	case "SEQ":
		out := []table.Production{{Precedence: prec}}
		for _, m := range r.Members {
			ps, e := c.flatten(m, field, prec)
			if e != nil {
				return nil, e
			}
			if len(ps) == 0 {
				return nil, nil
			}
			if len(out) > maxEntries/len(ps) {
				return nil, fmt.Errorf("%s: production expansion limit exceeded", r.Path)
			}
			var joined []table.Production
			for _, a := range out {
				for _, b := range ps {
					if err := c.step(1 + len(a.Body) + len(b.Body)); err != nil {
						return nil, err
					}
					p := table.Production{Body: append(append([]int{}, a.Body...), b.Body...), Fields: append(append([]string{}, a.Fields...), b.Fields...), Precedence: b.Precedence}
					joined = append(joined, p)
				}
			}
			out = joined
		}
		return out, nil
	case "REPEAT", "REPEAT1":
		id, ok := c.repeats[r]
		if !ok {
			var e error
			id, e = c.symbol(table.Symbol{Name: fmt.Sprintf("_repeat%d", len(c.repeats)+1), Hidden: true})
			if e != nil {
				return nil, e
			}
			c.repeats[r] = id
			c.auxiliary[id] = true
			if e = c.repeatProductions(id, r.Content, r.Path); e != nil {
				return nil, e
			}
		}
		out := single(id)
		if r.Type == "REPEAT" {
			out = append(out, table.Production{Precedence: prec})
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s: unsupported normalization form %s", r.Path, r.Type)
}

func (c *compiler) repeatProductions(id int, r *grammar.Rule, path string) error {
	// Upstream expand_repeats::wrap_in_binary_tree: R -> R R | content.
	if c.extended {
		if err := c.extendedProduction(normalizedProduction{production: table.Production{Head: id, Body: []int{id, id}, Fields: []string{"", ""}}, steps: make([]precedenceStep, 2)}, path); err != nil {
			return err
		}
		return c.extendedProductions(id, r, path)
	}
	if err := c.production(table.Production{Head: id, Body: []int{id, id}, Fields: []string{"", ""}}, path); err != nil {
		return err
	}
	ps, err := c.flatten(r, "", 0)
	if err != nil {
		return err
	}
	for _, p := range ps {
		p.Head = id
		if err := c.production(p, path); err != nil {
			return err
		}
	}
	return nil
}

type lexicalRule struct {
	expression         string
	accept             table.LexAccept
	implicitPrecedence int
	path               string
}

func (c *compiler) addToken(id int, r *grammar.Rule) error {
	root := r
	immediate := false
	implicitPrecedence := 0
	if root.Type == "TOKEN" || root.Type == "IMMEDIATE_TOKEN" {
		immediate = root.Type == "IMMEDIATE_TOKEN"
		if immediate {
			implicitPrecedence++
		}
		root = root.Content
	}
	precedence := 0
	if root.Type == "PREC" {
		precedence = root.Precedence
		root = root.Content
		if root.Type == "PREC" {
			return fmt.Errorf("%s: nested lexical PREC unsupported in B01", root.Path)
		}
	}
	if root.Type == "STRING" {
		implicitPrecedence += 2
	}
	expression, err := c.lexExpression(root)
	if err != nil {
		return err
	}
	c.language.Symbols[id].Immediate = immediate
	c.tokens = append(c.tokens, lexicalRule{expression: expression, accept: table.LexAccept{Symbol: id, Precedence: precedence, Literal: root.Type == "STRING", Order: len(c.tokens)}, implicitPrecedence: implicitPrecedence, path: r.Path})
	return nil
}

func (c *compiler) lexExpression(r *grammar.Rule) (string, error) {
	if err := c.step(1); err != nil {
		return "", err
	}
	switch r.Type {
	case "BLANK":
		return "(?:)", nil
	case "STRING":
		return regexp.QuoteMeta(r.Value), nil
	case "PATTERN":
		return unicodePattern(r.Value, r.Path)
	case "CHOICE", "SEQ":
		var parts []string
		for _, m := range r.Members {
			s, e := c.lexExpression(m)
			if e != nil {
				return "", e
			}
			parts = append(parts, "(?:"+s+")")
		}
		separator := ""
		if r.Type == "CHOICE" {
			separator = "|"
			if len(parts) == 0 {
				return "", fmt.Errorf("%s: empty lexical choice unsupported", r.Path)
			}
		}
		return "(?:" + strings.Join(parts, separator) + ")", nil
	case "REPEAT", "REPEAT1":
		s, e := c.lexExpression(r.Content)
		if e != nil {
			return "", e
		}
		quantifier := "*"
		if r.Type == "REPEAT1" {
			quantifier = "+"
		}
		return "(?:" + s + ")" + quantifier, nil
	default:
		return "", fmt.Errorf("%s: unsupported %s inside lexical token", r.Path, r.Type)
	}
}
