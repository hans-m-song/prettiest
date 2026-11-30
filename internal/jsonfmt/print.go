// Copyright © James Long and contributors (Prettier; MIT).
//
// This modified Go file adapts the JSON-relevant layout behavior from
// Prettier 3.10.1 at deda65fd47c285b974e2a4397f26a33cfc1746b8:
// src/language-js/print/array.js, object.js and literal.js, plus
// src/utilities/print-number.js and print-string.js. The pinned source license
// and provenance are recorded in docs/milestones/00-contracts/upstream-sources.md.
// This printer accepts only a validated RFC 8259 JSON tree; it does not print
// comments, JavaScript/TypeScript nodes or JSONC extensions.
package jsonfmt

import (
	"fmt"
	"strings"

	"prettiest/internal/doc"
	"prettiest/internal/syntax"
	"prettiest/internal/work"
)

// Print builds a Prettier-style document for one validated JSON value and
// appends the single final hard line required by the formatter contract.
func Print(tree *syntax.Tree, budget *work.Budget) (*doc.Doc, error) {
	if tree == nil {
		return nil, fmt.Errorf("JSON printing requires a tree")
	}
	if budget == nil {
		return nil, fmt.Errorf("JSON printing requires a work budget")
	}

	p := printPrinter{tree: tree, source: tree.Source(), budget: budget}
	root, err := p.printRead(tree.Root())
	if err != nil {
		return nil, err
	}
	if root.Type != "document" {
		return nil, fmt.Errorf("unsupported JSON print root %q", root.Type)
	}
	value, _, err := p.printDocument(root)
	if err != nil {
		return nil, err
	}
	finalLine, err := p.printHardLine()
	if err != nil {
		return nil, err
	}
	return p.printConcat(value, finalLine)
}

// PrintSelection builds the layout for a node in a validated JSON tree.
func PrintSelection(tree *syntax.Tree, node syntax.Node, budget *work.Budget) (*doc.Doc, error) {
	p := printPrinter{tree: tree, source: tree.Source(), budget: budget}
	layout, _, err := p.printNode(node)
	return layout, err
}

type printPrinter struct {
	tree   *syntax.Tree
	source string
	budget *work.Budget
}

type printChild struct {
	node  syntax.Node
	field string
	index int
}

type printArrayElement struct {
	child printChild
	doc   *doc.Doc
	items int
}

func (p *printPrinter) printDocument(node syntax.Node) (*doc.Doc, int, error) {
	children, err := p.printReadChildren(node)
	if err != nil {
		return nil, 0, err
	}
	if len(children) != 1 || children[0].field != "" {
		return nil, 0, fmt.Errorf("JSON document must contain exactly one value")
	}
	return p.printNode(children[0].node)
}

func (p *printPrinter) printNode(node syntax.Node) (*doc.Doc, int, error) {
	switch node.Type {
	case "document":
		return p.printDocument(node)
	case "object":
		return p.printObject(node)
	case "array":
		return p.printArray(node)
	case "pair":
		return p.printPair(node)
	case "string":
		return p.printString(node)
	case "number":
		return p.printNumber(node)
	case "true", "false", "null":
		return p.printLiteral(node)
	default:
		return nil, 0, fmt.Errorf("unsupported JSON print node %q at bytes %d:%d", node.Type, node.StartByte, node.EndByte)
	}
}

