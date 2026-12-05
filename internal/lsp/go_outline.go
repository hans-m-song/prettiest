package lsp

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

const (
	maxGoOutlineSymbols = 16384
	maxGoOutlineDetail  = 4096
	maxGoOutlineDepth   = 64

	symbolClass     = 5
	symbolMethod    = 6
	symbolField     = 8
	symbolInterface = 11
	symbolFunction  = 12
	symbolVariable  = 13
	symbolConstant  = 14
	symbolStruct    = 23
)

type goOutlineBuilder struct {
	ctx     context.Context
	source  string
	base    int
	errors  []int
	symbols int
}

func goOutline(ctx context.Context, source string) ([]outlineSymbol, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	file, parseErr := parser.ParseFile(fset, "buffer.go", source, parser.SkipObjectResolution|parser.AllErrors)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if file == nil || len(file.Decls) == 0 || !file.FileStart.IsValid() {
		return nil, nil
	}

	b := goOutlineBuilder{ctx: ctx, source: source, base: int(file.FileStart)}
	if errs, ok := parseErr.(scanner.ErrorList); ok {
		b.errors = make([]int, 0, len(errs))
		for _, err := range errs {
			b.errors = append(b.errors, err.Pos.Offset)
		}
		// Scanner positions can report adjusted lines from //line directives.
		// Symbol ranges and error filtering both use physical byte offsets.
		slices.Sort(b.errors)
	}
	var result []outlineSymbol
	for _, declaration := range file.Decls {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch decl := declaration.(type) {
		case *ast.FuncDecl:
			if err := b.function(&result, decl); err != nil {
				return nil, err
			}
		case *ast.GenDecl:
			if err := b.declaration(&result, decl); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func (b *goOutlineBuilder) function(result *[]outlineSymbol, decl *ast.FuncDecl) error {
	if decl.Name.Name == "_" {
		return nil
	}
	headerEnd := decl.Type.End()
	if decl.Body != nil {
		headerEnd = decl.Body.Lbrace
	}
	header := b.span(decl.Pos(), headerEnd)
	if !b.valid(header) {
		return nil
	}
	span := b.span(decl.Pos(), decl.End())
	if !span.contains(header, len(b.source)) {
		span = header
	}
	symbol, ok := b.named(decl.Name, symbolFunction, span)
	if !ok {
		return nil
	}
	if decl.Recv != nil {
		if len(decl.Recv.List) != 1 || len(decl.Recv.List[0].Names) > 1 {
			return nil
		}
		typ := decl.Recv.List[0].Type
		receiver := b.detail(typ)
		if receiver == "" {
			if name := embeddedGoName(typ); name != nil {
				receiver = name.Name
			}
		}
		if receiver == "" {
			return nil
		}
		symbol.Kind = symbolMethod
		symbol.Name = "(" + receiver + ")." + symbol.Name
	}
	symbol.Detail = b.detail(decl.Type)
	return b.add(result, symbol)
}

func (b *goOutlineBuilder) declaration(result *[]outlineSymbol, decl *ast.GenDecl) error {
	constantInitialized := false
	for _, item := range decl.Specs {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		span := b.span(item.Pos(), item.End())
		validated := span
		if !decl.Lparen.IsValid() {
			validated.Start = int(decl.Pos()) - b.base
		}
		if !b.valid(validated) {
			continue
		}
		switch spec := item.(type) {
		case *ast.TypeSpec:
			if spec.Name.Name == "_" {
				continue
			}
			symbol, ok := b.named(spec.Name, symbolClass, span)
			if !ok {
				continue
			}
			if err := b.describeType(&symbol, spec.Type, 0); err != nil {
				return err
			}
			if err := b.add(result, symbol); err != nil {
				return err
			}
		case *ast.ValueSpec:
			kind := symbolVariable
			if decl.Tok == token.CONST {
				kind = symbolConstant
				// A grouped const spec can reuse the preceding initializer.
				if len(spec.Values) != 0 {
					constantInitialized = true
				} else if !constantInitialized || spec.Type != nil {
					continue
				}
			}
			var shape outlineSymbol
			if err := b.describeType(&shape, spec.Type, 0); err != nil {
				return err
			}
			for _, ident := range spec.Names {
				if err := b.ctx.Err(); err != nil {
					return err
				}
				if ident.Name == "_" {
					continue
				}
				if symbol, ok := b.named(ident, kind, span); ok {
					symbol.Detail, symbol.Children = shape.Detail, shape.Children
					if err := b.add(result, symbol); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (b *goOutlineBuilder) describeType(symbol *outlineSymbol, typ ast.Expr, depth int) error {
	switch expr := typ.(type) {
	case *ast.FuncType:
		symbol.Kind = symbolFunction
		symbol.Detail = b.detail(typ)
		return nil
	case *ast.StructType:
		symbol.Kind = symbolStruct
		return b.members(symbol, expr.Fields, symbolField, "struct", depth)
	case *ast.InterfaceType:
		symbol.Kind = symbolInterface
		return b.members(symbol, expr.Methods, symbolMethod, "interface", depth)
	default:
		symbol.Detail = b.detail(typ)
		return nil
	}
}

func (b *goOutlineBuilder) members(parent *outlineSymbol, fields *ast.FieldList, kind int, detail string, depth int) error {
	if depth >= maxGoOutlineDepth {
		return fmt.Errorf("the Go outline exceeds %d nested types", maxGoOutlineDepth)
	}
	for _, field := range fields.List {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		var shape outlineSymbol
		if err := b.describeType(&shape, field.Type, depth+1); err != nil {
			return err
		}
		if len(field.Names) == 0 {
			span := b.span(field.Type.Pos(), field.Type.End())
			symbol := outlineSymbol{Name: shape.Detail, Kind: symbolField, Range: span, Selection: span}
			if name := embeddedGoName(field.Type); name != nil {
				named, ok := b.named(name, symbolField, span)
				if !ok {
					continue
				}
				symbol = named
				symbol.Detail = shape.Detail
			}
			if symbol.Name != "" {
				symbol.Children = shape.Children
				if err := b.add(&parent.Children, symbol); err != nil {
					return err
				}
			}
			continue
		}
		span := b.span(field.Pos(), field.End())
		for _, name := range field.Names {
			if err := b.ctx.Err(); err != nil {
				return err
			}
			if symbol, ok := b.named(name, kind, span); ok {
				symbol.Detail, symbol.Children = shape.Detail, shape.Children
				if err := b.add(&parent.Children, symbol); err != nil {
					return err
				}
			}
		}
	}
	if len(parent.Children) == 0 {
		parent.Detail = detail + "{}"
	} else {
		parent.Detail = detail + "{...}"
	}
	return nil
}

func embeddedGoName(expr ast.Expr) *ast.Ident {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	switch indexed := expr.(type) {
	case *ast.IndexExpr:
		expr = indexed.X
	case *ast.IndexListExpr:
		expr = indexed.X
	}
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr
	case *ast.SelectorExpr:
		if _, ok := expr.X.(*ast.Ident); ok {
			return expr.Sel
		}
	}
	return nil
}

func (b *goOutlineBuilder) span(start, end token.Pos) outlineSpan {
	return outlineSpan{int(start) - b.base, int(end) - b.base}
}

func (b *goOutlineBuilder) valid(span outlineSpan) bool {
	if !span.contains(span, len(b.source)) || span.Start == span.End {
		return false
	}
	if index, _ := slices.BinarySearch(b.errors, span.Start); index < len(b.errors) {
		// A missing separator can be reported at the first token following
		// the recovered declaration, outside its AST range.
		rest := b.source[span.End:]
		end := span.End + len(rest) - len(strings.TrimLeft(rest, " \t\r"))
		return b.errors[index] > end
	}
	return true
}

func (b *goOutlineBuilder) named(name *ast.Ident, kind int, span outlineSpan) (outlineSymbol, bool) {
	if name == nil || name.Name == "" {
		return outlineSymbol{}, false
	}
	selection := b.span(name.Pos(), name.End())
	if !span.contains(selection, len(b.source)) || b.source[selection.Start:selection.End] != name.Name {
		return outlineSymbol{}, false
	}
	return outlineSymbol{Name: name.Name, Kind: kind, Range: span, Selection: selection}, true
}

func (b *goOutlineBuilder) detail(expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	span := b.span(expr.Pos(), expr.End())
	if !span.contains(span, len(b.source)) || span.End-span.Start > maxGoOutlineDetail {
		return ""
	}
	detail := types.ExprString(expr)
	if len(detail) > maxGoOutlineDetail {
		return ""
	}
	return detail
}

func (b *goOutlineBuilder) add(result *[]outlineSymbol, symbol outlineSymbol) error {
	if b.symbols >= maxGoOutlineSymbols {
		return fmt.Errorf("the Go outline exceeds %d symbols", maxGoOutlineSymbols)
	}
	b.symbols++
	*result = append(*result, symbol)
	return nil
}
