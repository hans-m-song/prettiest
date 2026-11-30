package main

import (
	"context"

	"prettiest/internal/parse"
	"prettiest/internal/typescript"
)

func inspectTypeScript(ctx context.Context, source string) (*nativeInspectionTree, []parse.Diagnostic, error) {
	owner, err := typescript.Parse(ctx, []byte(source))
	if err != nil {
		return nil, nil, err
	}
	tree := &nativeInspectionTree{source: source, parsed: owner.Tree(), language: owner.Tree().Language(), release: owner.Release}
	diagnostics, err := tree.index(ctx)
	if err != nil {
		owner.Release()
		return nil, nil, err
	}
	return tree, diagnostics, nil
}

func inspectTypeScriptReparse(ctx context.Context, source string, previous *typescript.Snapshot) (*nativeInspectionTree, []parse.Diagnostic, *typescript.Reuse, error) {
	owner, reuse, err := typescript.Reparse(ctx, previous, []byte(source))
	if err != nil {
		return nil, nil, nil, err
	}
	tree := &nativeInspectionTree{source: source, parsed: owner.Tree(), language: owner.Tree().Language(), release: owner.Release}
	diagnostics, err := tree.index(ctx)
	if err != nil {
		owner.Release()
		return nil, nil, nil, err
	}
	return tree, diagnostics, &reuse, nil
}
