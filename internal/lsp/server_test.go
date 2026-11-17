package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strconv"
	"testing"
	"time"

	formatting "prettiest/internal/format"
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/lsp/wire"
)

type protocolSession struct {
	input      *io.PipeWriter
	output     *wire.Reader
	outputPipe *io.PipeReader
	cancel     context.CancelFunc
	done       chan int
}

func startProtocolSession(t *testing.T) *protocolSession {
	t.Helper()
	inputReader, inputWriter := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	session := &protocolSession{
		input:      inputWriter,
		output:     wire.NewReader(outputReader),
		outputPipe: outputReader,
		cancel:     cancel,
		done:       make(chan int, 1),
	}
	go func() {
		status := Run(ctx, inputReader, outputWriter, io.Discard)
		_ = outputWriter.Close()
		session.done <- status
	}()
	t.Cleanup(func() {
		_ = inputWriter.Close()
		cancel()
		_ = outputReader.Close()
	})
	return session
}

func (session *protocolSession) send(t *testing.T, message any) {
	t.Helper()
	frame, err := wire.Encode(message)
	if err != nil {
		t.Fatalf("encode input message: %v", err)
	}
	if _, err := session.input.Write(frame); err != nil {
		t.Fatalf("write input message: %v", err)
	}
}

func (session *protocolSession) next(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	type readResult struct {
		body []byte
		err  error
	}
	result := make(chan readResult, 1)
	go func() {
		body, err := session.output.Read()
		result <- readResult{body: body, err: err}
	}()
	var body []byte
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("read output frame: %v", got.err)
		}
		body = got.body
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for output frame")
	}
	var message map[string]json.RawMessage
	if err := json.Unmarshal(body, &message); err != nil {
		t.Fatalf("decode output JSON %q: %v", body, err)
	}
	return message
}

func (session *protocolSession) response(t *testing.T, id string) (map[string]json.RawMessage, []map[string]json.RawMessage) {
	t.Helper()
	var seen []map[string]json.RawMessage
	for range 32 {
		message := session.next(t)
		seen = append(seen, message)
		if bytes.Equal(bytes.TrimSpace(message["id"]), []byte(id)) {
			return message, seen
		}
	}
	t.Fatalf("did not receive response id %s; saw %d messages", id, len(seen))
	return nil, seen
}

func (session *protocolSession) diagnostics(t *testing.T) publishParams {
	t.Helper()
	for range 32 {
		message := session.next(t)
		if string(message["method"]) != `"textDocument/publishDiagnostics"` {
			continue
		}
		var params publishParams
		if err := json.Unmarshal(message["params"], &params); err != nil {
			t.Fatalf("decode diagnostics params: %v", err)
		}
		return params
	}
	t.Fatal("did not receive diagnostics notification")
	return publishParams{}
}

