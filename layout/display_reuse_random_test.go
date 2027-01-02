package layout

import (
	"os"
	"strconv"
	"testing"
	"time"
)

// The random test for Options.Previous. Every seed makes a style sheet and a
// document (display_reuse_grammar_test.go) and edits both like a template host
// does. Each frame is laid out on top of the display before it and has to equal
// a layout from nothing: operations, paint order, owners, boxes, page breaks
// and the retained box tree. The previous display is released first, so
// anything the new one still borrows from it reads recycled memory and shows up
// as a difference.
//
// A longer run over other seeds:
//
//	BLINKLESS_REUSE_SEED=1000 BLINKLESS_REUSE_TIME=45s go test ./layout -run 'TestDisplayReuseRandom$' -v

// TestDisplayReuseRandom plays random scripts. It fails with the seed and the
// smallest script that still shows the difference.
func TestDisplayReuseRandom(t *testing.T) {
	t.Parallel()

	const steps = 12

	first, count, budget := int64(1), int64(40), time.Duration(0)

	if value := os.Getenv("BLINKLESS_REUSE_SEED"); value != "" {
		first, _ = strconv.ParseInt(value, 10, 64)
		count = 1
	}

	if value := os.Getenv("BLINKLESS_REUSE_TIME"); value != "" {
		budget, _ = time.ParseDuration(value)
	}

	start := time.Now()
	stats := &reuseRunStats{}
	seed := first

	for ; seed < first+count || time.Since(start) < budget; seed++ {
		script := newReuseScript(seed, steps)

		at, problem := script.play(stats)
		if problem == "" {
			continue
		}

		script.frames = script.frames[:at+1]
		small := script.reduce(time.Now().Add(10 * time.Second))
		_, reduced := small.play(&reuseRunStats{})
		t.Errorf("seed %d, step %d: %s\nreduced: %s\n%s", seed, at, problem, reduced, small)

		if os.Getenv("BLINKLESS_REUSE_KEEP") == "" {
			break
		}
	}

	t.Logf("seeds %d to %d: %+v", first, seed-1, *stats)

	if !t.Failed() && count > 1 &&
		(stats.reused*2 < stats.steps || stats.recolored == 0 || stats.moved == 0 || stats.cells == 0 || stats.patched == 0) {
		t.Errorf("the run is close to vacuous: %+v", *stats)
	}
}
