package layout

import (
	"strings"
	"testing"
)

// TestBlockEllipsisFitsTheLine checks that a clamped line gives up characters to
// make room for the marker. Appended past the line end, it was cut by
// overflow:hidden.
func TestBlockEllipsisFitsTheLine(t *testing.T) {
	t.Parallel()

	for width := 100; width <= 140; width += 4 {
		res := layoutHTML(t, `<html><body style="margin:0"><div style="width:`+itoa(width)+`px;font-size:16px;`+
			`line-clamp:2;overflow:hidden">alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu</div></body></html>`)

		for _, op := range opsOfKind(res, OpText) {
			if !strings.HasSuffix(op.Text, "…") {
				continue
			}

			if end := op.X + op.W; end > float64(width)*0.75+0.5 {
				t.Errorf("width %dpx: %q ends at %.2fpt, past %.2fpt", width, op.Text, end, float64(width)*0.75)
			}
		}
	}
}
