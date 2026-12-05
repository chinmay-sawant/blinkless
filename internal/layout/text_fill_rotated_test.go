package layout

import (
	"math"
	"testing"
)

// A quarter-turned run (writing-mode: vertical-rl or vertical-lr, RotateDeg
// -90) keeps its fill-image and stroke-image. The rectangle is stored in the
// run's own unrotated text space, relative to its baseline origin: it spans
// the run's advance and the line's ascent and descent, and the host turns it
// with the glyphs.

func TestTextFillQuarterTurnedRunKeepsGradient(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		res := layoutHTML(t, `<html><body style="margin:0"><div style="width:80px;height:200px;margin:0;color:#000;`+
			`font-size:20px;writing-mode:`+mode+`;-webkit-text-stroke:2px #111;`+
			`fill-image:linear-gradient(90deg,#ef4444,#2563eb);`+
			`stroke-image:linear-gradient(90deg,#10b981,#f59e0b)">Gradient</div></body></html>`)

		_, run, found := textOpIndex(res, "Gradient")
		if !found {
			t.Fatalf("%s: no text op", mode)
		}

		if run.RotateDeg != -90 {
			t.Fatalf("%s: RotateDeg = %v, want -90", mode, run.RotateDeg)
		}

		for name, read := range map[string]func() (Op, bool){
			"fill": run.TextFillImage, "stroke": run.TextStrokeFillImage,
		} {
			img, ok := read()
			if !ok {
				t.Fatalf("%s: rotated run lost its %s gradient", mode, name)
			}

			// Unrotated text space: the rectangle starts at the origin's x,
			// is as wide as the run, and reaches above and below the
			// baseline by the font's ascent and descent.
			if math.Abs(img.X-run.X) > 0.01 || math.Abs(img.W-run.W) > 0.01 {
				t.Errorf("%s %s: rectangle x=%.2f w=%.2f, want x=%.2f w=%.2f", mode, name, img.X, img.W, run.X, run.W)
			}

			if img.Y >= run.Y || img.Y+img.H <= run.Y || img.H < 15*0.75 {
				t.Errorf("%s %s: rectangle y=%.2f h=%.2f does not straddle the baseline %.2f", mode, name, img.Y, img.H, run.Y)
			}
		}
	}
}
