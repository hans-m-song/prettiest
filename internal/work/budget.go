// Package work shares a logical formatting-work budget across validation,
// document construction and rendering after parsing.
package work

import (
	"context"
	"fmt"
)

const Maximum = 32_000_000

type Budget struct {
	ctx       context.Context
	remaining int
}

func New(ctx context.Context) *Budget {
	return &Budget{ctx: ctx, remaining: Maximum}
}

func (b *Budget) Use(count int) error {
	if b == nil || b.ctx == nil {
		return fmt.Errorf("format work budget requires a context")
	}
	if err := b.ctx.Err(); err != nil {
		return err
	}
	if count < 0 {
		return fmt.Errorf("invalid negative formatting work count")
	}
	if count > b.remaining {
		return fmt.Errorf("format work budget exceeded: limit is %d", Maximum)
	}
	b.remaining -= count
	return nil
}
