package layout

import "testing"

// TestImagePercentHeightUsesDefiniteBox pins percentage heights on inline
// replaced images: height:100% resolves against the containing block content
// height, not the intrinsic aspect ratio. Chrome gives the fixture-64 row 67/68
// image 68x36px inside a 72x40 border-box frame and the fixture-59 gallery
// image the full 250px item height.
func TestImagePercentHeightUsesDefiniteBox(t *testing.T) {
	t.Parallel()

	t.Run("fixture64 border-box frame", func(t *testing.T) {
		t.Parallel()

		res := layoutHTMLWithImages(t,
			`<html style="margin:0"><body style="margin:0">`+
				`<div id="frame" style="box-sizing:border-box;width:72px;height:40px;border:2px solid #036;overflow:hidden;">`+
				`<img src="x.png" style="width:100%;height:100%;object-fit:cover;"></div>`+
				`</body></html>`, tinyPNG(40, 10), "")
		frame := boxByID(t, res, "frame")
		if frame == nil {
			t.Fatal("missing #frame")
		}

		imgs := opsOfKind(res, OpImage)
		if len(imgs) != 1 {
			t.Fatalf("image ops = %d, want 1", len(imgs))
		}

		wantW, wantH := pxToPt(68), pxToPt(36)
		if !near(imgs[0].W, wantW) || !near(imgs[0].H, wantH) {
			t.Errorf("cover paint = %.2fx%.2fpt (%.1fx%.1fpx), want 68x36px",
				imgs[0].W, imgs[0].H, imgs[0].W/ptPerCSSPx, imgs[0].H/ptPerCSSPx)
		}

		if !near(imgs[0].X, frame.x+pxToPt(2)) || !near(imgs[0].Y, frame.y+pxToPt(2)) {
			t.Errorf("cover origin = (%.2f,%.2f), want content-box origin (%.2f,%.2f)",
				imgs[0].X, imgs[0].Y, frame.x+pxToPt(2), frame.y+pxToPt(2))
		}
	})

	t.Run("fixture59 gallery item", func(t *testing.T) {
		t.Parallel()

		res := layoutHTMLWithImages(t,
			`<html style="margin:0"><body style="margin:0">`+
				`<div style="box-sizing:border-box;width:400px;height:250px;overflow:hidden;">`+
				`<img src="x.png" style="width:100%;height:100%;object-fit:cover;"></div>`+
				`</body></html>`, tinyPNG(160, 48), "")

		imgs := opsOfKind(res, OpImage)
		if len(imgs) != 1 {
			t.Fatalf("image ops = %d, want 1", len(imgs))
		}

		wantW, wantH := pxToPt(400), pxToPt(250)
		if !near(imgs[0].W, wantW) || !near(imgs[0].H, wantH) {
			t.Errorf("gallery cover paint = %.2fx%.2fpt (%.1fx%.1fpx), want 400x250px",
				imgs[0].W, imgs[0].H, imgs[0].W/ptPerCSSPx, imgs[0].H/ptPerCSSPx)
		}
	})
}
