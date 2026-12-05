package lsp

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"unicode/utf8"
	"unsafe"
)

const (
	maxGoDefinitionSourceBytes = 4 << 20
	maxGoDefinitionASTNodes    = 250_000
	maxGoDefinitionASTDepth    = 128
)

type bindingOccurrence struct {
	originStart int32
	originEnd   int32
	targetStart int32
	targetEnd   int32
}

// documentBindings is immutable after construction and stores only compact byte
// spans. It retains no source, AST, package, or go/types state.
type documentBindings struct {
	entries    []bindingOccurrence
	schemaDocs []jsonSchemaAnnotations
	classes    []bindingClass
}

type goDefinitionImportDenied struct{}

func (goDefinitionImportDenied) Import(path string) (*types.Package, error) {
	return nil, fmt.Errorf("cannot resolve Go definition in imported package %q", path)
}

type goDefinitionWalkAbort struct{ err error }

// buildGoDefinitions resolves identifiers against one open document snapshot.
// Imports are deliberately unavailable: no package or filesystem lookup occurs.
func buildGoDefinitions(ctx context.Context, source string) (*documentBindings, error) {
	analysis, err := analyzeGoBuffer(ctx, source, 0, false)
	if err != nil {
		return nil, err
	}
	empty := &documentBindings{}
	if analysis == nil {
		return empty, nil
	}
	fset, info, identifiers := analysis.fset, analysis.info, analysis.identifiers

	declarations := make(map[types.Object]outlineSpan)
	ambiguous := make(map[types.Object]bool)
	visited := 0
	for ident, object := range info.Defs {
		visited++
		if visited&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if !goDefinitionObject(object) {
			continue
		}
		span := goDefinitionNodeSpan(fset, ident.Pos(), ident.End())
		if !goDefinitionValidIdentSpan(source, ident, span) {
			continue
		}
		if _, found := declarations[object]; found {
			ambiguous[object] = true
			continue
		}
		declarations[object] = span
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	entries := make([]bindingOccurrence, 0, min(len(info.Defs)+len(info.Uses), 16384))
	for index, ident := range identifiers {
		if index&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		object := analysis.objectOf(ident)
		if object == nil || !goDefinitionObject(object) || ambiguous[object] {
			continue
		}
		target, found := declarations[object]
		if !found {
			continue
		}
		origin := goDefinitionNodeSpan(fset, ident.Pos(), ident.End())
		if !goDefinitionValidIdentSpan(source, ident, origin) || !target.contains(target, len(source)) {
			continue
		}
		entries = append(entries, bindingOccurrence{
			originStart: int32(origin.Start), originEnd: int32(origin.End),
			targetStart: int32(target.Start), targetEnd: int32(target.End),
		})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	slices.SortFunc(entries, func(left, right bindingOccurrence) int {
		if left.originStart < right.originStart {
			return -1
		}
		if left.originStart > right.originStart {
			return 1
		}
		if left.originEnd < right.originEnd {
			return -1
		}
		if left.originEnd > right.originEnd {
			return 1
		}
		if left.targetStart < right.targetStart {
			return -1
		}
		if left.targetStart > right.targetStart {
			return 1
		}
		if left.targetEnd < right.targetEnd {
			return -1
		}
		if left.targetEnd > right.targetEnd {
			return 1
		}
		return 0
	})
	entries = deduplicateGoDefinitionEntries(entries)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return empty, nil
	}

	// Retain exactly the live rows; construction growth slack should not count
	// against the cache after the builder's temporary state becomes unreachable.
	compact := make([]bindingOccurrence, len(entries))
	copy(compact, entries)
	return &documentBindings{entries: compact}, nil
}

func (definitions *documentBindings) lookup(offset int) (origin, target outlineSpan, ok bool) {
	if definitions == nil || offset < 0 || int64(offset) > int64(maxGoDefinitionSourceBytes) {
		return outlineSpan{}, outlineSpan{}, false
	}
	lo, hi := 0, len(definitions.entries)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if int(definitions.entries[mid].originStart) <= offset {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo == 0 {
		return outlineSpan{}, outlineSpan{}, false
	}
	entry := definitions.entries[lo-1]
	if offset >= int(entry.originEnd) {
		return outlineSpan{}, outlineSpan{}, false
	}
	return outlineSpan{Start: int(entry.originStart), End: int(entry.originEnd)},
		outlineSpan{Start: int(entry.targetStart), End: int(entry.targetEnd)}, true
}

func (definitions *documentBindings) entryCount() int {
	if definitions == nil {
		return 0
	}
	return len(definitions.entries)
}

// retainedBytes estimates the table object and its exact-capacity entry slice.
// The source snapshot belongs to the document and is not included.
func (definitions *documentBindings) retainedBytes() int64 {
	if definitions == nil {
		return 0
	}
	return int64(unsafe.Sizeof(*definitions)) + int64(cap(definitions.entries))*int64(unsafe.Sizeof(bindingOccurrence{})) + int64(cap(definitions.schemaDocs))*int64(unsafe.Sizeof(jsonSchemaAnnotations{})) + int64(cap(definitions.classes))*int64(unsafe.Sizeof(bindingClass{}))
}

func goDefinitionObject(object types.Object) bool {
	switch object.(type) {
	case *types.Var, *types.Const, *types.Func, *types.TypeName:
		return true
	default:
		return false
	}
}

func goDefinitionNodeSpan(fset *token.FileSet, start, end token.Pos) outlineSpan {
	return outlineSpan{
		Start: fset.PositionFor(start, false).Offset,
		End:   fset.PositionFor(end, false).Offset,
	}
}

func goDefinitionValidIdentSpan(source string, ident *ast.Ident, span outlineSpan) bool {
	return ident != nil && span.Start >= 0 && span.Start < span.End && span.End <= len(source) &&
		source[span.Start:span.End] == ident.Name
}

func deduplicateGoDefinitionEntries(entries []bindingOccurrence) []bindingOccurrence {
	if len(entries) < 2 {
		return entries
	}
	write := 0
	for read := 0; read < len(entries); {
		end := read + 1
		for end < len(entries) && entries[end].originStart == entries[read].originStart {
			end++
		}
		consistent := true
		for index := read + 1; index < end; index++ {
			if entries[index].originEnd != entries[read].originEnd ||
				entries[index].targetStart != entries[read].targetStart || entries[index].targetEnd != entries[read].targetEnd {
				consistent = false
				break
			}
		}
		if consistent {
			entries[write] = entries[read]
			write++
		}
		read = end
	}
	return entries[:write]
}

func inspectGoDefinitionAST(ctx context.Context, root ast.Node, visit func(ast.Node) bool) (err error) {
	nodes, depth := 0, 0
	defer func() {
		if recovered := recover(); recovered != nil {
			abort, ok := recovered.(goDefinitionWalkAbort)
			if !ok {
				panic(recovered)
			}
			err = abort.err
		}
	}()
	ast.Inspect(root, func(node ast.Node) bool {
		if node == nil {
			depth--
			return false
		}
		nodes++
		if nodes > maxGoDefinitionASTNodes {
			panic(goDefinitionWalkAbort{fmt.Errorf("the Go definition AST exceeds %d nodes", maxGoDefinitionASTNodes)})
		}
		depth++
		if depth > maxGoDefinitionASTDepth {
			panic(goDefinitionWalkAbort{fmt.Errorf("the Go definition AST exceeds depth %d", maxGoDefinitionASTDepth)})
		}
		if nodes&255 == 0 {
			if err := ctx.Err(); err != nil {
				panic(goDefinitionWalkAbort{err})
			}
		}
		if !visit(node) {
			depth--
			return false
		}
		return true
	})
	return ctx.Err()
}

type goBufferAnalysis struct {
	fset        *token.FileSet
	file        *ast.File
	info        *types.Info
	pkg         *types.Package
	identifiers []*ast.Ident
	selectors   map[*ast.Ident]*ast.SelectorExpr
}

func (a *goBufferAnalysis) objectOf(id *ast.Ident) types.Object {
	if selector := a.selectors[id]; selector != nil {
		if selection := a.info.Selections[selector]; selection != nil {
			return selection.Obj()
		}
	}
	return a.info.ObjectOf(id)
}

func analyzeGoBuffer(ctx context.Context, source string, mode parser.Mode, scopes bool) (*goBufferAnalysis, error) {
	if ctx == nil {
		return nil, fmt.Errorf("looking up a Go definition requires a context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxGoDefinitionSourceBytes {
		return nil, fmt.Errorf("the Go definition source exceeds 4 MiB")
	}
	if !utf8.ValidString(source) {
		return nil, nil
	}

	fset := token.NewFileSet()
	file, parseErr := parser.ParseFile(fset, "buffer.go", source, mode|parser.SkipObjectResolution|parser.AllErrors)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if file == nil || parseErr != nil {
		return nil, nil
	}

	identifiers := make([]*ast.Ident, 0, 1024)
	selectors := make(map[*ast.Ident]*ast.SelectorExpr)
	if err := inspectGoDefinitionAST(ctx, file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Ident:
			identifiers = append(identifiers, node)
		case *ast.SelectorExpr:
			selectors[node.Sel] = node
		}
		return true
	}); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	info := &types.Info{
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	if scopes {
		info.Scopes = make(map[ast.Node]*types.Scope)
		info.Types = make(map[ast.Expr]types.TypeAndValue)
	}
	config := types.Config{
		Importer: goDefinitionImportDenied{},
		Error:    func(error) {},
	}
	pkg, _ := config.Check(file.Name.Name, fset, []*ast.File{file}, info)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return &goBufferAnalysis{fset, file, info, pkg, identifiers, selectors}, nil
}
