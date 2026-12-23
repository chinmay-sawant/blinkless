package layout

import (
	"bytes"
	"image"
	"image/color"
	_ "image/png"
	"testing"
)

func TestWebkitMaskBoxImageWidthChangesBand(t *testing.T) {
	t.Parallel()

	render := func(widthVal string, fill bool) (*MaskBorder, image.Image) {
		slice := "1"
		// Without fill only mask-border leaves the center empty; the -webkit-
		// shorthand always fills.
		property := "mask-border"
		if fill {
			slice, property = "1 fill", "-webkit-mask-box-image"
		}
		doc := `<!DOCTYPE html><html><body style="margin:0">` +
			`<div id="t" style="width:120px;height:44px;border:6px solid #334155;box-sizing:border-box;` +
			property + `:linear-gradient(90deg,#000,rgba(0,0,0,0.1)) ` + slice + `;` +
			`-webkit-mask-box-image-width:` + widthVal + `;">MASK</div>` +
			`</body></html>`
		res := layoutHTML(t, doc)
		var grp *BlendGroup
		for i := range res.Ops {
			if res.Ops[i].BlendGroup != nil && res.Ops[i].BlendGroup.MaskBorder != nil {
				grp = res.Ops[i].BlendGroup
				break
			}
		}
		if grp == nil || grp.Mask == nil || grp.Mask.Raster == nil {
			t.Fatalf("width=%s: missing MaskBorder raster", widthVal)
		}
		img, _, err := image.Decode(bytes.NewReader(grp.Mask.Raster.ImageBytes))
		if err != nil {
			t.Fatalf("width=%s: decode raster: %v", widthVal, err)
		}
		return grp.MaskBorder, img
	}

	alphaAt := func(img image.Image, x int) uint8 {
		b := img.Bounds()
		y := b.Min.Y + b.Dy()/2
		return color.NRGBAModel.Convert(img.At(b.Min.X+x, y)).(color.NRGBA).A
	}

	mb14, img14 := render("14px", true)
	mb3, img3 := render("3px", true)

	if !near(mb14.Width[0], pxToPt(14)) || !near(mb3.Width[0], pxToPt(3)) {
		t.Fatalf("resolved widths = %.2fpt / %.2fpt, want %.2fpt / %.2fpt",
			mb14.Width[0], mb3.Width[0], pxToPt(14), pxToPt(3))
	}

	// With fill, 14px keeps the left 11px band at full alpha while 3px already fades at x=10.
	if a14, a3 := alphaAt(img14, 10), alphaAt(img3, 10); a14 <= a3+15 {
		t.Errorf("x=10 alpha: 14px=%d should exceed 3px=%d by >15", a14, a3)
	}
	// Right 11px band at x=80 is already at the right-slice alpha (~27) for 14px, higher for 3px.
	if a14, a3 := alphaAt(img14, 80), alphaAt(img3, 80); a3 <= a14+15 {
		t.Errorf("x=80 alpha: 3px=%d should exceed 14px=%d by >15", a3, a14)
	}

	// Without fill, x=5 is inside the 14px band (opaque) and outside the 3px band (transparent).
	_, noFill14 := render("14px", false)
	_, noFill3 := render("3px", false)
	if a14, a3 := alphaAt(noFill14, 5), alphaAt(noFill3, 5); a14 < 200 || a3 != 0 {
		t.Errorf("no-fill x=5 alpha: 14px=%d (want >=200), 3px=%d (want 0)", a14, a3)
	}
}
