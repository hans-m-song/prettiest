package parse

import (
	"context"
	"sort"

	"prettiest/internal/syntax"
	"prettiest/internal/table"
)

const recoveryErrorState = -1

type recoveryVersion struct {
	top            *recoveryStackNode
	position       cursor
	skipped        bool
	lastErrorCount int
	summary        []summaryEntry
	paused         bool
	lookahead      token
	serial         int
	alive          bool
	root           int
	extras         []int
	cost           int
}

type summaryEntry struct {
	state, depth int
	position     cursor
}

type recovery struct {
	p            *runtime
	stats        RecoveryStats
	live         int
	stackNodes   int
	active       map[*recoveryVersion]bool
	bestFinished int
}

// Recover returns a complete source snapshot, possibly with syntax diagnostics.
// Operational failures discard all unfinished candidates. Parse remains strict.
func Recover(ctx context.Context, language *table.Language, source string) (*Result, error) {
	p, err := newRuntime(ctx, language, source)
	if err != nil {
		return nil, err
	}
	return recoverRuntime(p)
}

func recoverRuntime(p *runtime) (*Result, error) {
	hasEOF := false
	for _, symbol := range p.language.RecoveryTokens {
		if err := p.tick(); err != nil {
			return nil, err
		}
		hasEOF = hasEOF || symbol == 0
	}
	if !hasEOF {
		return nil, &OperationalError{Message: "recover requires error-mode lexical metadata including end of input"}
	}
	p.recoveryMode = true
	r := &recovery{p: p, live: 1, stats: RecoveryStats{VersionsCreated: 1, PeakVersions: 1}, active: make(map[*recoveryVersion]bool), bestFinished: -1}
	top, err := r.push(nil, nil, 0, cursor{})
	if err != nil {
		return nil, err
	}
	initial := &recoveryVersion{top: top, alive: true, serial: 1, root: -1}
	r.active[initial] = true
	return r.run(initial)
}

func (r *recovery) step() error {
	if r.stats.RecoverySteps >= maxRecoverySteps {
		return &BudgetExceededError{Limit: "recovery transitions", Maximum: maxRecoverySteps}
	}
	r.stats.RecoverySteps++
	return r.p.tick()
}

func (r *recovery) fork(v *recoveryVersion) (*recoveryVersion, error) {
	if err := r.step(); err != nil {
		return nil, err
	}
	if r.live >= maxVersions+versionOverflow {
		return nil, nil
	}
	copy := *v
	r.live++
	r.stats.VersionsCreated++
	copy.serial = r.stats.VersionsCreated
	copy.alive = true
	r.active[&copy] = true
	if r.live > r.stats.PeakVersions {
		r.stats.PeakVersions = r.live
	}
	return &copy, nil
}

func (r *recovery) drop(v *recoveryVersion) {
	if v.alive {
		v.alive = false
		r.live--
		delete(r.active, v)
	}
}

func versionCost(v *recoveryVersion) int {
	cost := v.top.cost
	if v.paused || (v.top.state == recoveryErrorState && len(v.top.links) > 0 && v.top.links[0].value == nil) {
		cost += costRecovery
	}
	return cost
}

func versionInError(v *recoveryVersion) bool { return v.paused || v.top.state == recoveryErrorState }

func statusCost(v *recoveryVersion) int {
	cost := versionCost(v)
	if v.paused {
		cost += costSkippedTree
	}
	return cost
}

func versionProgress(v *recoveryVersion) int {
	if v.top.count < v.lastErrorCount {
		v.lastErrorCount = v.top.count
	}
	return v.top.count - v.lastErrorCount
}

// With no dynamic precedence in the JSON stage, select_tree chooses the newer
// tree on equal positive error costs. Zero-cost canonical parses stay stable.
func preferRecoveryCost(candidate, current int) bool {
	return candidate < current || (candidate == current && candidate > 0)
}

