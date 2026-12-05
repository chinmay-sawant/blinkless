package layout

import (
	"math"
	"testing"
)

// Space-separated color syntax and color alpha on fill-color, fill-image,
// stroke-color and stroke-image of HTML text. The alpha of the glyph fill is
// the op's Alpha (what Opacity() folds in); the alpha of the outline is
// TextStrokeAlpha.

// textPaintRun lays out one short run with a style and returns it.
func textPaintRun(t *testing.T, style string) Op {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;font-size:16px;`+style+`">hi</p></body></html>`)

	for _, op := range opsOfKind(res, OpText) {
		if op.Text == "hi" {
			return op
		}
	}

	t.Fatalf("no run for %q", style)

	return Op{}
}

func closeTo(got, want float64) bool { return math.Abs(got-want) <= 0.01 }

func TestTextPaintSpaceSeparatedColors(t *testing.T) {
	t.Parallel()

	green, blue := [3]float64{0, 1, 0}, [3]float64{0, 0, 1}

	cases := []struct {
		style string
		want  [3]float64
		alpha float64
	}{
		{"fill-color:rgb(0 255 0)", green, 1},
		{"fill-color:rgb(0 255 0 / 50%)", green, 0.5},
		{"fill-color:rgb(0 255 0/.25)", green, 0.25},
		{"fill-color:hsl(120 100% 50%)", green, 1},
		{"fill-color:hsl(240 100% 50% / 40%)", blue, 0.4},
		{"fill-image:rgb(0 255 0)", green, 1},
		{"fill-image:hsl(120deg 100% 50% / 30%)", green, 0.3},
		{"fill-color:rgba(0,255,0,.5)", green, 0.5},
		{"fill-color:hsla(120,100%,50%,.5)", green, 0.5},
		{"fill-color:#00ff0080", green, 0.5},
		{"fill-color:rgb(0, 255, 0)", green, 1},
	}

	for _, tc := range cases {
		op := textPaintRun(t, tc.style)

		if got := runColor(op); !closeTo(got[0], tc.want[0]) || !closeTo(got[1], tc.want[1]) ||
			!closeTo(got[2], tc.want[2]) {
			t.Errorf("%s: run color %v, want %v", tc.style, got, tc.want)
		}

		if got := op.Opacity(); !closeTo(got, tc.alpha) {
			t.Errorf("%s: opacity %.3f, want %.3f", tc.style, got, tc.alpha)
		}
	}
}

func TestTextPaintSpaceSeparatedStroke(t *testing.T) {
	t.Parallel()

	for style, want := range map[string]struct {
		color [3]float64
		alpha float64
	}{
		"stroke-color:rgb(0 255 0)":                     {[3]float64{0, 1, 0}, 1},
		"stroke-color:rgb(0 255 0 / 40%)":               {[3]float64{0, 1, 0}, 0.4},
		"stroke-color:hsl(240 100% 50% / .25)":          {[3]float64{0, 0, 1}, 0.25},
		"stroke-image:rgb(255 0 0 / 60%)":               {[3]float64{1, 0, 0}, 0.6},
		"stroke-color:rgba(255,0,0,.4)":                 {[3]float64{1, 0, 0}, 0.4},
		"stroke-color:#ff000066":                        {[3]float64{1, 0, 0}, 0.4},
		"stroke-image:url(none.png) rgb(0 0 255 / 50%)": {[3]float64{0, 0, 1}, 0.5},
	} {
		op := textPaintRun(t, "-webkit-text-stroke-width:1px;"+style)

		width, color, ok := op.TextStroke()
		if !ok || width <= 0 {
			t.Fatalf("%s: no outline", style)
		}

		if !closeTo(color[0], want.color[0]) || !closeTo(color[1], want.color[1]) ||
			!closeTo(color[2], want.color[2]) {
			t.Errorf("%s: outline color %v, want %v", style, color, want.color)
		}

		if got := op.TextStrokeAlpha(); !closeTo(got, want.alpha) {
			t.Errorf("%s: outline alpha %.3f, want %.3f", style, got, want.alpha)
		}

		// The outline paint does not fade the fill.
		if got := op.Opacity(); got != 1 {
			t.Errorf("%s: fill opacity %.3f, want 1", style, got)
		}
	}
}

func TestTextPaintAlphaTransparentKeepsTheOp(t *testing.T) {
	t.Parallel()

	op := textPaintRun(t, "fill-color:transparent")
	if got := op.Opacity(); got <= 0 || got > 1.0/255 {
		t.Errorf("transparent fill: opacity %v, want a value that paints as 0 but is not the unset 0", got)
	}

	op = textPaintRun(t, "-webkit-text-stroke-width:1px;stroke-color:transparent")
	if got := op.TextStrokeAlpha(); got <= 0 || got > 1.0/255 {
		t.Errorf("transparent outline: alpha %v, want below one 8-bit step", got)
	}
}

