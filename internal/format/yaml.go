package format

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"hash"
	"sort"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/odvcencio/gotreesitter"
	yamlgrammar "github.com/odvcencio/gotreesitter/grammars/yaml"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
	"prettiest/internal/work"
)

const (
	yamlParseMemoryBytes = 512 << 20
	yamlMaxTreeDepth     = 1024
	yamlMaxDiagnostics   = 256
)

type yamlToken struct {
	start int
	end   int
	typ   string
	flow  int
}

type yamlEdit struct {
	start int
	end   int
	text  string
}

type yamlWalkEntry struct {
	node       *gotreesitter.Node
	depth      int
	insideFlow bool
	close      bool
}

// formatYAML formats a deliberately small, source-preserving YAML subset.
// It relies on GoTreeSitter for syntax boundaries and only rewrites trivia
// between concrete source tokens.
func formatYAML(ctx context.Context, source string) (*Result, error) {
	return formatYAMLSource(ctx, source, false)
}

func formatYAMLSource(ctx context.Context, source string, ansible bool) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("formatting YAML source requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("formatting YAML source exceeds the 64 MiB limit")
	}
	if !utf8.ValidString(source) {
		start := yamlInvalidUTF8Offset(source)
		return yamlUnsupportedSource(source, "YAML input must be valid UTF-8", start, min(start+1, len(source))), nil
	}
	if strings.HasPrefix(source, "\ufeff") {
		return yamlUnsupportedSource(source, "a leading byte-order mark is outside the YAML formatter scope", 0, len("\ufeff")), nil
	}
	if strings.TrimSpace(source) == "" {
		return yamlUnsupportedSource(source, "empty YAML documents are outside the formatter scope", 0, 0), nil
	}

	parsed, language, err := parseYAMLStrict(ctx, source)
	if err != nil {
		return nil, err
	}
	root := parsed.RootNode()
	if root == nil {
		parsed.Release()
		return nil, fmt.Errorf("YAML parser returned no root node")
	}
	if root.HasErrorOrMissing() || root.StartByte() != 0 || int(root.EndByte()) != len(source) {
		diagnostics, diagnosticErr := yamlSyntaxDiagnostics(ctx, source, root)
		parsed.Release()
		if diagnosticErr != nil {
			return nil, diagnosticErr
		}
		return &Result{Text: source, Diagnostics: diagnostics}, nil
	}

	if ansible {
		diagnostic, err := ansibleTemplateDiagnostic(ctx, source, root, language)
		if err != nil || diagnostic != nil {
			parsed.Release()
			if err != nil {
				return nil, err
			}
			return &Result{Text: source, Diagnostics: []parse.Diagnostic{*diagnostic}}, nil
		}
	}
	budget := work.New(ctx)
	tokens, before, unsupported, err := yamlAnalyze(ctx, budget, source, root, language)
	if err != nil {
		parsed.Release()
		return nil, err
	}
	if unsupported != nil {
		parsed.Release()
		return &Result{Text: source, Diagnostics: []parse.Diagnostic{*unsupported}}, nil
	}
	indentEdits, err := yamlIndentEdits(ctx, budget, source, root, language)
	if err != nil {
		parsed.Release()
		return nil, err
	}
	edits, err := yamlTokenGapEdits(budget, source, tokens)
	if err != nil {
		parsed.Release()
		return nil, err
	}
	edits = append(edits, indentEdits...)
	formatted, err := yamlApplyEdits(ctx, source, edits)
	parsed.Release()
	if err != nil {
		return nil, err
	}
	formatted, err = yamlNormalizeOutput(ctx, formatted, budget)
	if err != nil {
		return nil, err
	}

	if len(formatted) > MaxOutputBytes {
		return nil, fmt.Errorf("formatted YAML output exceeds the 128 MiB limit")
	}
	verified, verifiedLanguage, err := parseYAMLStrict(ctx, formatted)
	if err != nil {
		return nil, fmt.Errorf("verify formatted YAML: %w", err)
	}
	verifiedRoot := verified.RootNode()
	if verifiedRoot == nil || verifiedRoot.HasErrorOrMissing() || verifiedRoot.StartByte() != 0 || int(verifiedRoot.EndByte()) != len(formatted) {
		verified.Release()
		return yamlUnsupportedSource(source, "formatted YAML did not reparse cleanly; source was preserved", 0, len(source)), nil
	}
	_, after, verifyUnsupported, err := yamlAnalyze(ctx, budget, formatted, verifiedRoot, verifiedLanguage)
	verified.Release()
	if err != nil {
		return nil, err
	}
	if verifyUnsupported != nil || !bytes.Equal(before, after) {
		return yamlUnsupportedSource(source, "formatting changed the parsed YAML token structure; source was preserved", 0, len(source)), nil
	}
	return &Result{Text: formatted, Changed: formatted != source}, nil
}