func (r *recovery) run(initial *recoveryVersion) (*Result, error) {
	versions := []*recoveryVersion{initial}
	var finished *recoveryVersion
	for len(versions) > 0 {
		if err := r.p.tick(); err != nil {
			return nil, err
		}
		index := 0
		for i := 1; i < len(versions); i++ {
			if versions[i].top.position.byte < versions[index].top.position.byte {
				index = i
			}
		}
		v := versions[index]
		versions = append(versions[:index], versions[index+1:]...)
		if finished != nil && versionCost(v) > finished.cost {
			r.drop(v)
			continue
		}
		next, err := r.advance(v)
		if err != nil {
			return nil, err
		}
		for _, candidate := range next {
			if candidate.root >= 0 {
				r.drop(candidate)
				if finished == nil || preferRecoveryCost(candidate.cost, finished.cost) {
					finished = candidate
					r.bestFinished = candidate.cost
				}
			} else {
				versions = append(versions, candidate)
			}
		}
		versions, err = r.condense(versions)
		if err != nil {
			return nil, err
		}
		if len(versions) > 0 && versions[0].paused {
			v = versions[0]
			peers := make([]*recoveryVersion, 0, len(versions)-1)
			for _, other := range versions[1:] {
				if other.paused {
					r.drop(other)
				} else {
					peers = append(peers, other)
				}
			}
			v.paused = false
			recovered, recoveryErr := r.handleError(v, v.lookahead)
			err = recoveryErr
			if err != nil {
				return nil, err
			}
			versions = append(peers, recovered...)
			// EOF recovery can finish immediately, before another scheduler turn.
			active := versions[:0]
			for _, candidate := range versions {
				if candidate.root >= 0 {
					r.drop(candidate)
					if finished == nil || preferRecoveryCost(candidate.cost, finished.cost) {
						finished = candidate
						r.bestFinished = candidate.cost
					}
				} else {
					active = append(active, candidate)
				}
			}
			versions, err = r.condense(active)
			if err != nil {
				return nil, err
			}
		}
	}
	if finished == nil {
		return nil, &OperationalError{Message: "recovery exhausted all candidates"}
	}
	return r.publish(finished)
}

func (r *recovery) advance(v *recoveryVersion) ([]*recoveryVersion, error) {
	if r.p.reuse != nil {
		r.p.reuse.stats.ParserSteps++
	}
	r.p.position = v.position
	state := v.top.state
	lexState := state
	if lexState == recoveryErrorState {
		lexState = 0
	}
	lookahead, err := r.lex(lexState, v.skipped, state == recoveryErrorState)
	if err != nil {
		return nil, err
	}
	if lookahead.extra {
		if r.p.language.Symbols[lookahead.symbol].Named {
			if err := r.p.invalidateReuse("named-extra"); err != nil {
				return nil, err
			}
		}
		_, hasAction := r.p.actions[lexState][lookahead.symbol]
		if !hasAction || state == recoveryErrorState {
			if r.p.language.Symbols[lookahead.symbol].Named && !r.p.language.Symbols[lookahead.symbol].Hidden {
				value, err := r.p.shiftValue(lookahead)
				if err != nil {
					return nil, err
				}
				value.extra = true
				r.p.nodes[value.node].Extra = true
				v.top, err = r.push(v.top, value, state, lookahead.end)
				if err != nil {
					return nil, err
				}
			}
			v.position, v.skipped = lookahead.end, true
			return []*recoveryVersion{v}, nil
		}
	}
	if state == recoveryErrorState {
		return r.recoverError(v, lookahead)
	}
	action, ok := r.p.actions[state][lookahead.symbol]
	if !ok || lookahead.error {
		if err := r.p.invalidateReuse("syntax-recovery"); err != nil {
			return nil, err
		}
		v.paused = true
		v.lookahead = lookahead
		return []*recoveryVersion{v}, nil
	}
	switch action.Kind {
	case table.Shift:
		if lookahead.eof || lookahead.end.byte <= lookahead.start.byte {
			return nil, &OperationalError{Message: "table requested a non-progressing recovery shift"}
		}
		if reused, err := r.reuseSubtree(v); err != nil {
			return nil, err
		} else if reused {
			return []*recoveryVersion{v}, nil
		}
		value, err := r.p.shiftValue(lookahead)
		if err != nil {
			return nil, err
		}
		if r.p.reuse != nil {
			value.entryState, value.entrySkipped = state, v.skipped
		}
		v.top, err = r.push(v.top, value, action.Value, lookahead.end)
		if err != nil {
			return nil, err
		}
		v.position, v.skipped = lookahead.end, false
	case table.Reduce:
		return r.reduce(v, action.Value, lookahead.start)
	case table.Accept:
		if !lookahead.eof {
			return nil, &OperationalError{Message: "table accepted before end of input"}
		}
		if err := r.accept(v, false); err != nil {
			return nil, err
		}
	default:
		return nil, &OperationalError{Message: "unsupported recovery action"}
	}
	return []*recoveryVersion{v}, nil
}

