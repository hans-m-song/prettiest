package jsonfmt

import (
	"fmt"
	"unicode/utf8"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
	"prettiest/internal/work"
)

// Validate applies the selected RFC 8259 syntax policy to source-backed tree
// spans. It does not decode values, merge object members or repair source.
func Validate(tree *syntax.Tree, budget *work.Budget) ([]parse.Diagnostic, error) {
	diagnostics, _, err := validate(tree, budget, -1)
	return diagnostics, err
}

// ValidateLimited applies Validate's policy while retaining at most limit
// diagnostics. limited is true only when another diagnostic exceeded the cap.
func ValidateLimited(tree *syntax.Tree, budget *work.Budget, limit int) ([]parse.Diagnostic, bool, error) {
	if limit < 0 {
		return nil, false, fmt.Errorf("JSON diagnostic limit must not be negative")
	}
	return validate(tree, budget, limit)
}

func validate(tree *syntax.Tree, budget *work.Budget, limit int) ([]parse.Diagnostic, bool, error) {
	if tree == nil {
		return nil, false, fmt.Errorf("JSON validation requires a tree")
	}
	if budget == nil {
		return nil, false, fmt.Errorf("JSON validation requires a work budget")
	}
	v := validation{source: tree.Source(), budget: budget, lines: []int{0}, diagnosticLimit: limit}
	invalidEncoding := -1
	for at := 0; at < len(v.source); {
		if err := budget.Use(1); err != nil {
			return nil, false, err
		}
		r, size := utf8.DecodeRuneInString(v.source[at:])
		if r == utf8.RuneError && size == 1 && invalidEncoding < 0 {
			invalidEncoding = at
		}
		if r == '\n' {
			v.lines = append(v.lines, at+size)
		}
		at += size
	}
	if invalidEncoding >= 0 {
		if err := v.diagnostic("json-encoding", "input is not valid UTF-8", invalidEncoding, invalidEncoding+1); err != nil {
			return nil, false, err
		}
		if v.limited {
			return v.diagnostics, true, nil
		}
	}
	if len(v.source) >= 3 && v.source[:3] == "\xef\xbb\xbf" {
		if err := v.diagnostic("json-encoding", "leading UTF-8 BOM is not supported", 0, 3); err != nil {
			return nil, false, err
		}
		if v.limited {
			return v.diagnostics, true, nil
		}
	}
	if len(v.diagnostics) > 0 {
		return v.diagnostics, false, nil
	}
	root, ok := tree.Node(tree.Root())
	if !ok {
		return nil, false, fmt.Errorf("JSON tree has an invalid root")
	}
	// Recovered syntax already has parser diagnostics. Independent encoding
	// checks above still apply; avoid pretending recovery nodes form valid JSON.
	if root.HasError {
		return nil, false, nil
	}
	if root.Type != "document" {
		return nil, false, fmt.Errorf("unsupported JSON root %q", root.Type)
	}
	values, secondStart, lastEnd := 0, 0, 0
	for _, child := range root.Children {
		if err := budget.Use(1); err != nil {
			return nil, false, err
		}
		n, ok := tree.Node(child.Node)
		if !ok {
			return nil, false, fmt.Errorf("JSON document has an invalid child")
		}
		if n.Type != "comment" {
			values++
			if values == 2 {
				secondStart = n.StartByte
			}
			lastEnd = n.EndByte
		}
	}
	if values == 0 {
		if err := v.diagnostic("json-value", "expected one JSON value", len(v.source), len(v.source)); err != nil {
			return nil, false, err
		}
	} else if values > 1 {
		if err := v.diagnostic("json-value", "multiple JSON values are not supported", secondStart, lastEnd); err != nil {
			return nil, false, err
		}
	}
	if v.limited {
		return v.diagnostics, true, nil
	}
	stack := []int{tree.Root()}
	covered := 0
	for len(stack) > 0 {
		if err := budget.Use(1); err != nil {
			return nil, false, err
		}
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n, ok := tree.Node(id)
		if !ok || n.StartByte < 0 || n.EndByte < n.StartByte || n.EndByte > len(v.source) {
			return nil, false, fmt.Errorf("JSON validation encountered an invalid source span")
		}
		if n.Type == "document" || n.Type == "object" || n.Type == "array" || n.Type == "pair" {
			for i := len(n.Children) - 1; i >= 0; i-- {
				if err := budget.Use(1); err != nil {
					return nil, false, err
				}
				stack = append(stack, n.Children[i].Node)
			}
			continue
		}
		if n.StartByte < covered {
			return nil, false, fmt.Errorf("JSON validation encountered overlapping token spans")
		}
		if err := v.whitespace(covered, n.StartByte); err != nil {
			return nil, false, err
		}
		if v.limited {
			return v.diagnostics, true, nil
		}
		raw := v.source[n.StartByte:n.EndByte]
		switch n.Type {
		case "comment":
			if err := v.diagnostic("json-comment", "comments are not supported in JSON", n.StartByte, n.EndByte); err != nil {
				return nil, false, err
			}
		case "number":
			valid, err := validateNumber(raw, budget)
			if err != nil {
				return nil, false, err
			}
			if !valid {
				if err := v.diagnostic("json-number", "invalid JSON number", n.StartByte, n.EndByte); err != nil {
					return nil, false, err
				}
			}
		case "string":
			bad, err := validateString(raw, budget)
			if err != nil {
				return nil, false, err
			}
			if bad >= 0 {
				if err := v.diagnostic("json-string", "invalid JSON string escape or raw control character", n.StartByte+bad, n.StartByte+bad+1); err != nil {
					return nil, false, err
				}
			}
		case "true", "false", "null", "{", "}", "[", "]", ",", ":":
			if raw != n.Type {
				return nil, false, fmt.Errorf("JSON token %q does not match its source", n.Type)
			}
		default:
			return nil, false, fmt.Errorf("unsupported JSON validation node %q", n.Type)
		}
		if v.limited {
			return v.diagnostics, true, nil
		}
		covered = n.EndByte
	}
	if err := v.whitespace(covered, len(v.source)); err != nil {
		return nil, false, err
	}
	if v.limited {
		return v.diagnostics, true, nil
	}
	return v.diagnostics, false, nil
}

