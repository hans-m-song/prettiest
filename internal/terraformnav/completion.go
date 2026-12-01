package terraformnav

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

const (
	maxCompletionItems   = 200
	maxCompletionBytes   = 64 << 10
	maxQualifiedSegments = 32
)

type completionMode uint8

const (
	noCompletion completionMode = iota
	blockCompletion
	variableCompletion
	addressCompletion
)

// CompletionSite identifies the editable segment in an unsaved HCL buffer.
type CompletionSite struct {
	indexedInstance   bool
	tokens            hclsyntax.Tokens
	Span              Span
	mode              completionMode
	qualifier         string
	prefix            string
	functionNamespace string
	followedByDot     bool
	followedByCall    bool
	expression        bool
	functions         bool
	literals          bool
	booleanLiterals   bool
	referenceOnly     bool
	typeExpression    bool
	optionalType      bool
}

func (site CompletionSite) NeedsIndex() bool {
	if site.functionNamespace != "" {
		return false
	}
	if site.mode == variableCompletion {
		return true
	}
	if site.mode != addressCompletion {
		return false
	}
	for _, namespace := range []string{"count.", "each.", "path.", "terraform."} {
		if strings.HasPrefix(site.qualifier, namespace) {
			return false
		}
	}
	return true
}

func (site CompletionSite) Keywords() bool { return site.mode == blockCompletion }

func (site CompletionSite) ExpressionCompletions() bool {
	return site.expression && site.qualifier == "" && !site.followedByDot &&
		(site.functionNamespace == "" || site.functionNamespace == "core::")
}

func (site CompletionSite) FunctionCompletions() bool {
	return site.functions && site.ExpressionCompletions()
}

func (site CompletionSite) LiteralCompletions() bool {
	return site.literals && site.functionNamespace == "" && site.ExpressionCompletions()
}

func (site CompletionSite) BooleanLiteralsOnly() bool {
	return site.booleanLiterals && site.LiteralCompletions()
}

func (site CompletionSite) ReferenceOnly() bool { return site.referenceOnly }

func (site CompletionSite) TypeCompletions() bool {
	return site.typeExpression && site.qualifier == "" && !site.followedByDot && site.functionNamespace == ""
}

func (site CompletionSite) OptionalTypeCompletions() bool {
	return site.optionalType && site.TypeCompletions()
}

func (site CompletionSite) FollowedByCall() bool { return site.followedByCall }

func (site CompletionSite) Prefix() string { return site.prefix }

// VariableAttributeTarget reports the variable name when the cursor is in
// the first attribute segment of a declared object variable traversal.
func (site CompletionSite) VariableAttributeTarget() (string, bool) {
	if site.mode != addressCompletion || site.functionNamespace != "" || site.referenceOnly {
		return "", false
	}
	traversal, ok := strings.CutPrefix(site.qualifier, "var.")
	if !ok {
		return "", false
	}
	variablePath, ok := strings.CutSuffix(traversal, ".")
	if !ok || variablePath == "" {
		return "", false
	}
	parts := strings.Split(variablePath, ".")
	for _, part := range parts {
		if part == "" {
			return "", false
		}
	}
	return variablePath, true
}