func (r *recovery) addExternal(target *fragment, value *semanticValue) error {
	if value.extra {
		if err := r.p.addFragmentSegment(); err != nil {
			return err
		}
		appendSegment(target, &fragmentSegment{value: value})
	} else if value.external != nil && value.external.first != nil {
		if err := r.p.addFragmentSegment(); err != nil {
			return err
		}
		appendSegment(target, &fragmentSegment{nested: value.external})
	}
	if value.extra && value.external != nil && value.external.first != nil {
		if err := r.p.addFragmentSegment(); err != nil {
			return err
		}
		appendSegment(target, &fragmentSegment{nested: value.external})
	}
	return nil
}

func (r *recovery) parent(production table.Production, values []*semanticValue, at cursor) (*semanticValue, error) {
	structural := make([]*semanticValue, 0, len(values))
	external := &fragment{}
	extraCost, extraCount, extraVisible := 0, 0, 0
	for _, value := range values {
		if err := r.p.tick(); err != nil {
			return nil, err
		}
		if err := r.addExternal(external, value); err != nil {
			return nil, err
		}
		if value.extra {
			extraCost += value.errorCost
			extraCount += value.nodeCount
			extraVisible += value.visibleCount
			continue
		}
		structural = append(structural, value)
	}
	if len(structural) != len(production.Body) {
		return nil, &OperationalError{Message: "graph reduction has an invalid structural child count"}
	}
	value, err := r.p.buildReduction(production, structural, at)
	if err != nil {
		return nil, err
	}
	value.external = external
	value.childCount = len(values)
	value.errorCost += extraCost
	value.nodeCount += extraCount
	if r.p.language.Symbols[production.Head].Hidden {
		value.visibleCount += extraVisible
	}
	return value, nil
}

func (r *recovery) reduce(v *recoveryVersion, index int, at cursor) ([]*recoveryVersion, error) {
	if err := r.p.tick(); err != nil {
		return nil, err
	}
	production := r.p.language.Productions[index]
	slices, err := r.pop(v.top, len(production.Body))
	if err != nil {
		return nil, err
	}
	if len(slices) == 0 {
		return nil, &OperationalError{Message: "graph reduction would pop the initial parser state"}
	}
	type reduced struct {
		base     *recoveryStackNode
		value    *semanticValue
		trailing []*semanticValue
	}
	parents := make([]reduced, 0)
	byBase := make(map[*recoveryStackNode]int)
	for _, slice := range slices {
		if err := r.p.tick(); err != nil {
			return nil, err
		}
		end := len(slice.values)
		for end > 0 && slice.values[end-1].extra {
			if err := r.p.tick(); err != nil {
				return nil, err
			}
			end--
		}
		value, err := r.parent(production, slice.values[:end], at)
		if err != nil {
			return nil, err
		}
		if err := r.p.captureReuse(value); err != nil {
			return nil, err
		}
		if existing, ok := byBase[slice.base]; ok {
			if preferRecoveryCost(value.errorCost, parents[existing].value.errorCost) {
				parents[existing] = reduced{slice.base, value, slice.values[end:]}
			}
		} else {
			byBase[slice.base] = len(parents)
			parents = append(parents, reduced{slice.base, value, slice.values[end:]})
		}
	}
	next := make([]*recoveryVersion, 0, len(parents))
	for i, parent := range parents {
		candidate := v
		if i > 0 {
			candidate, err = r.fork(v)
			if err != nil {
				return nil, err
			}
			if candidate == nil {
				break
			}
		}
		state, ok := r.p.gotos[parent.base.state][production.Head]
		if !ok {
			return nil, &OperationalError{Message: "graph reduction has no goto for its endpoint"}
		}
		candidate.top, err = r.push(parent.base, parent.value, state, parent.value.end)
		if err != nil {
			return nil, err
		}
		for _, extra := range parent.trailing {
			candidate.top, err = r.push(candidate.top, extra, state, extra.end)
			if err != nil {
				return nil, err
			}
		}
		next = append(next, candidate)
	}
	return r.mergeCompatible(next)
}

