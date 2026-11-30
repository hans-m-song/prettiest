package parse

import (
	"errors"
	"unicode/utf8"

	"prettiest/internal/syntax"
)

// Recovery follows parser.c's potential reductions, missing-leaf insertion,
// previous-state summaries, skip alternative and EOF fallback at Tree-sitter
// 3fb7be49145acfb07e33b61ed5689e2b6771b2e9. Go graph nodes retain bounded
// predecessor links; semantic values and completed syntax nodes are immutable.
// Only the selected tree is published.
const (
	maxVersions       = 6
	versionOverflow   = 4
	maxSummaryDepth   = 16
	maxStackLinks     = 8
	maxRecoverySteps  = 1_000_000
	costRecovery      = 500
	costMissing       = 110
	costSkippedTree   = 100
	costSkippedLine   = 30
	costSkippedByte   = 1
	maxCostDifference = 18 * costSkippedTree
)

type Result struct {
	Tree        *syntax.Tree  `json:"tree"`
	Diagnostics []Diagnostic  `json:"diagnostics"`
	Complete    bool          `json:"complete"`
	Statistics  RecoveryStats `json:"statistics"`
	Reuse       *ReuseStats   `json:"reuse,omitempty"`
	work        int
	cache       *reuseCache
}

// WorkUsed lets the formatter continue the same request-wide logical budget.
func (r *Result) WorkUsed() int { return r.work }

type Diagnostic struct {
	Code       string       `json:"code"`
	Message    string       `json:"message"`
	StartByte  int          `json:"startByte"`
	EndByte    int          `json:"endByte"`
	StartPoint syntax.Point `json:"startPoint"`
	EndPoint   syntax.Point `json:"endPoint"`
}

type RecoveryStats struct {
	VersionsCreated int `json:"versionsCreated"`
	PeakVersions    int `json:"peakVersions"`
	RecoverySteps   int `json:"recoverySteps"`
	ErrorCost       int `json:"errorCost"`
}

// Error-mode lexing uses generated error eligibility, never the union of all
// tokens (string_content, for example, would swallow later JSON structure).
// Unrecognized runs retain their exact bytes, including invalid UTF-8 bytes.
func (r *recovery) lex(state int, skipped, inError bool) (token, error) {
	l := lexer{parser: r.p}
	if !inError {
		value, err := l.next(state, skipped)
		if err == nil {
			return value, nil
		}
		var incomplete *IncompleteError
		if !errors.As(err, &incomplete) {
			return token{}, err
		}
		if err := r.p.invalidateReuse("lexical-recovery"); err != nil {
			return token{}, err
		}
	}
	value, err := l.nextMode(state, false, true)
	if err == nil {
		return value, nil
	}
	var incomplete *IncompleteError
	if !errors.As(err, &incomplete) {
		return token{}, err
	}
	start := r.p.position
	current := start
	for current.byte < len(r.p.source) {
		if err := r.step(); err != nil {
			return token{}, err
		}
		// parser.c continues from the cursor reached by the failed error-mode
		// lexer. Retrying inside a consumed prefix would rescan long failed
		// comments and could expose their interior as ordinary JSON tokens.
		if r.p.lexFailure.byte > current.byte {
			current = r.p.lexFailure
		} else {
			ru, size := utf8.DecodeRuneInString(r.p.source[current.byte:])
			if r.p.reuse != nil {
				r.p.reuse.stats.LexedBytes += size
			}
			current = advance(current, ru, size)
		}
		r.p.position = current
		_, err := l.nextMode(state, false, true)
		if err == nil {
			break
		}
		if !errors.As(err, &incomplete) {
			r.p.position = start
			return token{}, err
		}
	}
	r.p.position = start
	return token{symbol: -1, start: start, end: current, error: true}, nil
}

func (r *recovery) publish(v *recoveryVersion) (*Result, error) {
	r.p.extras, r.p.position = v.extras, v.position
	// Publication is the sole mutation of an already-created node. No candidate
	// is advanced afterwards, and only reachable selected nodes enter the tree.
	root := r.p.nodeAt(v.root)
	root.StartByte, root.EndByte = 0, len(r.p.source)
	root.StartPoint, root.EndPoint = syntax.Point{}, toSyntaxPoint(v.position.point)
	if err := sortWithWork(r.p, r.p.extras, func(i, j int) bool {
		left, right := *r.p.nodeAt(i), *r.p.nodeAt(j)
		if left.StartByte != right.StartByte {
			return left.StartByte < right.StartByte
		}
		return left.EndByte < right.EndByte
	}); err != nil {
		return nil, err
	}
	if err := r.p.attachExtras(v.root); err != nil {
		return nil, err
	}
	capacityHint := 0
	if v.cost == 0 {
		capacityHint = v.top.count
	}
	nodes, rootID, diagnostics, err := r.compact(v.root, capacityHint)
	if err != nil {
		return nil, err
	}
	if err := cancellation(r.p.ctx); err != nil {
		return nil, err
	}
	tree, err := syntax.TakeTree(r.p.source, nodes, rootID)
	if err != nil {
		return nil, &OperationalError{Message: err.Error()}
	}
	r.stats.ErrorCost = v.cost
	result := &Result{Tree: tree, Diagnostics: diagnostics, Complete: true, Statistics: r.stats, work: r.p.work}
	if u := r.p.reuse; u != nil {
		result.Reuse = u.stats
		if u.capture && len(diagnostics) == 0 && v.cost == 0 {
			result.cache = &reuseCache{language: r.p.language, tree: tree, entries: u.published}
		}
	}
	return result, nil
}

