package layout

import (
	"math"
	"strings"
	"testing"
)

// lineStepYs returns the Y of each text op whose text starts with "Line".
func lineStepYs(t *testing.T, style string) []float64 {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="font-size:9pt;line-height:14px;`+style+
		`">Line one<br>Line two<br>Line three</div></body></html>`)

	var ys []float64

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpText && strings.HasPrefix(paintOp.Text, "Line") {
			ys = append(ys, paintOp.Y)
		}
	}

	return ys
}

// line-height-step rounds each line box up to a multiple of the step: 14px
// lines with a 30px step sit 30px (22.5pt) apart, and a step the line height
// already fits leaves the spacing alone.
func TestLineHeightStepRoundsLineBoxesUp(t *testing.T) {
	t.Parallel()

	plain := lineStepYs(t, "")
	stepped := lineStepYs(t, "line-height-step:30px;")
	exact := lineStepYs(t, "line-height-step:14px;")

	if len(plain) != 3 || len(stepped) != 3 || len(exact) != 3 {
		t.Fatalf("want 3 lines each, got plain=%d stepped=%d exact=%d", len(plain), len(stepped), len(exact))
	}

	if got := stepped[1] - stepped[0]; math.Abs(got-22.5) > 0.01 {
		t.Errorf("stepped line gap = %.3fpt, want 22.5pt (30px)", got)
	}

	if got, want := exact[1]-exact[0], plain[1]-plain[0]; math.Abs(got-want) > 0.01 {
		t.Errorf("step equal to the line height changed the gap: %.3f vs %.3f", got, want)
	}
}
