package lsp

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (r *navigationWork) goHover() (any, error) {
	source := r.snapshot.Text()
	a, err := analyzeGoBuffer(r.ctx, source, parser.ParseComments, false)
	if err != nil || a == nil {
		return nil, err
	}
	pos := a.fset.File(a.file.Pos()).Pos(r.offset)
	for _, id := range a.identifiers {
		if id.Pos() > pos || pos >= id.End() {
			continue
		}
		obj := a.objectOf(id)
		if obj == nil || !obj.Pos().IsValid() || !goDefinitionObject(obj) {
			return nil, nil
		}
		signature := types.ObjectString(obj, types.RelativeTo(a.pkg))
		if val, ok := obj.(*types.Const); ok {
			signature += " = " + val.Val().String()
		}
		if strings.Contains(signature, "invalid type") {
			return nil, nil
		}
		doc, err := goDeclarationDoc(r.ctx, a.file, obj.Pos())
		if err != nil {
			return nil, err
		}
		contents := signature
		if doc != "" {
			contents += "\n\n" + doc
		}
		span, err := bufferNavigationRange(r.ctx, r.snapshot, goDefinitionNodeSpan(a.fset, id.Pos(), id.End()))
		if err != nil {
			return nil, err
		}
		return map[string]any{"contents": completionMarkup{Kind: "plaintext", Value: contents}, "range": span}, nil
	}
	return nil, nil
}

func goDeclarationDoc(ctx context.Context, file *ast.File, position token.Pos) (string, error) {
	var text string
	err := inspectGoDefinitionAST(ctx, file, func(node ast.Node) bool {
		if position < node.Pos() || position >= node.End() {
			return false
		}
		switch d := node.(type) {
		case *ast.FuncDecl:
			if d.Name.Pos() == position {
				text = d.Doc.Text()
				return false
			}
		case *ast.GenDecl:
			if len(d.Specs) == 1 {
				switch sp := d.Specs[0].(type) {
				case *ast.TypeSpec:
					if sp.Name.Pos() == position {
						text = d.Doc.Text()
					}
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						if n.Pos() == position {
							text = d.Doc.Text()
						}
					}
				}
			}
		case *ast.TypeSpec:
			if d.Name.Pos() == position && d.Doc != nil {
				text = d.Doc.Text()
			}
		case *ast.ValueSpec:
			for _, n := range d.Names {
				if n.Pos() == position && d.Doc != nil {
					text = d.Doc.Text()
				}
			}
		case *ast.Field:
			for _, n := range d.Names {
				if n.Pos() == position {
					if d.Doc != nil {
						text = d.Doc.Text()
					} else {
						text = d.Comment.Text()
					}
				}
			}
		}
		return true
	})
	return strings.TrimSpace(text), err
}