func (p *printPrinter) printObject(node syntax.Node) (*doc.Doc, int, error) {
	children, err := p.printReadChildren(node)
	if err != nil {
		return nil, 0, err
	}
	if len(children) < 2 || children[0].node.Type != "{" || children[len(children)-1].node.Type != "}" {
		return nil, 0, fmt.Errorf("invalid JSON object shape at bytes %d:%d", node.StartByte, node.EndByte)
	}
	if node.StartByte != children[0].node.StartByte || node.EndByte != children[len(children)-1].node.EndByte {
		return nil, 0, fmt.Errorf("JSON object span does not match its delimiters")
	}
	if err := p.printRequireToken(children[0].node, "{"); err != nil {
		return nil, 0, err
	}
	if err := p.printRequireToken(children[len(children)-1].node, "}"); err != nil {
		return nil, 0, err
	}

	members := make([]printChild, 0, (len(children)-2+1)/2)
	for i := 1; i < len(children)-1; i++ {
		child := children[i]
		if child.field != "" {
			return nil, 0, fmt.Errorf("unexpected field %q on JSON object child", child.field)
		}
		if len(members) == 0 || children[i-1].node.Type == "," {
			if child.node.Type != "pair" {
				return nil, 0, fmt.Errorf("expected JSON object member, found %q", child.node.Type)
			}
			members = append(members, child)
			continue
		}
		if child.node.Type != "," {
			return nil, 0, fmt.Errorf("expected comma between JSON object members, found %q", child.node.Type)
		}
		if err := p.printRequireToken(child.node, ","); err != nil {
			return nil, 0, err
		}
	}
	if printExpectedSeparatorCount(len(members)) != len(children)-2 {
		return nil, 0, fmt.Errorf("JSON object members and separators do not alternate")
	}
	if len(members) == 0 {
		empty, err := p.printText("{}")
		return empty, 0, err
	}

	memberDocs := make([]*doc.Doc, len(members))
	for i, member := range members {
		printed, _, err := p.printNode(member.node)
		if err != nil {
			return nil, 0, err
		}
		memberDocs[i], err = p.printGroup(printed, false)
		if err != nil {
			return nil, 0, err
		}
	}

	parts := make([]*doc.Doc, 0, len(memberDocs)*3)
	parts = append(parts, memberDocs[0])
	for i := 1; i < len(memberDocs); i++ {
		comma, err := p.printText(",")
		if err != nil {
			return nil, 0, err
		}
		line, err := p.printLine()
		if err != nil {
			return nil, 0, err
		}
		parts = append(parts, comma, line)
		blank, err := p.printSourceBlankLine(members[i-1].node.EndByte, members[i].node.StartByte, false)
		if err != nil {
			return nil, 0, err
		}
		if blank {
			hardLine, err := p.printHardLine()
			if err != nil {
				return nil, 0, err
			}
			parts = append(parts, hardLine)
		}
		parts = append(parts, memberDocs[i])
	}

	openLine, err := p.printLine()
	if err != nil {
		return nil, 0, err
	}
	content, err := p.printConcat(parts...)
	if err != nil {
		return nil, 0, err
	}
	indented, err := p.printConcat(openLine, content)
	if err != nil {
		return nil, 0, err
	}
	indented, err = p.printIndent(indented)
	if err != nil {
		return nil, 0, err
	}
	closeLine, err := p.printLine()
	if err != nil {
		return nil, 0, err
	}
	openBrace, err := p.printText("{")
	if err != nil {
		return nil, 0, err
	}
	closeBrace, err := p.printText("}")
	if err != nil {
		return nil, 0, err
	}
	contents, err := p.printConcat(openBrace, indented, closeLine, closeBrace)
	if err != nil {
		return nil, 0, err
	}
	shouldBreak, err := p.printObjectWrapHint(children[0].node, members[0].node)
	if err != nil {
		return nil, 0, err
	}
	grouped, err := p.printGroup(contents, shouldBreak)
	return grouped, len(members), err
}

