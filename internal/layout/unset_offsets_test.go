package layout

import "testing"

// TestUnsetOffsets: initial, unset and revert take an offset back to auto.
func TestUnsetOffsets(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	for _, tc := range []struct {
		name, css    string
		wantX, wantY float64
	}{
		{"auto", `left: 20px; left: auto;`, 40, 30},
		{"unset", `left: 20px; left: unset;`, 40, 30},
		{"initial", `left: 20px; left: initial;`, 40, 30},
		{"revert", `left: 20px; left: revert;`, 40, 30},
		{"top", `top: 5px; top: unset;`, 40, 30},
		{"the other side counts again", `left: 20px; right: 10px; left: unset;`, 340, 30},
		{"shorthand", `inset: 0; inset: unset;`, 40, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><section><div></div></section></body></html>`,
				sheet(t, `body { margin: 0; } section { position: relative; width: 320px; padding: 30px 40px; }
					div { position: absolute; width: 50px; height: 20px; `+tc.css+` }`))

			box := findBox(t, res, "div")
			if x, y := box.x/pt, box.y/pt; !near(x, tc.wantX) || !near(y, tc.wantY) {
				t.Errorf("at %.1f,%.1f px, want %.0f,%.0f", x, y, tc.wantX, tc.wantY)
			}
		})
	}
}
