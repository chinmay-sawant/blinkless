package layout

import (
	"math"
	"testing"
)

// Columns beside a vertical float follow its shape-outside contour rather than
// its margin box: here the shape is the top half of a 60pt float:left.
func TestVerticalFloatShapeOutside(t *testing.T) {
	t.Parallel()

	for _, shape := range []string{
		"inset(0 0 50% 0)",
		"polygon(0 0, 100% 0, 100% 50%, 0 50%)",
		"linear-gradient(to bottom, black 50%, transparent 50%)",
	} {
		src := `<html><body><div class="v"><span class="f" style="float:left;shape-outside:` + shape + `"></span>` +
			verticalFloatText + `</div></body></html>`
		beside := 0

		for _, op := range layoutHTML(t, src, sheet(t, verticalFloatCSS)).Ops {
			// The float is 45pt wide at the right edge of the 225pt block.
			if op.Kind != OpText || op.X < 185 {
				continue
			}

			beside++

			if math.Abs(op.Y-30) > 0.5 {
				t.Errorf("%s: column at x=%.1f starts at %.1f, want 30", shape, op.X, op.Y)
			}
		}

		if beside < 2 {
			t.Errorf("%s: %d columns beside the shape", shape, beside)
		}
	}
}

// The contour is turned with the columns: a shape covering the float's physical
// left half leaves the first column of vertical-rl at full length.
func TestVerticalFloatShapeAcrossColumns(t *testing.T) {
	t.Parallel()

	src := `<html><body><div class="v"><span class="f" style="float:left;shape-outside:inset(0 50% 0 0)"></span>` +
		verticalFloatText + `</div></body></html>`

	var starts []float64

	for _, op := range layoutHTML(t, src, sheet(t, verticalFloatCSS)).Ops {
		if op.Kind == OpText {
			starts = append(starts, op.Y)
		}
	}

	if len(starts) < 3 || starts[0] != 0 || math.Abs(starts[1]-60) > 0.5 {
		t.Errorf("column starts = %v, want 0 then 60", starts)
	}
}