func (r *recovery) potentialReductions(v *recoveryVersion, lookahead int) ([]*recoveryVersion, error) {
	queue := []*recoveryVersion{v}
	result := make([]*recoveryVersion, 0)
	for len(queue) > 0 {
		if err := r.step(); err != nil {
			return nil, err
		}
		current := queue[0]
		queue = queue[1:]
		state := current.top.state
		reductions := make([]int, 0)
		seen := make(map[int]bool)
		canShift := false
		for _, action := range r.p.language.States[state].Actions {
			if err := r.p.tick(); err != nil {
				return nil, err
			}
			if (lookahead >= 0 && action.Symbol != lookahead) || (lookahead < 0 && action.Symbol == 0) {
				continue
			}
			if action.Kind == table.Reduce && len(r.p.language.Productions[action.Value].Body) > 0 && !seen[action.Value] {
				seen[action.Value] = true
				reductions = append(reductions, action.Value)
			} else if action.Kind == table.Shift || action.Kind == table.Accept {
				canShift = true
			}
		}
		if err := sortWithWork(r.p, reductions, func(i, j int) bool { return r.p.language.Productions[i].Head > r.p.language.Productions[j].Head }); err != nil {
			return nil, err
		}
		if canShift || (len(reductions) == 0 && lookahead < 0) {
			result = append(result, current)
		}
		usedCurrent := false
		for i, index := range reductions {
			candidate := current
			if canShift || i < len(reductions)-1 {
				candidateErr := error(nil)
				candidate, candidateErr = r.fork(current)
				if candidateErr != nil {
					return nil, candidateErr
				}
				if candidate == nil {
					continue
				}
			} else {
				usedCurrent = true
			}
			reduced, err := r.reduce(candidate, index, candidate.position)
			if err != nil {
				return nil, err
			}
			queue = append(queue, reduced...)
		}
		if !canShift && !usedCurrent && len(reductions) > 0 {
			r.drop(current)
		}
		if !canShift && len(reductions) == 0 && lookahead >= 0 {
			r.drop(current)
		}
	}
	return r.mergeCompatible(result)
}

func (r *recovery) handleError(v *recoveryVersion, lookahead token) ([]*recoveryVersion, error) {
	potential, err := r.potentialReductions(v, -1)
	if err != nil {
		return nil, err
	}
	next := make([]*recoveryVersion, 0)
	didInsert := false
	for _, candidate := range potential {
		state := candidate.top.state
		if !lookahead.error && !didInsert {
			for symbol := 1; symbol < len(r.p.language.Symbols); symbol++ {
				if err := r.step(); err != nil {
					return nil, err
				}
				action, ok := r.p.actions[state][symbol]
				if !ok || action.Kind != table.Shift || action.Value == state || r.p.extra[symbol] {
					continue
				}
				following, ok := r.p.actions[action.Value][lookahead.symbol]
				if !ok || following.Kind != table.Reduce {
					continue
				}
				missing, err := r.fork(candidate)
				if err != nil {
					return nil, err
				}
				if missing == nil {
					break
				}
				anchor := candidate.top.position
				leaf, err := r.p.shiftValue(token{symbol: symbol, start: anchor, end: anchor})
				if err != nil {
					return nil, err
				}
				if leaf.node < 0 {
					r.drop(missing)
					continue
				}
				r.p.nodes[leaf.node].Missing = true
				r.p.nodes[leaf.node].HasError = true
				leaf.errorCost = costRecovery + costMissing
				missing.top, err = r.push(candidate.top, leaf, action.Value, anchor)
				if err != nil {
					return nil, err
				}
				admitted, err := r.potentialReductions(missing, lookahead.symbol)
				if err != nil {
					return nil, err
				}
				if len(admitted) > 0 {
					next = append(next, admitted...)
					didInsert = true
					break
				}
			}
		}
		candidate.top, err = r.push(candidate.top, nil, recoveryErrorState, candidate.top.position)
		if err != nil {
			return nil, err
		}
		candidate.lastErrorCount = candidate.top.count
	}
	// All error discontinuities converge before the shared summary is taken.
	errorVersions, err := r.mergeCompatible(potential)
	if err != nil {
		return nil, err
	}
	for _, candidate := range errorVersions {
		candidate.summary, err = r.summary(candidate.top)
		if err != nil {
			return nil, err
		}
		recovered, err := r.recoverError(candidate, lookahead)
		if err != nil {
			return nil, err
		}
		next = append(next, recovered...)
	}
	return next, nil
}

