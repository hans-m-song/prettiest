package terraformnav

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/typeexpr"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// VariableAttributeLabels completes a dot traversal using the declared object
// type. Maps have arbitrary keys, so their type alone cannot supply names.
func (idx *Index) VariableAttributeLabels(ctx context.Context, path, variable, prefix string) ([]string, bool, error) {
	if idx == nil || ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	name, attributes, _ := strings.Cut(variable, ".")
	declaration, found := idx.unique(symbol{filepath.Dir(path), Variable, name})
	if !found || declaration.typeName == "" {
		return nil, false, nil
	}
	expr, diags := hclsyntax.ParseExpression([]byte(declaration.typeName), path, hcl.InitialPos)
	if diags.HasErrors() {
		return nil, false, nil
	}
	typ, _, diags := typeexpr.TypeConstraintWithDefaults(expr)
	if diags.HasErrors() {
		return nil, false, nil
	}
	for attributes != "" {
		var member string
		member, attributes, _ = strings.Cut(attributes, ".")
		if !typ.IsObjectType() || !typ.HasAttribute(member) {
			return nil, false, nil
		}
		typ = typ.AttributeType(member)
	}
	if !typ.IsObjectType() {
		return nil, false, nil
	}
	var labels []string
	for name := range typ.AttributeTypes() {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if strings.HasPrefix(name, prefix) && hclsyntax.ValidIdentifier(name) {
			labels = append(labels, name)
		}
	}
	slices.Sort(labels)
	total := 0
	for i, label := range labels {
		total += len(label)
		if i == maxCompletionItems || total > maxCompletionBytes {
			return labels[:i], true, nil
		}
	}
	return labels, false, nil
}
