// Package nativesyntax owns snapshots from the pinned GoTreeSitter grammars.
package nativesyntax

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	cssgrammar "github.com/odvcencio/gotreesitter/grammars/css"
	gogrammar "github.com/odvcencio/gotreesitter/grammars/go"
	pythongrammar "github.com/odvcencio/gotreesitter/grammars/python"
	swiftgrammar "github.com/odvcencio/gotreesitter/grammars/swift"
	tsgrammar "github.com/odvcencio/gotreesitter/grammars/typescript"
)

const (
	maxSourceBytes   = 64 << 20
	parseMemoryBytes = 512 << 20
)

// Language identifies a pinned grammar independently of the filename.
type Language string

const (
	CSS        Language = "css"
	Go         Language = "go"
	Python     Language = "python"
	Swift      Language = "swift"
	TypeScript Language = "typescript"
)

func (l Language) String() string {
	switch l {
	case CSS:
		return "CSS"
	case Go:
		return "Go"
	case Python:
		return "Python"
	case Swift:
		return "Swift"
	case TypeScript:
		return "TypeScript"
	default:
		return string(l)
	}
}

func (l Language) grammar() *gotreesitter.Language {
	switch l {
	case CSS:
		return cssgrammar.Language()
	case Go:
		return gogrammar.Language()
	case Python:
		return pythongrammar.Language()
	case Swift:
		return swiftgrammar.Language()
	case TypeScript:
		return tsgrammar.Language()
	default:
		return nil
	}
}

type parsePolicy struct {
	language   Language
	workLimits bool
}

func defaultPolicy(language Language) parsePolicy {
	return parsePolicy{
		language:   language,
		workLimits: language == Python || language == Swift || language == TypeScript,
	}
}

// Snapshot owns one parsed source version. Do not overlap use of a snapshot
// with its Release. Tree reads must also be serialized with Reparse on any
// snapshot sharing the same tree. GoTreeSitter's Tree.Copy can fold internal
// edit metadata without changing the public shape.
type Snapshot struct {
	policy parsePolicy
	tree   *gotreesitter.Tree
	treeMu *sync.Mutex // Serializes copy, retain and release of shared native handles.
}

// Reuse reports the old-tree route and compact-path reuse counters. The
// counters are available only when the compact path runs.
type Reuse struct {
	OldTreeRoute bool
	Subtrees     uint64
	Bytes        uint64
	Fallback     string
}

// Parse creates a snapshot using strict parser completion checks.
func Parse(ctx context.Context, language Language, source []byte) (*Snapshot, error) {
	if err := validateRequest(ctx, language, source); err != nil {
		return nil, err
	}
	return parse(ctx, defaultPolicy(language), bytes.Clone(source), nil)
}

// Reparse retains unchanged syntax or attempts an edit on a private copy of
// the previous tree. The returned snapshot has its own release handle.
func Reparse(ctx context.Context, language Language, previous *Snapshot, source []byte) (*Snapshot, Reuse, error) {
	return reparseSnapshot(ctx, defaultPolicy(language), previous, source, false)
}

// ReparseInspection preserves the CLI's work limits, including the upstream
// default logical limits used to inspect Go and Swift.
func ReparseInspection(ctx context.Context, language Language, previous *Snapshot, source []byte) (*Snapshot, Reuse, error) {
	policy := defaultPolicy(language)
	if language == Swift {
		policy.workLimits = false
	}
	return reparseSnapshot(ctx, policy, previous, source, language == TypeScript)
}

func reparseSnapshot(ctx context.Context, policy parsePolicy, previous *Snapshot, source []byte, tryCappedReuse bool) (*Snapshot, Reuse, error) {
	if err := validateRequest(ctx, policy.language, source); err != nil {
		return nil, Reuse{}, err
	}
	var fallback string
	switch {
	case previous == nil || previous.tree == nil:
		fallback = "no previous snapshot"
	case previous.policy != policy:
		fallback = "previous snapshot uses a different parser configuration"
	case bytes.Equal(previous.Source(), source):
		return retainSnapshot(ctx, previous)
	case policy.workLimits && !tryCappedReuse:
		// Explicit bounds disable ordinary changed-tree reuse in the pinned
		// runtime. Inspection keeps the existing TypeScript attempt observable.
		fallback = "configured work limits require a fresh parse"
	case previous.tree.RootNode().HasErrorOrMissing():
		fallback = "previous snapshot contains recovery syntax"
	default:
		snapshot, reuse, err := reparseChanged(ctx, previous, bytes.Clone(source))
		if err != nil {
			if ctx.Err() != nil {
				return nil, Reuse{}, err
			}
			fallback = "incremental parse did not complete"
		} else if snapshot.tree.RootNode().HasErrorOrMissing() {
			snapshot.Release()
			fallback = "incremental parse contains recovery syntax"
		} else {
			if err := ctx.Err(); err != nil {
				snapshot.Release()
				return nil, Reuse{}, err
			}
			return snapshot, reuse, nil
		}
	}

	snapshot, err := parse(ctx, policy, bytes.Clone(source), nil)
	return snapshot, Reuse{Fallback: fallback}, err
}