func (r *recovery) recoverError(v *recoveryVersion, lookahead token) ([]*recoveryVersion, error) {
	if err := r.step(); err != nil {
		return nil, err
	}
	next := make([]*recoveryVersion, 0)
	if !lookahead.error {
		for _, entry := range v.summary {
			if err := r.step(); err != nil {
				return nil, err
			}
			if entry.state == recoveryErrorState || entry.position.byte == v.top.position.byte {
				continue
			}
			estimate := versionCost(v) + entry.depth*costSkippedTree +
				(v.top.position.byte-entry.position.byte)*costSkippedByte + (v.top.position.point.row-entry.position.point.row)*costSkippedLine
			better, err := r.betterVersionExists(v, false, estimate)
			if err != nil {
				return nil, err
			}
			if better {
				break
			}
			if _, ok := r.p.actions[entry.state][lookahead.symbol]; !ok {
				continue
			}
			depth := entry.depth
			if versionProgress(v) > 0 {
				depth++
			}
			slices, err := r.pop(v.top, depth)
			if err != nil {
				return nil, err
			}
			found := false
			seenBase := make(map[*recoveryStackNode]bool)
			for _, slice := range slices {
				if err := r.p.tick(); err != nil {
					return nil, err
				}
				if slice.base.state != entry.state || seenBase[slice.base] {
					continue
				}
				seenBase[slice.base] = true
				recovered, err := r.fork(v)
				if err != nil {
					return nil, err
				}
				if recovered == nil {
					break
				}
				recovered.top = slice.base
				recovered.summary = nil
				// recover_to_state also removes a prior ERROR at the endpoint.
				// Its contents become an internal repeat, so the new grouping
				// refunds/recharges one extent rather than nesting penalties.
				for _, link := range recovered.top.links {
					if err := r.p.tick(); err != nil {
						return nil, err
					}
					if link.value == nil || (link.value.symbol != -1 && !link.value.repeat) {
						continue
					}
					recovered.top = link.previous
					if len(link.value.errorChildren) > 0 {
						nested, err := r.makeError(link.value.errorChildren, link.value.start, link.value.end, true, false)
						if err != nil {
							return nil, err
						}
						values := make([]*semanticValue, 0, len(slice.values)+1)
						values = append(values, nested)
						for _, value := range slice.values {
							if err := r.p.tick(); err != nil {
								return nil, err
							}
							values = append(values, value)
						}
						slice.values = values
					}
					break
				}
				end := len(slice.values)
				for end > 0 && slice.values[end-1].extra {
					if err := r.p.tick(); err != nil {
						return nil, err
					}
					end--
				}
				if end > 0 {
					value, err := r.makeError(slice.values[:end], entry.position, v.position, false, true)
					if err != nil {
						return nil, err
					}
					recovered.top, err = r.push(recovered.top, value, entry.state, value.end)
					if err != nil {
						return nil, err
					}
				}
				for _, extra := range slice.values[end:] {
					recovered.top, err = r.push(recovered.top, extra, entry.state, extra.end)
					if err != nil {
						return nil, err
					}
				}
				next = append(next, recovered)
				found = true
			}
			if found {
				break
			}
		}
	}
	if lookahead.eof {
		if err := r.accept(v, true); err != nil {
			return nil, err
		}
		return append(next, v), nil
	}
	if len(next) > 0 && r.live > maxVersions {
		r.drop(v)
		return next, nil
	}
	estimate := versionCost(v) + costSkippedTree + (lookahead.end.byte-v.top.position.byte)*costSkippedByte +
		(lookahead.end.point.row-v.top.position.point.row)*costSkippedLine
	better, err := r.betterVersionExists(v, false, estimate)
	if err != nil {
		return nil, err
	}
	if better {
		r.drop(v)
		return next, nil
	}
	var value *semanticValue
	err = nil
	if lookahead.error {
		value, err = r.rawError(lookahead)
	} else {
		value, err = r.p.shiftValue(lookahead)
	}
	if err != nil {
		return nil, err
	}
	base := v.top
	values := []*semanticValue{}
	if versionProgress(v) > 0 {
		slices, err := r.pop(v.top, 1)
		if err != nil {
			return nil, err
		}
		if len(slices) > 0 {
			base = slices[0].base
			values = slices[0].values
		}
	}
	values = append(values, value)
	repeat, err := r.makeError(values, lookahead.start, lookahead.end, true, false)
	if err != nil {
		return nil, err
	}
	v.top, err = r.push(base, repeat, recoveryErrorState, lookahead.end)
	if err != nil {
		return nil, err
	}
	v.position, v.skipped = lookahead.end, false
	return append(next, v), nil
}