// CompletionAt uses tokens so a missing label, member or closing delimiter
// cannot prevent completion. Byte spans are relative to the original buffer.
func CompletionAt(ctx context.Context, path, source string, offset int) (CompletionSite, error) {
	if err := ctx.Err(); err != nil {
		return CompletionSite{}, err
	}
	if len(source) > maxFileBytes || offset < 0 || offset > len(source) {
		return CompletionSite{}, nil
	}
	tokens, _ := hclsyntax.LexConfig([]byte(source), path, hcl.Pos{Line: 1, Column: 1})
	if err := ctx.Err(); err != nil {
		return CompletionSite{}, err
	}
	site := CompletionSite{Span: Span{offset, offset}, tokens: tokens}
	before, after := 0, 0
	for i, token := range tokens {
		start, end := token.Range.Start.Byte, token.Range.End.Byte
		if start <= offset && offset <= end && token.Type == hclsyntax.TokenIdent {
			site.Span = Span{start, end}
			site.prefix = source[start:offset]
			before, after = i, i+1
			break
		}
		if token.Type == hclsyntax.TokenComment && start <= offset &&
			(offset < end || (offset == end && !strings.HasPrefix(string(token.Bytes), "/*") && token.Bytes[len(token.Bytes)-1] != '\n')) {
			return CompletionSite{}, nil
		}
		if start < offset && offset < end {
			return CompletionSite{}, nil
		}
		if token.Type == hclsyntax.TokenEOF || end > offset {
			before, after = i, i
			break
		}
	}
	// Use the preceding qualified traversal for matching while editing only
	// the current identifier, which keeps any existing selector intact.
	root, segmentStart := before, site.Span.Start
	var reversed []string
	for root > 0 && tokens[root-1].Type == hclsyntax.TokenDot {
		dot := tokens[root-1]
		nameIndex := root - 2
		selectorEnd := dot.Range.Start.Byte
		if len(reversed) == 0 && nameIndex >= 0 && tokens[nameIndex].Type == hclsyntax.TokenCBrack {
			// An instance selector can itself contain indexed expressions.
			depth := 1
			for nameIndex--; nameIndex >= 0; nameIndex-- {
				switch tokens[nameIndex].Type {
				case hclsyntax.TokenCBrack:
					depth++
				case hclsyntax.TokenOBrack:
					depth--
				}
				if depth == 0 {
					selectorEnd = tokens[nameIndex].Range.Start.Byte
					nameIndex--
					break
				}
			}
			site.indexedInstance = true
		}
		if nameIndex < 0 || len(reversed) == maxQualifiedSegments || tokens[nameIndex].Type != hclsyntax.TokenIdent {
			return CompletionSite{}, nil
		}
		ident := tokens[nameIndex]
		if !horizontal(source[ident.Range.End.Byte:selectorEnd]) ||
			!horizontal(source[dot.Range.End.Byte:segmentStart]) {
			return CompletionSite{}, nil
		}
		reversed = append(reversed, string(ident.Bytes))
		root = nameIndex
		segmentStart = ident.Range.Start.Byte
	}
	slices.Reverse(reversed)
	if len(reversed) != 0 {
		site.qualifier = strings.Join(reversed, ".") + "."
	}
	if site.indexedInstance {
		if _, _, _, ok := site.resourceAddress(); !ok {
			return CompletionSite{}, nil
		}
	}
	site.followedByDot = after < len(tokens) && tokens[after].Type == hclsyntax.TokenDot &&
		horizontal(source[site.Span.End:tokens[after].Range.Start.Byte])
	site.functionNamespace = functionNamespace(source[:site.Span.Start])
	contextRoot := root
	if site.functionNamespace == "core::" {
		namespaceStart := site.Span.Start - len(site.functionNamespace)
		for i, token := range tokens {
			if token.Range.Start.Byte >= namespaceStart {
				contextRoot = i
				break
			}
		}
	}
	completion, err := completionContext(ctx, tokens[:contextRoot], source, filepath.Ext(path) == ".tfvars")
	mode := completion.mode
	if mode != addressCompletion && (site.qualifier != "" || site.followedByDot) {
		return CompletionSite{}, err
	}
	site.mode = mode
	site.expression = completion.expression
	site.functions = completion.functions
	site.literals = completion.literals
	site.booleanLiterals = completion.booleanLiterals
	site.referenceOnly = completion.referenceOnly
	site.typeExpression = completion.typeExpression
	site.optionalType = completion.optionalType
	if site.functionNamespace != "" && site.functionNamespace != "core::" {
		site.mode = noCompletion
		site.expression = false
		site.functions = false
		site.literals = false
		site.booleanLiterals = false
		site.typeExpression = false
		site.optionalType = false
	}
	site.followedByCall = after < len(tokens) && tokens[after].Type == hclsyntax.TokenOParen &&
		horizontal(source[site.Span.End:tokens[after].Range.Start.Byte])
	return site, err
}

func functionNamespace(left string) string {
	if !strings.HasSuffix(left, "::") {
		return ""
	}
	end := len(left) - 2
	start := end
	for start > 0 && identifierByte(left[start-1]) {
		start--
	}
	if start == end {
		return "unknown::"
	}
	for start >= 2 && left[start-2:start] == "::" {
		segmentEnd := start - 2
		segmentStart := segmentEnd
		for segmentStart > 0 && identifierByte(left[segmentStart-1]) {
			segmentStart--
		}
		if segmentStart == segmentEnd {
			break
		}
		start = segmentStart
	}
	return left[start:]
}

