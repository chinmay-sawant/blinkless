package layout

import "testing"

// TestFixedStaticPosition: a fixed box without offsets stays where it would
// have been in the flow (CSS 2.1 section 10.3.7), not in the corner of the
// viewport.
func TestFixedStaticPosition(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	for _, tc := range []struct {
		name, css    string
		wantX, wantY float64
	}{
		{"no offsets", ``, 40, 130},
		{"margins", `margin: 5px 0 0 -10px;`, 30, 135},
		{"left", `left: 7px;`, 7, 130},
		{"top", `top: 7px;`, 40, 7},
		{"left and top", `left: 7px; top: 8px;`, 7, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><section><p></p><div></div></section></body></html>`,
				sheet(t, `body, p { margin: 0; } p { height: 100px; } section { padding: 30px 40px; }
					div { position: fixed; width: 50px; height: 20px; `+tc.css+` }`))

			box := findBox(t, res, "div")
			if x, y := box.x/pt, box.y/pt; !near(x, tc.wantX) || !near(y, tc.wantY) {
				t.Errorf("at %.1f,%.1f px, want %.0f,%.0f", x, y, tc.wantX, tc.wantY)
			}
		})
	}
}