func TestTextPaintAlphaPrecedenceAndFallbacks(t *testing.T) {
	t.Parallel()

	// An opaque paint leaves the op as it was.
	if op := textPaintRun(t, "fill-color:#ff0000"); op.Alpha != 0 || op.Opacity() != 1 {
		t.Errorf("opaque fill-color changed the op alpha: %v", op.Alpha)
	}

	// An ordinary color rule on the element wins over the whole fill-color,
	// alpha included.
	if op := textPaintRun(t, "color:#0000ff;fill-color:rgba(255,0,0,.5)"); op.Opacity() != 1 || runColor(op) != ([3]float64{0, 0, 1}) {
		t.Errorf("own color lost to fill-color alpha: %v opacity %v", runColor(op), op.Opacity())
	}

	// fill-image over fill-color: the image's alpha wins.
	if op := textPaintRun(t, "fill-color:rgba(255,0,0,.9);fill-image:rgba(0,0,255,.3)"); !closeTo(op.Opacity(), 0.3) ||
		runColor(op) != ([3]float64{0, 0, 1}) {
		t.Errorf("fill-image over fill-color: color %v opacity %v", runColor(op), op.Opacity())
	}

	// The alpha of the fallback color under a gradient does not fade it.
	op := textPaintRun(t, "fill-color:rgba(255,0,0,.5);fill-image:linear-gradient(90deg,#f00,#00f)")
	if op.Opacity() != 1 {
		t.Errorf("fallback color alpha faded a gradient: %v", op.Opacity())
	}

	if _, ok := op.TextFillImage(); !ok {
		t.Error("gradient lost")
	}

	// A run opacity multiplies with the color alpha.
	op = textPaintRun(t, "fill-color:rgba(0,0,0,.5);opacity:.5")
	if got := op.Opacity(); !closeTo(got, 0.25) {
		t.Errorf("opacity and color alpha: %v", got)
	}
}

func TestTextPaintStrokeAlphaIsItsOwn(t *testing.T) {
	t.Parallel()

	// An outline with no paint of its own follows currentcolor (the run
	// color, not fill-color), so a translucent fill-color does not fade it.
	op := textPaintRun(t, "-webkit-text-stroke-width:1px;fill-color:rgba(0,255,0,.5)")

	_, color, ok := op.TextStroke()
	if !ok || color != ([3]float64{0, 0, 0}) {
		t.Errorf("outline color %v ok=%v, want the black run color", color, ok)
	}

	if got := op.TextStrokeAlpha(); got != 1 {
		t.Errorf("outline alpha %.3f, want 1", got)
	}

	if got := op.Opacity(); !closeTo(got, 0.5) {
		t.Errorf("fill opacity %.3f, want 0.5", got)
	}

	// A translucent outline paint and a translucent fill are independent.
	op = textPaintRun(t, "-webkit-text-stroke-width:1px;fill-color:rgba(0,255,0,.5);stroke-color:rgba(255,0,0,.25)")
	if !closeTo(op.Opacity(), 0.5) || !closeTo(op.TextStrokeAlpha(), 0.25) {
		t.Errorf("fill opacity %.3f outline alpha %.3f, want 0.5 and 0.25", op.Opacity(), op.TextStrokeAlpha())
	}

	// An outline color of its own, opaque, is not faded by the fill alpha.
	op = textPaintRun(t, "-webkit-text-stroke:1px #ff0000;fill-color:rgba(0,255,0,.5)")
	if got := op.TextStrokeAlpha(); got != 1 {
		t.Errorf("own outline color alpha %.3f, want 1", got)
	}

	// No stroke: no stroke alpha.
	if got := textPaintRun(t, "fill-color:rgba(0,255,0,.5)").TextStrokeAlpha(); got != 1 {
		t.Errorf("run without an outline: stroke alpha %v", got)
	}
}

func TestTextPaintAlphaIsPartOfOpEquality(t *testing.T) {
	t.Parallel()

	solid := textPaintRun(t, "-webkit-text-stroke-width:1px;stroke-color:#ff0000")
	faded := textPaintRun(t, "-webkit-text-stroke-width:1px;stroke-color:rgba(255,0,0,.5)")

	if sameExtraMeta(solid.opExtra, faded.opExtra) {
		t.Error("ops that differ in outline alpha compare equal")
	}
}