func parseYAMLStrict(ctx context.Context, source string) (*gotreesitter.Tree, *gotreesitter.Language, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	language := yamlgrammar.Language()
	if language == nil {
		return nil, nil, fmt.Errorf("GoTreeSitter YAML grammar is unavailable")
	}
	parser := gotreesitter.NewParser(language)
	parser.SetMemoryBudgetBytes(yamlParseMemoryBytes)
	var cancelled uint32
	parser.SetCancellationFlag(&cancelled)
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	parsed, err := parser.ParseStrict([]byte(source))
	stop()
	if contextErr := ctx.Err(); contextErr != nil {
		if parsed != nil {
			parsed.Release()
		}
		return nil, nil, contextErr
	}
	if err != nil {
		if parsed != nil {
			parsed.Release()
		}
		return nil, nil, fmt.Errorf("parse YAML: %w", err)
	}
	if parsed == nil {
		return nil, nil, fmt.Errorf("YAML parser returned no tree")
	}
	return parsed, language, nil
}

func yamlAnalyze(ctx context.Context, budget *work.Budget, source string, root *gotreesitter.Node, language *gotreesitter.Language) ([]yamlToken, []byte, *parse.Diagnostic, error) {
	tokens := make([]yamlToken, 0)
	documents := 0
	hasCollection := false
	stack := []yamlWalkEntry{{node: root}}
	fingerprint := sha256.New()
	for len(stack) > 0 {
		if err := budget.Use(1); err != nil {
			return nil, nil, nil, err
		}
		entry := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if entry.close {
			yamlWriteSignature(fingerprint, "E", "")
			continue
		}
		node := entry.node
		if node == nil {
			return nil, nil, nil, fmt.Errorf("YAML syntax tree contains a nil child")
		}
		if entry.depth > yamlMaxTreeDepth {
			return nil, nil, nil, fmt.Errorf("YAML syntax tree exceeds depth %d", yamlMaxTreeDepth)
		}
		typ := node.Type(language)
		insideFlow := entry.insideFlow || typ == "flow_mapping" || typ == "flow_sequence"
		if typ == "document" {
			documents++
		}
		if typ == "block_mapping" || typ == "block_sequence" || typ == "flow_mapping" || typ == "flow_sequence" {
			hasCollection = true
		}
		if message := yamlUnsupportedNode(typ); message != "" {
			diagnostic := yamlNodeDiagnostic(node, "yaml-unsupported", message)
			return nil, nil, &diagnostic, nil
		}
		if typ == "flow_mapping" || typ == "flow_sequence" {
			if node.StartPoint().Row != node.EndPoint().Row {
				diagnostic := yamlNodeDiagnostic(node, "yaml-unsupported", "multiline flow collections are outside the formatter scope")
				return nil, nil, &diagnostic, nil
			}
		}
		if typ == "plain_scalar" || typ == "single_quote_scalar" || typ == "double_quote_scalar" {
			if node.StartPoint().Row != node.EndPoint().Row {
				diagnostic := yamlNodeDiagnostic(node, "yaml-unsupported", "multiline scalar values are outside the formatter scope")
				return nil, nil, &diagnostic, nil
			}
		}
		if typ == "comment" && entry.insideFlow {
			diagnostic := yamlNodeDiagnostic(node, "yaml-unsupported", "comments inside flow collections are outside the formatter scope")
			return nil, nil, &diagnostic, nil
		}
		if typ == "block_mapping_pair" || typ == "flow_pair" {
			key := node.ChildByFieldName("key", language)
			keyOK, keyErr := yamlScalarKey(budget, key, language)
			if keyErr != nil {
				return nil, nil, nil, keyErr
			}
			if key == nil || !keyOK {
				diagnostic := yamlNodeDiagnostic(node, "yaml-unsupported", "mapping keys must be single-line scalar values in this formatter scope")
				return nil, nil, &diagnostic, nil
			}
			for index := 0; index < node.ChildCount(); index++ {
				child := node.Child(index)
				if child != nil && child.Type(language) == "?" {
					diagnostic := yamlNodeDiagnostic(node, "yaml-unsupported", "explicit mapping keys are outside the formatter scope")
					return nil, nil, &diagnostic, nil
				}
			}
		}

		childCount := node.ChildCount()
		if childCount == 0 {
			start, end := int(node.StartByte()), int(node.EndByte())
			if start < 0 || end < start || end > len(source) {
				return nil, nil, nil, fmt.Errorf("YAML syntax node has an invalid source span [%d,%d)", start, end)
			}
			text := source[start:end]
			if len(text) > 0 && strings.TrimSpace(text) != "" {
				tokens = append(tokens, yamlToken{start: start, end: end, typ: typ})
				yamlWriteSignature(fingerprint, "L", typ)
				yamlWriteSignature(fingerprint, "T", text)
			}
			continue
		}
		yamlWriteSignature(fingerprint, "N", typ)
		stack = append(stack, yamlWalkEntry{close: true})
		for index := childCount - 1; index >= 0; index-- {
			child := node.Child(index)
			if child == nil {
				return nil, nil, nil, fmt.Errorf("YAML syntax tree has a nil child")
			}
			stack = append(stack, yamlWalkEntry{
				node: child, depth: entry.depth + 1,
				insideFlow: insideFlow,
			})
		}
	}
	if documents != 1 {
		diagnostic := yamlDiagnosticAt(source, "yaml-unsupported", "only a single YAML document is supported", 0, len(source))
		return nil, nil, &diagnostic, nil
	}
	if !hasCollection {
		diagnostic := yamlDiagnosticAt(source, "yaml-unsupported", "the formatter supports documents containing block or flow mappings and sequences", 0, len(source))
		return nil, nil, &diagnostic, nil
	}
	for index := range tokens {
		if index > 0 && tokens[index].start < tokens[index-1].end {
			return nil, nil, nil, fmt.Errorf("YAML source tokens overlap at byte %d", tokens[index].start)
		}
	}
	yamlMarkFlowTokens(tokens)
	return tokens, fingerprint.Sum(nil), nil, nil
}

