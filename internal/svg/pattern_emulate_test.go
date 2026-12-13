package svg

import (
	"image/color"
	"testing"
)

// A shape filled by a userSpaceOnUse pattern is repeated tile by tile. The
// canvas parser alone paints it black. The tile is a light background with a
// dark dot at its center, so the tile center is dark and a tile corner is light.
func TestPatternFillRepeatsTile(t *testing.T) {
	t.Parallel()

	const body = `<defs><pattern id="p" width="40" height="40" patternUnits="userSpaceOnUse">` +
		`<rect width="40" height="40" fill="#dbeafe"/><circle cx="20" cy="20" r="10" fill="#1f4b99"/></pattern></defs>` +
		`<rect x="0" y="0" width="120" height="80" fill="url(#p)"/>`

	img := paintExtRaster(t, "pattern", body)

	centerDot := paintExtAt(img, 20, 20)
	corner := paintExtAt(img, 2, 2)
	nextDot := paintExtAt(img, 60, 20)

	if centerDot != (color.NRGBA{R: 0x1f, G: 0x4b, B: 0x99, A: 0xff}) {
		t.Errorf("tile dot = %v, want the dark blue dot", centerDot)
	}

	if corner != (color.NRGBA{R: 0xdb, G: 0xea, B: 0xfe, A: 0xff}) {
		t.Errorf("tile corner = %v, want the light tile background", corner)
	}

	if nextDot != centerDot {
		t.Errorf("second tile dot = %v, want the same as the first %v", nextDot, centerDot)
	}
}

// fill-size rescales the tile: a 20 unit tile puts a dot every 20 units.
func TestPatternFillSizeRescalesTile(t *testing.T) {
	t.Parallel()

	const body = `<defs><pattern id="p" width="40" height="40" patternUnits="userSpaceOnUse">` +
		`<rect width="40" height="40" fill="#dbeafe"/><circle cx="20" cy="20" r="10" fill="#1f4b99"/></pattern></defs>` +
		`<rect x="0" y="0" width="120" height="80" fill="url(#p)" fill-size="20px 20px"/>`

	img := paintExtRaster(t, "pattern_size", body)

	dot := color.NRGBA{R: 0x1f, G: 0x4b, B: 0x99, A: 0xff}
	if got := paintExtAt(img, 10, 10); got != dot {
		t.Errorf("small tile dot at (10,10) = %v, want dark blue", got)
	}

	if got := paintExtAt(img, 30, 10); got != dot {
		t.Errorf("second small tile dot at (30,10) = %v, want dark blue", got)
	}
}
