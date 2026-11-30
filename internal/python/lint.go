package python

import (
	"bytes"
	"context"
	"sort"
	"unicode"

	"github.com/odvcencio/gotreesitter"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

const bareExceptCode = "E722"

// Lint reports parser diagnostics and the built-in Ruff-compatible E722 rule.
// It recognizes handler-line noqa and standalone ruff/flake8 file directives.
func Lint(ctx context.Context, source string) ([]parse.Diagnostic, error) {
	document, err := Parse(ctx, []byte(source))
	if err != nil {
		return nil, err
	}
	defer document.Release()
	return LintDocument(ctx, document)
}

// LintDocument analyzes an existing parser snapshot without reparsing.
func LintDocument(ctx context.Context, document *Document) ([]parse.Diagnostic, error) {

	diagnostics := append([]parse.Diagnostic(nil), document.Diagnostics...)
	lintFindings, err := bareExceptFindings(ctx, document.Source, document.Tree.RootNode(), document.Language)
	if err != nil {
		return nil, err
	}
	for _, finding := range lintFindings {
		diagnostics = appendBounded(diagnostics, finding)
	}
	sortDiagnostics(diagnostics)
	return diagnostics, ctx.Err()
}

func bareExceptFindings(ctx context.Context, source []byte, root *gotreesitter.Node, language *gotreesitter.Language) ([]parse.Diagnostic, error) {
	suppressedRows := make(map[int]struct{})
	excepts := make([]*gotreesitter.Node, 0)
	nodes := []*gotreesitter.Node{root}
	for visited := 0; len(nodes) > 0; visited++ {
		if visited&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		last := len(nodes) - 1
		node := nodes[last]
		nodes = nodes[:last]
		if node == nil {
			continue
		}
		switch node.Type(language) {
		case "comment":
			start, end := int(node.StartByte()), int(node.EndByte())
			if start < 0 || end < start || end > len(source) {
				continue
			}
			comment := source[start:end]
			if fileNoqaSuppresses(comment, bareExceptCode) {
				column := int(node.StartPoint().Column)
				if column <= start && len(bytes.TrimSpace(source[start-column:start])) == 0 {
					return nil, ctx.Err()
				}
			}
			if commentSuppresses(comment, bareExceptCode) {
				suppressedRows[int(node.StartPoint().Row)] = struct{}{}
			}
		case "except_clause":
			excepts = append(excepts, node)
		}
		for i := node.ChildCount() - 1; i >= 0; i-- {
			nodes = append(nodes, node.Child(i))
		}
	}

	findings := make([]parse.Diagnostic, 0)
	for i, clause := range excepts {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if clause.HasErrorOrMissing() || clause.ChildByFieldName("value", language) != nil || exceptStarMarkerWithoutType(clause, language) != nil || hasDirectBareRaise(clause, language) {
			continue
		}
		start := clause.StartByte()
		end := clause.EndByte()
		for childIndex := 0; childIndex < clause.ChildCount(); childIndex++ {
			child := clause.Child(childIndex)
			if child != nil && child.Type(language) == "except" {
				start = child.StartByte()
				end = child.EndByte()
				break
			}
		}
		point := clause.StartPoint()
		if _, suppressed := suppressedRows[int(point.Row)]; suppressed {
			continue
		}
		findings = appendBounded(findings, parse.Diagnostic{
			Code: bareExceptCode, Message: "Do not use bare `except`",
			StartByte: int(start), EndByte: int(end),
			StartPoint: syntax.Point{Row: int(point.Row), Column: int(point.Column)},
			EndPoint:   syntax.Point{Row: int(point.Row), Column: int(point.Column) + int(end-start)},
		})
	}
	return findings, ctx.Err()
}

func hasDirectBareRaise(clause *gotreesitter.Node, language *gotreesitter.Language) bool {
	var body *gotreesitter.Node
	for i := 0; i < clause.ChildCount(); i++ {
		child := clause.Child(i)
		if child != nil && child.Type(language) == "block" {
			body = child
			break
		}
	}
	if body == nil {
		return false
	}
	for i := 0; i < body.NamedChildCount(); i++ {
		statement := body.NamedChild(i)
		if statement != nil && statement.Type(language) == "raise_statement" && statement.NamedChildCount() == 0 {
			return true
		}
	}
	return false
}

// Ruff recognizes case-sensitive tool prefixes on a standalone comment.
func fileNoqaSuppresses(comment []byte, rule string) bool {
	body := bytes.TrimSpace(bytes.TrimPrefix(comment, []byte("#")))
	prefix, rest, ok := bytes.Cut(body, []byte(":"))
	if !ok || (!bytes.Equal(prefix, []byte("ruff")) && !bytes.Equal(prefix, []byte("flake8"))) {
		return false
	}
	directive := bytes.TrimSpace(rest)
	if len(directive) < 4 || !bytes.EqualFold(directive[:4], []byte("noqa")) {
		return false
	}
	return noqaSuffixSuppresses(directive[4:], rule)
}

func commentSuppresses(comment []byte, rule string) bool {
	for offset := 0; offset < len(comment); {
		relative := bytes.IndexByte(comment[offset:], '#')
		if relative < 0 {
			break
		}
		hash := offset + relative
		offset = hash + 1
		text := bytes.TrimLeftFunc(comment[hash+1:], unicode.IsSpace)
		if len(text) < 4 || !bytes.EqualFold(text[:4], []byte("noqa")) {
			continue
		}
		if noqaSuffixSuppresses(text[4:], rule) {
			return true
		}
	}
	return false
}

func noqaSuffixSuppresses(afterKeyword []byte, rule string) bool {
	trimmed := bytes.TrimLeftFunc(afterKeyword, unicode.IsSpace)
	if len(trimmed) == 0 || trimmed[0] == '#' {
		return true
	}
	if len(trimmed) < len(afterKeyword) && trimmed[0] != ':' {
		return true
	}
	if trimmed[0] != ':' {
		return false
	}
	codes, _, _ := bytes.Cut(trimmed[1:], []byte("#"))
	for _, code := range bytes.FieldsFunc(codes, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		if !validNoqaCode(code) {
			break
		}
		if bytes.Equal(code, []byte(rule)) {
			return true
		}
	}
	return false
}

// Ruff stops reading the code list at the first malformed token.
func validNoqaCode(code []byte) bool {
	letters := 0
	for letters < len(code) && code[letters] >= 'A' && code[letters] <= 'Z' {
		letters++
	}
	if letters == 0 || letters == len(code) {
		return false
	}
	for _, ch := range code[letters:] {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func sortDiagnostics(diagnostics []parse.Diagnostic) {
	sort.SliceStable(diagnostics, func(i, j int) bool {
		if diagnostics[i].StartByte != diagnostics[j].StartByte {
			return diagnostics[i].StartByte < diagnostics[j].StartByte
		}
		if diagnostics[i].EndByte != diagnostics[j].EndByte {
			return diagnostics[i].EndByte < diagnostics[j].EndByte
		}
		return diagnostics[i].Code < diagnostics[j].Code
	})
}
