// Source map: Tree-sitter 3fb7be49145acfb07e33b61ed5689e2b6771b2e9,
// crates/generate/src/prepare_grammar.rs.
// Copyright (c) 2018 Max Brunsfeld. MIT; see third_party/tree-sitter/LICENSE.
package generate

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

// validateIndirectRecursion rejects cycles made only of single nonterminal
// productions. Direct self references are deliberately ignored, matching the
// Tree-sitter preparation pass.
func (c *compiler) validateIndirectRecursion() error {
	symbolCount := len(c.language.Symbols)
	transitions := make([]map[int]struct{}, symbolCount)
	pathByHead := make([]string, symbolCount)
	for i, symbol := range c.language.Symbols {
		if err := c.step(1); err != nil {
			return err
		}
		if !symbol.Terminal {
			transitions[i] = make(map[int]struct{})
		}
	}

	for i, production := range c.language.Productions {
		if err := c.step(1); err != nil {
			return err
		}
		if production.Head >= 0 && production.Head < symbolCount {
			head := production.Head
			if pathByHead[head] == "" && i < len(c.productionPaths) {
				pathByHead[head] = c.productionPaths[i]
			}
		}
		if len(production.Body) != 1 {
			continue
		}
		head, child := production.Head, production.Body[0]
		if head < 0 || head >= symbolCount || child < 0 || child >= symbolCount {
			return fmt.Errorf("grammar generation: indirect recursion check encountered an invalid symbol")
		}
		if c.language.Symbols[head].Terminal || c.language.Symbols[child].Terminal || head == child {
			continue
		}
		if _, exists := transitions[head][child]; exists {
			continue
		}
		if err := c.entry(1); err != nil {
			return err
		}
		transitions[head][child] = struct{}{}
	}

	adjacency := make([][]int, symbolCount)
	for head, children := range transitions {
		if children == nil {
			continue
		}
		if err := c.step(1); err != nil {
			return err
		}
		for child := range children {
			if err := c.step(1); err != nil {
				return err
			}
			adjacency[head] = append(adjacency[head], child)
		}
		if n := len(adjacency[head]); n > 1 {
			if err := c.step(n * bits.Len(uint(n))); err != nil {
				return err
			}
			slices.Sort(adjacency[head])
		}
	}

	// color tracks the iterative DFS state: unseen, on the current path, or
	// fully explored. pathIndex makes a back edge's cycle slice constant-time.
	const (
		unseen uint8 = iota
		active
		complete
	)
	colors := make([]uint8, symbolCount)
	pathIndex := make([]int, symbolCount)
	for i := range pathIndex {
		if err := c.step(1); err != nil {
			return err
		}
		pathIndex[i] = -1
	}
	path := make([]int, 0, symbolCount)
	type frame struct {
		node int
		next int
	}
	stack := make([]frame, 0, symbolCount)

	for start, symbol := range c.language.Symbols {
		if symbol.Terminal || colors[start] != unseen {
			continue
		}
		if err := c.step(1); err != nil {
			return err
		}
		colors[start] = active
		pathIndex[start] = len(path)
		path = append(path, start)
		stack = append(stack, frame{node: start})

		for len(stack) != 0 {
			current := &stack[len(stack)-1]
			if current.next == len(adjacency[current.node]) {
				colors[current.node] = complete
				pathIndex[current.node] = -1
				path = path[:len(path)-1]
				stack = stack[:len(stack)-1]
				continue
			}

			child := adjacency[current.node][current.next]
			current.next++
			if err := c.step(1); err != nil {
				return err
			}
			switch colors[child] {
			case active:
				cycle := append(append([]int(nil), path[pathIndex[child]:]...), child)
				return c.indirectRecursionError(cycle, pathByHead)
			case unseen:
				colors[child] = active
				pathIndex[child] = len(path)
				path = append(path, child)
				stack = append(stack, frame{node: child})
			}
		}
	}

	return nil
}

func (c *compiler) indirectRecursionError(cycle []int, pathByHead []string) error {
	names := make([]string, len(cycle))
	for i, symbol := range cycle {
		if err := c.step(1); err != nil {
			return err
		}
		names[i] = c.language.Symbols[symbol].Name
	}
	path := pathByHead[cycle[0]]
	if path == "" {
		path = "grammar"
	}
	return fmt.Errorf("%s: indirect recursion cycle: %s", path, strings.Join(names, " -> "))
}
