package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

// objectFitStripePNG builds a 100x50 image with three vertical stripes:
// orange 0..34, yellow 35..64, blue 65..99. It matches the prop-034 row 422
// source picture so the cover crop stripes can be checked numerically.
func objectFitStripePNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	orange := color.RGBA{0xe4, 0x57, 0x2e, 0xff}
	yellow := color.RGBA{0xf2, 0xb7, 0x05, 0xff}
	blue := color.RGBA{0x1f, 0x4b, 0x99, 0xff}

	for y := range 50 {
		for x := range 100 {
			c := orange
			switch {
			case x >= 65:
				c = blue
			case x >= 35:
				c = yellow
			}

			img.Set(x, y, c)
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatalf("encode stripe PNG: %v", err)
	}

	return out.Bytes()
}

// TestObjectPositionCoverPercentFrameCropsLeftAndRight pins prop-034 row 422:
// a 100x50 image with width:100%; height:100%; object-fit:cover inside a
// 68x46 border-box frame (66x44 content box) must paint the 66x44 box, not the
// outer flex/table cell width, and object-position left/right must crop
// different source stripes (left crop starts at source x=0, right crop starts
// at source x=25).
func TestObjectPositionCoverPercentFrameCropsLeftAndRight(t *testing.T) {
	t.Parallel()

	src := objectFitStripePNG(t)
	html := `<html style="margin:0"><body style="margin:0">` +
		`<div class="pair" style="display:flex;gap:6px;width:225px;">` +
		`<div style="flex:1"><div id="left" style="box-sizing:border-box;width:68px;height:46px;border:1px solid #b8c0cc;overflow:hidden;">` +
		`<img id="left-img" src="x.png" style="width:100%;height:100%;display:block;object-fit:cover;object-position:left center;" alt="left">` +
		`</div></div>` +
		`<div style="flex:1"><div id="right" style="box-sizing:border-box;width:68px;height:46px;border:1px solid #b8c0cc;overflow:hidden;">` +
		`<img id="right-img" src="x.png" style="width:100%;height:100%;display:block;object-fit:cover;object-position:right center;" alt="right">` +
		`</div></div>` +
		`</div></body></html>`

	res := layoutHTMLWithImages(t, html, src, "x.png")
	leftFrame := boxByID(t, res, "left")
	rightFrame := boxByID(t, res, "right")

	images := map[string]Op{}
	for _, op := range opsOfKind(res, OpImage) {
		images[op.ImageAlt()] = op
	}

	left, okLeft := images["left"]
	right, okRight := images["right"]
	if !okLeft || !okRight {
		t.Fatalf("image ops missing: left=%v right=%v (got %d ops)", okLeft, okRight, len(images))
	}

	const (
		contentW    = 66 * ptPerCSSPx
		contentH    = 44 * ptPerCSSPx
		frameBorder = 1 * ptPerCSSPx
	)

	for name, check := range map[string]struct {
		op    Op
		frame *box
	}{
		"left":  {left, leftFrame},
		"right": {right, rightFrame},
	} {
		if !near(check.op.W, contentW) || !near(check.op.H, contentH) {
			t.Errorf("%s paint rect = %.3fx%.3fpt (%.2fx%.2fpx), want 66x44px (%.3fx%.3fpt)",
				name, check.op.W, check.op.H, check.op.W/ptPerCSSPx, check.op.H/ptPerCSSPx, contentW, contentH)
		}

		wantX := check.frame.x + frameBorder
		wantY := check.frame.y + frameBorder
		if !near(check.op.X, wantX) || !near(check.op.Y, wantY) {
			t.Errorf("%s paint origin = (%.3f,%.3f)pt, want content-box origin (%.3f,%.3f)pt",
				name, check.op.X, check.op.Y, wantX, wantY)
		}

		if check.op.ImgW != 75 || check.op.ImgH != 50 {
			t.Errorf("%s cropped payload = %dx%d, want 75x50 (66/88 of 100 source px by 50)",
				name, check.op.ImgW, check.op.ImgH)
		}
	}

	leftOrange, leftBlue := stripePixelCounts(t, left.Image)
	rightOrange, rightBlue := stripePixelCounts(t, right.Image)

	if leftOrange <= rightOrange+15 {
		t.Errorf("left orange columns = %d, right = %d; want left clearly wider by >15",
			leftOrange, rightOrange)
	}
	if rightBlue <= leftBlue+15 {
		t.Errorf("right blue columns = %d, left = %d; want right clearly wider by >15",
			rightBlue, leftBlue)
	}
	if leftOrange < 30 || rightBlue < 30 {
		t.Errorf("crop stripe counts left orange=%d right blue=%d, want both >=30",
			leftOrange, rightBlue)
	}
}

// stripePixelCounts counts orange and blue columns along the middle row of a
// decoded PNG payload.
func stripePixelCounts(t *testing.T, data []byte) (int, int) {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode cropped payload: %v", err)
	}

	bd := img.Bounds()
	y := bd.Min.Y + bd.Dy()/2
	orange, blue := 0, 0

	for x := bd.Min.X; x < bd.Max.X; x++ {
		r, g, b, _ := img.At(x, y).RGBA()
		switch {
		case r > 0xc000 && g < 0x8000:
			orange++
		case b > 0x8000 && r < 0x6000:
			blue++
		}
	}

	return orange, blue
}

// TestObjectViewBoxInsetStillCropsSVG pins prop-034 row 423 after the image
// containing-block sizing change: the inset right frame still crops the outer
// bars and draws middle yellow pixels over a narrower raster than the control.
func TestObjectViewBoxInsetStillCropsSVG(t *testing.T) {
	t.Parallel()

	frame := func(id, viewBox string) string {
		return `<div style="width:96px;height:40px;overflow:hidden;"><svg id="` + id + `" width="96" height="40" viewBox="0 0 200 100" style="display:block;object-fit:contain;object-view-box:` + viewBox + `;">` +
			`<rect width="70" height="100" fill="#e4572e"/><rect x="70" width="60" height="100" fill="#f2b705"/>` +
			`<rect x="130" width="70" height="100" fill="#1f4b99"/><circle cx="100" cy="50" r="26" fill="#fff"/></svg></div>`
	}

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		frame("plain", "none")+frame("cropped", "inset(0% 25% 0% 25%)")+
		`</body></html>`)

	imgs := opsOfKind(res, OpImage)
	if len(imgs) != 2 {
		t.Fatalf("OpImage count = %d, want 2", len(imgs))
	}

	plain, cropped := imgs[0], imgs[1]
	if cropped.ImgW >= plain.ImgW {
		t.Errorf("cropped raster width = %d, want below plain width %d", cropped.ImgW, plain.ImgW)
	}

	img, err := png.Decode(bytes.NewReader(cropped.Image))
	if err != nil {
		t.Fatalf("decode cropped SVG raster: %v", err)
	}

	bd := img.Bounds()
	r, g, _, _ := img.At(bd.Min.X+bd.Dx()*3/10, bd.Min.Y+bd.Dy()/2).RGBA()
	if math.Abs(float64(r>>8)-0xe4) < 8 && math.Abs(float64(g>>8)-0x57) < 8 {
		t.Fatalf("cropped SVG sample is still orange (r=%d g=%d), want middle yellow after side bars cut", r>>8, g>>8)
	}
}
