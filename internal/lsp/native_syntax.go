package lsp

import (
	"context"
	"sync/atomic"

	formatting "prettiest/internal/format"
	"prettiest/internal/nativesyntax"
	"prettiest/internal/parse"
	"prettiest/internal/python"
)

const (
	maxNativeCacheSource = 1 << 20
	maxNativeTreeWeight  = 8 << 20
	maxNativeCacheWeight = 32 << 20
)

// nativeSnapshot holds a cache reference and, when dispatched, a worker lease.
// The single formatting worker accesses the tree. Eviction marks the cache
// reference obsolete immediately and releases storage after any worker lease.
type nativeSnapshot struct {
	snapshot   *nativesyntax.Snapshot
	generation uint64
	weight     int64
	refs       atomic.Int32
}

func (s *nativeSnapshot) retain() *nativeSnapshot {
	if s != nil {
		s.refs.Add(1)
	}
	return s
}

func (s *nativeSnapshot) release() {
	if s != nil && s.refs.Add(-1) == 0 {
		s.snapshot.Release()
	}
}

func (t task) nativeInput() (*nativesyntax.Snapshot, bool) {
	if t.previousNative == nil {
		return nil, false
	}
	snapshot := t.previousNative.snapshot
	current := t.previousNative.generation == t.job.generation || string(snapshot.Source()) == t.document.Text()
	return snapshot, current
}

func nativeLanguage(language string) nativesyntax.Language {
	switch language {
	case "css":
		return nativesyntax.CSS
	case "typescript":
		return nativesyntax.TypeScript
	case "swift":
		return nativesyntax.Swift
	case "python":
		return nativesyntax.Python
	default:
		return ""
	}
}

func (c *completion) formatNative(language nativesyntax.Language) {
	t := c.task
	ctx, source := t.job.ctx, t.document.Text()
	document, current := t.nativeInput()
	var reuse nativesyntax.Reuse
	if !current {
		document, reuse, c.err = nativesyntax.Reparse(ctx, language, document, []byte(source))
		if c.err != nil {
			return
		}
		// The completion takes ownership only when the tree qualifies for caching.
		defer func() {
			if c.native == nil {
				document.Release()
			}
		}()
	}
	switch language {
	case nativesyntax.CSS:
		c.result, c.err = formatting.FormatCSSTree(ctx, source, document.Tree())
	case nativesyntax.TypeScript:
		c.result, c.err = formatting.FormatTypeScriptTree(ctx, source, document.Tree())
	case nativesyntax.Swift:
		c.result, c.err = formatting.FormatSwiftTree(ctx, source, document.Tree())
	case nativesyntax.Python:
		var pythonDocument *python.Document
		pythonDocument, c.err = python.DocumentFromSnapshot(ctx, document)
		if c.err != nil {
			return
		}
		defer pythonDocument.Release()
		c.result, c.publishedDiagnostics, c.err = formatAndLintPythonDocument(ctx, source, pythonDocument)
	}
	if c.err == nil {
		c.err = ctx.Err()
	}
	if c.err != nil || c.result == nil || len(c.result.Diagnostics) != 0 || document.Tree().RootNode().HasErrorOrMissing() {
		return
	}
	if current {
		// An unchanged version can use the same cache lease. Avoid creating
		// separate handles to a tree whose release would have to be serialized.
		c.native = t.previousNative.retain()
		return
	}
	// Budget estimated weight. An edited tree can retain backing from the old
	// copy without recording it in the new arena telemetry.
	weight := int64(len(source)) + document.Tree().ParseRuntime().ArenaBytesAllocated
	if t.previousNative != nil && reuse.OldTreeRoute {
		weight += t.previousNative.weight
	}
	weight = max(int64(1<<20), weight)
	if weight <= maxNativeTreeWeight {
		c.native = &nativeSnapshot{snapshot: document, generation: t.job.generation, weight: weight}
		c.native.refs.Store(1)
	}
}

func (s *server) forgetNative(d *documentState) {
	if d.native != nil {
		s.cachedNativeWeight -= d.native.weight
		d.native.release()
		d.native = nil
	}
}

func (s *server) rememberNative(d *documentState, snapshot *nativeSnapshot) {
	if snapshot != nil && snapshot == d.native {
		d.native.generation = d.generation
		return
	}
	s.forgetNative(d)
	if snapshot != nil && snapshot.weight <= maxNativeCacheWeight-s.cachedNativeWeight {
		d.native = snapshot.retain()
		s.cachedNativeWeight += d.native.weight
	}
}

func formatAndLintPython(ctx context.Context, source string) (*formatting.Result, []parse.Diagnostic, error) {
	doc, err := python.Parse(ctx, []byte(source))
	if err != nil {
		return nil, nil, err
	}
	defer doc.Release()
	return formatAndLintPythonDocument(ctx, source, doc)
}

func formatAndLintPythonDocument(ctx context.Context, source string, doc *python.Document) (*formatting.Result, []parse.Diagnostic, error) {
	result, err := formatting.FormatPythonDocument(ctx, source, doc)
	if err != nil {
		return nil, nil, err
	}
	diagnostics, err := python.LintDocument(ctx, doc)
	return result, diagnostics, err
}
