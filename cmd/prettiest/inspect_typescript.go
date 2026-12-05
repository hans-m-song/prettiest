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
	return indexNativeInspection(ctx, source, owner)
}
