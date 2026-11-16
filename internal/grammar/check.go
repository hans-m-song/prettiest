package grammar

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
)

// Feature paths cover the complete input, including unused rules. Human-readable
// output may abbreviate them; the JSON report retains every occurrence.
type Feature struct {
	Name  string   `json:"name"`
	Count int      `json:"count"`
	Paths []string `json:"paths"`
}

type Blocker struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Count   int      `json:"count"`
	Paths   []string `json:"paths"`
}

type ExternalSymbol struct {
	ID    int    `json:"id"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type CheckReport struct {
	Name             string           `json:"name"`
	GrammarSHA256    string           `json:"grammarSHA256"`
	Scope            string           `json:"scope"`
	CompilerVerified bool             `json:"compilerVerified"`
	Rules            int              `json:"rules"`
	Features         []Feature        `json:"features"`
	Externals        []ExternalSymbol `json:"externals"`
	Blockers         []Blocker        `json:"blockers"`
	Limitations      []string         `json:"limitations"`
}

// Check inventories the extended frontend and known gaps in the current B01/B02
// compiler/table/runtime. It neither compiles nor registers a language. In
// particular a report without known blockers is not a compiler/parity proof.
func Check(ctx context.Context, source []byte) (*CheckReport, error) {
	g, err := DecodeExtended(ctx, source)
	if err != nil {
		return nil, err
	}
	report := &CheckReport{
		Name: g.Name, GrammarSHA256: fmt.Sprintf("%x", sha256.Sum256(source)),
		Scope: "extended-frontend-preflight", Rules: len(g.Rules),
		Features: []Feature{}, Externals: []ExternalSymbol{}, Blockers: []Blocker{},
		Limitations: []string{
			"Frontend decoding is not grammar compilation or TypeScript runtime support. No tables are emitted and no scanner is executed.",
			"Known blockers are inventoried across all rules, including unused inherited rules; no normalization or reduced grammar is substituted.",
			"Regex syntax/semantics and full lexical composition are not compiled by preflight; the report identifies known lexical gaps, not a complete regex compatibility proof.",
			"After these blockers are implemented, table generation must still resolve conflicts and satisfy symbol/state/production/work limits; the current table/runtime selects a single parse action per symbol.",
			"$schema and inherits are informational strings only; no schema, inheritance, network fetch or grammar.js evaluation is performed.",
		},
	}
	d := &decoder{ctx: ctx, work: g.DecodeWork, extended: true}
	rulesByName := make(map[string]*Rule, len(g.Rules))
	for _, rule := range g.Rules {
		rulesByName[rule.Name] = rule.Rule
	}
	features := make(map[string]*Feature)
	blockers := make(map[string]*Blocker)
	feature := func(name, path string) {
		f := features[name]
		if f == nil {
			f = &Feature{Name: name}
			features[name] = f
		}
		f.Count++
		f.Paths = append(f.Paths, path)
	}
	block := func(code, message, path string) {
		b := blockers[code]
		if b == nil {
			b = &Blocker{Code: code, Message: message}
			blockers[code] = b
		}
		b.Count++
		b.Paths = append(b.Paths, path)
	}
	var visit func(*Rule, bool, int, bool) error
	visit = func(r *Rule, token bool, lexicalPrecedence int, tokenContent bool) error {
		if err := d.step(1); err != nil {
			return err
		}
		feature("rule."+r.Type, r.Path)
		if token && (r.Type == "FIELD" || r.Type == "ALIAS" || r.Type == "PREC_DYNAMIC") {
			block("lexical-composition", "The current lexical compiler does not support this metadata inside a token.", r.Path)
		}
		isToken := r.Type == "TOKEN" || r.Type == "IMMEDIATE_TOKEN"
		switch r.Type {
		case "ALIAS":
			feature(fmt.Sprintf("alias.named.%t", r.Named), r.Path)
			block("aliases", "Alias normalization and production/tree alias metadata are not implemented.", r.Path)
		case "PREC_LEFT", "PREC_RIGHT":
			block("associativity", "Left/right associativity and precedence-based conflict resolution are not implemented.", r.Path)
		case "PREC_DYNAMIC":
			block("dynamic-precedence", "Dynamic precedence needs production scores and competing parse branches in the table/runtime.", r.Path)
		case "TOKEN", "IMMEDIATE_TOKEN":
			if token {
				block("nested-token", "Nested lexical token wrappers are not supported by the current token compiler.", r.Path)
			}
			token = true
		case "PATTERN":
			if err := d.step(len(r.Value)); err != nil {
				return err
			}
			for _, gap := range patternGaps(r.Value) {
				block("regex-"+gap, "Lexical regex support must be translated from pinned expand_tokens.rs: "+gap+" is not supported by the current compiler.", r.Path)
			}
			if r.FlagsPresent {
				feature("pattern.flags", r.Path+".flags")
				block("regex-flags", "Regex flags are preserved by the frontend but rejected by strict generation; flag semantics are not implemented.", r.Path+".flags")
			}
		}
		if r.Type == "PREC" || r.Type == "PREC_LEFT" || r.Type == "PREC_RIGHT" {
			if r.PrecedenceName != "" {
				feature("precedence.named", r.Path)
				block("named-precedence", "Named precedence ordering/comparison is not implemented by the compiler.", r.Path)
			} else {
				feature("precedence.integer", r.Path)
			}
			if !token {
				block("syntactic-precedence", "The compiler supports lexical root PREC only; syntactic precedence is not implemented.", r.Path)
			} else {
				if lexicalPrecedence > 0 {
					block("nested-lexical-precedence", "Nested lexical precedence is not supported by the current compiler.", r.Path)
				} else if !tokenContent {
					block("interior-lexical-precedence", "Lexical precedence is supported only directly inside a token wrapper.", r.Path)
				}
				lexicalPrecedence++
			}
		}
		if r.Content != nil {
			if err := visit(r.Content, token, lexicalPrecedence, isToken); err != nil {
				return err
			}
		}
		for _, member := range r.Members {
			if err := visit(member, token, lexicalPrecedence, false); err != nil {
				return err
			}
		}
		return nil
	}
	for _, rule := range g.Rules {
		if strings.HasPrefix(rule.Name, "_") {
			feature("hidden-rule", rule.Rule.Path)
		}
		if err := visit(rule.Rule, false, 0, false); err != nil {
			return nil, err
		}
	}
	for _, extra := range g.Extras {
		feature("extra", extra.Path)
		if extra.Type != "STRING" && extra.Type != "PATTERN" && extra.Type != "TOKEN" && extra.Type != "IMMEDIATE_TOKEN" && extra.Type != "SYMBOL" {
			block("nonterminal-extras", "Nonterminal extras require normalization/runtime handling not implemented in the current compiler.", extra.Path)
		}
		if extra.Type == "SYMBOL" {
			if rule := rulesByName[extra.Name]; rule != nil && rule.Type != "STRING" && rule.Type != "PATTERN" && rule.Type != "TOKEN" && rule.Type != "IMMEDIATE_TOKEN" {
				block("nonterminal-extras", "Nonterminal extras require normalization/runtime handling not implemented in the current compiler.", extra.Path)
			}
		}
		if err := visit(extra, false, 0, false); err != nil {
			return nil, err
		}
	}
	for _, external := range g.Externals {
		r := external.Rule
		value := r.Value
		if r.Type == "SYMBOL" {
			value = r.Name
		}
		report.Externals = append(report.Externals, ExternalSymbol{ID: external.ID, Type: r.Type, Value: value})
		feature("external", r.Path)
		block("external-scanner", "External token eligibility, scanner dispatch/state, rollback and scanner-aware recovery/reuse are not implemented; ordered IDs alone do not enable scanning.", r.Path)
		if err := visit(r, false, 0, false); err != nil {
			return nil, err
		}
	}
	for i, group := range g.Precedences {
		path := fmt.Sprintf("grammar.precedences[%d]", i)
		feature("precedence-group", path)
		block("precedence-groups", "Ordered named/symbol precedence groups are preserved but not compared during table construction.", path)
		for _, entry := range group {
			if err := visit(entry, false, 0, false); err != nil {
				return nil, err
			}
		}
	}
	for i := range g.Conflicts {
		path := fmt.Sprintf("grammar.conflicts[%d]", i)
		feature("conflict", path)
		block("declared-conflicts", "Declared conflicts require multiple parse actions and branch selection; the current compiler/runtime only supports the narrow B01 repeat conflict.", path)
	}
	for i := range g.Inline {
		path := fmt.Sprintf("grammar.inline[%d]", i)
		feature("inline", path)
		block("inline-rules", "Inline-rule normalization and its effects on fields/aliases are not implemented.", path)
	}
	for i := range g.Supertypes {
		feature("supertype", fmt.Sprintf("grammar.supertypes[%d]", i))
	}
	if g.WordPresent {
		feature("word", "grammar.word")
		block("word-token", "Word-token extraction and contextual keyword lexing are not implemented.", "grammar.word")
	}
	for _, f := range features {
		report.Features = append(report.Features, *f)
	}
	for _, b := range blockers {
		report.Blockers = append(report.Blockers, *b)
	}
	sort.Slice(report.Features, func(i, j int) bool { return report.Features[i].Name < report.Features[j].Name })
	sort.Slice(report.Blockers, func(i, j int) bool { return report.Blockers[i].Code < report.Blockers[j].Code })
	if err := d.step(len(report.Features) + len(report.Blockers)); err != nil {
		return nil, err
	}
	return report, nil
}

// This is a feature inventory, not a second regex parser. Escape/class tracking
// avoids treating literal braces, anchors or escaped backslashes as operators.
func patternGaps(pattern string) []string {
	gaps := map[string]bool{}
	inClass := false
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		if ch == '\\' && i+1 < len(pattern) {
			i++
			switch pattern[i] {
			case 'p', 'P':
				gaps["unicode-property"] = true
			case 'u':
				gaps["unicode-escape"] = true
			case 'w', 'W', 'b', 'B':
				gaps["word-class-or-boundary"] = true
			case 'D', 'S':
				if inClass {
					gaps["negated-class-escape"] = true
				}
			}
			continue
		}
		if ch == '[' {
			if inClass {
				gaps["nested-character-class"] = true
			}
			inClass = true
		} else if ch == ']' {
			inClass = false
		}
		if inClass {
			if i+1 < len(pattern) && ((ch == '&' && pattern[i+1] == '&') || (ch == '-' && pattern[i+1] == '-') || (ch == '~' && pattern[i+1] == '~')) {
				gaps["class-set-operations"] = true
			}
			continue
		}
		if ch == '{' && i+1 < len(pattern) && pattern[i+1] >= '0' && pattern[i+1] <= '9' {
			gaps["counted-repetition"] = true
		}
		if ch == '^' || ch == '$' {
			gaps["anchor"] = true
		}
		if ch == '(' && i+1 < len(pattern) && pattern[i+1] == '?' && (i+2 >= len(pattern) || pattern[i+2] != ':') {
			gaps["inline-flags-or-lookaround"] = true
		}
	}
	result := make([]string, 0, len(gaps))
	for gap := range gaps {
		result = append(result, gap)
	}
	sort.Strings(result)
	return result
}