func yamlUnsupportedNode(typ string) string {
	switch typ {
	case "block_scalar":
		return "block scalar values are outside the formatter scope"
	case "tag", "anchor", "alias", "anchor_name":
		return "tags, anchors, and aliases are outside the formatter scope"
	case "yaml_directive", "tag_directive", "reserved_directive", "yaml_version", "tag_handle", "tag_prefix", "directive_name":
		return "YAML directives are outside the formatter scope"
	}
	return ""
}

func yamlScalarKey(budget *work.Budget, node *gotreesitter.Node, language *gotreesitter.Language) (bool, error) {
	if node == nil {
		return false, nil
	}
	type entry struct {
		node  *gotreesitter.Node
		depth int
	}
	stack := []entry{{node: node}}
	for len(stack) > 0 {
		if err := budget.Use(1); err != nil {
			return false, err
		}
		currentEntry := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if currentEntry.depth > yamlMaxTreeDepth {
			return false, fmt.Errorf("YAML mapping key exceeds depth %d", yamlMaxTreeDepth)
		}
		current := currentEntry.node
		switch current.Type(language) {
		case "block_mapping", "block_sequence", "flow_mapping", "flow_sequence", "block_scalar", "tag", "anchor", "alias":
			return false, nil
		}
		for index := current.ChildCount() - 1; index >= 0; index-- {
			child := current.Child(index)
			if child != nil {
				stack = append(stack, entry{node: child, depth: currentEntry.depth + 1})
			}
		}
	}
	return true, nil
}

func yamlMarkFlowTokens(tokens []yamlToken) {
	depth := 0
	for index := range tokens {
		token := &tokens[index]
		switch token.typ {
		case "[", "{":
			depth++
			token.flow = depth
		case "]", "}":
			if depth > 0 {
				token.flow = depth
				depth--
			}
		default:
			token.flow = depth
		}
	}
}

