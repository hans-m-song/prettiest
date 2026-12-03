package lsp

import (
	"context"
	"fmt"

	"prettiest/internal/lsp/textdoc"
)

const maxGoDefinitionCacheBytes = 4 << 20

// The navigation worker owns this single-generation cache. The table retains
// byte offsets only, so replacing or closing a document does not pin its text.
type documentBindingCache struct {
	generation uint64
	table      *documentBindings
}

func (s *server) bufferNavigationRequest(m message, document *documentState, position textdoc.Position, includeDeclaration bool) error {
	if document.desynced || document.document == nil {
		return s.failure(m.id, requestFailed, "document synchronization lost")
	}
	if len(document.document.Text()) > maxGoDefinitionSourceBytes {
		if m.method == "textDocument/references" {
			return s.failure(m.id, requestFailed, outlineLabel(document.language)+" references source exceeds 4 MiB")
		}
		return s.failure(m.id, requestFailed, outlineLabel(document.language)+" definition source exceeds 4 MiB")
	}
	if s.requests[m.key] != nil || s.navigation.pending[m.key] != nil {
		return s.failure(m.id, invalidRequest, "request id already in flight")
	}
	offset, err := document.document.Offset(s.ctx, position)
	if err != nil {
		return s.failure(m.id, invalidParams, "position is outside the document")
	}

	ctx, cancel := context.WithCancel(s.ctx)
	work := &navigationWork{
		ctx: ctx, cancel: cancel, message: m, offset: offset,
		documentURI: document.uri, documentGeneration: document.generation,
		snapshot: document.document, definitionLinks: s.navigation.definitionLinks,
		includeDeclaration: includeDeclaration,
	}
	select {
	case s.navigation.queue <- work:
		s.navigation.pending[m.key] = work
		return nil
	default:
		cancel()
		return s.failure(m.id, requestFailed, "too many pending navigation requests")
	}
}

func (r *navigationWork) bufferNavigation(cache *documentBindingCache) (any, error) {
	table := cache.table
	if table == nil || cache.generation != r.documentGeneration {
		// Drop the older offsets before constructing the new table.
		*cache = documentBindingCache{}
		var err error
		switch r.snapshot.LanguageID() {
		case "go":
			table, err = buildGoDefinitions(r.ctx, r.snapshot.Text())
		case "markdown":
			table, err = buildMarkdownBindings(r.ctx, r.snapshot.Text())
		case "python":
			table, err = buildPythonBindings(r.ctx, r.snapshot.Text())
		case "css":
			table, err = buildCSSBindings(r.ctx, r.snapshot.Text())
		case "javascript", "javascriptreact", "typescript":
			table, err = buildScriptBindings(r.ctx, r.snapshot.Text(), r.snapshot.LanguageID())
		case "json":
			table, err = buildJSONBindings(r.ctx, r.snapshot.Text())
		case "swift":
			table, err = buildSwiftBindings(r.ctx, r.snapshot.Text())
		case "toml":
			table, err = buildTOMLBindings(r.ctx, r.snapshot.Text())
		case "html":
			table, err = buildHTMLBindings(r.ctx, r.snapshot.Text())
		case "yaml", "ansible":
			table, err = buildYAMLBindings(r.ctx, r.snapshot.Text())
		default:
			return nil, fmt.Errorf("unsupported document bindings for %s", r.snapshot.LanguageID())
		}
		if err != nil {
			return nil, err
		}
		if table.retainedBytes() <= maxGoDefinitionCacheBytes {
			*cache = documentBindingCache{generation: r.documentGeneration, table: table}
		}
	}
	if r.message.method == "textDocument/semanticTokens/full" {
		if r.snapshot.LanguageID() == "swift" {
			return r.swiftTokens(table)
		}
		return r.bindingTokens(table)
	}
	if r.message.method == "textDocument/hover" {
		switch r.snapshot.LanguageID() {
		case "html", "css":
			return r.htmlCSSHover(table)
		case "json":
			return r.jsonSchemaHover(table)
		case "swift":
			return r.swiftHover(table)
		case "markdown":
			return r.markdownHeadingHover(table)
		case "python":
			return r.pythonHover(table)
		case "javascript", "javascriptreact", "typescript":
			return r.scriptHover(table)
		case "yaml", "ansible":
			return r.yamlAliasHover(table)
		default:
			return nil, nil
		}
	}
	if r.message.method == "textDocument/codeLens" {
		return r.bindingLenses(table)
	}
	if r.message.method == "textDocument/references" {
		return r.goReferences(table)
	}
	return r.goDefinition(table)
}

func (r *navigationWork) goDefinition(table *documentBindings) (any, error) {
	origin, target, found := table.lookup(r.offset)
	if !found {
		return []navigationLocation{}, nil
	}
	destination, err := bufferNavigationRange(r.ctx, r.snapshot, target)
	if err != nil {
		return nil, err
	}
	if !r.definitionLinks {
		return []navigationLocation{{URI: r.documentURI, Range: destination}}, nil
	}
	selection, err := bufferNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return []navigationDefinitionLink{{
		OriginSelectionRange: selection, TargetURI: r.documentURI,
		TargetRange: destination, TargetSelectionRange: destination,
	}}, nil
}

func bufferNavigationRange(ctx context.Context, document *textdoc.Document, span outlineSpan) (textdoc.Range, error) {
	if !span.contains(span, len(document.Text())) || span.Start == span.End {
		return textdoc.Range{}, fmt.Errorf("Document navigation contains an invalid source range")
	}
	start, err := document.Position(ctx, span.Start)
	if err != nil {
		return textdoc.Range{}, err
	}
	end, err := document.Position(ctx, span.End)
	return textdoc.Range{Start: start, End: end}, err
}