func (p *printPrinter) printArray(node syntax.Node) (*doc.Doc, int, error) {
	children, err := p.printReadChildren(node)
	if err != nil {
		return nil, 0, err
	}
	if len(children) < 2 || children[0].node.Type != "[" || children[len(children)-1].node.Type != "]" {
		return nil, 0, fmt.Errorf("invalid JSON array shape at bytes %d:%d", node.StartByte, node.EndByte)
	}
	if node.StartByte != children[0].node.StartByte || node.EndByte != children[len(children)-1].node.EndByte {
		return nil, 0, fmt.Errorf("JSON array span does not match its delimiters")
	}
	if err := p.printRequireToken(children[0].node, "["); err != nil {
		return nil, 0, err
	}
	if err := p.printRequireToken(children[len(children)-1].node, "]"); err != nil {
		return nil, 0, err
	}

	elements := make([]printChild, 0, (len(children)-2+1)/2)
	for i := 1; i < len(children)-1; i++ {
		child := children[i]
		if child.field != "" {
			return nil, 0, fmt.Errorf("unexpected field %q on JSON array child", child.field)
		}
		if len(elements) == 0 || children[i-1].node.Type == "," {
			if !printIsValueType(child.node.Type) {
				return nil, 0, fmt.Errorf("expected JSON array value, found %q", child.node.Type)
			}
			elements = append(elements, child)
			continue
		}
		if child.node.Type != "," {
			return nil, 0, fmt.Errorf("expected comma between JSON array values, found %q", child.node.Type)
		}
		if err := p.printRequireToken(child.node, ","); err != nil {
			return nil, 0, err
		}
	}
	if printExpectedSeparatorCount(len(elements)) != len(children)-2 {
		return nil, 0, fmt.Errorf("JSON array values and separators do not alternate")
	}
	if len(elements) == 0 {
		empty, err := p.printText("[]")
		return empty, 0, err
	}

	printed := make([]printArrayElement, len(elements))
	numeric := true
	for i, element := range elements {
		doc, itemCount, err := p.printNode(element.node)
		if err != nil {
			return nil, 0, err
		}
		printed[i] = printArrayElement{child: element, doc: doc, items: itemCount}
		numeric = numeric && element.node.Type == "number"
	}
	shouldBreak := printShouldBreakArray(printed)

	var contents *doc.Doc
	if numeric {
		fillParts := make([]*doc.Doc, 0, len(printed)*2-1)
		for i, element := range printed {
			content := element.doc
			if i < len(printed)-1 {
				comma, err := p.printText(",")
				if err != nil {
					return nil, 0, err
				}
				content, err = p.printConcat(content, comma)
				if err != nil {
					return nil, 0, err
				}
				blank, err := p.printSourceBlankLine(element.child.node.EndByte, printed[i+1].child.node.StartByte, true)
				if err != nil {
					return nil, 0, err
				}
				var whitespace *doc.Doc
				if blank {
					firstLine, err := p.printHardLine()
					if err != nil {
						return nil, 0, err
					}
					secondLine, err := p.printHardLine()
					if err != nil {
						return nil, 0, err
					}
					whitespace, err = p.printConcat(firstLine, secondLine)
					if err != nil {
						return nil, 0, err
					}
				} else {
					whitespace, err = p.printLine()
				}
				if err != nil {
					return nil, 0, err
				}
				fillParts = append(fillParts, content, whitespace)
				continue
			}
			fillParts = append(fillParts, content)
		}
		filled, err := p.printFill(fillParts...)
		if err != nil {
			return nil, 0, err
		}
		openingLine, err := p.printSoftLine()
		if err != nil {
			return nil, 0, err
		}
		inside, err := p.printConcat(openingLine, filled)
		if err != nil {
			return nil, 0, err
		}
		contents, err = p.printIndent(inside)
		if err != nil {
			return nil, 0, err
		}
	} else {
		parts := make([]*doc.Doc, 0, len(printed)*3+2)
		openingLine, err := p.printSoftLine()
		if err != nil {
			return nil, 0, err
		}
		parts = append(parts, openingLine)
		for i, element := range printed {
			parts = append(parts, element.doc)
			if i == len(printed)-1 {
				continue
			}
			comma, err := p.printText(",")
			if err != nil {
				return nil, 0, err
			}
			line, err := p.printLine()
			if err != nil {
				return nil, 0, err
			}
			parts = append(parts, comma, line)
			blank, err := p.printSourceBlankLine(element.child.node.EndByte, printed[i+1].child.node.StartByte, true)
			if err != nil {
				return nil, 0, err
			}
			if blank {
				softLine, err := p.printSoftLine()
				if err != nil {
					return nil, 0, err
				}
				parts = append(parts, softLine)
			}
		}
		inside, err := p.printConcat(parts...)
		if err != nil {
			return nil, 0, err
		}
		contents, err = p.printIndent(inside)
		if err != nil {
			return nil, 0, err
		}
	}

	openBracket, err := p.printText("[")
	if err != nil {
		return nil, 0, err
	}
	closeBracket, err := p.printText("]")
	if err != nil {
		return nil, 0, err
	}
	groupContents, err := p.printConcat(openBracket, contents)
	if err != nil {
		return nil, 0, err
	}
	closingLine, err := p.printSoftLine()
	if err != nil {
		return nil, 0, err
	}
	groupContents, err = p.printConcat(groupContents, closingLine, closeBracket)
	if err != nil {
		return nil, 0, err
	}
	grouped, err := p.printGroup(groupContents, shouldBreak)
	return grouped, len(elements), err
}

