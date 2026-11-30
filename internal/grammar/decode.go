// Package grammar decodes strict compiler inputs and the extended M03 frontend.
// Adapted from Tree-sitter crates/generate/src/parse_grammar.rs at
// 3fb7be49145acfb07e33b61ed5689e2b6771b2e9. See third_party/tree-sitter/LICENSE.
package grammar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
)

const (
	MaxInputBytes = 16 << 20
	MaxWork       = 32000000
)

type Rule struct {
	Type       string
	Value      string
	Name       string
	Precedence int
	// PrecedenceName is distinct from integer precedence, including zero.
	PrecedenceName string
	Named          bool   // ALIAS namedness; Value is the alias spelling.
	Flags          string // PATTERN flags, preserved only by DecodeExtended.
	FlagsPresent   bool   // Strict Decode rejects even empty/null flag metadata.
	Members        []*Rule
	Content        *Rule
	Path           string
}

type NamedRule struct {
	Name string
	Rule *Rule
}
type Grammar struct {
	Name        string
	Schema      string
	Inherits    string
	Rules       []NamedRule
	Extras      []*Rule
	Supertypes  []string
	Externals   []External
	Conflicts   [][]string
	Precedences [][]*Rule // Ordered STRING names and SYMBOL references.
	Inline      []string
	Word        string
	WordPresent bool
	// DecodeWork is carried into generation's shared logical work budget.
	DecodeWork int
}

type decoder struct {
	ctx      context.Context
	work     int
	extended bool
}

func (d *decoder) step(n int) error {
	if err := d.ctx.Err(); err != nil {
		return err
	}
	if n > MaxWork-d.work {
		return fmt.Errorf("grammar decoding: work limit exceeded (%d)", MaxWork)
	}
	d.work += n
	return nil
}

type property struct {
	name  string
	value json.RawMessage
}

// object retains source property order: the first rule is the start rule.
func object(data []byte, path string) ([]property, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("%s: expected object", path)
	}
	var out []property
	seen := make(map[string]bool)
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		name, ok := t.(string)
		if !ok {
			return nil, fmt.Errorf("%s: expected property name", path)
		}
		if seen[name] {
			return nil, fmt.Errorf("%s.%s: duplicate property", path, name)
		}
		seen[name] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, fmt.Errorf("%s.%s: %w", path, name, err)
		}
		out = append(out, property{name, value})
	}
	if _, err := d.Token(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("%s: trailing JSON data", path)
	}
	return out, nil
}

func stringValue(data []byte, path string) (string, error) {
	var s string
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return "", fmt.Errorf("%s: expected string", path)
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return "", fmt.Errorf("%s: expected string", path)
	}
	return s, nil
}

