package lsp

import (
	"context"
	"encoding/json"
	"fmt"

	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/parse"
)

func (s *server) prune() {
	kept := s.queue[:0]
	for _, j := range s.queue {
		if !j.done {
			kept = append(kept, j)
		}
	}
	clear(s.queue[len(kept):])
	s.queue = kept
}

func (s *server) newJob(d *documentState, id json.RawMessage, key string) *job {
	ctx, cancel := context.WithCancel(s.ctx)
	return &job{uri: d.uri, generation: d.generation, id: id, key: key, ctx: ctx, cancel: cancel}
}

func (s *server) analyze(d *documentState) error {
	if !s.supported(d) {
		return s.publish(d, nil)
	}
	s.prune()
	j := s.newJob(d, nil, "")
	d.analysis = j
	s.queue = append(s.queue, j)
	return nil
}

func (s *server) formatRequest(m message) error {
	var p struct {
		TextDocument struct {
			URI *string `json:"uri"`
		} `json:"textDocument"`
		Options *struct {
			TabSize      *int  `json:"tabSize"`
			InsertSpaces *bool `json:"insertSpaces"`
		} `json:"options"`
	}
	if params(m.params, &p) != nil || p.TextDocument.URI == nil || p.Options == nil || p.Options.TabSize == nil || p.Options.InsertSpaces == nil || *p.Options.TabSize < 0 || *p.Options.TabSize > 2147483647 {
		return s.failure(m.id, invalidParams, "formatting requires document URI and tabSize/insertSpaces options")
	}
	d := s.documents[*p.TextDocument.URI]
	if d == nil {
		return s.failure(m.id, invalidParams, "document is not open")
	}
	if d.desynced {
		return s.failure(m.id, requestFailed, "document synchronization lost; resend full content or close/reopen")
	}
	if !s.supported(d) {
		if err := s.publish(d, nil); err != nil {
			return err
		}
		return s.reply(m.id, []textEdit{})
	}
	if s.requests[m.key] != nil {
		return s.failure(m.id, invalidRequest, "request id already in flight")
	}
	if len(s.requests) >= maxRequests {
		return s.failure(m.id, requestFailed, "pending formatting request limit exceeded")
	}
	s.prune()
	j := s.newJob(d, m.id, m.key)
	s.requests[j.key] = j
	s.queue = append(s.queue, j)
	return nil
}

func (s *server) dispatch() error {
	if s.active != nil || s.stage != 2 {
		return nil
	}
	s.prune()
	if len(s.queue) == 0 {
		return nil
	}
	j := s.queue[0]
	s.queue[0] = nil
	s.queue = s.queue[1:]
	d := s.documents[j.uri]
	// Invalidations eagerly complete requests and discard diagnostic jobs, so
	// only an invariant violation could leave a live job without this snapshot.
	if d == nil || d.desynced || d.generation != j.generation {
		return s.finish(j, []textEdit{}, nil)
	}
	language, supported := s.documentLanguage(d)
	if !supported {
		return s.finish(j, []textEdit{}, nil)
	}
	s.active = j
	s.tasks <- task{job: j, document: d.document, previous: d.parsed, language: language}
	return nil
}

func (s *server) finish(j *job, edits []textEdit, problem *protocolError) error {
	if j.done {
		return nil
	}
	j.done = true
	j.cancel()
	if len(j.id) == 0 {
		return nil
	}
	delete(s.requests, j.key)
	if problem != nil {
		return s.failure(j.id, problem.code, problem.message)
	}
	if edits == nil {
		edits = []textEdit{}
	}
	return s.reply(j.id, edits)
}

