package parse

import "prettiest/internal/syntax"

func (r *recovery) rawError(token token) (*semanticValue, error) {
	index, err := r.p.addNode(syntax.Node{Type: "ERROR", Named: true, Error: true, HasError: true,
		StartByte: token.start.byte, EndByte: token.end.byte, StartPoint: toSyntaxPoint(token.start.point), EndPoint: toSyntaxPoint(token.end.point), Children: []syntax.Child{}})
	if err != nil {
		return nil, err
	}
	return &semanticValue{node: index, symbol: -1, rawError: true, start: token.start, end: token.end, depth: 1, visibleCount: 1, nodeCount: 1}, nil
}

// makeError adapts subtree.c's summarize_children, including the _ERROR extent
// refund. Regrouping skipped tokens therefore does not multiply error penalties.
// Internal _ERROR repeats are hidden fragments, not additional public nodes.
func (r *recovery) makeError(values []*semanticValue, start, end cursor, repeat, extra bool) (*semanticValue, error) {
	value := &semanticValue{node: -1, symbol: -1, start: start, end: end, depth: 1, extra: extra, repeat: repeat, childCount: len(values), nodeCount: 1}
	if repeat {
		value.symbol = -2
		value.depth = 0
	}
	if len(values) > 0 && values[0] != nil && values[len(values)-1] != nil {
		value.start, value.end = values[0].start, values[len(values)-1].end
	}
	parts, external := &fragment{}, &fragment{}
	value.errorChildren = make([]*semanticValue, len(values))
	for index, child := range values {
		if err := r.p.tick(); err != nil {
			return nil, err
		}
		if child == nil {
			return nil, &OperationalError{Message: "error subtree contains an empty semantic value"}
		}
		value.errorChildren[index] = child
		if child.start.byte < value.start.byte {
			value.start = child.start
		}
		if child.end.byte > value.end.byte {
			value.end = child.end
		}
		if child.nodeCount > 0 {
			value.nodeCount += child.nodeCount
			if child.repeat {
				value.nodeCount--
			}
		}
		value.errorCost += child.errorCost
		if child.repeat {
			value.errorCost -= costRecovery + (child.end.byte-child.start.byte)*costSkippedByte + (child.end.point.row-child.start.point.row)*costSkippedLine
		} else if !child.extra && !child.rawError {
			value.errorCost += child.visibleCount * costSkippedTree
		}
		if err := r.addExternal(external, child); err != nil {
			return nil, err
		}
		if child.extra {
			if repeat {
				value.visibleCount += child.visibleCount
			}
			continue
		}
		if child.node >= 0 {
			if err := r.p.addFragmentSegment(); err != nil {
				return nil, err
			}
			appendSegment(parts, &fragmentSegment{value: child})
		} else if child.hidden != nil && child.hidden.first != nil {
			if err := r.p.addFragmentSegment(); err != nil {
				return nil, err
			}
			appendSegment(parts, &fragmentSegment{nested: child.hidden})
		}
		depth := child.depth
		if !repeat {
			depth++
		}
		if depth > value.depth {
			value.depth = depth
		}
		if repeat {
			value.visibleCount += child.visibleCount
		}
	}
	value.errorCost += costRecovery + (value.end.byte-value.start.byte)*costSkippedByte + (value.end.point.row-value.start.point.row)*costSkippedLine
	value.external = external
	if repeat {
		value.hidden = parts
		return value, nil
	}
	if value.depth > maxTreeDepth {
		return nil, &BudgetExceededError{Limit: "visible tree depth", Maximum: maxTreeDepth}
	}
	children := []syntax.Child{}
	if err := r.p.appendFragmentChildren(&children, parts, ""); err != nil {
		return nil, err
	}
	if err := r.p.addEdges(len(children)); err != nil {
		return nil, err
	}
	index, err := r.p.addNode(syntax.Node{Type: "ERROR", Named: true, Error: true, HasError: true, Extra: extra,
		StartByte: value.start.byte, EndByte: value.end.byte, StartPoint: toSyntaxPoint(value.start.point), EndPoint: toSyntaxPoint(value.end.point), Children: children})
	if err != nil {
		return nil, err
	}
	value.node = index
	value.visibleCount = 1
	return value, nil
}
