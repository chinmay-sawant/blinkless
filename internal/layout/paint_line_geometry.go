package layout

// PaintLineGeometry returns the line geometry after applying mixed-border
// inward painting. The returned width is in the same points as the operation.
func (paintOp Op) PaintLineGeometry() (float64, float64, float64, float64, float64) {
	width := paintOp.Width
	if width <= 0 {
		width = 1
	}

	lineX, lineY, lineW, lineH := paintOp.X, paintOp.Y, paintOp.W, paintOp.H

	const halfWidthRatio = 0.5
	halfWidth := width * halfWidthRatio

	switch paintOp.LineInset {
	case LineInsetTop:
		lineX += halfWidth
		lineY += halfWidth
		lineW -= width
	case LineInsetRight:
		lineX -= halfWidth
		lineY += halfWidth
		lineH -= width
	case LineInsetBottom:
		lineX += halfWidth
		lineY -= halfWidth
		lineW -= width
	case LineInsetLeft:
		lineX += halfWidth
		lineY += halfWidth
		lineH -= width
	case LineInsetCaps:
		// Pull both ends in so a square-cap painter ends on the path ends.
		trimX, trimY := min(halfWidth, lineW/2), min(halfWidth, lineH/2)
		lineX, lineY = lineX+trimX, lineY+trimY
		lineW, lineH = lineW-2*trimX, lineH-2*trimY
	}

	if paintOp.LineInset != 0 {
		if lineW < 0 {
			lineW = 0
		}

		if lineH < 0 {
			lineH = 0
		}
	}

	return lineX, lineY, lineW, lineH, width
}