func retainSnapshot(ctx context.Context, previous *Snapshot) (*Snapshot, Reuse, error) {
	previous.treeMu.Lock()
	defer previous.treeMu.Unlock()
	// The unchanged strict path returns the same tree with a new caller
	// handle. Use the previous immutable source bytes for that path.
	snapshot, err := parse(ctx, previous.policy, previous.Source(), previous.tree)
	if err != nil {
		return nil, Reuse{}, err
	}
	if snapshot.tree == previous.tree {
		snapshot.treeMu = previous.treeMu
		return snapshot, Reuse{OldTreeRoute: true, Fallback: "unchanged source"}, nil
	}
	return snapshot, Reuse{Fallback: "runtime selected a fresh parse"}, nil
}

func reparseChanged(ctx context.Context, previous *Snapshot, source []byte) (*Snapshot, Reuse, error) {
	edit, err := replacementEdit(ctx, previous.Source(), source)
	if err != nil {
		return nil, Reuse{}, err
	}
	previous.treeMu.Lock()
	if err := ctx.Err(); err != nil {
		previous.treeMu.Unlock()
		return nil, Reuse{}, err
	}
	oldTree := previous.tree.Copy()
	previous.treeMu.Unlock()
	defer oldTree.Release()
	if err := ctx.Err(); err != nil {
		return nil, Reuse{}, err
	}
	oldTree.Edit(edit)
	snapshot, err := parse(ctx, previous.policy, source, oldTree)
	if err != nil {
		return nil, Reuse{}, err
	}

	runtime := snapshot.tree.ParseRuntime()
	// The token-invariant fast path retains the root without setting either
	// of the general old-tree route flags.
	reuse := Reuse{
		OldTreeRoute: runtime.IncrementalOldTreeReuseRoute || runtime.CompactIncrementalReuseRoute ||
			snapshot.tree.RootNode() == oldTree.RootNode(),
		Subtrees: runtime.CompactIncrementalReusedSubtrees,
		Bytes:    runtime.CompactIncrementalReusedBytes,
		Fallback: runtime.CompactIncrementalFallbackReason,
	}
	if !reuse.OldTreeRoute && reuse.Fallback == "" {
		reuse.Fallback = "runtime selected a fresh parse"
	}
	return snapshot, reuse, nil
}

func validateRequest(ctx context.Context, language Language, source []byte) error {
	if ctx == nil {
		return fmt.Errorf("%s parse requires a context", language)
	}
	if len(source) > maxSourceBytes {
		return fmt.Errorf("%s source exceeds the 64 MiB limit", language)
	}
	return ctx.Err()
}

func parse(ctx context.Context, policy parsePolicy, source []byte, oldTree *gotreesitter.Tree) (*Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	grammar := policy.language.grammar()
	if grammar == nil {
		return nil, fmt.Errorf("unsupported syntax language %q", string(policy.language))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parser := gotreesitter.NewParser(grammar)
	parser.SetMemoryBudgetBytes(parseMemoryBytes)
	if policy.workLimits {
		parser.SetParseWorkLimits(gotreesitter.ParseWorkLimits{
			IterationLimit: 32_000_000, StackDepthLimit: 4_096, NodeLimit: 4_000_000,
		})
	}
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	defer stop()
	parser.SetCancellationFlag(&cancelled)
	var tree *gotreesitter.Tree
	var err error
	if oldTree == nil {
		tree, err = parser.ParseStrict(source)
	} else {
		tree, err = parser.ParseIncrementalStrict(source, oldTree)
	}
	if err == nil {
		switch {
		case tree == nil || tree.RootNode() == nil:
			err = fmt.Errorf("parser returned no syntax tree")
		case !bytes.Equal(tree.Source(), source):
			err = fmt.Errorf("parser returned a tree for different source")
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	if err != nil {
		// Every returned tree adds a handle, including an unchanged old tree.
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("parse %s: %w", policy.language, err)
	}
	return &Snapshot{policy: policy, tree: tree, treeMu: &sync.Mutex{}}, nil
}

// Source returns the immutable bytes owned by the snapshot.
func (s *Snapshot) Source() []byte { return s.Tree().Source() }

// Tree returns a tree for read-only access while the snapshot is live.
func (s *Snapshot) Tree() *gotreesitter.Tree {
	if s == nil {
		return nil
	}
	return s.tree
}

// Release relinquishes this snapshot's tree handle.
func (s *Snapshot) Release() {
	if s == nil || s.tree == nil {
		return
	}
	s.treeMu.Lock()
	s.tree.Release()
	s.treeMu.Unlock()
	s.tree = nil
}
