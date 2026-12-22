package layout

import (
	"bytes"
	"image/png"
	"testing"
)

// border-radius clips background images and gradients, not only the color.
func TestBackgroundImageFollowsBorderRadius(t *testing.T) {
	t.Parallel()

	for name, style := range map[string]string{
		"two color": "background:linear-gradient(135deg,red,blue)",
		"one axis":  "background:linear-gradient(red,blue)",
		"tiled":     "background:linear-gradient(red,blue);background-size:21px 21px",
	} {
		res := layoutHTML(t, `<div style="width:42px;height:42px;border-radius:50%;`+style+`"></div>`)
		images := opsOfKind(res, OpImage)

		if len(images) == 0 {
			t.Fatalf("%s: no image ops", name)
		}

		img, err := png.Decode(bytes.NewReader(images[0].Image))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		bounds := img.Bounds()
		if _, _, _, corner := img.At(0, 0).RGBA(); corner != 0 {
			t.Errorf("%s: corner alpha %d, want 0", name, corner)
		}

		if _, _, _, inner := img.At(bounds.Dx()-1, bounds.Dy()-1).RGBA(); name == "tiled" && inner != 0xffff {
			t.Errorf("%s: tile corner inside the circle has alpha %d, want opaque", name, inner)
		}

		// A circle needs enough pixels for a smooth edge.
		if name != "tiled" && bounds.Dx() < 100 {
			t.Errorf("%s: mask is %dpx wide", name, bounds.Dx())
		}
	}
}
