package svg

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func decodeMarkerTestPNG(t *testing.T, data []byte) image.Image {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	return img
}

type markerBounds struct {
	minX, minY, maxX, maxY int
	count                  int
}

func collectMarkerPixels(img image.Image, match func(color.NRGBA) bool) markerBounds {
	b := img.Bounds()
	out := markerBounds{minX: b.Max.X, minY: b.Max.Y, maxX: -1, maxY: -1}

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 128 || !match(c) {
				continue
			}

			out.count++
			if x < out.minX {
				out.minX = x
			}
			if y < out.minY {
				out.minY = y
			}
			if x > out.maxX {
				out.maxX = x
			}
			if y > out.maxY {
				out.maxY = y
			}
		}
	}

	return out
}

func isMarkerOrange(c color.NRGBA) bool {
	return c.R >= 180 && c.G >= 50 && c.G <= 140 && c.B <= 100
}

func isMarkerBlue(c color.NRGBA) bool {
	return c.B >= 120 && c.R <= 80 && c.G <= 110
}

// TestEmulateAutoStartReverseMarkersOrientStartAndEnd rasterizes a split shape
// whose marker definitions both use orient="auto-start-reverse". The orange
// start marker must point left (its tip lies past the start point) while the
// blue end marker must still point right (its tip lies past the end point).
// The pinned canvas parser instead adds 180 radians to every slot, so both
// arrows are skewed and the start marker looks like a clipped fragment.
func TestEmulateAutoStartReverseMarkersOrientStartAndEnd(t *testing.T) {
	t.Parallel()

	defs := `<defs>` +
		`<marker id="s" markerWidth="16" markerHeight="16" refX="13" refY="8" ` +
		`orient="auto-start-reverse" markerUnits="userSpaceOnUse">` +
		`<path d="M1 1 L15 8 L1 15 z" fill="#e4572e"/></marker>` +
		`<marker id="e" markerWidth="16" markerHeight="16" refX="13" refY="8" ` +
		`orient="auto-start-reverse" markerUnits="userSpaceOnUse">` +
		`<path d="M1 1 L15 8 L1 15 z" fill="#1f4b99"/></marker>` +
		`</defs>`

	cases := map[string]string{
		"attribute": `<path d="M60 40 H140" stroke="#12263f" stroke-width="3" fill="none" marker-start="url(#s)"/>`,
		"style":     `<path d="M60 40 H140" stroke="#12263f" stroke-width="3" fill="none" style="marker-start:url(#s)"/>`,
	}

	for name, startPath := range cases {
		src := `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="80" viewBox="0 0 200 80">` +
			defs + startPath +
			`<path d="M60 40 H140" fill="none" stroke="#12263f" stroke-dasharray="0 100000" marker-end="url(#e)"/>` +
			`</svg>`

		pngBytes, _, _, err := Rasterize([]byte(src), 400)
		if err != nil {
			t.Fatalf("%s: rasterize: %v", name, err)
		}

		img := decodeMarkerTestPNG(t, pngBytes)
		b := img.Bounds()
		// 200x80 user units rasterize at 2x under maxSide 400.
		startX := b.Min.X + 60*b.Dx()/200
		endX := b.Min.X + 140*b.Dx()/200
		centerY := b.Min.Y + 40*b.Dy()/80

		orange := collectMarkerPixels(img, isMarkerOrange)
		if orange.count == 0 {
			t.Fatalf("%s: orange start marker painted 0 pixels", name)
		}
		if orange.minX >= startX {
			t.Errorf("%s: orange minX = %d, want left of start %d (arrow tip points left)", name, orange.minX, startX)
		}
		if orange.maxX <= startX {
			t.Errorf("%s: orange maxX = %d, want right of start %d (complete arrow)", name, orange.maxX, startX)
		}
		if orange.minY >= centerY || orange.maxY <= centerY {
			t.Errorf("%s: orange y range %d..%d does not span center %d", name, orange.minY, orange.maxY, centerY)
		}

		blue := collectMarkerPixels(img, isMarkerBlue)
		if blue.count == 0 {
			t.Fatalf("%s: blue end marker painted 0 pixels", name)
		}
		if blue.maxX <= endX {
			t.Errorf("%s: blue maxX = %d, want right of end %d (arrow tip points right)", name, blue.maxX, endX)
		}
		if blue.minX >= endX {
			t.Errorf("%s: blue minX = %d, want left of end %d (complete arrow)", name, blue.minX, endX)
		}
		if blue.minY >= centerY || blue.maxY <= centerY {
			t.Errorf("%s: blue y range %d..%d does not span center %d", name, blue.minY, blue.maxY, centerY)
		}
	}
}