func identifierByte(b byte) bool {
	return b == '_' || b == '-' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

func horizontal(gap string) bool { return strings.Trim(gap, " \t") == "" }

type completionFrame struct {
	close           hclsyntax.TokenType
	body            bool
	object          bool
	value           bool
	operand         bool
	first           bool
	forClause       bool
	forBindings     bool
	blockType       string
	lastIdentifier  string
	typeExpression  bool
	typeObject      bool
	optionalCall    bool
	objectTypeBody  bool
	optionalType    bool
	functions       bool
	literals        bool
	booleanLiterals bool
	addresses       bool
	referenceOnly   bool
}

type completionContextResult struct {
	mode            completionMode
	expression      bool
	functions       bool
	literals        bool
	booleanLiterals bool
	referenceOnly   bool
	typeExpression  bool
	optionalType    bool
}

func completionContext(ctx context.Context, tokens hclsyntax.Tokens, source string, tfvars bool) (completionContextResult, error) {
	stack := []completionFrame{{body: true, operand: true}}
	for i, token := range tokens {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return completionContextResult{}, err
			}
		}
		frame := &stack[len(stack)-1]
		kind := token.Type
		if kind == hclsyntax.TokenComment {
			if token.Bytes[len(token.Bytes)-1] != '\n' {
				continue
			}
			kind = hclsyntax.TokenNewline
		}
		if kind == hclsyntax.TokenSlash && strings.HasPrefix(source[token.Range.End.Byte:], "*") {
			// The lexer recognizes a block comment once its closing delimiter exists.
			return completionContextResult{}, nil
		}
		if kind == frame.close {
			stack = stack[:len(stack)-1]
			continue
		}
		switch kind {
		case hclsyntax.TokenNewline:
			if (frame.body || frame.object) && !frame.forClause {
				frame.value, frame.operand = false, frame.body
				frame.lastIdentifier = ""
				if frame.body {
					frame.typeExpression = false
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = false, false, false, false, false
				}
			}
			continue
		case hclsyntax.TokenOBrace:
			body := frame.body && !frame.value
			blockType := ""
			if body {
				blockType = frame.lastIdentifier
			}
			frame.operand, frame.first = false, false
			frame.lastIdentifier = ""
			stack = append(stack, completionFrame{
				close: hclsyntax.TokenCBrace, body: body, object: !body,
				operand: body, first: !body, blockType: blockType,
				typeExpression: frame.typeExpression, objectTypeBody: frame.typeObject,
				optionalType: frame.optionalType,
				functions:    frame.functions, literals: frame.literals,
				booleanLiterals: frame.booleanLiterals, addresses: frame.addresses,
				referenceOnly: frame.referenceOnly,
			})
		case hclsyntax.TokenOBrack, hclsyntax.TokenOParen, hclsyntax.TokenOQuote, hclsyntax.TokenOHeredoc,
			hclsyntax.TokenTemplateInterp, hclsyntax.TokenTemplateControl:
			if frame.body && !frame.value && kind != hclsyntax.TokenOQuote {
				frame.operand = false
				continue
			}
			// Interpolation in an invalid quoted block label still belongs to
			// the label, so only open expression scopes for value templates.
			opens := completionOpening(kind, frame)
			if kind != hclsyntax.TokenOQuote || !frame.body || frame.value {
				frame.lastIdentifier = ""
			}
			frame.operand, frame.first = false, false
			stack = append(stack, opens)
		case hclsyntax.TokenIdent:
			name := string(token.Bytes)
			if frame.body && !frame.value {
				frame.lastIdentifier = name
			} else if frame.typeExpression {
				frame.lastIdentifier = name
			}
			switch {
			case name == "for" && frame.first && (frame.object || frame.close == hclsyntax.TokenCBrack || frame.close == hclsyntax.TokenTemplateSeqEnd):
				frame.forClause, frame.forBindings, frame.operand = true, true, false
			case name == "in" && frame.forBindings:
				frame.forBindings, frame.value, frame.operand = false, true, true
			case name == "if" && (frame.forClause || (frame.first && frame.close == hclsyntax.TokenTemplateSeqEnd)):
				frame.value, frame.operand = true, true
			default:
				frame.operand = false
			}
			frame.first = false
		case hclsyntax.TokenEqual:
			if frame.body {
				switch {
				case (frame.blockType == "variable" || frame.blockType == "output") && frame.lastIdentifier == "type":
					frame.typeExpression = true
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = false, false, false, false, false
				case tfvars || (len(stack) > 1 && stack[1].blockType == "terraform"):
					frame.typeExpression = false
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = false, true, false, false, false
				case frame.blockType == "variable" && frame.lastIdentifier == "default":
					frame.typeExpression = false
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = false, true, false, false, false
				case isBooleanTerraformAttribute(frame.blockType, frame.lastIdentifier):
					frame.typeExpression = false
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = false, true, true, false, false
				case isTerraformDependsOn(frame.blockType, frame.lastIdentifier):
					frame.typeExpression = false
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = false, false, false, true, true
				case isStaticTerraformAttribute(frame.blockType, frame.lastIdentifier):
					frame.typeExpression = false
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = false, false, false, false, false
				default:
					frame.typeExpression = false
					frame.optionalType = false
					frame.functions, frame.literals, frame.booleanLiterals, frame.addresses, frame.referenceOnly = true, true, false, true, false
				}
			} else if frame.typeExpression && frame.objectTypeBody {
				frame.optionalType = true
			}
			frame.lastIdentifier = ""
			frame.value, frame.operand, frame.first = true, true, false
		case hclsyntax.TokenColon:
			frame.value, frame.operand, frame.first = true, true, false
		case hclsyntax.TokenComma:
			if frame.object && !frame.forClause {
				frame.value, frame.operand = false, false
			} else {
				frame.operand = !frame.forBindings
			}
			if frame.optionalCall {
				frame.typeExpression = false
				frame.optionalType = false
			}
			frame.first = false
		case hclsyntax.TokenQuestion, hclsyntax.TokenFatArrow, hclsyntax.TokenPlus, hclsyntax.TokenMinus,
			hclsyntax.TokenStar, hclsyntax.TokenSlash, hclsyntax.TokenPercent, hclsyntax.TokenEqualOp,
			hclsyntax.TokenNotEqual, hclsyntax.TokenLessThan, hclsyntax.TokenLessThanEq, hclsyntax.TokenGreaterThan,
			hclsyntax.TokenGreaterThanEq, hclsyntax.TokenAnd, hclsyntax.TokenOr, hclsyntax.TokenBang:
			frame.operand, frame.first = true, false
		default:
			frame.operand, frame.first = false, false
		}
	}

	frame := stack[len(stack)-1]
	if !frame.operand {
		return completionContextResult{}, nil
	}
	if frame.typeExpression {
		return completionContextResult{typeExpression: true, optionalType: frame.optionalType}, ctx.Err()
	}
	if len(stack) == 1 {
		if frame.value {
			if tfvars && frame.literals {
				return completionContextResult{expression: true, literals: true}, ctx.Err()
			}
			return completionContextResult{}, nil
		}
		if tfvars {
			return completionContextResult{mode: variableCompletion}, ctx.Err()
		}
		return completionContextResult{mode: blockCompletion}, ctx.Err()
	}
	if frame.value {
		result := completionContextResult{
			expression: frame.functions || frame.literals,
			functions:  frame.functions, literals: frame.literals,
			booleanLiterals: frame.booleanLiterals,
			referenceOnly:   frame.referenceOnly,
		}
		if !tfvars && frame.addresses && !stack[0].value {
			result.mode = addressCompletion
		}
		return result, ctx.Err()
	}
	return completionContextResult{}, ctx.Err()
}

