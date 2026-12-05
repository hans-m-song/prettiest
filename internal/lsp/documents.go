package lsp

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"prettiest/internal/files"
	"prettiest/internal/languages"
	"prettiest/internal/lsp/textdoc"
)

func documentURI(uri string) (string, error) {
	if len(uri) > 8<<10 {
		return "", fmt.Errorf("document URI exceeds 8KiB limit")
	}
	return textdoc.Path(uri)
}

func (s *server) supported(d *documentState) bool {
	_, supported := s.documentLanguage(d)
	return supported
}

func (s *server) documentLanguage(d *documentState) (string, bool) {
	path, err := documentURI(d.uri)
	if err != nil || files.Excluded(path) {
		return "", false
	}
	return languages.ResolveFormatting(d.language, path)
}

func (s *server) invalidate(d *documentState) error {
	if err := s.cancelDocumentNavigation(d.uri); err != nil {
		return err
	}
	file := localFilePath(d.uri)
	switch filepath.Ext(file) {
	case ".tf":
		if err := s.navigationChanged(); err != nil {
			return err
		}
	case ".tfvars":
		for _, request := range s.navigation.pending {
			if request.file == file {
				if err := s.stopNavigation(request, -32801, "Terraform document changed"); err != nil {
					return err
				}
			}
		}
	}
	s.generation++
	d.generation = s.generation
	if s.reusable != nil && s.reusable.uri == d.uri {
		s.reusable = nil
	}
	if d.analysis != nil {
		d.analysis.done = true
		d.analysis.cancel()
		d.analysis = nil
	}
	// Queue removal is deferred until callers finish iterating it. Queued jobs
	// retain no text, and prune is called before every new append/dispatch.
	for _, j := range s.requests {
		if j.uri == d.uri && !j.done {
			if err := s.finish(j, []textEdit{}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *server) open(raw json.RawMessage) error {
	var p struct {
		TextDocument struct {
			URI      *string `json:"uri"`
			Language *string `json:"languageId"`
			Version  *int    `json:"version"`
			Text     *string `json:"text"`
		} `json:"textDocument"`
	}
	if err := params(raw, &p); err != nil || p.TextDocument.URI == nil || p.TextDocument.Language == nil || p.TextDocument.Version == nil || p.TextDocument.Text == nil {
		logf(s.log, "invalid didOpen parameters")
		return s.quarantineParams(raw)
	}
	v := p.TextDocument
	if len(*v.Language) > 128 {
		logf(s.log, "didOpen: languageId exceeds 128-byte limit")
		return s.quarantineParams(raw)
	}
	if _, err := documentURI(*v.URI); err != nil {
		logf(s.log, "didOpen: %v", err)
		return s.quarantineParams(raw)
	}
	old := s.documents[*v.URI]
	if old == nil && len(s.documents) >= maxDocuments {
		logf(s.log, "open document limit exceeded")
		return nil
	}
	previous := 0
	if old != nil && old.document != nil {
		previous = len(old.document.Text())
	}
	document, err := textdoc.New(s.ctx, *v.URI, *v.Language, *v.Text, *v.Version)
	if err != nil || len(*v.Text) > maxLiveSource-(s.liveSource-previous) {
		logf(s.log, "didOpen rejected: invalid document or source budget")
		return s.quarantineParams(raw)
	}
	if old != nil {
		if err := s.invalidate(old); err != nil {
			return err
		}
		s.forget(old)
		s.forgetNative(old)
	}
	s.generation++
	d := &documentState{document: document, uri: *v.URI, language: *v.Language, version: *v.Version, generation: s.generation}
	if old == nil && filepath.Ext(localFilePath(d.uri)) == ".tf" {
		if err := s.navigationChanged(); err != nil {
			return err
		}
	}
	s.documents[d.uri] = d
	s.liveSource += len(document.Text()) - previous
	return s.analyze(d)
}

func (s *server) change(raw json.RawMessage) error {
	var p struct {
		TextDocument struct {
			URI     *string `json:"uri"`
			Version *int    `json:"version"`
		} `json:"textDocument"`
		Changes *[]textdoc.Change `json:"contentChanges"`
	}
	if err := params(raw, &p); err != nil || p.TextDocument.URI == nil || p.TextDocument.Version == nil || p.Changes == nil {
		logf(s.log, "invalid didChange parameters")
		return s.quarantineParams(raw)
	}
	d := s.documents[*p.TextDocument.URI]
	if d == nil {
		logf(s.log, "didChange for unopened document")
		return nil
	}
	version := *p.TextDocument.Version
	if version <= d.version || version < -2147483648 || version > 2147483647 {
		return s.quarantine(d, "non-increasing or invalid version")
	}
	base := d.document
	var err error
	if d.desynced {
		if len(*p.Changes) == 0 || (*p.Changes)[0].Range != nil {
			d.version = version
			return s.quarantine(d, "full replacement required to resynchronize")
		}
		base, err = textdoc.New(s.ctx, d.uri, d.language, "", d.version)
	}
	var next *textdoc.Document
	if err == nil {
		next, err = base.Apply(s.ctx, version, *p.Changes)
	}
	previous := 0
	if d.document != nil {
		previous = len(d.document.Text())
	}
	if err != nil || next == nil || len(next.Text()) > maxLiveSource-(s.liveSource-previous) {
		d.version = version
		return s.quarantine(d, "invalid change or document resource limit")
	}
	if err := s.invalidate(d); err != nil {
		return err
	}
	s.liveSource += len(next.Text()) - previous
	d.document = next
	d.version = version
	d.desynced = false
	if len(next.Text()) > maxNativeCacheSource {
		s.forgetNative(d)
	}
	return s.analyze(d)
}

func (s *server) quarantineParams(raw json.RawMessage) error {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if json.Unmarshal(raw, &p) == nil {
		if d := s.documents[p.TextDocument.URI]; d != nil {
			return s.quarantine(d, "invalid synchronization parameters")
		}
	}
	return nil
}

func (s *server) quarantine(d *documentState, reason string) error {
	if err := s.invalidate(d); err != nil {
		return err
	}
	if d.document != nil {
		s.liveSource -= len(d.document.Text())
		d.document = nil
	}
	d.desynced = true
	s.forget(d)
	s.forgetNative(d)
	logf(s.log, "document synchronization lost: %s (send full content or close/reopen)", reason)
	return s.publish(d, nil)
}

func (s *server) close(raw json.RawMessage) error {
	var p struct {
		TextDocument struct {
			URI *string `json:"uri"`
		} `json:"textDocument"`
	}
	if params(raw, &p) != nil || p.TextDocument.URI == nil {
		logf(s.log, "invalid didClose parameters")
		return nil
	}
	delete(s.navigation.lastProviderUse, localFilePath(*p.TextDocument.URI))
	d := s.documents[*p.TextDocument.URI]
	if d == nil {
		return nil
	}
	if err := s.invalidate(d); err != nil {
		return err
	}
	if d.document != nil {
		s.liveSource -= len(d.document.Text())
	}
	delete(s.documents, d.uri)
	s.forget(d)
	s.forgetNative(d)
	return s.publish(d, nil)
}
