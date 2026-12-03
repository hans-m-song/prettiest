package lsp

import (
	"context"
	"prettiest/internal/lsp/textdoc"
	"strings"
	"testing"
)

func TestPythonLexicalSuggestionsRespectScopes(t *testing.T) {
	const base = "module_value=1\ndef other():\n    sibling_local=3\ndef probe(argument):\n    local_value=2\n    "
	for _, tc := range []struct{ tail, expected string }{{"return loc", "local_value"}, {"return ", "argument,local_value,module_value,other,probe"}, {"return obj.loc", ""}, {"# loc", ""}, {"return \"loc\"", ""}} {
		s := base + tc.tail
		d, e := textdoc.New(context.Background(), "untitled:py", "python", s, 1)
		if e != nil {
			t.Fatal(e)
		}
		off := len(s)
		if s[off-1] == '"' {
			off--
		}
		w := navigationWork{ctx: context.Background(), snapshot: d, offset: off}
		v, e := w.pythonCompletions()
		if e != nil {
			t.Fatal(e)
		}
		var names []string
		for _, i := range v.([]moduleCompletionItem) {
			names = append(names, i.Label)
		}
		if strings.Join(names, ",") != tc.expected {
			t.Fatalf("%q: %v", tc.tail, names)
		}
	}
}
