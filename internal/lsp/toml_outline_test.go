package lsp

import (
	"context"
	"testing"
)

func TestTOMLOutlineTables(t *testing.T) {
	s := "title='hello'\r\n[[packages]]\r\n\"🚀\"=true\r\n[[packages]]\r\nname = 'b'\r\n[tool.build]\r\nargs=[1,\n2]\r\nincomplete="
	result, err := tomlOutline(context.Background(), s)
	if err != nil || len(result) != 4 {
		t.Fatalf("result: %+v, err %v", result, err)
	}
	for i, name := range []string{"title", "packages", "packages", "tool.build"} {
		node := result[i]
		if node.Name != name || s[node.Selection.Start:node.Selection.End] != name {
			t.Fatalf("bad table %+v", node)
		}
	}
	if result[1].Children[0].Name != "\"🚀\"" || result[2].Children[0].Name != "name" || result[3].Children[0].Kind != 18 || s[result[3].Children[0].Range.Start:result[3].Children[0].Range.End] != "args=[1,\n2]" {
		t.Fatalf("wrong keys %+v", result)
	}
}