func yamlIndentEdits(ctx context.Context, budget *work.Budget, source string, root *gotreesitter.Node, language *gotreesitter.Language) ([]yamlEdit, error) {
	type entry struct {
		node         *gotreesitter.Node
		depth        int
		hasParent    bool
		parentIndent int
	}
	stack := []entry{{node: root}}
	byLine := make(map[int]yamlEdit)
	for len(stack) > 0 {
		if err := budget.Use(1); err != nil {
			return nil, err
		}
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if current.node == nil {
			return nil, fmt.Errorf("YAML syntax tree contains a nil child")
		}
		if current.depth > yamlMaxTreeDepth {
			return nil, fmt.Errorf("YAML syntax tree exceeds depth %d", yamlMaxTreeDepth)
		}
		typ := current.node.Type(language)
		indent := current.parentIndent
		hasCollection := current.hasParent
		if typ == "block_mapping" || typ == "block_sequence" {
			indent = 0
			if current.hasParent {
				indent = current.parentIndent + IndentWidth
			}
			hasCollection = true
		}
		if typ == "block_mapping_pair" {
			yamlAddIndentEdit(source, int(current.node.StartByte()), indent, byLine)
		}
		if typ == "block_sequence_item" {
			for childIndex := 0; childIndex < current.node.ChildCount(); childIndex++ {
				child := current.node.Child(childIndex)
				if child != nil && child.Type(language) == "-" {
					yamlAddIndentEdit(source, int(child.StartByte()), indent, byLine)
					break
				}
			}
		}
		for childIndex := current.node.ChildCount() - 1; childIndex >= 0; childIndex-- {
			child := current.node.Child(childIndex)
			if child == nil {
				return nil, fmt.Errorf("YAML syntax tree has a nil child")
			}
			stack = append(stack, entry{node: child, depth: current.depth + 1, hasParent: hasCollection, parentIndent: indent})
		}
	}
	edits := make([]yamlEdit, 0, len(byLine))
	for _, edit := range byLine {
		edits = append(edits, edit)
	}
	return edits, nil
}

func yamlAddIndentEdit(source string, tokenStart, target int, byLine map[int]yamlEdit) {
	if tokenStart < 0 || tokenStart > len(source) {
		return
	}
	lineStart := tokenStart
	for lineStart > 0 && source[lineStart-1] != '\n' && source[lineStart-1] != '\r' {
		lineStart--
	}
	for offset := lineStart; offset < tokenStart; offset++ {
		if source[offset] != ' ' && source[offset] != '\t' {
			return
		}
	}
	if target < 0 {
		return
	}
	if _, exists := byLine[lineStart]; exists {
		return
	}
	byLine[lineStart] = yamlEdit{start: lineStart, end: tokenStart, text: strings.Repeat(" ", target)}
}

func yamlTokenGapEdits(budget *work.Budget, source string, tokens []yamlToken) ([]yamlEdit, error) {
	edits := make([]yamlEdit, 0, len(tokens)/2)
	for index := 1; index < len(tokens); index++ {
		if err := budget.Use(1); err != nil {
			return nil, err
		}
		previous, next := tokens[index-1], tokens[index]
		if previous.end > next.start {
			return nil, fmt.Errorf("YAML source tokens overlap at byte %d", next.start)
		}
		gap := source[previous.end:next.start]
		formatted, change := yamlFormatGap(previous, next, gap)
		if change && formatted != gap {
			edits = append(edits, yamlEdit{start: previous.end, end: next.start, text: formatted})
		}
	}
	return edits, nil
}

