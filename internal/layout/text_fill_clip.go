package layout

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
)

// background-clip:text clips the background to the glyphs and the text color
// then paints over it, as Chrome does: an opaque color hides the gradient and
// a translucent one tints it. That differs from fill-image, which paints above
// the color.

// clipTextUnder prepares the fill of a clipped background for a run of the
// given color and alpha. It returns nil when the color hides the gradient, and
// otherwise the alpha left for the flat color under the image.
func clipTextUnder(fill *TextFill, rgb [3]float64, alpha float64) (*TextFill, float64) {
	if alpha >= 1 {
		return nil, alpha
	}

	if alpha > 0 {
		pend := fill.pend
		pend.over = color.NRGBA{
			R: textTileChannel(rgb[0]), G: textTileChannel(rgb[1]), B: textTileChannel(rgb[2]), A: textTileChannel(alpha),
		}
		// Runs of different colors need different images.
		pend.key += fmt.Sprintf("|over%v", pend.over)
	}

	// The color is in the image now, so none of it goes underneath.
	return fill, 0
}

// overPNG paints a translucent color over every pixel of a PNG.
func overPNG(data []byte, over color.NRGBA) []byte {
	if over.A == 0 {
		return data
	}

	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}

	img := textTileNRGBA(decoded)
	bounds := img.Bounds()

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			img.SetNRGBA(x, y, overBackdrop(over, img.NRGBAAt(x, y)))
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return data
	}

	return buf.Bytes()
}
