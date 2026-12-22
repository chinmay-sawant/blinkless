package layout

import (
	"math"
	"testing"
)

// A column is a line box turned a quarter: the baseline lies half the leading
// plus the descent (ascent for sideways-lr, whose glyph tops point left) in
// from the column's left edge, and the text starts at the inline start of the
// box, as in Chrome.
func TestVerticalTextBaselineSitsInsideTheColumn(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"vertical-rl", "vertical-lr", "sideways-rl", "sideways-lr"} {
		for _, lineHeight := range []string{"1", "2.5"} {
			res := layoutHTML(t, `<html><body style="margin:0"><div id="v" style="writing-mode:`+mode+
				`;height:200pt;font-size:10pt;line-height:`+lineHeight+
				`"><a href="https://example.test/" style="text-decoration:underline;background:#ff0">gjpq</a></div></body></html>`)
			box := boxByID(t, res, "v")
			run := textOps(res)[0]
			ascent := float64(run.Font.Ascent()) * run.Size / float64(run.Font.UnitsPerEm())
			descent := -float64(run.Font.Descent()) * run.Size / float64(run.Font.UnitsPerEm())

			left, right, start := descent, ascent, box.y
			if mode == writingModeSidewaysLR {
				left, right, start = ascent, descent, box.y+box.height
			}

			want := box.x + (box.w-ascent-descent)/2 + left
			if !near(run.X, want) || !near(run.Y, start) {
				t.Errorf("%s/%s: run at %.2f,%.2f, want %.2f,%.2f (box %.2f..%.2f)",
					mode, lineHeight, run.X, run.Y, want, start, box.x, box.x+box.w)
			}

			for _, op := range res.Ops {
				switch {
				case op.Kind == OpFillRect && op.H == run.W, op.Kind == OpLinkURI:
					if !near(op.X, run.X-left) || !near(op.W, left+right) {
						t.Errorf("%s/%s: rect x=%.2f w=%.2f, run x=%.2f", mode, lineHeight, op.X, op.W, run.X)
					}
				case op.Kind == OpLine && op.W == 0:
					offset := -descent
					if mode == writingModeSidewaysLR {
						offset = descent
					}

					if !near(op.X, run.X+offset) {
						t.Errorf("%s/%s: underline x=%.2f, run x=%.2f", mode, lineHeight, op.X, run.X)
					}
				}
			}
		}
	}
}

// Runs of different sizes in one column share its baseline.
func TestSidewaysLRMixedSizesShareABaseline(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, sidewaysDoc("sideways-lr", "", `a <span style="font-size:20pt">Big</span>`))
	runs := textOps(res)

	if len(runs) < 2 || !near(runs[0].X, runs[len(runs)-1].X) {
		t.Fatalf("baselines differ: %+v", runs)
	}

	if math.Abs(runs[0].Size-runs[len(runs)-1].Size) < 1 {
		t.Fatal("want two sizes")
	}
}

// Content the column path does not cover still starts inside its box.
func TestVerticalFallbackRunStaysInsideTheBox(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"vertical-rl", "vertical-lr", "sideways-lr"} {
		res := layoutHTML(t, `<html><body style="margin:0"><div id="v" style="writing-mode:`+mode+
			`;height:200pt;width:40pt;font-size:10pt"><a href="https://example.test/" `+
			`style="mix-blend-mode:multiply">gjpq</a></div></body></html>`)
		box := boxByID(t, res, "v")
		run := textOps(res)[0]
		ascent := float64(run.Font.Ascent()) * run.Size / float64(run.Font.UnitsPerEm())
		descent := -float64(run.Font.Descent()) * run.Size / float64(run.Font.UnitsPerEm())

		left, right, top := run.X-descent, run.X+ascent, run.Y
		if mode == writingModeSidewaysLR {
			left, right, top = run.X-ascent, run.X+descent, run.Y-run.W
		}

		if left < box.x-0.01 || right > box.x+box.w+0.01 || !near(top, box.y) {
			t.Errorf("%s: ink %.2f..%.2f from %.2f, box %.2f..%.2f from %.2f",
				mode, left, right, top, box.x, box.x+box.w, box.y)
		}

		for _, op := range res.Ops {
			if op.Kind == OpLinkURI && (!near(op.X, left) || !near(op.Y, top) || !near(op.H, run.W)) {
				t.Errorf("%s: link %.2f,%.2f h=%.2f, run from %.2f,%.2f w=%.2f", mode, op.X, op.Y, op.H, left, top, run.W)
			}
		}
	}
}
