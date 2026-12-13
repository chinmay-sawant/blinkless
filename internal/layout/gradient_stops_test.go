package layout

import (
	"bytes"
	"image/png"
	"testing"
)

func gradientPixel(t *testing.T, raw string, w, h float64, x, y int) (r, g, b, a uint32) {
	t.Helper()

	data, _, _, ok := renderGradientPNG(raw, w, h, [3]float64{})
	if !ok {
		t.Fatalf("gradient %q did not render", raw)
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	return img.At(x, y).RGBA()
}

// A radial-gradient circle with length stops paints a disc of that radius and
// leaves the corners of the tile transparent.
func TestRadialGradientCircleLengthStops(t *testing.T) {
	t.Parallel()

	const dot = "radial-gradient(circle,#e4572e 5px,transparent 6px)"

	if _, _, _, a := gradientPixel(t, dot, 12, 12, 6, 6); a == 0 {
		t.Error("tile centre is transparent, want the dot color")
	}

	if _, _, _, a := gradientPixel(t, dot, 12, 12, 0, 0); a != 0 {
		t.Error("tile corner is opaque, want transparent around the dot")
	}
}

// A repeating-linear-gradient with two-position stops makes hard stripes.
func TestRepeatingLinearGradientLengthStripes(t *testing.T) {
	t.Parallel()

	const stripes = "repeating-linear-gradient(90deg,#1f4b99 0 6pt,#f2b705 6pt 12pt)"

	r0, _, b0, _ := gradientPixel(t, stripes, 48, 4, 2, 1)
	r1, _, b1, _ := gradientPixel(t, stripes, 48, 4, 8, 1)

	if r0 == r1 && b0 == b1 {
		t.Fatal("first and second stripe have the same color, want alternating stripes")
	}
}