// Complete lexical names in scope and members of resolvable receivers.
func (r *navigationWork) goCompletions() (any, error) {
	source := r.snapshot.Text()
	start := r.offset
	for start > 0 {
		ch, w := utf8.DecodeLastRuneInString(source[:start])
		if ch != '_' && !unicode.IsLetter(ch) && !unicode.IsDigit(ch) {
			break
		}
		start -= w
	}
	prefix := source[start:r.offset]
	member := strings.HasSuffix(strings.TrimRightFunc(source[:start], unicode.IsSpace), ".")
	if member && prefix == "" {
		source = source[:start] + "__prettiest_member" + source[start:]
	}
	a, err := analyzeGoBuffer(r.ctx, source, parser.ParseComments, true)
	if err != nil {
		return nil, err
	}
	if a == nil || a.pkg == nil {
		return []any{}, nil
	}
	pos := a.fset.File(a.file.Pos()).Pos(r.offset)
	if member {
		for id, selector := range a.selectors {
			if a.fset.File(id.Pos()).Offset(id.Pos()) == start {
				return goMemberCompletions(r.ctx, a, selector, prefix)
			}
		}
		return []any{}, nil
	}
	scope := a.pkg.Scope().Innermost(pos)
	if scope == nil {
		return []any{}, nil
	}
	for _, group := range a.file.Comments {
		if group.Pos() <= pos && pos <= group.End() {
			return []any{}, nil
		}
	}
	inLiteral := false
	if err := inspectGoDefinitionAST(r.ctx, a.file, func(n ast.Node) bool {
		if pos < n.Pos() || pos > n.End() {
			return false
		}
		if lit, ok := n.(*ast.BasicLit); ok && lit.Pos() < pos && pos < lit.End() {
			inLiteral = true
		}
		return true
	}); err != nil {
		return nil, err
	}
	if inLiteral {
		return []any{}, nil
	}
	seen := make(map[string]bool)
	items := []map[string]any{}
	for current := scope; current != nil; current = current.Parent() {
		for _, name := range current.Names() {
			if seen[name] || name == "_" || !strings.HasPrefix(name, prefix) {
				continue
			}
			_, obj := scope.LookupParent(name, pos)
			if obj == nil {
				continue
			}
			seen[name] = true
			kind := 6
			switch obj.(type) {
			case *types.Const:
				kind = 21
			case *types.Func, *types.Builtin:
				kind = 3
			case *types.TypeName:
				kind = 7
			case *types.PkgName:
				kind = 9
			case *types.Var, *types.Nil:
			default:
				continue
			}
			items = append(items, map[string]any{"label": name, "kind": kind})
			if len(items) > 4096 {
				return nil, fmt.Errorf("the Go completion exceeds 4096 visible names")
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i]["label"].(string) < items[j]["label"].(string) })
	return items, r.ctx.Err()
}

// Enumerate possible member names, then let go/types decide visibility,
// promotion, addressability and ambiguity for the concrete receiver.
func goMemberCompletions(ctx context.Context, a *goBufferAnalysis, selector *ast.SelectorExpr, prefix string) (any, error) {
	receiver, ok := a.info.Types[selector.X]
	if !ok || receiver.Type == nil {
		return []any{}, nil
	}
	names := make(map[string]bool)
	addMethods := func(typ types.Type) {
		methods := types.NewMethodSet(typ)
		for i := 0; i < methods.Len(); i++ {
			names[methods.At(i).Obj().Name()] = true
		}
	}
	addMethods(receiver.Type)
	if receiver.Addressable() {
		if _, pointer := receiver.Type.Underlying().(*types.Pointer); !pointer {
			addMethods(types.NewPointer(receiver.Type))
		}
	}
	pending := []types.Type{receiver.Type}
	seen := map[types.Type]bool{}
	for len(pending) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		typ := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seen[typ] {
			continue
		}
		seen[typ] = true
		if pointer, ok := typ.Underlying().(*types.Pointer); ok {
			typ = pointer.Elem()
		}
		structure, ok := typ.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := 0; i < structure.NumFields(); i++ {
			field := structure.Field(i)
			names[field.Name()] = true
			if field.Embedded() {
				pending = append(pending, field.Type())
			}
		}
	}
	var result []map[string]any
	for name := range names {
		if name == "_" || !strings.HasPrefix(name, prefix) {
			continue
		}
		obj, _, _ := types.LookupFieldOrMethod(receiver.Type, receiver.Addressable(), a.pkg, name)
		if obj == nil {
			continue
		}
		kind := 2
		if _, ok := obj.(*types.Var); ok {
			if receiver.IsType() {
				continue
			}
			kind = 5
		}
		result = append(result, map[string]any{"label": name, "kind": kind})
		if len(result) > 4096 {
			return nil, fmt.Errorf("the Go completion exceeds 4096 members")
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i]["label"].(string) < result[j]["label"].(string) })
	if result == nil {
		return []any{}, nil
	}
	return result, ctx.Err()
}
