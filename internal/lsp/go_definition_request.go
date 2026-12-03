package lsp

import (
	"context"
	"fmt"

	"prettiest/internal/lsp/textdoc"
)

const maxGoDefinitionCacheBytes = 4 << 20

// The navigation worker owns this single-generation cache. The table retains
// byte offsets only, so replacing or closing a document does not pin its text.
type goDefinitionCache struct {
	generation uint64
	table      *goDefinitions
}

func (s *server) goNavigationRequest(m message, document *documentState, position textdoc.Position, includeDeclaration bool) error {
	if document.desynced || document.document == nil {
		return s.failure(m.id, requestFailed, "document synchronization lost")
	}
	if len(document.document.Text()) > maxGoDefinitionSourceBytes {
		if m.method == "textDocument/references" {
			return s.failure(m.id, requestFailed, "Go references source exceeds 4 MiB")
		}
		return s.failure(m.id, requestFailed, "Go definition source exceeds 4 MiB")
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

func (r *navigationWork) goNavigation(cache *goDefinitionCache) (any, error) {
	table := cache.table
	if table == nil || cache.generation != r.documentGeneration {
		// Drop the older offsets before constructing the new table.
		*cache = goDefinitionCache{}
		var err error
		table, err = buildGoDefinitions(r.ctx, r.snapshot.Text())
		if err != nil {
			return nil, err
		}
		if table.retainedBytes() <= maxGoDefinitionCacheBytes {
			*cache = goDefinitionCache{generation: r.documentGeneration, table: table}
		}
	}
	if r.message.method == "textDocument/references" {
		return r.goReferences(table)
	}
	return r.goDefinition(table)
}

func (r *navigationWork) goDefinition(table *goDefinitions) (any, error) {
	origin, target, found := table.lookup(r.offset)
	if !found {
		return []navigationLocation{}, nil
	}
	destination, err := goNavigationRange(r.ctx, r.snapshot, target)
	if err != nil {
		return nil, err
	}
	if !r.definitionLinks {
		return []navigationLocation{{URI: r.documentURI, Range: destination}}, nil
	}
	selection, err := goNavigationRange(r.ctx, r.snapshot, origin)
	if err != nil {
		return nil, err
	}
	return []navigationDefinitionLink{{
		OriginSelectionRange: selection, TargetURI: r.documentURI,
		TargetRange: destination, TargetSelectionRange: destination,
	}}, nil
}

func goNavigationRange(ctx context.Context, document *textdoc.Document, span outlineSpan) (textdoc.Range, error) {
	if !span.contains(span, len(document.Text())) || span.Start == span.End {
		return textdoc.Range{}, fmt.Errorf("Go navigation contains an invalid source range")
	}
	start, err := document.Position(ctx, span.Start)
	if err != nil {
		return textdoc.Range{}, err
	}
	end, err := document.Position(ctx, span.End)
	return textdoc.Range{Start: start, End: end}, err
}
