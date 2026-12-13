package layout

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestInlineSVGObjectViewBoxCropsRaster(t *testing.T) {
	t.Parallel()

	const bars = `<svg width="96" height="40" viewBox="0 0 200 100" style="object-view-box:%s">` +
		`<rect width="70" height="100" fill="#e4572e"/><rect x="70" width="60" height="100" fill="#f2b705"/>` +
		`<rect x="130" width="70" height="100" fill="#1f4b99"/></svg>`

	sample := func(viewBox string) (r, g, b uint32, w int) {
		res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
			sprintfBars(bars, viewBox)+`</body></html>`)

		for _, op := range res.Ops {
			if op.Kind != OpImage {
				continue
			}

			data, _, _ := op.ImageBytes()

			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}

			bd := img.Bounds()
			r, g, b, _ = img.At(bd.Min.X+bd.Dx()*3/10, bd.Min.Y+bd.Dy()/2).RGBA()

			return r >> 8, g >> 8, b >> 8, bd.Dx()
		}

		t.Fatal("no image op")

		return 0, 0, 0, 0
	}

	r0, _, _, w0 := sample("none")
	_, g1, _, w1 := sample("inset(0% 25% 0% 25%)")

	if r0 != 228 {
		t.Fatalf("uncropped sample point should be orange, got r=%d", r0)
	}

	if w1 >= w0 {
		t.Fatalf("cropped raster width %d should be below %d", w1, w0)
	}

	if g1 != 183 {
		t.Fatalf("cropped sample point should be yellow (orange bar cut away), got g=%d", g1)
	}
}

func sprintfBars(format, viewBox string) string {
	return strings.Replace(format, "%s", viewBox, 1)
}
