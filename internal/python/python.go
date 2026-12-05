// Package python exposes the pinned GoTreeSitter Python parser to formatting
// and linting. It reports parser recovery without converting recovery nodes
// into edits. Syntax checks add a few structural guards for grammar-accepted
// invalid suites and exception handlers; they are not a CPython compiler.
package python

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	pythonGrammar "github.com/odvcencio/gotreesitter/grammars/python"

	"prettiest/internal/nativesyntax"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

const (
	// MaxSourceBytes bounds one Python parse to the source limit used by the CLI.
	MaxSourceBytes = 64 << 20

	// These fixed parser limits fail closed through ParseStrict.
	pythonParseMemoryBytes = 512 << 20
	pythonParseIterations  = 32_000_000
	pythonParseStackDepth  = 4_096
	pythonParseNodes       = 4_000_000
	// Keep one diagnostic beyond the CLI's 4096-result cap so it marks output incomplete.
	maxDiagnostics = 4_097
)

// Document exposes a Python tree and its source bytes. Parse transfers ownership
// to the document. DocumentFromSnapshot borrows the tree from its caller.
type Document struct {
	Source      []byte
	Language    *gotreesitter.Language
	Tree        *gotreesitter.Tree
	Diagnostics []parse.Diagnostic

	hasErrors bool
	borrowed  bool
}

// HasErrors reports whether parsing found syntax errors or a structurally
// invalid suite/exception handler. It does not imply that CPython would reject
// every error-free tree.
func (d *Document) HasErrors() bool { return d != nil && d.hasErrors }

// Release releases the GoTreeSitter tree. The document must not be used for
// further tree operations after this call.
func (d *Document) Release() {
	if d == nil || d.Tree == nil {
		return
	}
	if !d.borrowed {
		d.Tree.Release()
	}
	d.Tree = nil
}

// Parse parses a Python source snapshot using the pinned GoTreeSitter Python
// grammar. It returns parser diagnostics for inspectable recovery trees and an
// error only when parsing cannot complete, the context is cancelled, or a
// deterministic source/work/memory bound is reached. The source bytes remain
// caller-owned and must not be changed while the document is in use.
func Parse(ctx context.Context, source []byte) (*Document, error) {
	if ctx == nil {
		return nil, fmt.Errorf("parse Python requires a context")
	}
	if len(source) > MaxSourceBytes {
		return nil, fmt.Errorf("input exceeds the 64 MiB Python source limit")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	language := pythonGrammar.Language()
	parser := gotreesitter.NewParser(language)
	parser.SetMemoryBudgetBytes(pythonParseMemoryBytes)
	parser.SetParseWorkLimits(gotreesitter.ParseWorkLimits{
		IterationLimit:  pythonParseIterations,
		StackDepthLimit: pythonParseStackDepth,
		NodeLimit:       pythonParseNodes,
	})
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	parser.SetCancellationFlag(&cancelled)
	tree, err := parser.ParseStrict(source)
	stop()
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	if err != nil {
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("parse Python: %w", err)
	}
	if tree == nil || tree.RootNode() == nil {
		if tree != nil {
			tree.Release()
		}
		return nil, fmt.Errorf("parser did not produce a Python syntax tree")
	}

	document, err := documentFromTree(ctx, source, tree, language)
	if err != nil {
		tree.Release()
	}
	return document, err
}

// DocumentFromSnapshot computes current diagnostics for a Python snapshot.
// The owner must keep the snapshot alive until all uses of the document end.
func DocumentFromSnapshot(ctx context.Context, snapshot *nativesyntax.Snapshot) (*Document, error) {
	if snapshot == nil || snapshot.Tree() == nil || snapshot.Tree().Language() != pythonGrammar.Language() {
		return nil, fmt.Errorf("collecting Python diagnostics requires a live Python snapshot")
	}
	document, err := documentFromTree(ctx, snapshot.Source(), snapshot.Tree(), pythonGrammar.Language())
	if err == nil {
		document.borrowed = true
	}
	return document, err
}

func documentFromTree(ctx context.Context, source []byte, tree *gotreesitter.Tree, language *gotreesitter.Language) (*Document, error) {
	diagnostics, err := syntaxDiagnostics(ctx, tree.RootNode(), language)
	if err != nil {
		return nil, err
	}
	return &Document{
		Source:      source,
		Language:    language,
		Tree:        tree,
		Diagnostics: diagnostics,
		hasErrors:   len(diagnostics) > 0,
	}, nil
}

type syntaxVisit struct {
	node       *gotreesitter.Node
	underError bool
}

func syntaxDiagnostics(ctx context.Context, root *gotreesitter.Node, language *gotreesitter.Language) ([]parse.Diagnostic, error) {
	diagnostics := make([]parse.Diagnostic, 0)
	stack := []syntaxVisit{{node: root}}
	for visited := 0; len(stack) > 0; visited++ {
		if visited&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		node := current.node
		if node == nil {
			continue
		}
		underError := current.underError || node.IsError()
		if !current.underError {
			switch {
			case node.IsMissing():
				diagnostics = appendBounded(diagnostics, syntaxDiagnostic(node, "missing-syntax", "missing "+node.Type(language)))
			case node.IsError():
				diagnostics = appendBounded(diagnostics, syntaxDiagnostic(node, "syntax-error", "unrecognized syntax"))
			case node.Type(language) == "try_statement":
				if issue, message := trySyntaxIssue(node, language); issue != nil {
					diagnostics = appendBounded(diagnostics, syntaxDiagnostic(issue, "syntax-error", message))
				}
			case node.Type(language) == "except_clause":
				if star := exceptStarMarkerWithoutType(node, language); star != nil {
					diagnostics = appendBounded(diagnostics, syntaxDiagnostic(star, "missing-syntax", "expected an exception type after 'except*'"))
				}
			case node.Type(language) == "block" && node.StartByte() == node.EndByte():
				// The pinned grammar represents an omitted required suite as an
				// empty block, without an ERROR or MISSING node.
				diagnostics = appendBounded(diagnostics, syntaxDiagnostic(node, "missing-syntax", "expected an indented block"))
			}
		}
		for i := node.ChildCount() - 1; i >= 0; i-- {
			stack = append(stack, syntaxVisit{node: node.Child(i), underError: underError})
		}
	}
	if len(diagnostics) == 0 && root.HasErrorOrMissing() {
		diagnostics = append(diagnostics, syntaxDiagnostic(root, "syntax-error", "unrecognized syntax"))
	}
	sortDiagnostics(diagnostics)
	return diagnostics, ctx.Err()
}

func exceptStarMarkerWithoutType(node *gotreesitter.Node, language *gotreesitter.Language) *gotreesitter.Node {
	if node == nil || node.ChildByFieldName("value", language) != nil {
		return nil
	}
	return exceptStarToken(node, language)
}

func exceptStarToken(node *gotreesitter.Node, language *gotreesitter.Language) *gotreesitter.Node {
	if node == nil {
		return nil
	}
	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil && child.Type(language) == "*" {
			return child
		}
	}
	return nil
}

