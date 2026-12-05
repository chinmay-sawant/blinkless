package svg

import "testing"

// TestDashArrayIsInUserUnits pins that stroke-dasharray and stroke-dashoffset
// are drawn in user units whatever the stroke width. The canvas rasterizer
// alone draws them in stroke widths, so width 4 with "14 8" came out 56/32.
func TestDashArrayIsInUserUnits(t *testing.T) {
	t.Parallel()

	line := func(extra string) string {
		return `<line x1="0" y1="20" x2="120" y2="20" stroke="#000" stroke-width="4" stroke-dasharray="14 8"` + extra + `/>`
	}

	img := paintExtRaster(t, "dash_units", line(""))

	for _, c := range []struct {
		x       float64
		painted bool
	}{
		{7, true}, {18, false}, {29, true}, {40, false}, {51, true},
	} {
		if got := paintExtPainted(img, c.x, 20); got != c.painted {
			t.Errorf("width 4, dash 14 8: x=%v painted=%v, want %v", c.x, got, c.painted)
		}
	}

	shifted := paintExtRaster(t, "dash_units_offset", line(` stroke-dashoffset="5"`))

	for _, c := range []struct {
		x       float64
		painted bool
	}{
		{4, true}, {12, false}, {24, true},
	} {
		if got := paintExtPainted(shifted, c.x, 20); got != c.painted {
			t.Errorf("dashoffset 5: x=%v painted=%v, want %v", c.x, got, c.painted)
		}
	}
}
