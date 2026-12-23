package layout

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

// The text color paints over a background clipped to text, and under
// fill-image.
func TestClipTextColorPaintsOverGradient(t *testing.T) {
	t.Parallel()

	const clip = "background-image:linear-gradient(#00f,#00f);background-clip:text;"

	pixel := func(op Op) color.NRGBA {
		t.Helper()

		fill, ok := op.TextFillImage()
		if !ok {
			t.Fatal("run has no gradient")
		}

		img, err := png.Decode(bytes.NewReader(fill.Image))
		if err != nil {
			t.Fatal(err)
		}

		return color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	}

	half := textPaintRun(t, clip+"color:rgba(255,0,0,.5)")
	if got := pixel(half); got.R < 126 || got.R > 130 || got.B < 125 || got.B > 129 || got.A != 255 {
		t.Errorf("half red over blue = %v, want purple", got)
	}

	if got := half.TextFlatAlpha(); got > 0.01 {
		t.Errorf("flat alpha under the image = %v, want none", got)
	}

	if got := pixel(textPaintRun(t, clip+"color:transparent")); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("transparent color = %v, want blue", got)
	}

	opaque := textPaintRun(t, clip+"color:#f00")
	if _, ok := opaque.TextFillImage(); ok {
		t.Error("an opaque color must hide the gradient")
	}

	under := textPaintRun(t, "fill-image:linear-gradient(#00f,#00f);color:rgba(255,0,0,.5)")
	if got := pixel(under); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("fill-image = %v, want the color underneath", got)
	}
}