func array(data []byte, path string) ([]json.RawMessage, error) {
	if len(bytes.TrimSpace(data)) == 0 || bytes.TrimSpace(data)[0] != '[' {
		return nil, fmt.Errorf("%s: expected array", path)
	}
	var out []json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

// Decode rejects unsupported behavior even in unreachable rules.
func Decode(ctx context.Context, source []byte) (*Grammar, error) {
	return decode(ctx, source, false)
}

// DecodeExtended preserves the M03 grammar frontend forms without compiling
// tables. It does not normalize away unused rules or metadata. Compile continues
// to use strict Decode, so accepting frontend syntax cannot enable it at runtime.
func DecodeExtended(ctx context.Context, source []byte) (*Grammar, error) {
	return decode(ctx, source, true)
}

func decode(ctx context.Context, source []byte, extended bool) (*Grammar, error) {
	if ctx == nil {
		return nil, fmt.Errorf("grammar decoding requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxInputBytes {
		return nil, fmt.Errorf("grammar: input exceeds %d-byte limit", MaxInputBytes)
	}
	d := &decoder{ctx: ctx, extended: extended}
	if err := d.step(len(source)); err != nil {
		return nil, err
	}
	props, err := object(source, "grammar")
	if err != nil {
		return nil, err
	}
	g := &Grammar{}
	for _, p := range props {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := "grammar." + p.name
		switch p.name {
		case "$schema", "inherits":
			value, err := stringValue(p.value, path)
			if err != nil {
				return nil, err
			}
			if p.name == "$schema" {
				g.Schema = value
			} else {
				g.Inherits = value
			}
		case "name":
			g.Name, err = stringValue(p.value, path)
		case "rules":
			if err := d.step(len(p.value)); err != nil {
				return nil, err
			}
			var rules []property
			rules, err = object(p.value, path)
			if err != nil {
				return nil, err
			}
			for _, rule := range rules {
				if len(g.Rules) >= 4095 {
					return nil, fmt.Errorf("%s: symbol limit exceeded (4096)", path)
				}
				if rule.name == "" {
					return nil, fmt.Errorf("%s: empty rule name", path)
				}
				r, e := d.rule(rule.value, path+"."+rule.name, 0)
				if e != nil {
					return nil, e
				}
				g.Rules = append(g.Rules, NamedRule{rule.name, r})
			}
		case "extras":
			var extras []json.RawMessage
			extras, err = array(p.value, path)
			if err != nil {
				return nil, err
			}
			for i, value := range extras {
				r, e := d.rule(value, fmt.Sprintf("%s[%d]", path, i), 0)
				if e != nil {
					return nil, e
				}
				g.Extras = append(g.Extras, r)
			}
		case "supertypes":
			var values []json.RawMessage
			values, err = array(p.value, path)
			if err != nil {
				return nil, err
			}
			for i, v := range values {
				s, e := stringValue(v, fmt.Sprintf("%s[%d]", path, i))
				if e != nil {
					return nil, e
				}
				g.Supertypes = append(g.Supertypes, s)
			}
		case "externals", "conflicts", "precedences", "inline":
			if extended {
				err = d.metadata(g, p, path)
				break
			}
			var values []json.RawMessage
			values, err = array(p.value, path)
			if err == nil && len(values) != 0 {
				err = fmt.Errorf("%s: nonempty %s is unsupported in B01", path, p.name)
			}
		case "word":
			if !extended {
				return nil, fmt.Errorf("%s: unsupported grammar metadata", path)
			}
			if bytes.Equal(bytes.TrimSpace(p.value), []byte("null")) {
				break
			}
			g.WordPresent = true
			g.Word, err = stringValue(p.value, path)
			if err == nil && g.Word == "" {
				err = fmt.Errorf("%s: must not be empty", path)
			}
		default:
			return nil, fmt.Errorf("%s: unsupported grammar metadata", path)
		}
		if err != nil {
			return nil, err
		}
	}
	if g.Name == "" {
		return nil, fmt.Errorf("grammar.name: required nonempty string")
	}
	if len(g.Rules) == 0 {
		return nil, fmt.Errorf("grammar.rules: at least one rule required")
	}
	if len(g.Rules) > 4095 {
		return nil, fmt.Errorf("grammar.rules: symbol limit exceeded (4096)")
	}
	if extended {
		if err := d.validate(g); err != nil {
			return nil, err
		}
	}
	g.DecodeWork = d.work
	return g, nil
}

func (d *decoder) rule(source []byte, path string, depth int) (*Rule, error) {
	if err := d.step(len(source) + 1); err != nil {
		return nil, err
	}
	if depth > 128 {
		return nil, fmt.Errorf("%s: rule nesting limit exceeded (128)", path)
	}
	props, err := object(source, path)
	if err != nil {
		return nil, err
	}
	r := &Rule{Path: path}
	values := make(map[string]json.RawMessage, len(props))
	for _, p := range props {
		values[p.name] = p.value
	}
	r.Type, err = stringValue(values["type"], path+".type")
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{"type": true}
	switch r.Type {
	case "BLANK":
	case "STRING", "PATTERN":
		allowed["value"] = true
		if d.extended && r.Type == "PATTERN" {
			allowed["flags"] = true
		}
	case "SYMBOL":
		allowed["name"] = true
	case "CHOICE", "SEQ":
		allowed["members"] = true
	case "REPEAT", "REPEAT1", "TOKEN", "IMMEDIATE_TOKEN":
		allowed["content"] = true
	case "FIELD":
		allowed["name"] = true
		allowed["content"] = true
	case "PREC":
		allowed["value"] = true
		allowed["content"] = true
	case "PREC_LEFT", "PREC_RIGHT", "PREC_DYNAMIC":
		if !d.extended {
			return nil, fmt.Errorf("%s.type: unsupported rule form %q", path, r.Type)
		}
		allowed["value"] = true
		allowed["content"] = true
	case "ALIAS":
		if !d.extended {
			return nil, fmt.Errorf("%s.type: unsupported rule form %q", path, r.Type)
		}
		allowed["value"] = true
		allowed["named"] = true
		allowed["content"] = true
	default:
		return nil, fmt.Errorf("%s.type: unsupported rule form %q", path, r.Type)
	}
	for _, p := range props {
		if !allowed[p.name] {
			return nil, fmt.Errorf("%s.%s: unsupported %s metadata", path, p.name, r.Type)
		}
	}
	if allowed["name"] {
		r.Name, err = stringValue(values["name"], path+".name")
		if err != nil {
			return nil, err
		}
		if r.Name == "" {
			return nil, fmt.Errorf("%s.name: must not be empty", path)
		}
	}
	if allowed["value"] {
		if r.Type == "PREC" || r.Type == "PREC_LEFT" || r.Type == "PREC_RIGHT" || r.Type == "PREC_DYNAMIC" {
			trimmed := bytes.TrimSpace(values["value"])
			if d.extended && r.Type != "PREC_DYNAMIC" && len(trimmed) > 0 && trimmed[0] == '"' {
				r.PrecedenceName, err = stringValue(values["value"], path+".value")
				if err != nil {
					return nil, err
				}
				if r.PrecedenceName == "" {
					return nil, fmt.Errorf("%s.value: named precedence must not be empty", path)
				}
			} else {
				if err = json.Unmarshal(values["value"], &r.Precedence); err != nil || bytes.Equal(bytes.TrimSpace(values["value"]), []byte("null")) {
					return nil, fmt.Errorf("%s.value: expected integer precedence", path)
				}
				if r.Precedence < -2147483648 || r.Precedence > 2147483647 {
					return nil, fmt.Errorf("%s.value: precedence outside signed 32-bit range", path)
				}
			}
		} else {
			r.Value, err = stringValue(values["value"], path+".value")
			if err != nil {
				return nil, err
			}
		}
	}
	if allowed["named"] {
		if err := json.Unmarshal(values["named"], &r.Named); err != nil || bytes.Equal(bytes.TrimSpace(values["named"]), []byte("null")) {
			return nil, fmt.Errorf("%s.named: expected boolean", path)
		}
		if r.Value == "" {
			return nil, fmt.Errorf("%s.value: alias must not be empty", path)
		}
	}
	if flags, ok := values["flags"]; ok && allowed["flags"] {
		r.FlagsPresent = true
		if bytes.Equal(bytes.TrimSpace(flags), []byte("null")) {
			flags = []byte(`""`)
		}
		r.Flags, err = stringValue(flags, path+".flags")
		if err != nil {
			return nil, err
		}
	}
	if allowed["content"] {
		r.Content, err = d.rule(values["content"], path+".content", depth+1)
		if err != nil {
			return nil, err
		}
	}
	if allowed["members"] {
		members, e := array(values["members"], path+".members")
		if e != nil {
			return nil, e
		}
		for i, v := range members {
			m, e := d.rule(v, fmt.Sprintf("%s.members[%d]", path, i), depth+1)
			if e != nil {
				return nil, e
			}
			r.Members = append(r.Members, m)
		}
	}
	return r, nil
}
