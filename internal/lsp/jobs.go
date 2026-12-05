package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	formatting "prettiest/internal/format"
	"prettiest/internal/languages"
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
		Range   json.RawMessage `json:"range"`
		Options *struct {
			TabSize      *int  `json:"tabSize"`
			InsertSpaces *bool `json:"insertSpaces"`
		} `json:"options"`
	}
	if params(m.params, &p) != nil || p.TextDocument.URI == nil || p.Options == nil || p.Options.TabSize == nil || p.Options.InsertSpaces == nil || *p.Options.TabSize < 0 || *p.Options.TabSize > 2147483647 {
		return s.failure(m.id, invalidParams, "formatting requires document URI and tabSize/insertSpaces options")
	}
	isRange := m.method == "textDocument/rangeFormatting"
	var selected textdoc.Range
	if isRange {
		if json.Unmarshal(p.Range, &selected) != nil || selected.End.Line < selected.Start.Line ||
			selected.End.Line == selected.Start.Line && selected.End.Character < selected.Start.Character {
			return s.failure(m.id, invalidParams, "range formatting requires an ordered range")
		}
	}
	d := s.documents[*p.TextDocument.URI]
	if d == nil {
		return s.failure(m.id, invalidParams, "document is not open")
	}
	if d.desynced {
		return s.failure(m.id, requestFailed, "document synchronization lost; resend full content or close/reopen")
	}
	language, supported := s.documentLanguage(d)
	if isRange && (!supported || !languages.SupportsRangeFormatting(language)) {
		return s.reply(m.id, []textEdit{})
	}
	if !supported {
		if err := s.publish(d, nil); err != nil {
			return err
		}
		return s.reply(m.id, []textEdit{})
	}
	if s.requests[m.key] != nil || s.navigation.pending[m.key] != nil {
		return s.failure(m.id, invalidRequest, "request id already in flight")
	}
	if len(s.requests) >= maxRequests {
		return s.failure(m.id, requestFailed, "pending formatting request limit exceeded")
	}
	s.prune()
	j := s.newJob(d, m.id, m.key)
	if isRange {
		j.selection = &selected
	}
	s.requests[j.key] = j
	s.queue = append(s.queue, j)
	return nil
}

