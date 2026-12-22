package layout

import (
	"bytes"
	"image/png"
	"testing"
)

// The alpha of an ordinary text color is the op's Alpha, as for fill-color.
func TestTextColorAlphaOnRuns(t *testing.T) {
	t.Parallel()

	cases := map[string]float64{
		"color:transparent":                                    0,
		"color:rgba(0,0,0,0)":                                  0,
		"-webkit-text-fill-color:transparent":                  0,
		"color:rgba(0,0,0,.3)":                                 0.3,
		"color:#ff000080":                                      0.5,
		"color:hsla(240,100%,50%,.5)":                          0.5,
		"--c:rgba(0,0,0,.25);color:var(--c)":                   0.25,
		"color:rgba(0,0,0,.5);opacity:.5":                      0.25,
		"color:red":                                            1,
		"color:rgba(0,0,0,.3);font-variant:small-caps":         0.3,
		"color:rgba(0,0,0,.3);text-overflow:fade;width:2000px": 0.3,
	}

	for style, want := range cases {
		res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;`+style+`">hi</p></body></html>`)
		ops := opsOfKind(res, OpText)

		if len(ops) == 0 {
			t.Fatalf("%s: no text ops", style)
		}

		for _, op := range ops {
			if got := op.Opacity(); !closeTo(got, want) {
				t.Errorf("%s: %q opacity %.3f, want %.3f", style, op.Text, got, want)
			}
		}
	}
}

// Color alpha inherits, a child color replaces it, and bullets, underlines and
// form control text carry it. A text shadow keeps the shadow color's alpha.
func TestTextColorAlphaInheritance(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0;color:rgba(0,0,0,.5)">`+
		`<p>par <span style="color:red">red</span> <span style="color:inherit">inh</span></p>`+
		`<ul><li>item</li></ul><p><u>under</u></p><p><s>struck</s></p><input type="text" value="field" style="border:0;width:120px;height:20px;color:rgba(0,0,0,.5)">`+
		`<p style="text-shadow:2px 2px 0 green">shade</p></body></html>`)
	seen := map[string]float64{}

	for _, op := range res.Ops {
		switch {
		case op.Kind == OpLine:
			if got := op.Opacity(); !closeTo(got, 0.5) {
				t.Errorf("decoration line opacity %.3f, want 0.5", got)
			}
		case (op.Kind == OpText || op.Kind == OpBullet) && !(op.Text == "shade" && op.G > 0):
			seen[op.Text] = op.Opacity()
		}
	}

	want := map[string]float64{"red": 1, "inh": 0.5, "item": 0.5, "under": 0.5, "field": 0.5, "shade": 0.5}

	for text, alpha := range want {
		if got, ok := seen[text]; !ok || !closeTo(got, alpha) {
			t.Errorf("%q opacity %.3f (found %v), want %.3f", text, got, ok, alpha)
		}
	}

	for _, op := range res.Ops {
		if op.Text == "shade" && op.G > 0 && op.Opacity() < 0.99 {
			t.Errorf("shadow opacity %.3f, want 1", op.Opacity())
		}
	}
}

// Under a gradient the run's color alpha does not fade the picture; it is
// reported apart. An outline that follows currentcolor takes it too.
func TestTextColorAlphaUnderGradientAndStroke(t *testing.T) {
	t.Parallel()

	grad := textPaintRun(t, "color:transparent;background:linear-gradient(red,blue);-webkit-background-clip:text")
	if got := grad.Opacity(); !closeTo(got, 1) {
		t.Errorf("gradient run opacity %.3f, want 1", got)
	}

	if got := grad.TextFlatAlpha(); !closeTo(got, 0) {
		t.Errorf("gradient flat alpha %.3f, want 0", got)
	}

	own := textPaintRun(t, "color:transparent;-webkit-text-stroke:1px red")
	if got := own.TextStrokeAlpha(); !closeTo(got, 1) {
		t.Errorf("own outline alpha %.3f, want 1", got)
	}

	current := textPaintRun(t, "color:rgba(0,0,0,.4);-webkit-text-stroke-width:1px")
	if got := current.TextStrokeAlpha(); !closeTo(got, 0.4) {
		t.Errorf("currentcolor outline alpha %.3f, want 0.4", got)
	}
}

// A tiled fill is composed over the run color with that color's alpha.
func TestTextColorAlphaUnderTiledFill(t *testing.T) {
	t.Parallel()

	op := textPaintRun(t, "color:transparent;fill-image:linear-gradient(red,blue);"+
		"fill-size:2px 2px;fill-repeat:no-repeat")

	fill, ok := op.TextFillImage()
	if !ok {
		t.Fatal("no fill image")
	}

	data, width, height := fill.ImageBytes()

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	if _, _, _, alpha := img.At(width-1, height-1).RGBA(); alpha != 0 {
		t.Errorf("pixel outside the tile has alpha %d, want 0", alpha)
	}
}
