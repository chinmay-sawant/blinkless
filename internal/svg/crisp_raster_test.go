package svg

import (
	"bytes"
	"image/png"
	"testing"
)

func crispPartialPixels(t *testing.T, mode string) int {
	t.Helper()

	data := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="64" viewBox="0 0 120 64">` +
		`<polygon points="8,58 112,40 30,6" shape-rendering="` + mode + `" fill="#1f4b99"/></svg>`)

	raw, _, _, err := Rasterize(data, 512)
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}

	partial := 0
	b := img.Bounds()

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 && a != 0xffff {
				partial++
			}
		}
	}

	return partial
}

// crispEdges must remove the anti-aliased fringe from a polygon, which the
// coordinate rounding alone cannot do.
func TestCrispEdgesPolygonHasNoPartialAlpha(t *testing.T) {
	t.Parallel()

	crisp, smooth := crispPartialPixels(t, "crispEdges"), crispPartialPixels(t, "geometricPrecision")
	if crisp != 0 || smooth == 0 {
		t.Fatalf("partial pixels crisp=%d smooth=%d, want 0 and >0", crisp, smooth)
	}
}