func (s *server) complete(c completion) error {
	j := c.task.job
	if s.active == j {
		s.active = nil
	}
	if j.done {
		return nil
	}
	d := s.documents[j.uri]
	if d == nil || d.desynced || d.generation != j.generation {
		return s.finish(j, []textEdit{}, nil)
	}
	if c.err != nil || c.result == nil {
		return s.failedAnalysis(j, d, c.err)
	}
	values := make([]diagnostic, 0, min(len(c.result.Diagnostics), maxDiagnostics))
	s.remember(d, c.parsed)
	// Position mapping scans line prefixes. Charge full source offsets as a
	// conservative upper bound so many errors on a long line cannot amplify
	// owner-thread scanning without bound.
	mappingBytes := 128 << 20
	for _, value := range c.result.Diagnostics[:min(len(c.result.Diagnostics), maxDiagnostics)] {
		cost := value.StartByte + value.EndByte
		if cost < 0 || cost > mappingBytes {
			fmt.Fprintln(s.log, "diagnostic position mapping budget reached")
			break
		}
		mappingBytes -= cost
		span, err := diagnosticRange(s.ctx, c.task.document, value.StartByte, value.EndByte)
		if err != nil {
			return s.failedAnalysis(j, d, err)
		}
		values = append(values, diagnostic{Range: span, Severity: 1, Code: value.Code, Source: "prettiest", Message: value.Message})
	}
	if len(c.result.Diagnostics) > maxDiagnostics {
		fmt.Fprintln(s.log, "diagnostics truncated to", maxDiagnostics)
	}
	if err := s.publish(d, values); err != nil {
		return err
	}
	if len(j.id) == 0 {
		j.done = true
		j.cancel()
		if d.analysis == j {
			d.analysis = nil
		}
		return nil
	}
	edits := []textEdit{}
	if len(c.result.Diagnostics) == 0 && c.result.Changed {
		end, err := c.task.document.Position(s.ctx, len(c.task.document.Text()))
		if err != nil {
			return err
		}
		edits = append(edits, textEdit{Range: textdoc.Range{Start: textdoc.Position{}, End: end}, NewText: c.result.Text})
	}
	return s.finish(j, edits, nil)
}

func (s *server) failedAnalysis(j *job, d *documentState, cause error) error {
	if err := s.publish(d, nil); err != nil {
		return err
	}
	if len(j.id) > 0 {
		return s.finish(j, nil, &protocolError{requestFailed, "formatting failed or exceeded resource limits"})
	}
	fmt.Fprintln(s.log, "document analysis failed:", cause)
	j.done = true
	j.cancel()
	return nil
}

func (s *server) forget(d *documentState) {
	if d.parsed == nil {
		return
	}
	s.cachedSource -= len(d.parsed.Tree.Source())
	s.cachedNodes -= d.parsed.Tree.Len()
	d.parsed = nil
}

func (s *server) remember(d *documentState, p *parse.Result) {
	s.forget(d)
	if p == nil || p.Tree == nil || !p.Complete || len(p.Diagnostics) != 0 {
		return
	}
	source, nodes := len(p.Tree.Source()), p.Tree.Len()
	if source > maxCachedSource-s.cachedSource || nodes > maxCachedNodes-s.cachedNodes {
		return
	}
	d.parsed = p
	s.cachedSource += source
	s.cachedNodes += nodes
}

func diagnosticRange(ctx context.Context, d *textdoc.Document, start, end int) (textdoc.Range, error) {
	source := d.Text()
	if start < 0 || end < start || end > len(source) {
		return textdoc.Range{}, fmt.Errorf("diagnostic span outside document")
	}
	// Lexical validators can flag one byte of a multibyte invalid escape.
	// Protocol ranges must cover complete Unicode code points.
	for start > 0 && start < len(source) && source[start]&0xc0 == 0x80 {
		start--
	}
	for end < len(source) && source[end]&0xc0 == 0x80 {
		end++
	}
	a, err := d.Position(ctx, start)
	if err != nil {
		return textdoc.Range{}, err
	}
	b, err := d.Position(ctx, end)
	if err != nil {
		return textdoc.Range{}, err
	}
	return textdoc.Range{Start: a, End: b}, nil
}