func yamlFormatGap(previous, next yamlToken, gap string) (string, bool) {
	if strings.ContainsAny(gap, "\r\n") {
		return gap, false
	}
	for index := 0; index < len(gap); index++ {
		if gap[index] != ' ' && gap[index] != '\t' {
			return gap, false
		}
	}
	if next.typ == "comment" {
		return " ", true
	}
	if next.typ == ":" || next.typ == "," {
		return "", true
	}
	if previous.typ == ":" {
		if next.typ == "]" || next.typ == "}" || next.typ == "," {
			return "", true
		}
		return " ", true
	}
	if previous.typ == "-" && previous.flow == 0 {
		return " ", true
	}
	if previous.flow > 0 || next.flow > 0 {
		if previous.typ == "," {
			if next.typ == "]" || next.typ == "}" {
				return "", true
			}
			return " ", true
		}
		if previous.typ == "[" {
			return "", true
		}
		if previous.typ == "{" {
			if next.typ == "}" {
				return "", true
			}
			return " ", true
		}
		if next.typ == "]" {
			return "", true
		}
		if next.typ == "}" {
			if previous.typ == "{" {
				return "", true
			}
			return " ", true
		}
	}
	return gap, false
}

func yamlApplyEdits(ctx context.Context, source string, edits []yamlEdit) (string, error) {
	sort.SliceStable(edits, func(left, right int) bool {
		if edits[left].start != edits[right].start {
			return edits[left].start < edits[right].start
		}
		return edits[left].end < edits[right].end
	})
	writer := &formatOutputWriter{ctx: ctx}
	position := 0
	for _, edit := range edits {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if edit.start < position || edit.end < edit.start || edit.end > len(source) {
			return "", fmt.Errorf("YAML formatter generated overlapping or invalid edits")
		}
		if _, err := writer.Write([]byte(source[position:edit.start])); err != nil {
			return "", err
		}
		if _, err := writer.Write([]byte(edit.text)); err != nil {
			return "", err
		}
		position = edit.end
	}
	if _, err := writer.Write([]byte(source[position:])); err != nil {
		return "", err
	}
	if writer.buffer.Len() == 0 || writer.buffer.Bytes()[writer.buffer.Len()-1] != '\n' && writer.buffer.Bytes()[writer.buffer.Len()-1] != '\r' {
		if _, err := writer.Write([]byte("\n")); err != nil {
			return "", err
		}
	}
	return writer.buffer.String(), nil
}

func yamlNormalizeOutput(ctx context.Context, source string, budget *work.Budget) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	output := make([]byte, 0, len(source)+1)
	lineStart := 0
	for offset := 0; offset < len(source); {
		if offset&4095 == 0 {
			if err := budget.Use(min(4096, len(source)-offset)); err != nil {
				return "", err
			}
		}
		character := source[offset]
		offset++
		if character == '\r' {
			if offset < len(source) && source[offset] == '\n' {
				offset++
			}
			character = '\n'
		}
		if character == '\n' {
			for len(output) > lineStart && (output[len(output)-1] == ' ' || output[len(output)-1] == '\t') {
				output = output[:len(output)-1]
			}
			output = append(output, '\n')
			lineStart = len(output)
			continue
		}
		output = append(output, character)
		if len(output) > MaxOutputBytes {
			return "", fmt.Errorf("formatted YAML output exceeds the 128 MiB limit")
		}
	}
	for len(output) > 0 && output[len(output)-1] == '\n' {
		output = output[:len(output)-1]
	}
	if len(output) >= MaxOutputBytes {
		return "", fmt.Errorf("formatted YAML output exceeds the 128 MiB limit")
	}
	output = append(output, '\n')
	return string(output), nil
}

func yamlWriteSignature(destination hash.Hash, kind, text string) {
	destination.Write([]byte{byte(len(kind))})
	destination.Write([]byte(kind))
	var length [8]byte
	textLength := uint64(len(text))
	for index := range length {
		length[index] = byte(textLength >> (8 * index))
	}
	destination.Write(length[:])
	destination.Write([]byte(text))
}

