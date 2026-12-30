package layout

import "testing"

// TestShrinkToFitSeesMinWidth: a box sized by its content has room for the
// minimum width of the boxes in it.
func TestShrinkToFitSeesMinWidth(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	for _, tc := range []struct {
		name, css string
		want      float64
	}{
		{"inline-block in a float", `div { float: left; } b { display: inline-block; }`, 32},
		{"inline-flex in a float", `div { float: left; } b { display: inline-flex; }`, 32},
		{"flex in a float", `div { float: left; } b { display: flex; }`, 32},
		{"block in a float", `div { float: left; } b { display: block; }`, 32},
		{"inline-block in a flex item", `main { display: flex; } b { display: inline-block; }`, 32},
		{"inline-flex in a flex item", `main { display: flex; } b { display: inline-flex; }`, 32},
		{"flex item of a flex item", `main, div { display: flex; }`, 32},
		{"padding and margin", `div { float: left; } b { display: inline-block; padding: 0 5px; margin: 0 3px; }`, 48},
		{"border box", `div { float: left; } b { display: inline-block; padding: 0 5px; box-sizing: border-box; }`, 32},
		{"em", `div { float: left; } b { display: inline-block; font-size: 10px; min-width: 4em; }`, 40},
		{"less than the content", `div { float: left; } b { display: inline-block; min-width: 10px; }`, 20},
		{"no minimum on inline text", `div { float: left; } b { display: inline; }`, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><main><div><b><i></i></b></div></main></body></html>`,
				sheet(t, `b { min-width: 32px; } i { display: inline-block; width: 20px; height: 20px; } `+tc.css))

			if got := findBox(t, res, "div").w / pt; !near(got, tc.want) {
				t.Errorf("%.2fpx wide, want %.0fpx", got, tc.want)
			}
		})
	}
}
