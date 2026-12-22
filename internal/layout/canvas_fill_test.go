package layout

import "testing"

// Only the background color that propagates to the canvas is marked, so a
// paginating host can extend it over every page.
func TestCanvasFillMark(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		markup string
		red    float64
		count  int
	}{
		"body":  {`<body style="background:#f00;border:2px solid #00f">x</body>`, 1, 1},
		"html":  {`<html style="background:#800000"><body style="background:#f00">x</body></html>`, 128.0 / 255, 1},
		"plain": {`<body><div style="background:#f00">x</div></body>`, 0, 0},
	}

	for name, tc := range cases {
		res := layoutHTML(t, tc.markup)
		count := 0

		for _, op := range res.Ops {
			if !op.IsCanvasFill() {
				continue
			}

			count++

			if op.Kind != OpFillRect || !closeTo(op.R, tc.red) {
				t.Errorf("%s: canvas fill kind %v red %v", name, op.Kind, op.R)
			}
		}

		if count != tc.count {
			t.Errorf("%s: %d canvas fills, want %d", name, count, tc.count)
		}
	}
}