func initializeSession(t *testing.T, session *protocolSession) {
	t.Helper()
	session.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"capabilities": map[string]any{
				"textDocument": map[string]any{
					"publishDiagnostics": map[string]any{"versionSupport": true},
				},
			},
		},
	})
	response, _ := session.response(t, "1")
	if len(response["error"]) != 0 {
		t.Fatalf("initialize returned error: %s", response["error"])
	}
	var result struct {
		Capabilities struct {
			PositionEncoding string `json:"positionEncoding"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(response["result"], &result); err != nil {
		t.Fatalf("decode initialize result: %v", err)
	}
	if result.Capabilities.PositionEncoding != "utf-16" {
		t.Fatalf("position encoding = %q, want utf-16", result.Capabilities.PositionEncoding)
	}
	session.send(t, map[string]any{"jsonrpc": "2.0", "method": "initialized"})
}

func openDocument(t *testing.T, session *protocolSession, uri, language string, version int, source string) {
	t.Helper()
	session.send(t, map[string]any{
		"jsonrpc": "2.0",
		"method":  "textDocument/didOpen",
		"params": map[string]any{
			"textDocument": map[string]any{
				"uri": uri, "languageId": language, "version": version, "text": source,
			},
		},
	})
}

func requestFormatting(t *testing.T, session *protocolSession, id int, uri string) (map[string]json.RawMessage, []map[string]json.RawMessage) {
	t.Helper()
	session.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  "textDocument/formatting",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": uri},
			"options":      map[string]any{"tabSize": 8, "insertSpaces": false},
		},
	})
	return session.response(t, strconv.Itoa(id))
}

func shutdownSession(t *testing.T, session *protocolSession) {
	t.Helper()
	session.send(t, map[string]any{"jsonrpc": "2.0", "id": 99, "method": "shutdown"})
	response, _ := session.response(t, "99")
	if string(response["result"]) != "null" || len(response["error"]) != 0 {
		t.Fatalf("shutdown response = %s", response["result"])
	}
	session.send(t, map[string]any{"jsonrpc": "2.0", "method": "exit"})
	_ = session.input.Close()
	select {
	case status := <-session.done:
		if status != 0 {
			t.Fatalf("Run status = %d after shutdown and exit, want 0", status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after exit")
	}
}

func TestRunFormatsUnsavedJSONWithSharedDefaultsAndReopens(t *testing.T) {
	session := startProtocolSession(t)
	initializeSession(t, session)

	uri := "untitled:shared.json"
	source := `{"a":1,"b":[2,3],"raw":"\\uD800"}`
	openDocument(t, session, uri, "json", 1, source)
	diagnostics := session.diagnostics(t)
	if diagnostics.URI != uri || diagnostics.Version == nil || *diagnostics.Version != 1 || len(diagnostics.Diagnostics) != 0 {
		t.Fatalf("open diagnostics = %+v, want empty diagnostics for version 1", diagnostics)
	}

	response, _ := requestFormatting(t, session, 2, uri)
	if len(response["error"]) != 0 {
		t.Fatalf("formatting returned error: %s", response["error"])
	}
	var edits []textEdit
	if err := json.Unmarshal(response["result"], &edits); err != nil {
		t.Fatalf("decode formatting result: %v", err)
	}
	if len(edits) != 1 {
		t.Fatalf("formatting returned %d edits, want one full-document edit", len(edits))
	}
	if got, want := edits[0].NewText, "{ \"a\": 1, \"b\": [2, 3], \"raw\": \"\\\\uD800\" }\n"; got != want {
		t.Fatalf("formatted text = %q, want fixed built-in output %q", got, want)
	}
	wantRange := textdoc.Range{Start: textdoc.Position{}, End: textdoc.Position{Line: 0, Character: len(source)}}
	if edits[0].Range != wantRange {
		t.Fatalf("format range = %+v, want full-document range %+v", edits[0].Range, wantRange)
	}

	session.send(t, map[string]any{
		"jsonrpc": "2.0", "method": "textDocument/didClose",
		"params": map[string]any{"textDocument": map[string]any{"uri": uri}},
	})
	closed := session.diagnostics(t)
	if closed.URI != uri || len(closed.Diagnostics) != 0 {
		t.Fatalf("close diagnostics = %+v, want cleared diagnostics", closed)
	}
	openDocument(t, session, uri, "json", 1, source)
	reopened := session.diagnostics(t)
	if reopened.Version == nil || *reopened.Version != 1 || len(reopened.Diagnostics) != 0 {
		t.Fatalf("reopened diagnostics = %+v, want version 1 and no diagnostics", reopened)
	}
	shutdownSession(t, session)
}

func TestRunMalformedJSONPublishesDiagnosticsAndReturnsNoEdits(t *testing.T) {
	session := startProtocolSession(t)
	initializeSession(t, session)
	uri := "untitled:invalid.json"
	openDocument(t, session, uri, "json", 1, `{"a":1`)
	diagnostics := session.diagnostics(t)
	if len(diagnostics.Diagnostics) == 0 || diagnostics.Version == nil || *diagnostics.Version != 1 {
		t.Fatalf("malformed document diagnostics = %+v, want diagnostics for version 1", diagnostics)
	}

	response, _ := requestFormatting(t, session, 2, uri)
	if len(response["error"]) != 0 {
		t.Fatalf("formatting malformed document returned error: %s", response["error"])
	}
	var edits []textEdit
	if err := json.Unmarshal(response["result"], &edits); err != nil {
		t.Fatalf("decode formatting result: %v", err)
	}
	if len(edits) != 0 {
		t.Fatalf("malformed document produced formatting edits: %+v", edits)
	}
	shutdownSession(t, session)
}

func TestRunQuarantinesInvalidChangeAndResynchronizesByFullReplacement(t *testing.T) {
	session := startProtocolSession(t)
	initializeSession(t, session)
	uri := "untitled:sync.json"
	openDocument(t, session, uri, "json", 1, `{"a":1}`)
	if diagnostics := session.diagnostics(t); len(diagnostics.Diagnostics) != 0 {
		t.Fatalf("initial diagnostics = %+v, want none", diagnostics.Diagnostics)
	}

	session.send(t, map[string]any{
		"jsonrpc": "2.0", "method": "textDocument/didChange",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": uri, "version": 2},
			"contentChanges": []any{map[string]any{
				"range": map[string]any{
					"start": map[string]any{"line": 4, "character": 0},
					"end":   map[string]any{"line": 4, "character": 1},
				},
				"text": "x",
			}},
		},
	})
	quarantined := session.diagnostics(t)
	if quarantined.URI != uri || len(quarantined.Diagnostics) != 0 || quarantined.Version != nil {
		t.Fatalf("quarantine notification = %+v, want cleared diagnostics without a synchronized version", quarantined)
	}
	denied, _ := requestFormatting(t, session, 2, uri)
	var remoteError struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(denied["error"], &remoteError); err != nil || remoteError.Code != requestFailed {
		t.Fatalf("format while quarantined error = %s, want code %d", denied["error"], requestFailed)
	}

	session.send(t, map[string]any{
		"jsonrpc": "2.0", "method": "textDocument/didChange",
		"params": map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": 3},
			"contentChanges": []any{map[string]any{"text": `{"a":1,"b":2}`}},
		},
	})
	resynchronized := session.diagnostics(t)
	if resynchronized.Version == nil || *resynchronized.Version != 3 || len(resynchronized.Diagnostics) != 0 {
		t.Fatalf("resynchronized diagnostics = %+v, want clean version 3", resynchronized)
	}
	response, _ := requestFormatting(t, session, 3, uri)
	var edits []textEdit
	if err := json.Unmarshal(response["result"], &edits); err != nil {
		t.Fatalf("decode formatting result: %v", err)
	}
	if len(edits) != 1 || edits[0].NewText != "{ \"a\": 1, \"b\": 2 }\n" {
		t.Fatalf("format after full replacement = %+v, want one formatted edit", edits)
	}
	shutdownSession(t, session)
}

func TestRunRejectsMalformedWireAndUnpairedProtocolSurrogate(t *testing.T) {
	t.Run("duplicate content length", func(t *testing.T) {
		frame := []byte("Content-Length: 2\r\nContent-Length: 2\r\n\r\n{}")
		status, output := runBytes(frame)
		if status != 1 || len(output) != 0 {
			t.Fatalf("Run returned status=%d output=%q, want fatal wire error without a protocol frame", status, output)
		}
	})

	t.Run("unpaired escaped surrogate", func(t *testing.T) {
		body := []byte(`{"jsonrpc":"2.0","id":1,"method":"example","params":{"text":"\uD800"}}`)
		status, output := runBytes(rawFrame(body))
		if status != 1 {
			t.Fatalf("Run status = %d, want 1 for malformed protocol string", status)
		}
		reader := wire.NewReader(bytes.NewReader(output))
		responseBody, err := reader.Read()
		if err != nil {
			t.Fatalf("read parse-error response: %v", err)
		}
		var response struct {
			Error struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(responseBody, &response); err != nil {
			t.Fatalf("decode parse-error response: %v", err)
		}
		if response.Error.Code != parseError {
			t.Fatalf("parse error code = %d, want %d", response.Error.Code, parseError)
		}
	})
}

func runBytes(input []byte) (int, []byte) {
	var output bytes.Buffer
	status := Run(context.Background(), bytes.NewReader(input), &output, io.Discard)
	return status, output.Bytes()
}

func rawFrame(body []byte) []byte {
	frame := []byte("Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n")
	return append(frame, body...)
}

func TestFormattingCancellationAndSupersessionCompleteOnce(t *testing.T) {
	t.Run("cancelled request returns one cancellation error", func(t *testing.T) {
		server, _ := newStateServer(t, `{"a":1}`)
		receiveStateMessage(t, server, formattingRequestMessage(7, "untitled:state.json"))
		if err := server.dispatch(); err != nil {
			t.Fatalf("dispatch returned error: %v", err)
		}
		task := <-server.tasks
		receiveStateMessage(t, server, map[string]any{
			"jsonrpc": "2.0", "method": "$/cancelRequest", "params": map[string]any{"id": 7},
		})
		if err := server.complete(completion{task: task, result: &formatting.Result{Text: "stale", Changed: true}}); err != nil {
			t.Fatalf("complete cancelled task returned error: %v", err)
		}

		messages := stateOutputMessages(t, server)
		if len(messages) != 1 {
			t.Fatalf("received %d messages, want one cancellation response", len(messages))
		}
		var response struct {
			ID    int `json:"id"`
			Error struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(messages[0], &response); err != nil {
			t.Fatalf("decode cancellation response: %v", err)
		}
		if response.ID != 7 || response.Error.Code != requestCancelled {
			t.Fatalf("cancellation response = %+v, want id 7 and code %d", response, requestCancelled)
		}
	})

	t.Run("changed snapshot returns empty edits and ignores old completion", func(t *testing.T) {
		server, _ := newStateServer(t, `{"a":1}`)
		receiveStateMessage(t, server, formattingRequestMessage(8, "untitled:state.json"))
		if err := server.dispatch(); err != nil {
			t.Fatalf("dispatch returned error: %v", err)
		}
		task := <-server.tasks
		receiveStateMessage(t, server, map[string]any{
			"jsonrpc": "2.0", "method": "textDocument/didChange",
			"params": map[string]any{
				"textDocument":   map[string]any{"uri": "untitled:state.json", "version": 2},
				"contentChanges": []any{map[string]any{"text": `{"b":2}`}},
			},
		})
		if err := server.complete(completion{task: task, result: &formatting.Result{Text: "stale edit", Changed: true}}); err != nil {
			t.Fatalf("complete superseded task returned error: %v", err)
		}

		messages := stateOutputMessages(t, server)
		if len(messages) != 1 {
			t.Fatalf("received %d messages, want one superseded response", len(messages))
		}
		var response struct {
			ID     int               `json:"id"`
			Result []json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(messages[0], &response); err != nil {
			t.Fatalf("decode superseded response: %v", err)
		}
		if response.ID != 8 || len(response.Result) != 0 {
			t.Fatalf("superseded response = %+v, want id 8 with an empty edit array", response)
		}
	})
}

func newStateServer(t *testing.T, source string) (*server, *documentState) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	const uri = "untitled:state.json"
	document, err := textdoc.New(ctx, uri, "json", source, 1)
	if err != nil {
		t.Fatalf("create test document: %v", err)
	}
	d := &documentState{document: document, uri: uri, language: "json", version: 1, generation: 1}
	state := &server{
		ctx:        ctx,
		log:        io.Discard,
		stage:      2,
		documents:  map[string]*documentState{uri: d},
		requests:   make(map[string]*job),
		output:     make(chan []byte, 16),
		written:    make(chan writeResult, 16),
		tasks:      make(chan task, 1),
		completed:  make(chan completion, 1),
		generation: 1,
	}
	return state, d
}

func formattingRequestMessage(id int, uri string) any {
	return map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "textDocument/formatting",
		"params": map[string]any{
			"textDocument": map[string]any{"uri": uri},
			"options":      map[string]any{"tabSize": 2, "insertSpaces": true},
		},
	}
}

func receiveStateMessage(t *testing.T, state *server, message any) {
	t.Helper()
	body, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal state message: %v", err)
	}
	stop, status, err := state.receive(input{body: body})
	if err != nil || stop || status != 0 {
		t.Fatalf("receive returned stop=%t status=%d err=%v", stop, status, err)
	}
}

func stateOutputMessages(t *testing.T, state *server) [][]byte {
	t.Helper()
	var messages [][]byte
	for {
		select {
		case frame := <-state.output:
			body, err := wire.NewReader(bytes.NewReader(frame)).Read()
			if err != nil {
				t.Fatalf("read queued protocol frame: %v", err)
			}
			messages = append(messages, body)
		default:
			return messages
		}
	}
}
