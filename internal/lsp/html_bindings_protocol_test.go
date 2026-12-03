package lsp

import (
	"prettiest/internal/lsp/textdoc"
	"testing"
)

func TestHTMLFragmentDefinitionProtocol(t *testing.T) {
	const uri = "untitled:links"
	s := startProtocolSession(t)
	initializeSession(t, s)
	openDocument(t, s, uri, "html", 1, "<a href='#here'>go</a>\r\n<h2 id='here'>🌐</h2>")
	span := func(line, start, end int) textdoc.Range {
		return textdoc.Range{Start: textdoc.Position{Line: line, Character: start}, End: textdoc.Position{Line: line, Character: end}}
	}
	use, decl := span(0, 9, 14), span(1, 8, 12)
	assertGoDefinition(t, s, 2, uri, false, use, decl)
	assertGoReferences(t, s, 3, uri, decl.Start, false, []navigationLocation{{URI: uri, Range: use}})
	shutdownSession(t, s)
}
