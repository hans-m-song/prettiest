package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	formatting "prettiest/internal/format"
	"prettiest/internal/lsp/textdoc"
	"prettiest/internal/lsp/wire"
	"prettiest/internal/parse"
)

const (
	maxDocuments          = 64
	maxLiveSource         = 128 << 20
	maxRequests           = 32
	maxOutputFrames       = 64
	maxOutputBytes        = 128 << 20
	maxDiagnostics        = 256
	maxReusableText       = 16 << 20
	maxRetainedPythonText = 1 << 20
	maxCachedSource       = 32 << 20
	maxCachedNodes        = 250_000
)

type input struct {
	sequence uint64
	body     []byte
	err      error
}
type writeResult struct {
	size int
	err  error
}
type task struct {
	job            *job
	document       *textdoc.Document
	previous       *parse.Result
	previousNative *nativeSnapshot
	language       string
	validated      bool
	largeJSON      bool
}
type completion struct {
	task                 task
	result               *formatting.Result
	err                  error
	parsed               *parse.Result
	native               *nativeSnapshot
	rangeEdits           []textEdit
	rangeProblem         *protocolError
	publishedDiagnostics []parse.Diagnostic
	largeEdits           []textEdit
}
type reusableFormatting struct {
	uri         string
	generation  uint64
	edits       []textEdit
	retain      bool
	frontier    uint64
	frontierSet bool
}

type documentState struct {
	document         *textdoc.Document
	uri, language    string
	version          int
	generation       uint64
	desynced         bool
	analysis         *job
	parsed           *parse.Result
	parsedGeneration uint64
	native           *nativeSnapshot
}

type job struct {
	uri        string
	generation uint64
	id         json.RawMessage
	key        string
	ctx        context.Context
	cancel     context.CancelFunc
	done       bool
	selection  *textdoc.Range
}

type server struct {
	ctx                       context.Context
	log                       io.Writer
	stage                     int // 0: before initialize, 1: awaiting initialized, 2: running, 3: shutdown
	versionDiagnostics        bool
	documents                 map[string]*documentState
	requests                  map[string]*job
	queue                     []*job
	active                    *job
	reusable                  *reusableFormatting
	generation                uint64
	liveSource                int
	cachedSource, cachedNodes int
	cachedNativeWeight        int64
	incoming                  chan input
	readSequence              atomic.Uint64
	processed                 uint64
	output                    chan []byte
	written                   chan writeResult
	writerDone                chan struct{}
	outputBytes, outputFrames int
	tasks                     chan task
	completed                 chan completion
	navigation                navigationSession
}

