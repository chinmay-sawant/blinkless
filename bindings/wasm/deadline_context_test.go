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