func (r *recovery) betterVersionExists(v *recoveryVersion, inError bool, cost int) (bool, error) {
	if r.bestFinished >= 0 && r.bestFinished <= cost {
		return true, nil
	}
	for other := range r.active {
		if err := r.p.tick(); err != nil {
			return false, err
		}
		if other == v || other.paused || other.top.position.byte < v.top.position.byte {
			continue
		}
		otherError, otherCost := versionInError(other), statusCost(other)
		if inError && !otherError && otherCost < cost {
			return true, nil
		}
		if !inError && otherError {
			continue
		}
		if otherCost < cost && (cost-otherCost)*(1+versionProgress(other)) > maxCostDifference {
			return true, nil
		}
		if otherCost < cost && compatibleNodes(other.top, v.top) {
			return true, nil
		}
	}
	return false, nil
}

func (r *recovery) accept(v *recoveryVersion, fallback bool) error {
	slices, err := r.pop(v.top, -1)
	if err != nil {
		return err
	}
	bestCost := -1
	for _, slice := range slices {
		if err := r.p.tick(); err != nil {
			return err
		}
		var value *semanticValue
		if fallback {
			value, err = r.makeError(slice.values, cursor{}, v.position, false, false)
			if err != nil {
				return err
			}
		} else {
			for _, candidate := range slice.values {
				if err := r.p.tick(); err != nil {
					return err
				}
				if !candidate.extra {
					value = candidate
				}
			}
			if value == nil || value.symbol != r.p.language.Start || value.node < 0 {
				return &OperationalError{Message: "table accepted without a visible start node"}
			}
		}
		cost := 0
		if fallback {
			cost = value.errorCost
		} else {
			for _, child := range slice.values {
				if err := r.p.tick(); err != nil {
					return err
				}
				cost += child.errorCost
			}
		}
		if bestCost >= 0 && !preferRecoveryCost(cost, bestCost) {
			continue
		}
		external := &fragment{}
		for _, child := range slice.values {
			if err := r.p.tick(); err != nil {
				return err
			}
			if err := r.addExternal(external, child); err != nil {
				return err
			}
		}
		if fallback {
			external = value.external
		}
		children := []syntax.Child{}
		if external != nil {
			if err := r.p.appendFragmentChildren(&children, external, ""); err != nil {
				return err
			}
		}
		extras := make([]int, len(children))
		for index, child := range children {
			if err := r.p.tick(); err != nil {
				return err
			}
			extras[index] = child.Node
		}
		v.root, v.extras, v.cost = value.node, extras, cost
		bestCost = cost
	}
	if v.root < 0 {
		return &OperationalError{Message: "recovery could not assemble a completed tree"}
	}
	return nil
}

func (r *recovery) mergeCompatible(versions []*recoveryVersion) ([]*recoveryVersion, error) {
	kept := make([]*recoveryVersion, 0, len(versions))
	for _, v := range versions {
		if err := r.p.tick(); err != nil {
			return nil, err
		}
		merged := false
		for _, other := range kept {
			if err := r.p.tick(); err != nil {
				return nil, err
			}
			if !v.paused && !other.paused && v.position.byte == other.position.byte && v.skipped == other.skipped && compatibleNodes(v.top, other.top) {
				if err := r.mergeNodes(other.top, v.top); err != nil {
					return nil, err
				}
				if other.top.state == recoveryErrorState {
					other.lastErrorCount = other.top.count
				}
				r.drop(v)
				merged = true
				break
			}
		}
		if !merged {
			kept = append(kept, v)
		}
	}
	return kept, nil
}

func (r *recovery) condense(versions []*recoveryVersion) ([]*recoveryVersion, error) {
	var err error
	versions, err = r.mergeCompatible(versions)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(versions, func(i, j int) bool {
		left, right := versions[i], versions[j]
		if versionInError(left) != versionInError(right) {
			return !versionInError(left)
		}
		if statusCost(left) != statusCost(right) {
			return statusCost(left) < statusCost(right)
		}
		return left.serial < right.serial
	})
	kept := make([]*recoveryVersion, 0, maxVersions)
	for _, v := range versions {
		if err := r.p.tick(); err != nil {
			return nil, err
		}
		pruned := false
		for _, better := range kept {
			if statusCost(better) < statusCost(v) && ((!versionInError(better) && versionInError(v)) ||
				(statusCost(v)-statusCost(better))*(1+versionProgress(better)) > maxCostDifference) {
				pruned = true
				break
			}
		}
		if pruned || len(kept) == maxVersions {
			r.drop(v)
			continue
		}
		kept = append(kept, v)
	}
	if len(kept) > 0 && !kept[0].paused {
		active := kept[:0]
		for _, v := range kept {
			if v.paused {
				r.drop(v)
			} else {
				active = append(active, v)
			}
		}
		kept = active
	}
	return kept, nil
}
