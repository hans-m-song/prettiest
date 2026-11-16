package parse

import (
	"context"
	"fmt"
	"strings"

	"prettiest/internal/syntax"
)

// IncompleteError reports syntax the B01 deterministic runtime could not
// parse. B01 deliberately does not construct recovery trees.
type IncompleteError struct {
	Byte       int
	Point      syntax.Point
	Unexpected string
	Expected   []string
}

func (e *IncompleteError) Error() string {
	message := fmt.Sprintf(
		"incomplete parse at row %d, byte column %d (byte %d): unexpected %s",
		e.Point.Row,
		e.Point.Column,
		e.Byte,
		e.Unexpected,
	)
	if len(e.Expected) > 0 {
		message += "; expected " + strings.Join(e.Expected, ", ")
	}
	return message + "; recovery not implemented in B01"
}

type BudgetExceededError struct {
	Limit   string
	Maximum int
}

func (e *BudgetExceededError) Error() string {
	return fmt.Sprintf("parse budget exceeded: %s limit is %d", e.Limit, e.Maximum)
}

type CancelledError struct {
	Cause error
}

func (e *CancelledError) Error() string {
	return "parse cancelled: " + e.Cause.Error()
}

func (e *CancelledError) Unwrap() error {
	return e.Cause
}

type OperationalError struct {
	Message string
}

func (e *OperationalError) Error() string {
	return e.Message
}

func cancellation(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return &CancelledError{Cause: err}
	}
	return nil
}