func completionOpening(kind hclsyntax.TokenType, parent *completionFrame) completionFrame {
	inValue := parent.value || (parent.object && kind == hclsyntax.TokenOParen)
	opened := completionFrame{
		value: inValue, typeExpression: parent.typeExpression,
		functions: parent.functions, literals: parent.literals,
		booleanLiterals: parent.booleanLiterals, addresses: parent.addresses,
		referenceOnly: parent.referenceOnly,
	}
	switch kind {
	case hclsyntax.TokenOBrack:
		opened.close, opened.operand, opened.first = hclsyntax.TokenCBrack, true, true
	case hclsyntax.TokenOParen:
		opened.close, opened.operand = hclsyntax.TokenCParen, true
		opened.typeObject = parent.typeExpression && parent.lastIdentifier == "object"
		opened.optionalCall = parent.typeExpression && parent.lastIdentifier == "optional"
		opened.optionalType = false
	case hclsyntax.TokenOQuote:
		opened.close = hclsyntax.TokenCQuote
	case hclsyntax.TokenOHeredoc:
		opened.close = hclsyntax.TokenCHeredoc
	case hclsyntax.TokenTemplateInterp:
		opened.close, opened.operand = hclsyntax.TokenTemplateSeqEnd, true
	default:
		opened.close, opened.first = hclsyntax.TokenTemplateSeqEnd, inValue
	}
	return opened
}