// Formatting uses in-memory documents. Terraform navigation can also read
// configuration files under a workspace folder supplied by the client.
func Run(ctx context.Context, inputStream io.Reader, outputStream, logs io.Writer) int {
	if ctx == nil || inputStream == nil || outputStream == nil || logs == nil {
		return 1
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &server{
		ctx:        ctx,
		log:        logs,
		documents:  make(map[string]*documentState),
		requests:   make(map[string]*job),
		incoming:   make(chan input, 1),
		output:     make(chan []byte, maxOutputFrames),
		written:    make(chan writeResult, maxOutputFrames),
		writerDone: make(chan struct{}),
		// A successful hand-off transfers the snapshot lease to the receiver.
		tasks:     make(chan task),
		completed: make(chan completion),
	}
	go s.read(inputStream)
	go s.write(outputStream)
	go s.work()
	s.startNavigation()
	status := s.loop()
	for _, j := range s.requests {
		j.cancel()
	}
	if s.active != nil {
		s.active.cancel()
	}
	for _, d := range s.documents {
		if d.analysis != nil {
			d.analysis.cancel()
		}
		s.forgetNative(d)
	}
	// Exit/shutdown is ordered after preceding responses. Flush a bounded
	// queue, but never hang exit indefinitely on a client that stopped reading.
	close(s.output)
	select {
	case <-s.writerDone:
	case <-ctx.Done():
		status = 1
	case <-time.After(2 * time.Second):
		logf(logs, "LSP output flush timed out")
		status = 1
	}
	for {
		select {
		case result := <-s.written:
			if result.err != nil {
				status = 1
			}
		default:
			return status
		}
	}
}

// logf keeps advisory logging from obscuring protocol and output failures.
func logf(destination io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(destination, format+"\n", args...)
}

func (s *server) read(stream io.Reader) {
	r := wire.NewReader(stream)
	for {
		body, err := r.Read()
		n := s.readSequence.Add(1)
		select {
		case s.incoming <- input{n, body, err}:
		case <-s.ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

func (s *server) write(stream io.Writer) {
	defer close(s.writerDone)
	for frame := range s.output {
		err := wire.Write(stream, frame)
		select {
		case s.written <- writeResult{len(frame), err}:
		case <-s.ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

func (s *server) work() {
	for {
		select {
		case t := <-s.tasks:
			c := completion{task: t}
			native := nativeLanguage(t.language)
			if t.job.selection != nil {
				c.rangeEdits, c.rangeProblem = rangeEdits(t)
			} else if native != "" && len(t.document.Text()) <= maxNativeCacheSource {
				c.formatNative(native)
			} else if t.language == "python" {
				c.result, c.publishedDiagnostics, c.err = formatAndLintPython(t.job.ctx, t.document.Text())
			} else if t.largeJSON {
				c.result, c.parsed, c.largeEdits, c.err = formatLargeJSON(t.job.ctx, t.document, t.previous, len(t.job.id) == 0)
			} else {
				c.result, c.parsed, c.err = formatting.FormatSnapshot(t.job.ctx, t.language, t.document.Text(), t.previous)
			}
			t.previousNative.release()
			c.task.previousNative = nil
			// The worker owns c.native until the event loop receives c.
			select {
			case s.completed <- c:
			case <-s.ctx.Done():
				c.native.release()
				return
			}
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *server) loop() int {
	for {
		if err := s.dispatch(); err != nil {
			logf(s.log, "%v", err)
			return 1
		}
		select {
		case <-s.ctx.Done():
			logf(s.log, "%v", s.ctx.Err())
			return 1
		case incoming := <-s.incoming:
			stop, status, err := s.receive(incoming)
			if err != nil {
				logf(s.log, "%v", err)
				return 1
			}
			if stop {
				return status
			}
		case written := <-s.written:
			if err := s.ack(written); err != nil {
				logf(s.log, "%v", err)
				return 1
			}
		case <-s.navigation.refresh:
			s.navigation.refresh = nil
			s.navigation.refreshID++
			if err := s.send(map[string]any{"jsonrpc": "2.0", "id": fmt.Sprintf("lens-%d", s.navigation.refreshID), "method": "workspace/codeLens/refresh"}); err != nil {
				return 1
			}
		case result := <-s.navigation.results:
			if stop, status := s.consumeInputFrontier(); stop {
				return status
			}
			if err := s.finishNavigation(result); err != nil {
				logf(s.log, "%v", err)
				return 1
			}
		case result := <-s.completed:
			if stop, status := s.consumeInputFrontier(); stop {
				result.native.release()
				return status
			}
			if err := s.complete(result); err != nil {
				logf(s.log, "%v", err)
				return 1
			}
		}
	}
}

func (s *server) consumeInputFrontier() (bool, int) {
	// Only consume the input frontier already framed when the result
	// arrived. A continuously typing client cannot starve publication.
	frontier := s.readSequence.Load()
	for s.processed < frontier {
		select {
		case incoming := <-s.incoming:
			stop, status, err := s.receive(incoming)
			if err != nil {
				logf(s.log, "%v", err)
				return true, 1
			}
			if stop {
				return true, status
			}
		case written := <-s.written:
			if err := s.ack(written); err != nil {
				logf(s.log, "%v", err)
				return true, 1
			}
		case <-s.ctx.Done():
			return true, 1
		}
	}
	return false, 0
}

func (s *server) ack(result writeResult) error {
	s.outputBytes -= result.size
	s.outputFrames--
	return result.err
}

func (s *server) send(value any) error {
	// Acks waiting in the bounded channel release capacity before deciding
	// whether the client's output backlog exceeds the session budget.
	if err := s.drainWritten(); err != nil {
		return err
	}
	frame, err := wire.Encode(value)
	if err != nil {
		return err
	}
	if len(frame) > maxOutputBytes-s.outputBytes || s.outputFrames >= maxOutputFrames {
		return fmt.Errorf("LSP output queue exhausted")
	}
	select {
	case s.output <- frame:
		s.outputBytes += len(frame)
		s.outputFrames++
		return nil
	default:
		return fmt.Errorf("LSP output queue exhausted")
	}
}

func (s *server) drainWritten() error {
	for {
		select {
		case r := <-s.written:
			if err := s.ack(r); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

func (s *server) reply(id json.RawMessage, value any) error {
	return s.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": value})
}
func (s *server) failure(id json.RawMessage, code int, message string) error {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return s.send(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}})
}

func (s *server) publish(d *documentState, values []diagnostic) error {
	if values == nil {
		values = []diagnostic{}
	}
	p := publishParams{URI: d.uri, Diagnostics: values}
	if s.versionDiagnostics && !d.desynced {
		v := d.version
		p.Version = &v
	}
	return s.send(map[string]any{"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics", "params": p})
}
