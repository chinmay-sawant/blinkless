package layout

import (
	"math"
	"testing"
)

// TestTailAdvancesMatchesTailRemaining pins that the one-pass table returns the
// per-index sums the per-line loop used to recompute, including across hard
// breaks and negative margins.
func TestTailAdvancesMatchesTailRemaining(t *testing.T) {
	t.Parallel()

	items := []inlineItem{
		{w: 10, marginL: 1, marginR: 2},
		{w: 20},
		{forceBreak: true, w: 99},
		{w: 5, marginL: -3},
		{w: 7, marginR: 4},
		{forceBreak: true},
		{w: 8},
	}

	got := tailAdvances(items, nil)
	if len(got) != len(items)+1 {
		t.Fatalf("len = %d, want %d", len(got), len(items)+1)
	}

	for i := range items {
		want, _ := tailRemaining(items, i)
		if math.Abs(got[i]-want) > 1e-9 {
			t.Errorf("tailAdvances[%d] = %v, want %v", i, got[i], want)
		}
	}

	// A reused buffer with leftover contents must be overwritten.
	again := tailAdvances(items[:2], got)
	if again[0] != 33 || again[2] != 0 {
		t.Errorf("reused buffer = %v, want [33 20 0]", again)
	}
}