func (p *printPrinter) printPair(node syntax.Node) (*doc.Doc, int, error) {
	children, err := p.printReadChildren(node)
	if err != nil {
		return nil, 0, err
	}
	if len(children) != 3 || children[0].field != "key" || children[0].node.Type != "string" || children[1].field != "" || children[1].node.Type != ":" || children[2].field != "value" || !printIsValueType(children[2].node.Type) {
		return nil, 0, fmt.Errorf("invalid JSON pair shape at bytes %d:%d", node.StartByte, node.EndByte)
	}
	if node.StartByte != children[0].node.StartByte || node.EndByte != children[2].node.EndByte {
		return nil, 0, fmt.Errorf("JSON pair span does not match its key and value")
	}
	if err := p.printRequireToken(children[1].node, ":"); err != nil {
		return nil, 0, err
	}
	key, _, err := p.printNode(children[0].node)
	if err != nil {
		return nil, 0, err
	}
	value, _, err := p.printNode(children[2].node)
	if err != nil {
		return nil, 0, err
	}
	colon, err := p.printText(": ")
	if err != nil {
		return nil, 0, err
	}
	result, err := p.printConcat(key, colon, value)
	return result, 0, err
}

func (p *printPrinter) printString(node syntax.Node) (*doc.Doc, int, error) {
	children, err := p.printReadChildren(node)
	if err != nil {
		return nil, 0, err
	}
	if len(children) < 2 || children[0].node.Type != `"` || children[len(children)-1].node.Type != `"` {
		return nil, 0, fmt.Errorf("invalid JSON string shape at bytes %d:%d", node.StartByte, node.EndByte)
	}
	cursor := node.StartByte
	for i, child := range children {
		if child.field != "" || child.node.StartByte != cursor || len(child.node.Children) != 0 {
			return nil, 0, fmt.Errorf("invalid JSON string child at bytes %d:%d", child.node.StartByte, child.node.EndByte)
		}
		switch {
		case i == 0 || i == len(children)-1:
			if child.node.Type != `"` {
				return nil, 0, fmt.Errorf("invalid JSON string quote node %q", child.node.Type)
			}
		default:
			if child.node.Type != "string_content" && child.node.Type != "escape_sequence" {
				return nil, 0, fmt.Errorf("unsupported JSON string child %q", child.node.Type)
			}
		}
		cursor = child.node.EndByte
	}
	if cursor != node.EndByte {
		return nil, 0, fmt.Errorf("JSON string span does not match its content")
	}
	return p.printSourceText(node.StartByte, node.EndByte)
}

func (p *printPrinter) printNumber(node syntax.Node) (*doc.Doc, int, error) {
	if len(node.Children) != 0 {
		return nil, 0, fmt.Errorf("JSON number unexpectedly has child nodes")
	}
	raw := p.source[node.StartByte:node.EndByte]
	normalized, err := p.printNormalizeNumber(raw)
	if err != nil {
		return nil, 0, err
	}
	result, err := p.printText(normalized)
	return result, 0, err
}

func (p *printPrinter) printLiteral(node syntax.Node) (*doc.Doc, int, error) {
	if len(node.Children) != 0 {
		return nil, 0, fmt.Errorf("JSON literal %q unexpectedly has child nodes", node.Type)
	}
	if p.source[node.StartByte:node.EndByte] != node.Type {
		return nil, 0, fmt.Errorf("JSON literal %q does not match its source", node.Type)
	}
	result, err := p.printText(node.Type)
	return result, 0, err
}

func (p *printPrinter) printRead(index int) (syntax.Node, error) {
	if err := p.budget.Use(1); err != nil {
		return syntax.Node{}, err
	}
	node, ok := p.tree.Node(index)
	if !ok {
		return syntax.Node{}, fmt.Errorf("JSON printer encountered invalid node index %d", index)
	}
	if node.StartByte < 0 || node.EndByte < node.StartByte || node.EndByte > len(p.source) {
		return syntax.Node{}, fmt.Errorf("JSON printer encountered invalid source span for %q", node.Type)
	}
	if node.Error || node.Missing || node.HasError || node.Extra {
		return syntax.Node{}, fmt.Errorf("JSON printer cannot print recovery or extra node %q at bytes %d:%d", node.Type, node.StartByte, node.EndByte)
	}
	return node, nil
}

