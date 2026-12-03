package lsp

import (
	"go/types"
	"sort"
)

// Keep Terraform's existing legend index stable for clients using its custom
// address token. The remaining entries are standard protocol classifications.
var editorTokenTypes = []string{"terraformAddress", "namespace", "type", "typeParameter", "interface", "struct", "function", "method", "variable", "property", "label", "class", "parameter", "enum"}

func (r *navigationWork) goTokens() (any, error) {
	source := r.snapshot.Text()
	a, err := analyzeGoBuffer(r.ctx, source, 0, false)
	data := []int{}
	if err != nil || a == nil {
		return map[string]any{"data": data}, err
	}
	// Composite expressions can place their identifiers outside AST visitation order.
	sort.SliceStable(a.identifiers, func(i, j int) bool { return a.identifiers[i].Pos() < a.identifiers[j].Pos() })
	mapping := outlineMapping{ctx: r.ctx, snapshot: r.snapshot, label: "Go semantic tokens"}
	var lastLine, lastColumn int
	for i, id := range a.identifiers {
		if i%256 == 0 {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
		}
		obj := a.objectOf(id)
		kind, mod := 0, 0
		if a.info.Defs[id] != nil {
			mod = 1
		} // declaration
		switch o := obj.(type) {
		case *types.PkgName:
			kind = 1
		case *types.TypeName:
			kind = 2
			if _, ok := o.Type().(*types.TypeParam); ok {
				kind = 3
			} else {
				switch o.Type().Underlying().(type) {
				case *types.Interface:
					kind = 4
				case *types.Struct:
					kind = 5
				}
			}
		case *types.Func:
			kind = 6
			if o.Signature().Recv() != nil {
				kind = 7
			}
		case *types.Builtin:
			kind = 6
		case *types.Var:
			kind = 8
			if o.IsField() {
				kind = 9
			}
		case *types.Const:
			kind = 8
			mod |= 2 // readonly
		case *types.Label:
			kind = 10
		default:
			continue
		}
		span := goDefinitionNodeSpan(a.fset, id.Pos(), id.End())
		if !goDefinitionValidIdentSpan(source, id, span) {
			continue
		}
		where, err := mapping.convertRange(span)
		if err != nil {
			return nil, err
		}
		deltaLine, column := where.Start.Line-lastLine, where.Start.Character
		if deltaLine == 0 {
			column -= lastColumn
		}
		data = append(data, deltaLine, column, where.End.Character-where.Start.Character, kind, mod)
		lastLine, lastColumn = where.Start.Line, where.Start.Character
	}
	return map[string]any{"data": data}, r.ctx.Err()
}
