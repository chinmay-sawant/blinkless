package layout

import "testing"

// Each <br> ends a line, so one on an empty line leaves a blank line, as in
// Chrome.
func TestLineBreakTagKeepsBlankLines(t *testing.T) {
	t.Parallel()

	gap := func(body string) float64 {
		res := layoutHTML(t, `<html><body style="margin:0;font:20px/40px sans-serif"><div>top</div><div>`+
			body+`</div><div>end</div></body></html>`)

		return textOpY(t, res, "end") - textOpY(t, res, "top")
	}

	line := gap("x") / 2

	for body, lines := range map[string]float64{
		"<br>x": 2, "x<br>": 1, "x<br><br>y": 3, "<br>": 1, "x<br> <div>y</div>": 2,
	} {
		if got := gap(body) / line; got < lines+0.9 || got > lines+1.1 {
			t.Errorf("%q: %.2f lines, want %.0f", body, got-1, lines)
		}
	}
}