func (p *printPrinter) printReadChildren(parent syntax.Node) ([]printChild, error) {
	children := make([]printChild, 0, len(parent.Children))
	previousEnd := parent.StartByte
	for _, child := range parent.Children {
		node, err := p.printRead(child.Node)
		if err != nil {
			return nil, err
		}
		if node.StartByte < parent.StartByte || node.EndByte > parent.EndByte || node.StartByte < previousEnd {
			return nil, fmt.Errorf("JSON node %q has an invalid child span", parent.Type)
		}
		children = append(children, printChild{node: node, field: child.Field, index: child.Node})
		previousEnd = node.EndByte
	}
	return children, nil
}

func (p *printPrinter) printRequireToken(node syntax.Node, token string) error {
	if node.Type != token || len(node.Children) != 0 || p.source[node.StartByte:node.EndByte] != token {
		return fmt.Errorf("JSON token %q does not match its source", token)
	}
	return nil
}

func (p *printPrinter) printSourceText(start, end int) (*doc.Doc, int, error) {
	if start < 0 || end < start || end > len(p.source) {
		return nil, 0, fmt.Errorf("JSON printer encountered invalid source text span %d:%d", start, end)
	}
	result, err := p.printText(p.source[start:end])
	return result, 0, err
}

func (p *printPrinter) printNormalizeNumber(raw string) (string, error) {
	if len(raw) <= 1 {
		return raw, nil
	}
	exponentAt, err := p.printFindExponent(raw)
	if err != nil {
		return "", err
	}
	mantissa := raw
	exponent := ""
	if exponentAt >= 0 {
		mantissa = raw[:exponentAt]
		exponentText := raw[exponentAt+1:]
		sign := ""
		if strings.HasPrefix(exponentText, "+") {
			exponentText = exponentText[1:]
		} else if strings.HasPrefix(exponentText, "-") {
			sign = "-"
			exponentText = exponentText[1:]
		}
		if len(exponentText) == 0 {
			return "", fmt.Errorf("invalid JSON number exponent")
		}
		zeroes, err := p.printExponentLeadingZeroes(exponentText)
		if err != nil {
			return "", err
		}
		exponentText = exponentText[zeroes:]
		if exponentText != "0" {
			exponent = "e" + sign + exponentText
		}
	}

	if dot := strings.IndexByte(mantissa, '.'); dot >= 0 {
		end := len(mantissa)
		for end > dot+2 {
			start := max(dot+2, end-256)
			if err := p.budget.Use(end - start); err != nil {
				return "", err
			}
			for end > start {
				if mantissa[end-1] != '0' {
					return mantissa[:end] + exponent, nil
				}
				end--
			}
		}
		mantissa = mantissa[:end]
	}
	return mantissa + exponent, nil
}

func (p *printPrinter) printExponentLeadingZeroes(exponent string) (int, error) {
	limit := len(exponent) - 1
	for at := 0; at < limit; {
		end := min(at+256, limit)
		if err := p.budget.Use(end - at); err != nil {
			return 0, err
		}
		for at < end {
			if exponent[at] != '0' {
				return at, nil
			}
			at++
		}
	}
	return limit, nil
}

func (p *printPrinter) printFindExponent(raw string) (int, error) {
	for start := 0; start < len(raw); {
		end := min(start+256, len(raw))
		if err := p.budget.Use(end - start); err != nil {
			return -1, err
		}
		for at := start; at < end; at++ {
			if raw[at] == 'e' || raw[at] == 'E' {
				return at, nil
			}
		}
		start = end
	}
	return -1, nil
}

func (p *printPrinter) printObjectWrapHint(openBrace, firstMember syntax.Node) (bool, error) {
	start, end := openBrace.EndByte, firstMember.StartByte
	if err := p.printChargeSourceRange(start, end); err != nil {
		return false, err
	}
	for at := start; at < end; at++ {
		if (at-start)%256 == 0 {
			if err := p.budget.Use(0); err != nil {
				return false, err
			}
		}
		if p.source[at] == '\n' || p.source[at] == '\r' {
			return true, nil
		}
	}
	return false, nil
}

