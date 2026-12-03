package lsp

import (
	"context"
	"strings"
	"testing"
)

func TestTypeScriptSemanticClassifications(t *testing.T) {
	const src = "interface Shape {}\nclass Box {}\nfunction build<T>(value:T):Shape { return new Box() }\nconst instance=build(2)"
	b, e := buildScriptBindings(context.Background(), src, "typescript")
	if e != nil {
		t.Fatal(e)
	}
	for name, k := range map[string]int{"Shape": 4, "Box": tokenClass, "build": tokenFunction, "value": tokenParameter, "T": 3} {
		_, target, ok := b.lookup(strings.LastIndex(src, name))
		if !ok || b.tokenClassAt(int32(target.Start)) != k {
			t.Fatal(name, target, k)
		}
	}
}
