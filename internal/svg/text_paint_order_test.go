package svg

import (
	"bytes"
	"image/png"
	"testing"
)

// textFillVisible rasterizes a bold stroked word and reports whether any pixel
// is the fill color: with stroke painted first the fill sits on top and shows.
func textFillVisible(t *testing.T, extra string) bool {
	t.Helper()

	src := `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="60" viewBox="0 0 200 60">` +
		`<text x="100" y="45" text-anchor="middle" font-family="Liberation Sans" font-size="44" ` +
		`font-weight="bold" fill="#ffff00" stroke="#0000ff" stroke-width="10" ` + extra + `>HI</text></svg>`

	data, _, _, err := Rasterize([]byte(src), 400)
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	bounds := img.Bounds()

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			red, green, blue, alpha := img.At(x, y).RGBA()
			if alpha > 0xf000 && red > 0xf000 && green > 0xf000 && blue < 0x4000 {
				return true
			}
		}
	}

	return false
}

func TestTextPaintOrderStrokeFirstShowsFill(t *testing.T) {
	if textFillVisible(t, "") {
		t.Fatal("default order: the stroke should cover the thin fill")
	}

	if !textFillVisible(t, `paint-order="stroke fill"`) {
		t.Fatal("paint-order stroke fill attribute: yellow fill should show on top")
	}

	if !textFillVisible(t, `style="paint-order:stroke fill"`) {
		t.Fatal("paint-order stroke fill style: yellow fill should show on top")
	}

	if textFillVisible(t, `paint-order="fill stroke"`) {
		t.Fatal("paint-order fill stroke is the default order")
	}
}
