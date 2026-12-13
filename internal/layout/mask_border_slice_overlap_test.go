package layout

import (
	"bytes"
	"image/png"
	"testing"
)

// A slice larger than half the box makes the middle band empty but must not
// make the top slice swallow the bottom one: both edge bars and all four
// corners still draw.
func TestMaskBorderOverlappingSlicesKeepBothEdges(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="box-sizing:border-box;width:120px;height:38px;border:5px solid #123;mask-border:linear-gradient(90deg,#1f4b99,#f2b705) 30"></div></body></html>`)
	group := onlyMaskBorderGroup(t, res)

	img, err := png.Decode(bytes.NewReader(group.Mask.RasterBytes()))
	if err != nil {
		t.Fatal(err)
	}

	bounds := img.Bounds()
	opaque := func(x, y int) bool {
		_, _, _, a := img.At(x, y).RGBA()

		return a > 0
	}

	last := bounds.Dy() - 1
	mid := bounds.Dx() / 2

	if !opaque(mid, 0) || !opaque(mid, last) {
		t.Fatalf("top and bottom edge bars must both be opaque (top=%v bottom=%v)", opaque(mid, 0), opaque(mid, last))
	}

	if !opaque(0, last) || !opaque(bounds.Dx()-1, last) || !opaque(0, 0) {
		t.Fatal("corners must be opaque")
	}

	if opaque(mid, bounds.Dy()/2) {
		t.Fatal("the middle must stay empty without fill")
	}
}
