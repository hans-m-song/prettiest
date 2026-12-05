// Package typescript provides TypeScript snapshots from the pinned grammar.
package typescript

import (
	"context"

	"prettiest/internal/nativesyntax"
)

type Snapshot = nativesyntax.Snapshot
type Reuse = nativesyntax.Reuse

// Parse creates a TypeScript snapshot using strict parser completion checks.
func Parse(ctx context.Context, source []byte) (*Snapshot, error) {
	return nativesyntax.Parse(ctx, nativesyntax.TypeScript, source)
}

// Reparse retains unchanged syntax or reparses the current TypeScript source.
func Reparse(ctx context.Context, previous *Snapshot, source []byte) (*Snapshot, Reuse, error) {
	return nativesyntax.Reparse(ctx, nativesyntax.TypeScript, previous, source)
}
