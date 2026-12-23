package layout

import "math"

// disc, circle and square markers are drawn shapes, not glyphs. Blink sizes and
// places them from the font ascent in whole CSS pixels (ListMarker and
// ListMarkerPainter), which the constants below follow.
const (
	symbolMarkerNum = 2 // the ascent is split into thirds
	symbolMarkerDen = 3
	// symbolMarkerGapPx is added to two thirds of the ascent between an
	// outside marker's left edge and the content.
	symbolMarkerGapPx = 7
)

// symbolMarker is the shape of a list marker, in points.
type symbolMarker struct {
	size   float64 // edge of the square the shape fills
	top    float64 // distance from the baseline up to that square
	outer  float64 // distance from the content edge to the near side, outside
	indent float64 // how far inside text starts past the content edge
	px     float64 // one CSS pixel
}

func isSymbolMarker(typ string) bool {
	return typ == listStyleDisc || typ == listStyleCircle || typ == listStyleSquare
}

func (e *engine) symbolMarkerFor(style *ResolvedStyle) symbolMarker {
	px := e.scalePt(pxToPt(1))
	size := e.scalePt(style.FontSize)
	ascent := int(math.Round(e.fontAscentFace(e.faceFor(style), size) / px))
	twoThirds := ascent * symbolMarkerNum / symbolMarkerDen
	edge := (twoThirds + 1) / symbolMarkerNum

	return symbolMarker{
		size:   float64(edge) * px,
		top:    float64(ascent-symbolMarkerDen*(ascent-twoThirds)/symbolMarkerNum) * px,
		outer:  float64(twoThirds+symbolMarkerGapPx) * px,
		indent: size + float64(edge+1)*px,
		px:     px,
	}
}

// x is the left edge of the shape.
func (m symbolMarker) x(position string, contentX, contentW float64, rtl bool) float64 {
	switch {
	case position == listPosInside && rtl:
		return contentX + contentW - m.size
	case position == listPosInside:
		return contentX
	case rtl:
		return contentX + contentW + m.outer - m.size
	default:
		return contentX - m.outer
	}
}

// MarkerShape returns the fill or stroke that draws a disc, circle or square
// list marker, and false for any other operation. On such a marker X is the
// left edge of the shape, W its edge, H the height of its top above the
// baseline Y, and Width one CSS pixel.
func (op Op) MarkerShape() (Op, bool) {
	if op.Kind != OpBullet || op.W <= 0 || op.H <= 0 {
		return Op{}, false //nolint:exhaustruct // unused
	}

	shape := op
	shape.Kind = OpFillRect
	shape.Y, shape.H = op.Y-op.H, op.W
	shape.Text, shape.Font, shape.Width = "", nil, 0

	switch op.Text {
	case bulletDisc:
		shape.Radius = op.W / symbolMarkerNum
	case formatCounter(0, listStyleCircle):
		// A one pixel ring inside the square.
		inset := op.Width / symbolMarkerNum
		shape.Kind, shape.Width = OpStrokeRect, op.Width
		shape.X, shape.Y = shape.X+inset, shape.Y+inset
		shape.W, shape.H = shape.W-op.Width, shape.H-op.Width
		shape.Radius = shape.W / symbolMarkerNum
	}

	return shape, true
}
