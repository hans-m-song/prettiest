package lsp

import (
	"context"
	"github.com/odvcencio/gotreesitter/grammars/css"
	"github.com/odvcencio/gotreesitter/grammars/swift"
	"github.com/odvcencio/gotreesitter/grammars/yaml"
	"testing"
)

func TestConfigurationAndSwiftOutlines(t *testing.T) {
	y, err := syntaxOutline(context.Background(), "outer:\r\n  child: 123\r\n", yaml.Language(), yamlDeclaration)
	if err != nil || len(y) != 1 || len(y[0].Children) != 1 || y[0].Children[0].Name != "child" {
		t.Fatalf("yaml: %+v %v", y, err)
	}
	c, err := syntaxOutline(context.Background(), "@media screen { .a, #b { color:red } }", css.Language(), cssDeclaration)
	if err != nil || len(c) != 1 || c[0].Name != ".a, #b" {
		t.Fatalf("css: %+v %v", c, err)
	}
	s, err := syntaxOutline(context.Background(), "struct Box { let value: Int\n func show() {} }", swift.Language(), swiftDeclaration)
	if err != nil || len(s) != 1 || s[0].Kind != symbolStruct || len(s[0].Children) != 2 || s[0].Children[1].Name != "show" || s[0].Children[1].Kind != symbolMethod {
		t.Fatalf("swift: %+v %v", s, err)
	}
}
