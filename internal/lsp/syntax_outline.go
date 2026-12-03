package lsp

import (
	"context"
	"fmt"
	"sync/atomic"

	ts "github.com/odvcencio/gotreesitter"
)

func documentSyntaxTree(ctx context.Context, source string, grammar *ts.Language) (*ts.Tree, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > maxOutlineSourceBytes {
		return nil, fmt.Errorf("document source exceeds 4 MiB")
	}
	parser := ts.NewParser(grammar)
	parser.SetMemoryBudgetBytes(128 << 20)
	parser.SetParseWorkLimits(ts.ParseWorkLimits{IterationLimit: 16_000_000, StackDepthLimit: 4096, NodeLimit: 1_000_000})
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	defer stop()
	parser.SetCancellationFlag(&cancelled)
	tree, err := parser.ParseStrict([]byte(source))
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		if tree != nil {
			tree.Release()
		}
		return nil, err
	}
	if tree == nil || tree.RootNode() == nil {
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("parser returned no tree")
	}
	return tree, nil
}

const pruneOutlineBranch = -1

func syntaxOutline(ctx context.Context, source string, grammar *ts.Language, declaration func(*ts.Node, *ts.Language) (*ts.Node, int)) ([]outlineSymbol, error) {
	tree, err := documentSyntaxTree(ctx, source, grammar)
	if err != nil {
		return nil, err
	}
	defer tree.Release()
	visited, count := 0, 0
	var walk func(*ts.Node, *[]outlineSymbol, int) error
	walk = func(node *ts.Node, output *[]outlineSymbol, depth int) error {
		if depth > 512 || visited >= 1_000_000 {
			return fmt.Errorf("outline exceeds syntax traversal limit")
		}
		visited++
		if visited%128 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		name, kind := declaration(node, grammar)
		if kind == pruneOutlineBranch {
			return nil
		}
		if name != nil && !name.HasErrorOrMissing() && name.EndByte() > name.StartByte() && int(name.EndByte()) <= len(source) {
			count++
			if count > 16384 {
				return fmt.Errorf("outline exceeds 16384 symbols")
			}
			selection := outlineSpan{int(name.StartByte()), int(name.EndByte())}
			*output = append(*output, outlineSymbol{Name: source[selection.Start:selection.End], Kind: kind, Range: outlineSpan{int(node.StartByte()), int(node.EndByte())}, Selection: selection})
			output = &(*output)[len(*output)-1].Children
		}
		for i := 0; i < node.ChildCount(); i++ {
			if child := node.Child(i); child != nil && child.IsNamed() {
				if err := walk(child, output, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var symbols []outlineSymbol
	if err := walk(tree.RootNode(), &symbols, 0); err != nil {
		return nil, err
	}
	return symbols, ctx.Err()
}