func (s *server) dispatch() error {
	if s.active != nil || s.stage != 2 {
		return nil
	}
	s.prune()
	if s.reusable != nil {
		document := s.documents[s.reusable.uri]
		if document == nil || document.generation != s.reusable.generation || document.desynced {
			s.reusable = nil
		} else if hasMatchingFormattingJob(s.queue, s.reusable.uri, s.reusable.generation) {
			if err := s.drainWritten(); err != nil {
				return err
			}
			if s.outputFrames > 0 {
				// Capture a fresh finite frontier once the previous frame has
				// been acknowledged, so cancellations received during backpressure
				// are considered before the next reused response.
				s.reusable.frontierSet = false
				return nil
			}
			if !s.reusable.frontierSet {
				s.reusable.frontier = s.readSequence.Load()
				s.reusable.frontierSet = true
			}
			if s.processed < s.reusable.frontier {
				return nil
			}
			j := s.queue[0]
			s.queue[0] = nil
			s.queue = s.queue[1:]
			if err := s.finish(j, s.reusable.edits, nil); err != nil {
				return err
			}
			s.reusable.frontierSet = false
			s.prune()
			if !s.reusable.retain && !hasMatchingFormattingJob(s.queue, s.reusable.uri, s.reusable.generation) {
				s.reusable = nil
			}
			return nil
		} else if !s.reusable.retain {
			s.reusable = nil
		}
	}
	if len(s.queue) == 0 {
		return nil
	}
	// Prioritize a queued range request over background analysis. Preserve
	// ordering between explicit formatting requests and avoid preempting an
	// analysis once the worker has started it.
	for index, queued := range s.queue {
		if len(queued.id) == 0 {
			continue
		}
		if index > 0 && queued.selection != nil {
			copy(s.queue[1:index+1], s.queue[:index])
			s.queue[0] = queued
		}
		break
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
	t := task{
		job: j, document: d.document, previous: d.parsed, language: language,
		validated: d.parsed != nil && d.parsedGeneration == d.generation,
		largeJSON: j.selection == nil && language == "json" && len(d.document.Text()) >= largeJSONThreshold,
	}
	if nativeLanguage(language) != "" && len(d.document.Text()) <= maxNativeCacheSource {
		t.previousNative = d.native.retain()
	}
	select {
	case s.tasks <- t:
		s.active = j
		return nil
	case <-s.ctx.Done():
		t.previousNative.release()
		j.cancel()
		return s.ctx.Err()
	}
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
	defer c.native.release()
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
	if j.selection != nil {
		return s.finish(j, c.rangeEdits, c.rangeProblem)
	}
	if c.err != nil || c.result == nil {
		return s.failedAnalysis(j, d, c.err)
	}
	diagnostics := c.result.Diagnostics
	if c.publishedDiagnostics != nil {
		diagnostics = c.publishedDiagnostics
	}
	values := make([]diagnostic, 0, min(len(diagnostics), maxDiagnostics))
	s.remember(d, c.parsed)
	if d.parsed != nil && len(c.result.Diagnostics) == 0 {
		d.parsedGeneration = d.generation
	}
	// Position mapping scans from each line start. Count the actual UTF-8
	// prefixes rather than absolute document offsets so line count does not
	// make unrelated short lines appear expensive.
	mappingBytes := 128 << 20
	for _, value := range diagnostics[:min(len(diagnostics), maxDiagnostics)] {
		start, end, boundaryBytes, err := diagnosticOffsets(c.task.document, value.StartByte, value.EndByte)
		if err != nil {
			return s.failedAnalysis(j, d, err)
		}
		cost, err := c.task.document.PositionScanBytes(start)
		if err != nil {
			return s.failedAnalysis(j, d, err)
		}
		if end != start {
			endCost, err := c.task.document.PositionScanBytes(end)
			if err != nil {
				return s.failedAnalysis(j, d, err)
			}
			cost += endCost
		}
		cost += boundaryBytes
		if cost < 0 || cost > mappingBytes {
			logf(s.log, "diagnostic position mapping budget reached")
			break
		}
		mappingBytes -= cost
		span, err := diagnosticRange(s.ctx, c.task.document, start, end)
		if err != nil {
			return s.failedAnalysis(j, d, err)
		}
		values = append(values, diagnostic{Range: span, Severity: 1, Code: value.Code, Source: "prettiest", Message: value.Message})
	}
	if len(diagnostics) > maxDiagnostics {
		logf(s.log, "diagnostics truncated to %d", maxDiagnostics)
	}
	if err := s.publish(d, values); err != nil {
		return err
	}
	if nativeLanguage(c.task.language) != "" {
		s.rememberNative(d, c.native)
	}
	if len(j.id) == 0 {
		j.done = true
		j.cancel()
		if d.analysis == j {
			d.analysis = nil
		}
		if c.task.largeJSON {
			return nil
		}
		return s.reuseQueuedFormatting(j, c.task.document, c.result, nil, c.task.language == "python")
	}
	edits := c.largeEdits
	if edits == nil {
		var err error
		edits, err = formattingEdits(s.ctx, c.task.document, c.result)
		if err != nil {
			return err
		}
	}
	if err := s.finish(j, edits, nil); err != nil {
		return err
	}
	return s.reuseQueuedFormatting(j, c.task.document, c.result, edits, c.task.language == "python")
}

func formattingEdits(ctx context.Context, document *textdoc.Document, result *formatting.Result) ([]textEdit, error) {
	edits := []textEdit{}
	if len(result.Diagnostics) != 0 || !result.Changed {
		return edits, nil
	}
	end, err := document.Position(ctx, len(document.Text()))
	if err != nil {
		return nil, err
	}
	return append(edits, textEdit{
		Range:   textdoc.Range{Start: textdoc.Position{}, End: end},
		NewText: result.Text,
	}), nil
}

// reuseQueuedFormatting retains a bounded edit for requests on the same
// snapshot. Python analysis results also stay available for later formatting
// requests until that document changes or another snapshot replaces the cache.
func (s *server) reuseQueuedFormatting(completed *job, document *textdoc.Document, result *formatting.Result, edits []textEdit, retain bool) error {
	s.prune()
	matching := hasMatchingFormattingJob(s.queue, completed.uri, completed.generation)
	if !retain && !matching {
		return nil
	}
	if retain && !matching && edits == nil && len(result.Diagnostics) == 0 &&
		result.Changed && len(result.Text) > maxRetainedPythonText {
		return nil
	}
	if edits == nil {
		if len(result.Diagnostics) == 0 && result.Changed && len(result.Text) > maxReusableText {
			return nil
		}
		var err error
		edits, err = formattingEdits(s.ctx, document, result)
		if err != nil {
			return err
		}
	}
	if len(edits) > 0 && len(edits[0].NewText) > maxReusableText {
		return nil
	}
	retain = retain && (len(edits) == 0 || len(edits[0].NewText) <= maxRetainedPythonText)
	if !retain && !matching {
		return nil
	}
	s.reusable = &reusableFormatting{uri: completed.uri, generation: completed.generation, edits: edits, retain: retain}
	return nil
}

func hasMatchingFormattingJob(queue []*job, uri string, generation uint64) bool {
	if len(queue) == 0 {
		return false
	}
	next := queue[0]
	return !next.done && len(next.id) > 0 && next.selection == nil && next.uri == uri && next.generation == generation
}

func (s *server) failedAnalysis(j *job, d *documentState, cause error) error {
	s.forgetNative(d)
	if err := s.publish(d, nil); err != nil {
		return err
	}
	if len(j.id) > 0 {
		message := "formatting failed or exceeded resource limits"
		if errors.Is(cause, errLargeJSONEditLimit) {
			message = "formatted document exceeds the LSP response size limit"
		}
		return s.finish(j, nil, &protocolError{requestFailed, message})
	}
	logf(s.log, "document analysis failed: %v", cause)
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
	d.parsedGeneration = 0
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
	start, end, _, err := diagnosticOffsets(d, start, end)
	if err != nil {
		return textdoc.Range{}, err
	}
	a, err := d.Position(ctx, start)
	if err != nil {
		return textdoc.Range{}, err
	}
	if start == end {
		return textdoc.Range{Start: a, End: a}, nil
	}
	b, err := d.Position(ctx, end)
	if err != nil {
		return textdoc.Range{}, err
	}
	return textdoc.Range{Start: a, End: b}, nil
}

func diagnosticOffsets(d *textdoc.Document, start, end int) (int, int, int, error) {
	source := d.Text()
	if start < 0 || end < start || end > len(source) {
		return 0, 0, 0, fmt.Errorf("diagnostic span outside document")
	}
	// Lexical validators can flag one byte of a multibyte invalid escape.
	// Protocol ranges must cover complete Unicode code points.
	boundaryBytes := 0
	for start > 0 && start < len(source) {
		boundaryBytes++
		if source[start]&0xc0 != 0x80 {
			break
		}
		start--
	}
	for end < len(source) {
		boundaryBytes++
		if source[end]&0xc0 != 0x80 {
			break
		}
		end++
	}
	return start, end, boundaryBytes, nil
}
