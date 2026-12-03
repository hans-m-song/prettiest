package lsp

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"prettiest/internal/lsp/textdoc"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/javascript"
	"github.com/odvcencio/gotreesitter/grammars/typescript"
)

const (
	maxScriptCompletionItems = 4096
	maxScriptCompletionBytes = 1 << 20
	scriptCompletionCursor   = "PrettiestCompletionCursor"
)

func (r *navigationWork) scriptCompletions() (any, error) {
	empty := []moduleCompletionItem{}
	if r.snapshot == nil || r.offset < 0 || r.offset > len(r.snapshot.Text()) {
		return empty, nil
	}
	source := r.snapshot.Text()
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("script completion source exceeds 4 MiB")
	}
	start, end := scriptCompletionWord(source, r.offset)
	prefix := source[start:r.offset]
	if len(prefix) > 0 && !scriptIdentifierStart([]rune(prefix)[0]) {
		return empty, nil
	}
	if scriptMemberCompletion(source[:start]) {
		return empty, nil
	}
	modified := source[:start] + scriptCompletionCursor + source[end:]
	builder, err := analyzeScriptCompletion(r.ctx, modified, r.snapshot.LanguageID())
	if err != nil {
		return nil, err
	}
	if builder == nil {
		return empty, nil
	}
	var active *scriptBindingUse
	for i := range builder.uses {
		use := &builder.uses[i]
		if use.span.Start == start && modified[use.span.Start:use.span.End] == scriptCompletionCursor {
			active = use
			break
		}
	}
	if active == nil {
		return empty, nil
	}
	if active.jsx && len(prefix) > 0 && !scriptJSXComponentName(prefix) {
		return empty, nil
	}
	from, err := r.snapshot.Position(r.ctx, start)
	if err != nil {
		return nil, err
	}
	to, err := r.snapshot.Position(r.ctx, end)
	if err != nil {
		return nil, err
	}
	replace := textdoc.Range{Start: from, End: to}
	seen := make(map[string]struct{})
	items := make([]moduleCompletionItem, 0)
	responseBytes := 0
	for scope := active.scope; scope != nil; scope = scope.parent {
		bindings := scope.values
		if active.namespace == scriptTypeNamespace {
			bindings = scope.types
		}
		for name := range bindings {
			if _, found := seen[name]; found {
				continue
			}
			seen[name] = struct{}{}
			if name == "_" || !strings.HasPrefix(name, prefix) || active.jsx && !scriptJSXComponentName(name) {
				continue
			}
			binding, found := resolveScriptBinding(active.scope, name, active.namespace)
			if !found || binding.ambiguous {
				continue
			}
			kind := 6 // Variable
			if active.namespace == scriptTypeNamespace {
				kind = 7 // Class
			}
			items = append(items, moduleCompletionItem{
				Label: name, Kind: kind, Detail: scriptCompletionDetail(r.snapshot.LanguageID()),
				Edit: textEdit{Range: replace, NewText: name},
			})
			responseBytes += len(name) + len(scriptCompletionDetail(r.snapshot.LanguageID()))
			if len(items) > maxScriptCompletionItems || responseBytes > maxScriptCompletionBytes {
				return nil, fmt.Errorf("script lexical completion exceeds response budget")
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Label < items[j].Label })
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func analyzeScriptCompletion(ctx context.Context, source, language string) (*scriptBindingBuilder, error) {
	if ctx == nil {
		return nil, fmt.Errorf("script completion requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("script completion source exceeds 4 MiB")
	}
	var grammar *ts.Language
	switch language {
	case "javascript", "javascriptreact", "jsx":
		grammar = javascript.Language()
	case "typescript":
		grammar = typescript.Language()
	default:
		return nil, fmt.Errorf("unsupported script completion language %q", language)
	}
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	root := tree.RootNode()
	if root == nil || root.HasErrorOrMissing() {
		return nil, nil
	}
	builder := &scriptBindingBuilder{ctx: ctx, source: source, grammar: grammar}
	if err := builder.walk(root, newScriptBindingScope(nil, scriptProgramScope), nil, "", 0); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return builder, nil
}

func scriptCompletionWord(source string, offset int) (int, int) {
	start, end := offset, offset
	for start > 0 {
		r, width := utf8.DecodeLastRuneInString(source[:start])
		if !scriptIdentifierContinue(r) {
			break
		}
		start -= width
	}
	for end < len(source) {
		r, width := utf8.DecodeRuneInString(source[end:])
		if !scriptIdentifierContinue(r) {
			break
		}
		end += width
	}
	return start, end
}

func scriptIdentifierStart(r rune) bool {
	return r == '$' || r == '_' || unicode.IsLetter(r) || unicode.Is(unicode.Nl, r)
}

func scriptIdentifierContinue(r rune) bool {
	return scriptIdentifierStart(r) || unicode.IsDigit(r) || unicode.IsMark(r) || unicode.Is(unicode.Pc, r) || r == '\u200c' || r == '\u200d'
}

func scriptJSXComponentName(name string) bool {
	for _, r := range name {
		if r == '$' || r == '_' {
			continue
		}
		return unicode.IsUpper(r)
	}
	return false
}

func scriptMemberCompletion(source string) bool {
	before := strings.TrimRightFunc(source, unicode.IsSpace)
	return strings.HasSuffix(before, ".") || strings.HasSuffix(before, "?.")
}

func scriptCompletionDetail(language string) string {
	if language == "typescript" {
		return "TypeScript lexical binding"
	}
	return "JavaScript lexical binding"
}
