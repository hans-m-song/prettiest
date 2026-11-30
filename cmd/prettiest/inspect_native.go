package main

import (
	"context"
	"fmt"
	"io"
	"sort"
	"sync/atomic"

	"github.com/odvcencio/gotreesitter"
	gogrammar "github.com/odvcencio/gotreesitter/grammars/go"
	"github.com/odvcencio/gotreesitter/grammars/swift"

	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

func writeNativeInspection(ctx context.Context, stdout, stderr io.Writer, name, source string, summary, asJSON bool) int {
	var language *gotreesitter.Language
	switch name {
	case "go":
		language = gogrammar.Language()
	case "swift":
		language = swift.Language()
	default:
		return fail(stderr, fmt.Sprintf("unsupported native inspection language %q", name))
	}
	parser := gotreesitter.NewParser(language)
	parser.SetMemoryBudgetBytes(512 << 20)
	var cancelled uint32
	stop := context.AfterFunc(ctx, func() { atomic.StoreUint32(&cancelled, 1) })
	defer stop()
	parser.SetCancellationFlag(&cancelled)
	tree, err := parser.ParseStrict([]byte(source))
	if tree != nil {
		defer tree.Release()
	}
	if ctx.Err() != nil {
		return fail(stderr, ctx.Err())
	}
	if err != nil {
		return fail(stderr, err)
	}
	if tree == nil || tree.RootNode() == nil {
		return fail(stderr, "parser returned no syntax tree")
	}
	index := &nativeInspectionTree{source: source, parsed: tree, language: language}
	diagnostics, err := index.index(ctx)
	if err != nil {
		return fail(stderr, err)
	}
	return writeInspection(ctx, stdout, stderr, inspectionResult{tree: index, diagnostics: diagnostics}, summary, asJSON)
}

type nativeInspectionTree struct {
	source   string
	parsed   *gotreesitter.Tree
	language *gotreesitter.Language
	nodes    []nativeInspectionNode
	release  func()
}

type nativeInspectionNode struct {
	node       *gotreesitter.Node
	firstChild int
	underError bool
}

func (t *nativeInspectionTree) Release() {
	if t != nil && t.release != nil {
		t.release()
		t.release = nil
		t.parsed = nil
	}
}

func (t *nativeInspectionTree) index(ctx context.Context) ([]parse.Diagnostic, error) {
	t.nodes = []nativeInspectionNode{{node: t.parsed.RootNode()}}
	diagnostics := make([]parse.Diagnostic, 0)
	// Breadth-first numbering keeps each node's direct children contiguous,
	// so the index holds GoTreeSitter node references and the first child ID.
	for i := 0; i < len(t.nodes); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entry := t.nodes[i]
		node := entry.node
		t.nodes[i].firstChild = len(t.nodes)
		childCount := node.ChildCount()
		underError := entry.underError || node.IsError()
		for childIndex := 0; childIndex < childCount; childIndex++ {
			if childIndex%256 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			child := node.Child(childIndex)
			if child == nil {
				return nil, fmt.Errorf("invalid child in syntax tree")
			}
			t.nodes = append(t.nodes, nativeInspectionNode{node: child, underError: underError})
		}
		if node.IsMissing() {
			diagnostics = append(diagnostics, nativeDiagnostic(node, "missing-syntax", "missing "+node.Type(t.language)))
		} else if node.IsError() && !entry.underError {
			diagnostics = append(diagnostics, nativeDiagnostic(node, "syntax-error", "unrecognized syntax"))
		}
	}
	if len(diagnostics) == 0 && t.parsed.RootNode().HasError() {
		diagnostics = append(diagnostics, nativeDiagnostic(t.parsed.RootNode(), "syntax-error", "unrecognized syntax"))
	}
	sort.SliceStable(diagnostics, func(i, j int) bool {
		if diagnostics[i].StartByte != diagnostics[j].StartByte {
			return diagnostics[i].StartByte < diagnostics[j].StartByte
		}
		return diagnostics[i].EndByte < diagnostics[j].EndByte
	})
	return diagnostics, ctx.Err()
}

func nativeDiagnostic(node *gotreesitter.Node, code, message string) parse.Diagnostic {
	return parse.Diagnostic{
		Code: code, Message: message, StartByte: int(node.StartByte()), EndByte: int(node.EndByte()),
		StartPoint: nativePoint(node.StartPoint()), EndPoint: nativePoint(node.EndPoint()),
	}
}

func nativePoint(point gotreesitter.Point) syntax.Point {
	return syntax.Point{Row: int(point.Row), Column: int(point.Column)}
}

func (t *nativeInspectionTree) Source() string { return t.source }
func (t *nativeInspectionTree) Root() int      { return 0 }
func (t *nativeInspectionTree) Len() int       { return len(t.nodes) }

func (t *nativeInspectionTree) Node(id int) (syntax.Node, bool) {
	if id < 0 || id >= len(t.nodes) {
		return syntax.Node{}, false
	}
	entry := t.nodes[id]
	node := entry.node
	children := make([]syntax.Child, node.ChildCount())
	for i := range children {
		children[i] = syntax.Child{Node: entry.firstChild + i, Field: node.FieldNameForChild(i, t.language)}
	}
	return syntax.Node{
		Type: node.Type(t.language), Named: node.IsNamed(), Extra: node.IsExtra(),
		Error: node.IsError(), Missing: node.IsMissing(), HasError: node.HasError() || node.IsMissing(),
		StartByte: int(node.StartByte()), EndByte: int(node.EndByte()),
		StartPoint: nativePoint(node.StartPoint()), EndPoint: nativePoint(node.EndPoint()),
		Children: children,
	}, true
}
