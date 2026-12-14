package layout

import (
	"strings"
	"testing"
)

func boxSnapTextY(t *testing.T, res *Result, text string) float64 {
	t.Helper()

	for _, op := range res.Ops {
		if op.Kind == OpText && strings.Contains(op.Text, text) {
			return op.Y
		}
	}

	t.Fatalf("no text op containing %q", text)

	return 0
}

// TestBoxSnapBlockStartShiftsToGrid: a normal-flow block child with
// box-snap: block-start inside a line-grid: create parent shifts down
// to the next grid line, and the following sibling moves with it. The
// same markup without a creator parent does not move.
func TestBoxSnapBlockStartShiftsToGrid(t *testing.T) {
	t.Parallel()

	rules := ".g{line-grid:create;font-size:12pt;line-height:20pt}" +
		".b{font-size:18pt;line-height:24pt}"
	body := `<div class="g"><p class="b">Beta</p><p>After</p></div>`
	src := `<html><body>` + body + `</body></html>`

	control := layoutHTML(t, src, sheet(t, rules))
	snapped := layoutHTML(t, src, sheet(t, rules+".b{box-snap:block-start}"))

	shift := boxSnapTextY(t, snapped, "Beta") - boxSnapTextY(t, control, "Beta")
	if shift <= 0 || shift >= 20 {
		t.Errorf("block-start shift = %.2f, want in (0, 20)", shift)
	}

	afterShift := boxSnapTextY(t, snapped, "After") - boxSnapTextY(t, control, "After")
	if diff := afterShift - shift; diff < -0.01 || diff > 0.01 {
		t.Errorf("following sibling shift = %.2f, want same as box shift %.2f", afterShift, shift)
	}

	noGrid := layoutHTML(t, src, sheet(t, ".b{font-size:18pt;line-height:24pt;box-snap:block-start}"))
	if drift := boxSnapTextY(t, noGrid, "Beta") - boxSnapTextY(t, control, "Beta"); drift < -0.01 || drift > 0.01 {
		t.Errorf("no-creator drift = %.2f, want 0", drift)
	}
}
