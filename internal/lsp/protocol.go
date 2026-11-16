// Package lsp serves the JSON formatter over the LSP 3.17 stdio subset.
package lsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"unicode/utf8"

	"prettiest/internal/lsp/textdoc"
)

const (
	parseError       = -32700
	invalidRequest   = -32600
	methodNotFound   = -32601
	invalidParams    = -32602
	internalError    = -32603
	notInitialized   = -32002
	requestFailed    = -32803
	requestCancelled = -32800
)

type message struct {
	id       json.RawMessage
	key      string
	method   string
	params   json.RawMessage
	response bool
}

type protocolError struct {
	code    int
	message string
}

func decodeMessage(body []byte) (message, *protocolError) {
	var m message
	if !utf8.Valid(body) || !json.Valid(body) {
		return m, &protocolError{parseError, "invalid UTF-8 JSON"}
	}
	// encoding/json replaces unpaired escaped surrogates with U+FFFD. Reject
	// them before decoding so an editor buffer is never silently rewritten.
	if !scalarStrings(body) {
		return m, &protocolError{parseError, "unpaired surrogate in protocol string"}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return m, &protocolError{invalidRequest, "message must be an object"}
	}
	var version string
	if json.Unmarshal(fields["jsonrpc"], &version) != nil || version != "2.0" {
		return m, &protocolError{invalidRequest, "jsonrpc must be 2.0"}
	}
	if fields["method"] == nil && fields["id"] != nil && (fields["result"] != nil || fields["error"] != nil) {
		// Responses can have null IDs (for example a peer's parse error).
		// This server sends no requests, so there is nothing to correlate.
		m.response = true
		return m, nil
	}
	if id, ok := fields["id"]; ok {
		key, err := requestKey(id)
		if err != nil {
			return m, &protocolError{invalidRequest, err.Error()}
		}
		m.id, m.key = id, key
	}
	if raw, ok := fields["method"]; ok {
		if json.Unmarshal(raw, &m.method) != nil || m.method == "" || len(m.method) > 256 {
			return m, &protocolError{invalidRequest, "method must be a nonempty bounded string"}
		}
	} else {
		return m, &protocolError{invalidRequest, "message has no method"}
	}
	m.params = fields["params"]
	return m, nil
}

func scalarStrings(body []byte) bool {
	inside := false
	for i := 0; i < len(body); i++ {
		if body[i] == '"' {
			inside = !inside
			continue
		}
		if !inside || body[i] != '\\' {
			continue
		}
		i++
		if body[i] != 'u' {
			continue
		}
		value := hexCode(body[i+1 : i+5])
		i += 4
		if value >= 0xdc00 && value <= 0xdfff {
			return false
		}
		if value >= 0xd800 && value <= 0xdbff {
			if i+6 >= len(body) || body[i+1] != '\\' || body[i+2] != 'u' {
				return false
			}
			low := hexCode(body[i+3 : i+7])
			if low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

func hexCode(digits []byte) uint16 {
	var value uint16
	for _, digit := range digits {
		value <<= 4
		switch {
		case digit >= '0' && digit <= '9':
			value += uint16(digit - '0')
		case digit >= 'a' && digit <= 'f':
			value += uint16(digit - 'a' + 10)
		case digit >= 'A' && digit <= 'F':
			value += uint16(digit - 'A' + 10)
		}
	}
	return value
}

func requestKey(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || len(raw) > 24<<10 {
		return "", fmt.Errorf("invalid request id")
	}
	if raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || len(value) > 4<<10 {
			return "", fmt.Errorf("request string id exceeds limit or is invalid")
		}
		return "s:" + value, nil
	}
	number, err := strconv.ParseInt(string(raw), 10, 32)
	if err != nil {
		return "", fmt.Errorf("request id must be a string or 32-bit integer")
	}
	return "n:" + strconv.FormatInt(number, 10), nil
}

func params(raw json.RawMessage, target any) error {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || bytes.TrimSpace(raw)[0] != '{' {
		return fmt.Errorf("params must be an object")
	}
	return json.Unmarshal(raw, target)
}

type diagnostic struct {
	Range    textdoc.Range `json:"range"`
	Severity int           `json:"severity"`
	Code     string        `json:"code"`
	Source   string        `json:"source"`
	Message  string        `json:"message"`
}

type textEdit struct {
	Range   textdoc.Range `json:"range"`
	NewText string        `json:"newText"`
}

type publishParams struct {
	URI         string       `json:"uri"`
	Version     *int         `json:"version,omitempty"`
	Diagnostics []diagnostic `json:"diagnostics"`
}
