// Package typescript provides an immutable-snapshot wrapper around the pinned
// GoTreeSitter TypeScript parser and its incremental reparse API.
package typescript

import (
	"bytes"
	"context"
	"fmt"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	grammar "github.com/odvcencio/gotreesitter/grammars/typescript"
)

const (
	maxSourceBytes   = 64 << 20
	parseMemoryBytes = 512 << 20
)

// Snapshot owns one parsed source version. Do not read its tree concurrently
// with Reparse, because GoTreeSitter's Tree.Copy folds internal edit metadata.
// Release must not overlap reads or another Release.
type Snapshot struct {
	source []byte
	tree   *gotreesitter.Tree
}

// Reuse reports whether the parser selected its old-tree route and the number
// of compact subtrees reused, when that runtime path exposes counts.
type Reuse struct {
	OldTreeRoute bool
	Subtrees     uint64
	Bytes        uint64
	Fallback     string
}

// Parse creates a TypeScript snapshot using strict parser completion checks.
func Parse(ctx context.Context, source []byte) (*Snapshot, error) {
	if ctx == nil {
		return nil, fmt.Errorf("TypeScript parse requires a context")
	}
	if len(source) > maxSourceBytes {
		return nil, fmt.Errorf("TypeScript source exceeds the 64 MiB limit")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return parse(ctx, bytes.Clone(source), nil)
}

// Reparse applies the minimal single replacement between snapshots and source.
// It edits a tree copy so the previous snapshot remains readable and reusable.
func Reparse(ctx context.Context, previous *Snapshot, source []byte) (*Snapshot, Reuse, error) {
	if ctx == nil {
		return nil, Reuse{}, fmt.Errorf("TypeScript parse requires a context")
	}
	if len(source) > maxSourceBytes {
		return nil, Reuse{}, fmt.Errorf("TypeScript source exceeds the 64 MiB limit")
	}
	if err := ctx.Err(); err != nil {
		return nil, Reuse{}, err
	}
	owned := bytes.Clone(source)
	var oldTree *gotreesitter.Tree
	if previous != nil && previous.tree != nil {
		oldTree = previous.tree.Copy()
		if !bytes.Equal(previous.source, owned) {
			computed := replacementEdit(previous.source, owned)
			oldTree.Edit(computed)
		}
	}
	if previous == nil || previous.tree == nil {
		snapshot, err := parse(ctx, owned, nil)
		return snapshot, Reuse{Fallback: "no previous snapshot"}, err
	}
	snapshot, err := parse(ctx, owned, oldTree)
	if err != nil {
		oldTree.Release()
		return nil, Reuse{}, err
	}
	if snapshot.tree != oldTree {
		oldTree.Release()
	}
	runtime := snapshot.tree.ParseRuntime()
	return snapshot, Reuse{
		OldTreeRoute: runtime.IncrementalOldTreeReuseRoute || runtime.CompactIncrementalReuseRoute,
		Subtrees:     runtime.CompactIncrementalReusedSubtrees,
		Bytes:        runtime.CompactIncrementalReusedBytes,
		Fallback:     runtime.CompactIncrementalFallbackReason,
	}, nil
}

func parse(ctx context.Context, source []byte, oldTree *gotreesitter.Tree) (*Snapshot, error) {
	if ctx == nil {
		return nil, fmt.Errorf("TypeScript parse requires a context")
	}
	if len(source) > maxSourceBytes {
		return nil, fmt.Errorf("TypeScript source exceeds the 64 MiB limit")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parser := gotreesitter.NewParser(grammar.Language())
	parser.SetMemoryBudgetBytes(parseMemoryBytes)
	parser.SetParseWorkLimits(gotreesitter.ParseWorkLimits{IterationLimit: 32_000_000, StackDepthLimit: 4096, NodeLimit: 4_000_000})
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	parser.SetCancellationFlag(&cancelled)
	var tree *gotreesitter.Tree
	var err error
	if oldTree == nil {
		tree, err = parser.ParseStrict(source)
	} else {
		tree, err = parser.ParseIncrementalStrict(source, oldTree)
	}
	stop()
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	if err != nil {
		if tree != nil && tree != oldTree {
			tree.Release()
		}
		return nil, fmt.Errorf("parse TypeScript: %w", err)
	}
	if tree == nil || tree.RootNode() == nil {
		if tree != nil && tree != oldTree {
			tree.Release()
		}
		return nil, fmt.Errorf("TypeScript parser returned no syntax tree")
	}
	return &Snapshot{source: source, tree: tree}, nil
}

// Tree returns the snapshot's tree for read-only inspection.
func (s *Snapshot) Tree() *gotreesitter.Tree {
	if s == nil {
		return nil
	}
	return s.tree
}

// Release releases tree storage owned by the snapshot.
func (s *Snapshot) Release() {
	if s == nil || s.tree == nil {
		return
	}
	s.tree.Release()
	s.tree = nil
	s.source = nil
}

func replacementEdit(oldSource, newSource []byte) gotreesitter.InputEdit {
	prefix := 0
	for prefix < len(oldSource) && prefix < len(newSource) && oldSource[prefix] == newSource[prefix] {
		prefix++
	}
	for prefix > 0 && ((prefix < len(oldSource) && isContinuation(oldSource[prefix])) || (prefix < len(newSource) && isContinuation(newSource[prefix]))) {
		prefix--
	}
	suffix := 0
	for suffix < len(oldSource)-prefix && suffix < len(newSource)-prefix && oldSource[len(oldSource)-1-suffix] == newSource[len(newSource)-1-suffix] {
		suffix++
	}
	oldEnd := len(oldSource) - suffix
	newEnd := len(newSource) - suffix
	for suffix > 0 && ((oldEnd < len(oldSource) && isContinuation(oldSource[oldEnd])) || (newEnd < len(newSource) && isContinuation(newSource[newEnd]))) {
		suffix--
		oldEnd++
		newEnd++
	}
	return gotreesitter.InputEdit{
		StartByte: uint32(prefix), OldEndByte: uint32(oldEnd), NewEndByte: uint32(newEnd),
		StartPoint: bytePoint(oldSource, prefix), OldEndPoint: bytePoint(oldSource, oldEnd), NewEndPoint: bytePoint(newSource, newEnd),
	}
}

func isContinuation(value byte) bool { return value&0xc0 == 0x80 }

func bytePoint(source []byte, offset int) gotreesitter.Point {
	point := gotreesitter.Point{}
	for _, value := range source[:offset] {
		if value == '\n' {
			point.Row++
			point.Column = 0
		} else {
			point.Column++
		}
	}
	return point
}
