package lsp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRunLanguageOutlines(t *testing.T) {
	cases := []struct{ id, source, top, child string }{
		{"html", "<main><span>sample</span></main>", "main", "span"},
		{"python", "class Engine:\n    def start(self):\n        pass\n", "Engine", "start"},
		{"markdown", "# Engine\n\n## Start\n", "Engine", "Start"},
		{"swift", "struct Engine { func start() {} }", "Engine", "start"},
		{"typescript", "interface Engine { start(): void }", "Engine", "start"},
		{"javascript", "class Engine { start() {} }", "Engine", "start"},
		{"javascriptreact", "class Engine { start() {return <b/>} }", "Engine", "start"},
		{"toml", "[engine]\nstart=true\n", "engine", "start"},
		{"yaml", "engine:\n  start: true\n", "engine", "start"},
		{"ansible", "engine:\n  start: true\n", "engine", "start"},
		{"css", ".engine { color: red }", ".engine", ""},
	}
	for _, hier := range []bool{true, false} {
		session := startProtocolSession(t)
		initializeOutlineSession(t, session, hier)
		for i, c := range cases {
			uri := "untitled:outline-" + c.id
			openDocument(t, session, uri, c.id, 1, c.source)
			raw := requestOutlineSymbols(t, session, 2+i, uri)
			if len(raw) == 0 {
				t.Fatalf("empty %s response", c.id)
			}
			var first documentSymbol
			if err := json.Unmarshal(raw[0], &first); err != nil || !strings.Contains(first.Name, c.top) {
				t.Fatalf("%s: %s", c.id, raw)
			}
			if c.child == "" {
				continue
			}
			if hier {
				if len(first.Children) != 1 || !strings.Contains(first.Children[0].Name, c.child) {
					t.Fatalf("%s hierarchy: %s", c.id, raw)
				}
				continue
			}
			var child symbolInformation
			if len(raw) != 2 || json.Unmarshal(raw[1], &child) != nil || child.ContainerName == nil || *child.ContainerName != first.Name || !strings.Contains(child.Name, c.child) || child.Location.URI != uri {
				t.Fatalf("%s legacy: %s", c.id, raw)
			}
		}
		shutdownSession(t, session)
	}
}
