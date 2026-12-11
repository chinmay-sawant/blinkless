package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// TestDeadlineContextReportsExpiryWithoutTimer pins that Err reads the clock:
// the parent has no timer, yet an elapsed deadline is reported.
func TestDeadlineContextReportsExpiryWithoutTimer(t *testing.T) {
	t.Parallel()

	ctx := withClockDeadline(context.Background(), time.Hour)
	if err := ctx.Err(); err != nil {
		t.Fatalf("Err before deadline = %v, want nil", err)
	}

	ctx = withClockDeadline(context.Background(), -time.Second)
	if err := ctx.Err(); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Err after deadline = %v, want DeadlineExceeded", err)
	}

	parent, cancel := context.WithCancel(context.Background())
	cancel()

	if err := withClockDeadline(parent, time.Hour).Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Err of canceled parent = %v, want Canceled", err)
	}
}

// TestDeadlineContextStopsBusyLoop pins the case the clock check exists for.
// On js/wasm there is one thread and no preemption, so the timer goroutine of
// context.WithTimeout cannot run while a loop polls Err (measured: Err stays
// nil for the whole loop). Layout polls Err the same way. With the clock check
// the loop stops near the deadline on every platform.
func TestDeadlineContextStopsBusyLoop(t *testing.T) {
	t.Parallel()

	const (
		timeout = 100 * time.Millisecond
		guard   = 3 * time.Second
	)

	timer, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)

	ctx := withClockDeadline(timer, timeout)
	started := time.Now()
	spins := 0

	for ctx.Err() == nil && time.Since(started) < guard {
		spins++
	}

	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("Err = %v after %v and %d spins, want DeadlineExceeded", ctx.Err(), time.Since(started), spins)
	}

	if elapsed := time.Since(started); elapsed > guard/2 {
		t.Fatalf("busy loop ran %v, want it to stop near %v", elapsed, timeout)
	}
}

// TestMinOpJSONBytesIsALowerBound keeps the early output cap safe: a zero op
// must serialize to at least minOpJSONBytes.
func TestMinOpJSONBytesIsALowerBound(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(drawOpJSON{})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	if len(raw) < minOpJSONBytes {
		t.Fatalf("zero op serializes to %d bytes, below minOpJSONBytes %d", len(raw), minOpJSONBytes)
	}
}
