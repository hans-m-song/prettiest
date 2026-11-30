package jsonstream

import (
	"context"
	"io"
	"sync"

	"prettiest/internal/format"
	"prettiest/internal/parse"
)

const (
	parallelInputBytes = 1 << 20
	memberWorkers      = 2
	memberSlots        = 4
	pendingSourceBytes = 512 << 10
)

type memberJob struct {
	member member
	indent int
	result chan<- memberResult
}

type memberResult struct {
	text string
	err  error
}

type memberPool struct {
	jobs    chan memberJob
	results [memberSlots]chan memberResult
	cancel  context.CancelFunc
	workers sync.WaitGroup
}

func newMemberPool(ctx context.Context, source io.ReaderAt, size int64, prepared *parse.Prepared) *memberPool {
	ctx, cancel := context.WithCancel(ctx)
	pool := &memberPool{
		jobs:   make(chan memberJob, memberSlots),
		cancel: cancel,
	}
	for index := range pool.results {
		// A worker can always finish its one reserved slot, even when the
		// coordinator has stopped taking results after an error.
		pool.results[index] = make(chan memberResult, 1)
	}
	for range memberWorkers {
		pool.workers.Go(func() {
			worker := formatter{ctx: ctx, source: source, size: size, prepared: prepared}
			for job := range pool.jobs {
				if ctx.Err() != nil {
					return
				}
				text, err := worker.formatMember(job.member, job.indent, true)
				job.result <- memberResult{text: text, err: err}
			}
		})
	}
	return pool
}

func (pool *memberPool) stop() {
	pool.cancel()
	close(pool.jobs)
	pool.workers.Wait()
}

func (f *formatter) parallelMembers(scanner *objectScanner, depth int, prefix string) error {
	pool := f.members
	var pending [memberSlots]member
	var pendingBytes int64
	head, tail := 0, 0
	indent := (depth + 1) * format.IndentWidth
	publish := func() error {
		index := head % memberSlots
		current := pending[index]
		if err := f.emitMemberPrefix(current, prefix); err != nil {
			return err
		}
		select {
		case <-f.ctx.Done():
			return f.ctx.Err()
		case result := <-pool.results[index]:
			if result.err != nil {
				return result.err
			}
			if err := f.emit(result.text); err != nil {
				return err
			}
			head++
			pendingBytes -= current.end - current.keyStart
			return f.emit("\n")
		}
	}

	for {
		current, ok, scanErr := scanner.Next()
		sourceBytes := current.end - current.keyStart
		if scanErr == nil && ok && sourceBytes <= maxFragmentBytes {
			// Limit the source bytes admitted and reserve at most one
			// maxFragmentOutput render per slot.
			for tail-head == memberSlots || pendingBytes+sourceBytes > pendingSourceBytes {
				if err := publish(); err != nil {
					return err
				}
			}
			index := tail % memberSlots
			pending[index] = current
			pool.jobs <- memberJob{member: current, indent: indent, result: pool.results[index]}
			tail++
			pendingBytes += sourceBytes
			continue
		}

		// Drain before propagating a scanner error or reusing the pool in
		// a nested object. This preserves the first error in source order.
		for head < tail {
			if err := publish(); err != nil {
				return err
			}
		}
		if scanErr != nil || !ok {
			return scanErr
		}
		if err := f.writeMember(current, depth, prefix); err != nil {
			return err
		}
	}
}