func (r *recovery) compact(root, capacityHint int) ([]syntax.Node, int, []Diagnostic, error) {
	type frame struct {
		index      int
		depth      int
		exit       bool
		underError bool
	}
	// Stack counts can overestimate the selected tree after candidate merging.
	// Bound reservation independently of the arena; growth remains unchanged.
	capacityHint = min(max(capacityHint, 0), r.p.nodeCount, 65_536)
	if capacityHint > 0 {
		if err := cancellation(r.p.ctx); err != nil {
			return nil, 0, nil, err
		}
	}
	stack := []frame{{index: root, depth: 1}}
	ids := make(map[int]int, capacityHint)
	hasErrors := make([]bool, 0, capacityHint)
	diagnostics := make([]Diagnostic, 0)
	for len(stack) > 0 {
		if err := r.p.tick(); err != nil {
			return nil, 0, nil, err
		}
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		original := *r.p.nodeAt(current.index)
		if current.depth > maxTreeDepth {
			return nil, 0, nil, &BudgetExceededError{Limit: "visible tree depth", Maximum: maxTreeDepth}
		}
		if !current.exit {
			if _, exists := ids[current.index]; exists {
				continue
			}
			current.exit = true
			stack = append(stack, current)
			for i := len(original.Children) - 1; i >= 0; i-- {
				if err := r.p.tick(); err != nil {
					return nil, 0, nil, err
				}
				stack = append(stack, frame{index: original.Children[i].Node, depth: current.depth + 1, underError: current.underError || original.Error})
			}
			continue
		}
		hasError := original.HasError || original.Error || original.Missing
		for _, child := range original.Children {
			if err := r.p.tick(); err != nil {
				return nil, 0, nil, err
			}
			id, ok := ids[child.Node]
			if !ok {
				return nil, 0, nil, &OperationalError{Message: "recovery tree has a cyclic child path"}
			}
			hasError = hasError || hasErrors[id]
		}
		ids[current.index] = len(hasErrors)
		hasErrors = append(hasErrors, hasError)
		if original.Missing || (original.Error && !current.underError) {
			code, message := "syntax-error", "unrecognized syntax"
			if original.Missing {
				code, message = "missing-syntax", "missing "+original.Type
			}
			diagnostics = append(diagnostics, Diagnostic{Code: code, Message: message,
				StartByte: original.StartByte, EndByte: original.EndByte, StartPoint: original.StartPoint, EndPoint: original.EndPoint})
		}
	}
	if err := sortWithWork(r.p, diagnostics, func(left, right Diagnostic) bool {
		if left.StartByte != right.StartByte {
			return left.StartByte < right.StartByte
		}
		return left.EndByte < right.EndByte
	}); err != nil {
		return nil, 0, nil, err
	}
	// Keep B01 creation order for valid trees, including comments. A DFS-only
	// compaction would move extras around in the node array even on valid input.
	remap := make([]int, len(hasErrors))
	ordered := make([]syntax.Node, len(hasErrors))
	next := 0
	for old := 0; old < r.p.nodeCount; old++ {
		if err := r.p.tick(); err != nil {
			return nil, 0, nil, err
		}
		if id, reachable := ids[old]; reachable {
			remap[id] = next
			ordered[next] = *r.p.nodeAt(old)
			ordered[next].HasError = hasErrors[id]
			next++
		}
	}
	for index := range ordered {
		if err := r.p.tick(); err != nil {
			return nil, 0, nil, err
		}
		node := &ordered[index]
		original := node.Children
		node.Children = make([]syntax.Child, len(original))
		for index, child := range original {
			if err := r.p.tick(); err != nil {
				return nil, 0, nil, err
			}
			node.Children[index] = syntax.Child{Node: remap[ids[child.Node]], Field: child.Field}
		}
	}
	if err := r.p.remapReuse(ids, remap, root); err != nil {
		return nil, 0, nil, err
	}
	return ordered, remap[ids[root]], diagnostics, nil
}

// Stable merge sorting polls and charges every copied element. Standard sort
// callbacks alone do not bound cancellation gaps while moving large slices.
func sortWithWork[T any](p *runtime, values []T, less func(T, T) bool) error {
	if len(values) < 2 {
		return nil
	}
	scratch := make([]T, len(values))
	for width := 1; width < len(values); width *= 2 {
		for start := 0; start < len(values); start += 2 * width {
			middle, end := min(start+width, len(values)), min(start+2*width, len(values))
			left, right := start, middle
			for next := start; next < end; next++ {
				if err := p.tick(); err != nil {
					return err
				}
				if left < middle && (right == end || !less(values[right], values[left])) {
					scratch[next] = values[left]
					left++
				} else {
					scratch[next] = values[right]
					right++
				}
			}
		}
		for index := range values {
			if err := p.tick(); err != nil {
				return err
			}
			values[index] = scratch[index]
		}
	}
	return nil
}
