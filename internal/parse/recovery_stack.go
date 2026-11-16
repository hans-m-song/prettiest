package parse

// This is the JSON-stage translation of stack.c at the pinned Tree-sitter
// revision. Stack nodes may gain compatible incoming links; semantic values
// remain immutable. Eight links bound each node, not the total number of paths.
const maxStackIterators = 64

type recoveryStackNode struct {
	state    int
	position cursor
	cost     int
	count    int
	links    []recoveryStackLink
}

type recoveryStackLink struct {
	previous *recoveryStackNode
	value    *semanticValue // nil is an error-state discontinuity
}

type recoverySlice struct {
	base   *recoveryStackNode
	values []*semanticValue
}

func (r *recovery) push(previous *recoveryStackNode, value *semanticValue, state int, at cursor) (*recoveryStackNode, error) {
	if err := r.p.tick(); err != nil {
		return nil, err
	}
	if r.stackNodes >= maxNodes {
		return nil, &BudgetExceededError{Limit: "stack nodes", Maximum: maxNodes}
	}
	r.stackNodes++
	node := &recoveryStackNode{state: state, position: at}
	if previous != nil {
		node.cost, node.count = previous.cost, previous.count
		node.links = []recoveryStackLink{{previous: previous, value: value}}
	}
	if value != nil {
		node.cost += value.errorCost
		node.count += value.nodeCount
	}
	return node, nil
}

func compatibleNodes(left, right *recoveryStackNode) bool {
	return left.state == right.state && left.position.byte == right.position.byte && left.cost == right.cost
}

func (r *recovery) equivalentLinks(left, right recoveryStackLink) bool {
	a, b := left.value, right.value
	if a == b {
		return true
	}
	if a == nil || b == nil || a.symbol != b.symbol {
		return false
	}
	if a.errorCost > 0 && b.errorCost > 0 {
		return true
	}
	return a.start.byte-left.previous.position.byte == b.start.byte-right.previous.position.byte &&
		a.end.byte-a.start.byte == b.end.byte-b.start.byte && a.childCount == b.childCount && a.extra == b.extra
}

// addLink uses an explicit work stack for stack_node_add_link's recursive
// predecessor merging, avoiding Go call-stack growth on deep input.
func (r *recovery) addLink(target *recoveryStackNode, link recoveryStackLink) error {
	type operation struct {
		target *recoveryStackNode
		link   recoveryStackLink
	}
	work := []operation{{target, link}}
	for len(work) > 0 {
		if err := r.p.tick(); err != nil {
			return err
		}
		current := work[len(work)-1]
		work = work[:len(work)-1]
		if current.target == current.link.previous {
			continue
		}
		merged := false
		for _, existing := range current.target.links {
			if err := r.p.tick(); err != nil {
				return err
			}
			if !r.equivalentLinks(existing, current.link) {
				continue
			}
			if existing.previous == current.link.previous {
				merged = true
				break
			}
			if compatibleNodes(existing.previous, current.link.previous) {
				for index := len(current.link.previous.links) - 1; index >= 0; index-- {
					if err := r.p.tick(); err != nil {
						return err
					}
					work = append(work, operation{existing.previous, current.link.previous.links[index]})
				}
				merged = true
				break
			}
		}
		if merged || len(current.target.links) == maxStackLinks {
			continue
		}
		current.target.links = append(current.target.links, current.link)
		count := current.link.previous.count
		if current.link.value != nil {
			count += current.link.value.nodeCount
		}
		if count > current.target.count {
			current.target.count = count
		}
	}
	return nil
}

func (r *recovery) mergeNodes(target, source *recoveryStackNode) error {
	if target == source {
		return nil
	}
	for _, link := range source.links {
		if err := r.addLink(target, link); err != nil {
			return err
		}
	}
	return nil
}

// pop follows stack.c's at-most-64 concurrent iterators. Each yielded slice
// keeps its own ordered values, including extras; extras do not consume depth.
// A negative count pops to the initial node.
func (r *recovery) pop(top *recoveryStackNode, count int) ([]recoverySlice, error) {
	type path struct {
		value    *semanticValue
		previous *path
	}
	type iterator struct {
		node  *recoveryStackNode
		depth int
		path  *path
	}
	iterators := []iterator{{node: top}}
	slices := make([]recoverySlice, 0)
	for len(iterators) > 0 {
		for index, size := 0, len(iterators); index < size; index++ {
			current := iterators[index]
			if err := r.p.tick(); err != nil {
				return nil, err
			}
			shouldPop := (count >= 0 && current.depth == count) || (count < 0 && len(current.node.links) == 0)
			if shouldPop {
				values := make([]*semanticValue, 0)
				for step := current.path; step != nil; step = step.previous {
					if err := r.p.tick(); err != nil {
						return nil, err
					}
					values = append(values, step.value)
				}
				slices = append(slices, recoverySlice{base: current.node, values: values})
			}
			if shouldPop || len(current.node.links) == 0 {
				for next := index + 1; next < len(iterators); next++ {
					if err := r.p.tick(); err != nil {
						return nil, err
					}
					iterators[next-1] = iterators[next]
				}
				iterators = iterators[:len(iterators)-1]
				index--
				size--
				continue
			}
			advance := func(link recoveryStackLink) iterator {
				depth := current.depth
				if link.value == nil || !link.value.extra {
					depth++
				}
				values := current.path
				if link.value != nil {
					values = &path{value: link.value, previous: values}
				}
				return iterator{node: link.previous, depth: depth, path: values}
			}
			for alternative := 1; alternative < len(current.node.links); alternative++ {
				if err := r.p.tick(); err != nil {
					return nil, err
				}
				if len(iterators) == maxStackIterators {
					continue
				}
				iterators = append(iterators, advance(current.node.links[alternative]))
			}
			iterators[index] = advance(current.node.links[0])
		}
	}
	return slices, nil
}

func (r *recovery) summary(top *recoveryStackNode) ([]summaryEntry, error) {
	type iterator struct {
		node  *recoveryStackNode
		depth int
	}
	queue := []iterator{{node: top}}
	result := make([]summaryEntry, 0, maxSummaryDepth)
	for len(queue) > 0 {
		for index, size := 0, len(queue); index < size; index++ {
			current := queue[index]
			if err := r.p.tick(); err != nil {
				return nil, err
			}
			stop := current.depth > maxSummaryDepth
			duplicate := false
			for index := len(result) - 1; index >= 0 && result[index].depth >= current.depth; index-- {
				if err := r.p.tick(); err != nil {
					return nil, err
				}
				if result[index].depth == current.depth && result[index].state == current.node.state {
					duplicate = true
					break
				}
			}
			if !stop && !duplicate {
				result = append(result, summaryEntry{state: current.node.state, depth: current.depth, position: current.node.position})
			}
			if stop || len(current.node.links) == 0 {
				for next := index + 1; next < len(queue); next++ {
					if err := r.p.tick(); err != nil {
						return nil, err
					}
					queue[next-1] = queue[next]
				}
				queue = queue[:len(queue)-1]
				index--
				size--
				continue
			}
			advance := func(link recoveryStackLink) iterator {
				depth := current.depth
				if link.value == nil || !link.value.extra {
					depth++
				}
				return iterator{link.previous, depth}
			}
			for alternative := 1; alternative < len(current.node.links); alternative++ {
				if err := r.p.tick(); err != nil {
					return nil, err
				}
				if len(queue) == maxStackIterators {
					continue
				}
				queue = append(queue, advance(current.node.links[alternative]))
			}
			queue[index] = advance(current.node.links[0])
		}
	}
	return result, nil
}
