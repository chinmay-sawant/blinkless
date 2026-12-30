package layout

import "testing"

// TestShrinkToFitWidth: a float is as wide as the widest line in it, with an
// inline-block counted as one unit and the items of a flex row side by side.
func TestShrinkToFitWidth(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	for _, tc := range []struct {
		name, html, css string
		want            float64
	}{
		{"width", `<b></b><b></b>`, `b { width: 40px; }`, 80},
		{"min-width", `<b></b><b></b>`, `b { min-width: 40px; }`, 80},
		{"min-width with padding", `<b></b>`, `b { min-width: 40px; padding: 0 5px; margin: 0 3px; }`, 56},
		{"min-width border-box", `<b></b>`, `b { min-width: 40px; padding: 0 5px; box-sizing: border-box; }`, 40},
		{"min-width below the content", `<b><i></i></b>`, `b { min-width: 40px; } i { width: 70px; }`, 70},
		{"block inside", `<b><p></p></b><b><p></p></b>`, `p { width: 40px; margin: 0; }`, 80},
		{"two blocks inside", `<b><p></p><p></p></b><b><p></p></b>`, `p { width: 40px; margin: 0; }`, 80},
		{"padding around a block", `<b><p></p></b><i></i>`, `b { padding: 0 4px; } p { width: 40px; margin: 0; } i { width: 10px; }`, 58},
		{"flex row", `<p></p><p></p>`, `div { display: flex; } p { width: 40px; margin: 0; }`, 80},
		{"flex row with a gap", `<p></p><p></p>`, `div { display: flex; column-gap: 10px; } p { width: 40px; margin: 0; }`, 90},
		{"flex column", `<p></p><p></p>`, `div { display: flex; flex-direction: column; } p { width: 40px; margin: 0; }`, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><div>`+tc.html+`</div></body></html>`,
				sheet(t, `div { float: left; } b, i { display: inline-block; height: 10px; } `+tc.css))

			if got := findBox(t, res, "div").w / pt; !near(got, tc.want) {
				t.Errorf("%.1f px wide, want %.0f", got, tc.want)
			}
		})
	}
}
