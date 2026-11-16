package grammar

import "fmt"

// External IDs are zero-based positions in grammar.externals, matching the
// scanner's valid_symbols/result_symbol interface. They are not runtime table
// symbol IDs. Preserve even unused entries and anonymous string externals.
type External struct {
	ID   int
	Rule *Rule
}

// Metadata and validation follow parse_grammar.rs and the symbol-reference
// checks in prepare_grammar/intern_symbols.rs at the pin in decode.go. This
// frontend deliberately retains unused declarations for complete preflight;
// upstream's normalize pass belongs to compilation, not decoding here.
func (d *decoder) metadata(g *Grammar, p property, path string) error {
	values, err := array(p.value, path)
	if err != nil {
		return err
	}
	for i, value := range values {
		if err := d.step(len(value) + 1); err != nil {
			return err
		}
		entryPath := fmt.Sprintf("%s[%d]", path, i)
		switch p.name {
		case "externals":
			r, err := d.rule(value, entryPath, 0)
			if err != nil {
				return err
			}
			if r.Type != "SYMBOL" && r.Type != "STRING" {
				return fmt.Errorf("%s: external must be SYMBOL or STRING in the M03 frontend", entryPath)
			}
			g.Externals = append(g.Externals, External{ID: i, Rule: r})
		case "inline":
			name, err := nonemptyString(value, entryPath)
			if err != nil {
				return err
			}
			g.Inline = append(g.Inline, name)
		case "conflicts":
			items, err := array(value, entryPath)
			if err != nil {
				return err
			}
			var names []string
			for j, item := range items {
				name, err := nonemptyString(item, fmt.Sprintf("%s[%d]", entryPath, j))
				if err != nil {
					return err
				}
				names = append(names, name)
			}
			g.Conflicts = append(g.Conflicts, names)
		case "precedences":
			items, err := array(value, entryPath)
			if err != nil {
				return err
			}
			var group []*Rule
			for j, item := range items {
				r, err := d.rule(item, fmt.Sprintf("%s[%d]", entryPath, j), 0)
				if err != nil {
					return err
				}
				if r.Type != "STRING" && r.Type != "SYMBOL" {
					return fmt.Errorf("%s: precedence entry must be STRING or SYMBOL", r.Path)
				}
				if r.Type == "STRING" && r.Value == "" {
					return fmt.Errorf("%s.value: precedence name must not be empty", r.Path)
				}
				group = append(group, r)
			}
			g.Precedences = append(g.Precedences, group)
		}
	}
	return nil
}

func nonemptyString(source []byte, path string) (string, error) {
	value, err := stringValue(source, path)
	if err == nil && value == "" {
		err = fmt.Errorf("%s: must not be empty", path)
	}
	return value, err
}

func (d *decoder) validate(g *Grammar) error {
	internal := make(map[string]bool, len(g.Rules))
	symbols := make(map[string]bool, len(g.Rules)+len(g.Externals))
	precedences := make(map[string]bool)
	for _, rule := range g.Rules {
		internal[rule.Name] = true
		symbols[rule.Name] = true
	}
	for _, external := range g.Externals {
		if external.Rule.Type == "SYMBOL" {
			symbols[external.Rule.Name] = true
		}
	}
	for _, group := range g.Precedences {
		for _, r := range group {
			if err := d.step(1); err != nil {
				return err
			}
			if r.Type == "STRING" {
				precedences[r.Value] = true
			} else if !symbols[r.Name] {
				return fmt.Errorf("%s.name: unknown symbol %q", r.Path, r.Name)
			}
		}
	}
	checkName := func(name, path string, names map[string]bool) error {
		if err := d.step(1); err != nil {
			return err
		}
		if !names[name] {
			return fmt.Errorf("%s: unknown rule %q", path, name)
		}
		return nil
	}
	for i, name := range g.Inline {
		if err := checkName(name, fmt.Sprintf("grammar.inline[%d]", i), internal); err != nil {
			return err
		}
	}
	for i, name := range g.Supertypes {
		if err := checkName(name, fmt.Sprintf("grammar.supertypes[%d]", i), internal); err != nil {
			return err
		}
	}
	for i, group := range g.Conflicts {
		for j, name := range group {
			if err := checkName(name, fmt.Sprintf("grammar.conflicts[%d][%d]", i, j), symbols); err != nil {
				return err
			}
		}
	}
	if g.Word != "" {
		if err := checkName(g.Word, "grammar.word", internal); err != nil {
			return err
		}
	}
	var visit func(*Rule, bool) error
	visit = func(r *Rule, token bool) error {
		if err := d.step(1); err != nil {
			return err
		}
		if r.Type == "SYMBOL" {
			if token {
				return fmt.Errorf("%s: SYMBOL is not allowed inside TOKEN or IMMEDIATE_TOKEN", r.Path)
			}
			if !symbols[r.Name] {
				return fmt.Errorf("%s.name: unknown symbol %q", r.Path, r.Name)
			}
		}
		if r.PrecedenceName != "" && !precedences[r.PrecedenceName] {
			return fmt.Errorf("%s.value: undeclared named precedence %q", r.Path, r.PrecedenceName)
		}
		token = token || r.Type == "TOKEN" || r.Type == "IMMEDIATE_TOKEN"
		if r.Content != nil {
			if err := visit(r.Content, token); err != nil {
				return err
			}
		}
		for _, member := range r.Members {
			if err := visit(member, token); err != nil {
				return err
			}
		}
		return nil
	}
	for _, rule := range g.Rules {
		if err := visit(rule.Rule, false); err != nil {
			return err
		}
	}
	for _, extra := range g.Extras {
		if extra.Type == "STRING" && extra.Value == "" {
			return fmt.Errorf("%s: extras must not contain empty strings", extra.Path)
		}
		if err := visit(extra, false); err != nil {
			return err
		}
	}
	return d.step(len(g.Externals) + len(g.Inline) + len(g.Supertypes) + len(g.Conflicts) + len(g.Precedences))
}
