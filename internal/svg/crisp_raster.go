package svg

import (
	"image"
	"regexp"
)

// shape-rendering: crispEdges for any shape, polygons and paths included.
// The coordinate rounding in emulateDroppedPresentation only reaches
// rect, circle, ellipse and line. A document that asks for crispEdges is
// also drawn at one pixel per CSS pixel, and every pixel is then made fully
// opaque or fully clear, so no anti-aliased fringe remains. The request
// applies to the whole image when any element makes it.

const (
	crispAlphaCut  = 0x80
	crispAlphaFull = 0xff
)

var crispRE = regexp.MustCompile(`(?i)shape-rendering\s*[:=]\s*["']?\s*crispedges`)

func svgWantsCrisp(data []byte) bool {
	return crispRE.Match(data)
}

// WantsCrispEdges reports whether the SVG source asks for crispEdges. Its
// raster is drawn at one pixel per CSS pixel, so the painter must scale it
// with nearest-neighbour sampling to keep the edges hard at any zoom.
func WantsCrispEdges(data []byte) bool {
	return svgWantsCrisp(data)
}

// crispScale returns the supersampling factor: 1 for crisp images, the
// normal factor otherwise.
func crispScale(data []byte, normal float64) float64 {
	if svgWantsCrisp(data) {
		return 1.0
	}

	return normal
}

// crispen snaps every pixel of a crisp document to opaque or clear. Other
// images pass through untouched.
func crispen(data []byte, img *image.RGBA) *image.RGBA {
	if img == nil || !svgWantsCrisp(data) {
		return img
	}

	for offset := 0; offset+3 < len(img.Pix); offset += 4 {
		alpha := img.Pix[offset+3]
		if alpha == 0 || alpha == crispAlphaFull {
			continue
		}

		if alpha < crispAlphaCut {
			img.Pix[offset], img.Pix[offset+1], img.Pix[offset+2], img.Pix[offset+3] = 0, 0, 0, 0

			continue
		}

		// Premultiplied pixels: scale the colour back up to full alpha.
		for channel := range 3 {
			value := uint16(img.Pix[offset+channel]) * crispAlphaFull / uint16(alpha)
			if value <= crispAlphaFull {
				img.Pix[offset+channel] = uint8(value)
			} else {
				img.Pix[offset+channel] = crispAlphaFull
			}
		}

		img.Pix[offset+3] = crispAlphaFull
	}

	return img
}