type validation struct {
	source          string
	budget          *work.Budget
	lines           []int
	diagnostics     []parse.Diagnostic
	diagnosticLimit int
	limited         bool
}

func (v *validation) point(at int) (syntax.Point, error) {
	low, high := 0, len(v.lines)
	for low < high {
		if err := v.budget.Use(1); err != nil {
			return syntax.Point{}, err
		}
		middle := low + (high-low)/2
		if v.lines[middle] <= at {
			low = middle + 1
		} else {
			high = middle
		}
	}
	row := low - 1
	return syntax.Point{Row: row, Column: at - v.lines[row]}, nil
}

func (v *validation) diagnostic(code, message string, start, end int) error {
	if v.diagnosticLimit >= 0 && len(v.diagnostics) >= v.diagnosticLimit {
		v.limited = true
		return nil
	}
	if start < 0 || end < start || end > len(v.source) {
		return fmt.Errorf("invalid JSON diagnostic range")
	}
	from, err := v.point(start)
	if err != nil {
		return err
	}
	to, err := v.point(end)
	if err != nil {
		return err
	}
	v.diagnostics = append(v.diagnostics, parse.Diagnostic{Code: code, Message: message, StartByte: start, EndByte: end, StartPoint: from, EndPoint: to})
	return nil
}

func (v *validation) whitespace(start, end int) error {
	for at := start; at < end; at++ {
		if err := v.budget.Use(1); err != nil {
			return err
		}
		switch v.source[at] {
		case ' ', '\t', '\r', '\n':
		default:
			_, size := utf8.DecodeRuneInString(v.source[at:end])
			return v.diagnostic("json-whitespace", "JSON whitespace must be space, tab, CR or LF", at, at+size)
		}
	}
	return nil
}

func validateNumber(raw string, budget *work.Budget) (bool, error) {
	at := 0
	digit := func(b byte) bool { return b >= '0' && b <= '9' }
	if len(raw) > 0 && raw[0] == '-' {
		at++
	}
	if at == len(raw) {
		return false, nil
	}
	if raw[at] == '0' {
		at++
	} else if raw[at] >= '1' && raw[at] <= '9' {
		for at < len(raw) && digit(raw[at]) {
			if err := budget.Use(1); err != nil {
				return false, err
			}
			at++
		}
	} else {
		return false, nil
	}
	if at < len(raw) && raw[at] == '.' {
		at++
		start := at
		for at < len(raw) && digit(raw[at]) {
			if err := budget.Use(1); err != nil {
				return false, err
			}
			at++
		}
		if at == start {
			return false, nil
		}
	}
	if at < len(raw) && (raw[at] == 'e' || raw[at] == 'E') {
		at++
		if at < len(raw) && (raw[at] == '+' || raw[at] == '-') {
			at++
		}
		start := at
		for at < len(raw) && digit(raw[at]) {
			if err := budget.Use(1); err != nil {
				return false, err
			}
			at++
		}
		if at == start {
			return false, nil
		}
	}
	return at == len(raw), nil
}

func validateString(raw string, budget *work.Budget) (int, error) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return 0, nil
	}
	for at := 1; at < len(raw)-1; at++ {
		if err := budget.Use(1); err != nil {
			return 0, err
		}
		if raw[at] < 0x20 || raw[at] == '"' {
			return at, nil
		}
		if raw[at] != '\\' {
			continue
		}
		start := at
		at++
		if at >= len(raw)-1 {
			return start, nil
		}
		switch raw[at] {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		case 'u':
			if len(raw)-1-at < 5 {
				return start, nil
			}
			for i := 0; i < 4; i++ {
				at++
				b := raw[at]
				if (b < '0' || b > '9') && (b < 'a' || b > 'f') && (b < 'A' || b > 'F') {
					return at, nil
				}
			}
		default:
			return at, nil
		}
	}
	return -1, nil
}
