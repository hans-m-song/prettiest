package parse_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	jsonlang "prettiest/internal/languages/json"
	"prettiest/internal/parse"
	"prettiest/internal/syntax"
)

func TestReparseSequentialEditsMatchFreshSnapshots(t *testing.T) {
	ctx := context.Background()
	const original = "{\n  \"nested\": {\"values\": [1, 2]},\n  \"tail\": {\"label\": \"é🙂\", \"values\": [3, 4]}\n}\n"
	headEdit := strings.Replace(original, "  \"nested\"", "    \"nested\"", 1)
	nestedEdit := strings.Replace(headEdit, "[1, 2]", "[1, 20]", 1)
	if headEdit == original || nestedEdit == headEdit {
		t.Fatal("test edits did not change their source")
	}

	previous, err := parse.Reparse(ctx, jsonlang.Definition, nil, original)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []struct {
		name   string
		source string
	}{
		{name: "head edit", source: headEdit},
		{name: "nested edit", source: nestedEdit},
		{name: "undo", source: headEdit},
	} {
		t.Run(edit.name, func(t *testing.T) {
			oldSnapshot := observeTree(t, previous.Tree)
			incremental, err := parse.Reparse(ctx, jsonlang.Definition, previous, edit.source)
			if err != nil {
				t.Fatal(err)
			}
			if incremental.Reuse == nil || incremental.Reuse.ReusedSubtrees == 0 {
				t.Fatalf("edit did not reuse an eligible suffix: %+v", incremental.Reuse)
			}
			fresh, err := parse.Recover(ctx, jsonlang.Definition, edit.source)
			if err != nil {
				t.Fatal(err)
			}
			assertEquivalentResults(t, incremental, fresh)
			if got := observeTree(t, previous.Tree); !reflect.DeepEqual(got, oldSnapshot) {
				t.Fatal("reparse changed the older source snapshot")
			}
			previous = incremental
		})
	}
}

func TestReparseUnchangedSnapshotSharesTreeAndIsolatesCounters(t *testing.T) {
	ctx := context.Background()
	const source = "{\n  \"nested\": {\"values\": [1, 2]},\n  \"tail\": {\"label\": \"é🙂\", \"values\": [3, 4]}\n}\n"
	previous, err := parse.Reparse(ctx, jsonlang.Definition, nil, source)
	if err != nil {
		t.Fatal(err)
	}
	first, err := parse.Reparse(ctx, jsonlang.Definition, previous, source)
	if err != nil {
		t.Fatal(err)
	}
	second, err := parse.Reparse(ctx, jsonlang.Definition, previous, source)
	if err != nil {
		t.Fatal(err)
	}
	if first == previous || second == previous || first == second {
		t.Fatal("unchanged reparses must return independent result values")
	}
	if first.Tree != previous.Tree || second.Tree != previous.Tree {
		t.Fatal("unchanged reparses did not share the immutable tree snapshot")
	}
	if first.Reuse == nil || second.Reuse == nil || first.Reuse == second.Reuse {
		t.Fatal("unchanged reparses must return independent reuse counters")
	}
	if first.Reuse.ReusedSubtrees != 1 || first.Reuse.ReusedBytes != len(source) || second.Reuse.ReusedSubtrees != 1 || second.Reuse.ReusedBytes != len(source) {
		t.Fatalf("unexpected unchanged-snapshot counters: first=%+v second=%+v", first.Reuse, second.Reuse)
	}
	secondBytes := second.Reuse.ReusedBytes
	first.Reuse.ReusedBytes = 0
	if second.Reuse.ReusedBytes != secondBytes {
		t.Fatal("mutating one result's counters changed another result")
	}
}

func TestReparseFallsBackForRecoveryAndNamedExtras(t *testing.T) {
	tests := []struct {
		name       string
		previous   string
		next       string
		wantReason string
	}{
		{
			name:       "malformed input fallback",
			previous:   `[{"nested":[1,2]},{"tail":[3,4]}]`,
			next:       `[{"nested":[1,2]} {"tail":[3,4]}]`,
			wantReason: "lexical-recovery",
		},
		{
			name:       "named extra",
			previous:   `[{"nested":[1,2]},{"tail":[3,4]}]`,
			next:       `[{"nested":[1,20]}, /* keep */ {"tail":[3,4]}]`,
			wantReason: "named-extra",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			previous, err := parse.Reparse(ctx, jsonlang.Definition, nil, test.previous)
			if err != nil {
				t.Fatal(err)
			}
			incremental, err := parse.Reparse(ctx, jsonlang.Definition, previous, test.next)
			if err != nil {
				t.Fatal(err)
			}
			if incremental.Reuse == nil || incremental.Reuse.FallbackReason != test.wantReason || incremental.Reuse.ReusedSubtrees != 0 || incremental.Reuse.ReusedBytes != 0 {
				t.Fatalf("got reuse stats %+v; want fresh fallback %q", incremental.Reuse, test.wantReason)
			}
			fresh, err := parse.Recover(ctx, jsonlang.Definition, test.next)
			if err != nil {
				t.Fatal(err)
			}
			assertEquivalentResults(t, incremental, fresh)
		})
	}
}

type observedTree struct {
	Source string
	Length int
	Root   observedNode
}

type observedNode struct {
	Type       string
	Named      bool
	Text       string
	StartByte  int
	EndByte    int
	StartPoint syntax.Point
	EndPoint   syntax.Point
	Extra      bool
	Error      bool
	Missing    bool
	HasError   bool
	Children   []observedChild
}

type observedChild struct {
	Field string
	Node  observedNode
}

func observeTree(t *testing.T, tree *syntax.Tree) observedTree {
	t.Helper()
	if tree == nil {
		t.Fatal("missing syntax tree")
	}
	return observedTree{Source: tree.Source(), Length: tree.Len(), Root: observeNode(t, tree, tree.Root())}
}

func observeNode(t *testing.T, tree *syntax.Tree, id int) observedNode {
	t.Helper()
	n, ok := tree.Node(id)
	if !ok {
		t.Fatalf("missing syntax node %d", id)
	}
	if n.StartByte < 0 || n.StartByte > n.EndByte || n.EndByte > len(tree.Source()) {
		t.Fatalf("invalid syntax span: %+v", n)
	}
	view := observedNode{
		Type: n.Type, Named: n.Named, Text: tree.Source()[n.StartByte:n.EndByte],
		StartByte: n.StartByte, EndByte: n.EndByte, StartPoint: n.StartPoint, EndPoint: n.EndPoint,
		Extra: n.Extra, Error: n.Error, Missing: n.Missing, HasError: n.HasError,
		Children: make([]observedChild, 0, len(n.Children)),
	}
	for _, child := range n.Children {
		view.Children = append(view.Children, observedChild{Field: child.Field, Node: observeNode(t, tree, child.Node)})
	}
	return view
}

func assertEquivalentResults(t *testing.T, got, want *parse.Result) {
	t.Helper()
	if got.Complete != want.Complete {
		t.Fatalf("Complete differs: got %t, want %t", got.Complete, want.Complete)
	}
	if actual, expected := observeTree(t, got.Tree), observeTree(t, want.Tree); !reflect.DeepEqual(actual, expected) {
		t.Fatalf("tree differs from fresh parse:\n got: %#v\nwant: %#v", actual, expected)
	}
	if !reflect.DeepEqual(got.Diagnostics, want.Diagnostics) {
		t.Fatalf("diagnostics differ from fresh parse:\n got: %#v\nwant: %#v", got.Diagnostics, want.Diagnostics)
	}
}