func yamlSyntaxDiagnostics(ctx context.Context, source string, root *gotreesitter.Node) ([]parse.Diagnostic, error) {
	type entry struct {
		node    *gotreesitter.Node
		inError bool
		depth   int
	}
	stack := []entry{{node: root}}
	diagnostics := make([]parse.Diagnostic, 0)
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if current.depth > yamlMaxTreeDepth {
			return nil, fmt.Errorf("YAML syntax tree exceeds depth %d", yamlMaxTreeDepth)
		}
		node := current.node
		if node == nil {
			return nil, fmt.Errorf("YAML syntax tree contains a nil child")
		}
		if node.IsMissing() {
			diagnostics = append(diagnostics, yamlNodeDiagnostic(node, "yaml-missing-syntax", "missing "+node.Type(yamlgrammar.Language())))
		} else if node.IsError() && !current.inError {
			diagnostics = append(diagnostics, yamlNodeDiagnostic(node, "yaml-syntax", "unrecognized YAML syntax"))
		}
		if len(diagnostics) >= yamlMaxDiagnostics {
			break
		}
		inError := current.inError || node.IsError()
		for index := node.ChildCount() - 1; index >= 0; index-- {
			child := node.Child(index)
			if child == nil {
				return nil, fmt.Errorf("YAML syntax tree contains a nil child")
			}
			stack = append(stack, entry{node: child, inError: inError, depth: current.depth + 1})
		}
	}
	if len(diagnostics) == 0 {
		end := min(int(root.EndByte()), len(source))
		diagnostics = append(diagnostics, yamlDiagnosticAt(source, "yaml-syntax", "invalid YAML syntax", end, end))
	}
	sort.SliceStable(diagnostics, func(left, right int) bool { return diagnostics[left].StartByte < diagnostics[right].StartByte })
	return diagnostics, nil
}

func yamlNodeDiagnostic(node *gotreesitter.Node, code, message string) parse.Diagnostic {
	start, end := int(node.StartByte()), int(node.EndByte())
	if end < start {
		end = start
	}
	return parse.Diagnostic{
		Code: code, Message: message, StartByte: start, EndByte: end,
		StartPoint: syntax.Point{Row: int(node.StartPoint().Row), Column: int(node.StartPoint().Column)},
		EndPoint:   syntax.Point{Row: int(node.EndPoint().Row), Column: int(node.EndPoint().Column)},
	}
}

func yamlUnsupportedSource(source, message string, start, end int) *Result {
	diagnostic := yamlDiagnosticAt(source, "yaml-unsupported", message, start, end)
	return &Result{Text: source, Diagnostics: []parse.Diagnostic{diagnostic}}
}

func yamlDiagnosticAt(source, code, message string, start, end int) parse.Diagnostic {
	start = max(0, min(start, len(source)))
	end = max(start, min(end, len(source)))
	return parse.Diagnostic{
		Code: code, Message: message, StartByte: start, EndByte: end,
		StartPoint: yamlPointAt(source, start), EndPoint: yamlPointAt(source, end),
	}
}

func yamlPointAt(source string, offset int) syntax.Point {
	point := syntax.Point{}
	for index := 0; index < offset; index++ {
		switch source[index] {
		case '\r':
			point.Row++
			point.Column = 0
			if index+1 < offset && source[index+1] == '\n' {
				index++
			}
		case '\n':
			point.Row++
			point.Column = 0
		default:
			point.Column++
		}
	}
	return point
}

func yamlInvalidUTF8Offset(source string) int {
	for offset := 0; offset < len(source); {
		_, size := utf8.DecodeRuneInString(source[offset:])
		if size == 1 && source[offset] >= utf8.RuneSelf {
			return offset
		}
		offset += size
	}
	return 0
}

// Only quoted YAML scalars and comments may contain template delimiters in
// this dialect slice. Validate the gaps between those source ranges in order.
func ansibleTemplateDiagnostic(ctx context.Context, source string, root *gotreesitter.Node, language *gotreesitter.Language) (*parse.Diagnostic, error) {
	gap := func(start, end int) *parse.Diagnostic {
		for i := start; i+1 < end; i++ {
			if source[i] == '{' && (source[i+1] == '{' || source[i+1] == '%' || source[i+1] == '#') {
				d := yamlDiagnosticAt(source, "ansible-unsupported", "template expressions require a quoted scalar in this formatter", i, i+2)
				return &d
			}
		}
		return nil
	}
	cursor := 0
	stack := []*gotreesitter.Node{root}
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch n.Type(language) {
		case "single_quote_scalar", "double_quote_scalar", "comment":
			if d := gap(cursor, int(n.StartByte())); d != nil {
				return d, nil
			}
			cursor = int(n.EndByte())
		default:
			for i := n.ChildCount() - 1; i >= 0; i-- {
				stack = append(stack, n.Child(i))
			}
		}
	}
	return gap(cursor, len(source)), nil
}