func isBooleanTerraformAttribute(blockType, attribute string) bool {
	switch blockType {
	case "variable":
		return attribute == "const" || attribute == "nullable" || attribute == "sensitive" || attribute == "ephemeral"
	case "output":
		return attribute == "sensitive" || attribute == "ephemeral"
	default:
		return false
	}
}

func isStaticTerraformAttribute(blockType, attribute string) bool {
	switch blockType {
	case "variable", "output":
		return attribute == "description" || attribute == "deprecated"
	case "module":
		return attribute == "source" || attribute == "version"
	case "provider":
		return attribute == "alias"
	case "terraform":
		return attribute == "required_version"
	default:
		return false
	}
}

func isTerraformDependsOn(blockType, attribute string) bool {
	if attribute != "depends_on" {
		return false
	}
	switch blockType {
	case "action", "data", "ephemeral", "module", "output", "resource":
		return true
	default:
		return false
	}
}

var terraformBlockKeywords = []string{
	"action", "check", "data", "ephemeral", "import", "locals", "module", "moved",
	"output", "provider", "removed", "resource", "terraform", "variable",
}

// Labels returns matching declarations from the active module, or core block
// keywords when the cursor is at the configuration root.
func (site CompletionSite) Labels(ctx context.Context, index *Index, path string) ([]string, bool, error) {
	var labels []string
	if site.functionNamespace != "" {
		return labels, false, ctx.Err()
	}
	add := func(address string) {
		label, qualified := strings.CutPrefix(address, site.qualifier)
		if qualified && strings.HasPrefix(label, site.prefix) {
			if site.followedByDot {
				label, _, _ = strings.Cut(label, ".")
			}
			if label != "" {
				labels = append(labels, label)
			}
		}
	}
	if site.Keywords() {
		for _, keyword := range terraformBlockKeywords {
			add(keyword)
		}
	} else if site.NeedsIndex() && index != nil {
		module := filepath.Dir(path)
		for key := range index.definitions {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			if key.directory != module {
				continue
			}
			if site.referenceOnly && key.kind != Resource && key.kind != Data && key.kind != Module {
				continue
			}
			if site.mode == variableCompletion {
				if key.kind == Variable {
					add(key.name)
				}
				continue
			}
			address := completionAddress(key, site.qualifier)
			if address != "" {
				add(address)
			}
		}
	}
	slices.Sort(labels)
	labels = slices.Compact(labels)
	total := 0
	for i, label := range labels {
		total += len(label)
		if i == maxCompletionItems || total > maxCompletionBytes {
			return labels[:i], true, ctx.Err()
		}
	}
	return labels, false, ctx.Err()
}

func completionAddress(key symbol, qualifier string) string {
	switch key.kind {
	case Variable:
		return "var." + key.name
	case Local:
		return "local." + key.name
	case Module:
		return "module." + key.name
	case Data:
		return "data." + key.name
	case Resource:
		if strings.HasPrefix(qualifier, "resource.") {
			return "resource." + key.name
		}
		root, _, _ := strings.Cut(key.name, ".")
		if !reservedTerraformRoot(root) {
			return key.name
		}
	}
	return ""
}