func (p *printPrinter) printSourceBlankLine(start, end int, afterComma bool) (bool, error) {
	if start < 0 || end < start || end > len(p.source) {
		return false, fmt.Errorf("JSON printer encountered invalid source gap %d:%d", start, end)
	}
	if err := p.printChargeSourceRange(start, end); err != nil {
		return false, err
	}
	index := start
	if afterComma {
		for index < end && p.source[index] != ',' {
			if (index-start)%256 == 0 {
				if err := p.budget.Use(0); err != nil {
					return false, err
				}
			}
			if !printIsJSONWhitespace(p.source[index]) {
				return false, nil
			}
			index++
		}
		if index == end {
			return false, fmt.Errorf("JSON array separator is missing from source gap")
		}
		index++
	}

	for index < end {
		if (index-start)%256 == 0 {
			if err := p.budget.Use(0); err != nil {
				return false, err
			}
		}
		if p.source[index] == '\n' || p.source[index] == '\r' {
			index = printSkipJSONNewline(p.source, index, end)
			for index < end && (p.source[index] == ' ' || p.source[index] == '\t') {
				if (index-start)%256 == 0 {
					if err := p.budget.Use(0); err != nil {
						return false, err
					}
				}
				index++
			}
			return index < end && (p.source[index] == '\n' || p.source[index] == '\r'), nil
		}
		if afterComma {
			if p.source[index] != ' ' && p.source[index] != '\t' {
				return false, nil
			}
		} else if p.source[index] != ',' && !printIsJSONWhitespace(p.source[index]) {
			return false, nil
		}
		index++
	}
	return false, nil
}

func printSkipJSONNewline(source string, at, end int) int {
	if source[at] == '\r' {
		at++
		if at < end && source[at] == '\n' {
			at++
		}
		return at
	}
	return at + 1
}

func printIsJSONWhitespace(char byte) bool {
	switch char {
	case ' ', '\t', '\r', '\n':
		return true
	default:
		return false
	}
}

func (p *printPrinter) printChargeScan(count int) error {
	for count > 0 {
		chunk := min(count, 256)
		if err := p.budget.Use(chunk); err != nil {
			return err
		}
		count -= chunk
	}
	return nil
}

func (p *printPrinter) printChargeSourceRange(start, end int) error {
	if start < 0 || end < start || end > len(p.source) {
		return fmt.Errorf("JSON printer encountered invalid source range %d:%d", start, end)
	}
	return p.printChargeScan(end - start)
}

func (p *printPrinter) printText(text string) (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	if err := p.printChargeScan(len(text)); err != nil {
		return nil, err
	}
	return doc.Text(text), nil
}

func (p *printPrinter) printConcat(parts ...*doc.Doc) (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	if err := p.budget.Use(len(parts)); err != nil {
		return nil, err
	}
	return doc.Concat(parts...), nil
}

func (p *printPrinter) printGroup(contents *doc.Doc, shouldBreak bool) (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	return doc.Group(contents, shouldBreak), nil
}

func (p *printPrinter) printIndent(contents *doc.Doc) (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	return doc.Indent(contents), nil
}

func (p *printPrinter) printFill(parts ...*doc.Doc) (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	if err := p.budget.Use(len(parts)); err != nil {
		return nil, err
	}
	return doc.Fill(parts...), nil
}

func (p *printPrinter) printLine() (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	return doc.Line(), nil
}

func (p *printPrinter) printSoftLine() (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	return doc.SoftLine(), nil
}

func (p *printPrinter) printHardLine() (*doc.Doc, error) {
	if err := p.budget.Use(1); err != nil {
		return nil, err
	}
	return doc.HardLine(), nil
}

func printIsValueType(nodeType string) bool {
	switch nodeType {
	case "object", "array", "string", "number", "true", "false", "null":
		return true
	default:
		return false
	}
}

func printExpectedSeparatorCount(values int) int {
	if values == 0 {
		return 0
	}
	return 2*values - 1
}

func printShouldBreakArray(elements []printArrayElement) bool {
	if len(elements) < 2 {
		return false
	}
	for i, element := range elements {
		if (element.child.node.Type != "array" && element.child.node.Type != "object") || element.items <= 1 {
			return false
		}
		if i+1 < len(elements) && element.child.node.Type != elements[i+1].child.node.Type {
			return false
		}
	}
	return true
}
