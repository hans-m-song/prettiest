package lsp

import (
	"encoding/json"
	"fmt"
	"io"
)

func (s *server) receive(in input) (bool, int, error) {
	s.processed = in.sequence
	if in.err != nil {
		if in.err == io.EOF && s.stage == 3 {
			return true, 0, nil
		}
		return false, 1, fmt.Errorf("LSP input: %w", in.err)
	}
	m, problem := decodeMessage(in.body)
	if problem != nil {
		if problem.code == parseError {
			// A malformed frame body might have been a document update whose
			// target cannot be trusted. End the session instead of keeping
			// older snapshots eligible for destructive formatting edits.
			return true, 1, s.failure(m.id, problem.code, problem.message)
		}
		return false, 0, s.failure(m.id, problem.code, problem.message)
	}
	if m.response {
		return false, 0, nil
	}
	if m.method == "exit" && len(m.id) == 0 {
		if s.stage == 3 {
			return true, 0, nil
		}
		return true, 1, nil
	}
	if s.stage == 0 && m.method != "initialize" {
		if len(m.id) > 0 {
			return false, 0, s.failure(m.id, notInitialized, "server not initialized")
		}
		return false, 0, nil
	}
	if s.stage == 3 {
		if len(m.id) > 0 {
			return false, 0, s.failure(m.id, invalidRequest, "server has shut down")
		}
		return false, 0, nil
	}
	if m.method == "initialize" {
		if len(m.id) == 0 {
			return false, 0, nil
		}
		if s.stage != 0 {
			return false, 0, s.failure(m.id, invalidRequest, "initialize may only be sent once")
		}
		var p struct {
			Capabilities *struct {
				TextDocument struct {
					PublishDiagnostics struct {
						VersionSupport bool `json:"versionSupport"`
					} `json:"publishDiagnostics"`
				} `json:"textDocument"`
			} `json:"capabilities"`
		}
		if err := params(m.params, &p); err != nil || p.Capabilities == nil {
			return false, 0, s.failure(m.id, invalidParams, "initialize requires capabilities object")
		}
		s.versionDiagnostics = p.Capabilities.TextDocument.PublishDiagnostics.VersionSupport
		s.stage = 1
		return false, 0, s.reply(m.id, map[string]any{
			"capabilities": map[string]any{"positionEncoding": "utf-16", "textDocumentSync": map[string]any{"openClose": true, "change": 2}, "documentFormattingProvider": true},
			"serverInfo":   map[string]string{"name": "prettiest"},
		})
	}
	if m.method == "initialized" && len(m.id) == 0 {
		if s.stage == 1 {
			s.stage = 2
		}
		return false, 0, nil
	}
	if m.method == "shutdown" && len(m.id) > 0 {
		s.stage = 3
		for _, j := range s.queue {
			if !j.done && len(j.id) > 0 {
				if err := s.finish(j, []textEdit{}, nil); err != nil {
					return false, 0, err
				}
			}
		}
		if s.active != nil && !s.active.done && len(s.active.id) > 0 {
			if err := s.finish(s.active, []textEdit{}, nil); err != nil {
				return false, 0, err
			}
		}
		for _, d := range s.documents {
			if d.analysis != nil {
				d.analysis.done = true
				d.analysis.cancel()
			}
		}
		s.queue = nil
		return false, 0, s.reply(m.id, nil)
	}
	if s.stage != 2 {
		if len(m.id) > 0 {
			return false, 0, s.failure(m.id, notInitialized, "awaiting initialized notification")
		}
		return false, 0, nil
	}
	if m.method == "$/cancelRequest" && len(m.id) == 0 {
		var p struct {
			ID json.RawMessage `json:"id"`
		}
		if params(m.params, &p) == nil {
			if key, err := requestKey(p.ID); err == nil {
				if j := s.requests[key]; j != nil {
					return false, 0, s.finish(j, nil, &protocolError{requestCancelled, "request cancelled"})
				}
			}
		}
		return false, 0, nil
	}
	if len(m.id) > 0 {
		if m.method == "textDocument/formatting" {
			return false, 0, s.formatRequest(m)
		}
		return false, 0, s.failure(m.id, methodNotFound, "method not supported: "+m.method)
	}
	switch m.method {
	case "textDocument/didOpen":
		return false, 0, s.open(m.params)
	case "textDocument/didChange":
		return false, 0, s.change(m.params)
	case "textDocument/didClose":
		return false, 0, s.close(m.params)
	default:
		return false, 0, nil // Unknown notifications never receive responses.
	}
}
