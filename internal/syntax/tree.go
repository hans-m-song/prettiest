// Package syntax defines immutable source snapshots returned by the parser.
// Tree construction adapts subtree.c at Tree-sitter commit
// 3fb7be49145acfb07e33b61ed5689e2b6771b2e9: Go owns compact node IDs and
// absolute byte/point ranges instead of C's relative extents and reference-
// counted pooled storage. Incremental reuse is outside this B01 representation.
package syntax

import (
	"fmt"
	"sort"
)

type Point struct {
	Row    int `json:"row"`
	Column int `json:"column"`
}

type Child struct {
	Node  int    `json:"node"`
	Field string `json:"field,omitempty"`
}

type Node struct {
	Type       string  `json:"type"`
	Named      bool    `json:"named"`
	StartByte  int     `json:"startByte"`
	EndByte    int     `json:"endByte"`
	StartPoint Point   `json:"startPoint"`
	EndPoint   Point   `json:"endPoint"`
	Children   []Child `json:"children"`
	Extra      bool    `json:"extra"`
	Error      bool    `json:"error,omitempty"`
	Missing    bool    `json:"missing,omitempty"`
	HasError   bool    `json:"hasError,omitempty"`
}

// Tree is an immutable source snapshot. Node accessors return copies so callers
// cannot mutate the tree through its exported node and child fields.
type Tree struct {
	source string
	nodes  []Node
	root   int
}

// TakeTree transfers ownership of nodes and their child slices to a Tree.
// The caller must not retain or mutate either slice after this call.
func TakeTree(source string, nodes []Node, root int) (*Tree, error) {
	if root < 0 || root >= len(nodes) {
		return nil, fmt.Errorf("tree root index %d is out of range", root)
	}
	return &Tree{source: source, nodes: nodes, root: root}, nil
}

func (t *Tree) Source() string {
	return t.source
}

func (t *Tree) Root() int {
	return t.root
}

func (t *Tree) Len() int {
	return len(t.nodes)
}

func (t *Tree) Node(index int) (Node, bool) {
	if index < 0 || index >= len(t.nodes) {
		return Node{}, false
	}
	return cloneNode(t.nodes[index]), true
}

// NodeBounds reports the type and byte span without copying the child list.
func (t *Tree) NodeBounds(index int) (kind string, start, end int, ok bool) {
	if index < 0 || index >= len(t.nodes) {
		return "", 0, 0, false
	}
	node := t.nodes[index]
	return node.Type, node.StartByte, node.EndByte, true
}

// NamedChildCovering finds a child covering a nonempty span in a validated
// tree with source-ordered, nonoverlapping children.
func (t *Tree) NamedChildCovering(parent, start, end int) (int, bool) {
	children := t.nodes[parent].Children
	index := sort.Search(len(children), func(i int) bool {
		return t.nodes[children[i].Node].EndByte >= end
	})
	if index == len(children) {
		return 0, false
	}
	id := children[index].Node
	child := t.nodes[id]
	return id, child.Named && child.StartByte <= start
}

func cloneNode(node Node) Node {
	children := make([]Child, len(node.Children))
	copy(children, node.Children)
	node.Children = children
	return node
}
