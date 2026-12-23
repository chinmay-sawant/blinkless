package layout

import (
	"math"
	"testing"
)

// Rows of a collapsed table share their borders, as in Chrome: the row pitch is
// content plus padding plus one border, not two.
func TestCollapsedRowsShareBorders(t *testing.T) {
	t.Parallel()

	pitch := func(collapse, cellCSS string) float64 {
		t.Helper()

		res := layoutHTML(t, `<html><body><table><tr><td>a</td></tr><tr><td>b</td></tr></table></body></html>`,
			sheet(t, "body{margin:0;font-size:10pt}table{border-collapse:"+collapse+
				";border-spacing:0}td{padding:0;line-height:12pt;"+cellCSS+"}"))

		var ys []float64

		for _, op := range res.Ops {
			if op.Kind == OpText {
				ys = append(ys, op.Y)
			}
		}

		if len(ys) != 2 {
			t.Fatalf("text ops=%d, want 2", len(ys))
		}

		return ys[1] - ys[0]
	}

	for name, tc := range map[string]struct {
		collapse, css string
		want          float64
	}{
		"collapse all sides":   {"collapse", "border:2pt solid", 14},
		"collapse bottom only": {"collapse", "border-bottom:2pt solid", 14},
		"separate":             {"separate", "border:2pt solid", 16},
	} {
		if got := pitch(tc.collapse, tc.css); math.Abs(got-tc.want) > 0.01 {
			t.Errorf("%s: row pitch = %v, want %v", name, got, tc.want)
		}
	}
}