func trySyntaxIssue(node *gotreesitter.Node, language *gotreesitter.Language) (*gotreesitter.Node, string) {
	var starClause, ordinaryClause, bareClause, previousBare *gotreesitter.Node
	for i := 0; i < node.ChildCount(); i++ {
		clause := node.Child(i)
		if clause == nil || clause.Type(language) != "except_clause" {
			continue
		}
		if previousBare != nil && bareClause == nil {
			bareClause = previousBare
		}
		if exceptStarToken(clause, language) != nil {
			if starClause == nil {
				starClause = clause
			}
			previousBare = nil
			continue
		}
		if ordinaryClause == nil {
			ordinaryClause = clause
		}
		if clause.ChildByFieldName("value", language) == nil {
			previousBare = clause
		} else {
			previousBare = nil
		}
	}
	if starClause != nil && ordinaryClause != nil {
		return exceptKeyword(starClause, language), "cannot mix 'except' and 'except*' in one try statement"
	}
	if bareClause != nil {
		return exceptKeyword(bareClause, language), "a bare 'except' must be last"
	}
	return nil, ""
}

func exceptKeyword(clause *gotreesitter.Node, language *gotreesitter.Language) *gotreesitter.Node {
	for i := 0; i < clause.ChildCount(); i++ {
		child := clause.Child(i)
		if child != nil && child.Type(language) == "except" {
			return child
		}
	}
	return clause
}

func syntaxDiagnostic(node *gotreesitter.Node, code, message string) parse.Diagnostic {
	start := node.StartPoint()
	end := node.EndPoint()
	return parse.Diagnostic{
		Code: code, Message: message, StartByte: int(node.StartByte()), EndByte: int(node.EndByte()),
		StartPoint: syntax.Point{Row: int(start.Row), Column: int(start.Column)},
		EndPoint:   syntax.Point{Row: int(end.Row), Column: int(end.Column)},
	}
}

func appendBounded(diagnostics []parse.Diagnostic, diagnostic parse.Diagnostic) []parse.Diagnostic {
	if len(diagnostics) >= maxDiagnostics {
		return diagnostics
	}
	return append(diagnostics, diagnostic)
}
