package main

import (
	"context"
	"time"
)

// deadlineContext makes Err report an expired deadline by reading the clock.
// A context.WithTimeout deadline is delivered by a timer goroutine, and the
// js/wasm runtime may not schedule that goroutine while layout loops, so a
// poll of Err would stay nil past the deadline. Layout and the SVG code only
// poll Err, so this keeps the timeout effective. The check is defensive: it
// costs one clock read per poll and changes nothing where the timer fires.
type deadlineContext struct {
	context.Context

	deadline time.Time
}

// withClockDeadline wraps ctx so Err also compares the clock with timeout.
func withClockDeadline(ctx context.Context, timeout time.Duration) deadlineContext {
	return deadlineContext{Context: ctx, deadline: time.Now().Add(timeout)}
}

// Err returns the wrapped context error, or context.DeadlineExceeded once
// the clock passes the deadline.
func (c deadlineContext) Err() error {
	if err := c.Context.Err(); err != nil {
		return err
	}

	if !time.Now().Before(c.deadline) {
		return context.DeadlineExceeded
	}

	return nil
}
