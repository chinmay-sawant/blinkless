package layout

import "math"

const roundedBorderArcSteps = 12

// appendMixedRoundedBorderPaths emits one filled OpPath polygon per visible
// solid border side when a rounded border has differing side widths or colors.
// Each polygon spans the annulus between the outer rounded border box and the
// inner padding box, split at each corner proportionally to the adjacent side
// widths so every side stays flush within [posX, posX+width] x [posY, posY+height].
func (e *engine) appendMixedRoundedBorderPaths(
	dst []Op, sty *ResolvedStyle,
	posX, posY, width, height float64,
	rx, ry [4]float64,
) []Op {
	if width <= 0 || height <= 0 {
		return dst
	}

	bTop := sty.borders().BorderTop
	bRight := sty.borders().BorderRight
	bBottom := sty.borders().BorderBottom
	bLeft := sty.borders().BorderLeft

	tW := sideSolidBorderWidth(e, bTop)
	rW := sideSolidBorderWidth(e, bRight)
	bW := sideSolidBorderWidth(e, bBottom)
	lW := sideSolidBorderWidth(e, bLeft)

	if lW+rW > width && lW+rW > 0 {
		scale := width / (lW + rW)
		lW *= scale
		rW *= scale
	}
	if tW+bW > height && tW+bW > 0 {
		scale := height / (tW + bW)
		tW *= scale
		bW *= scale
	}

	ix0, iy0 := posX+lW, posY+tW
	ix1, iy1 := posX+width-rW, posY+height-bW

	irx := [4]float64{
		math.Max(rx[0]-lW, 0),
		math.Max(rx[1]-rW, 0),
		math.Max(rx[2]-rW, 0),
		math.Max(rx[3]-lW, 0),
	}
	iry := [4]float64{
		math.Max(ry[0]-tW, 0),
		math.Max(ry[1]-tW, 0),
		math.Max(ry[2]-bW, 0),
		math.Max(ry[3]-bW, 0),
	}

	outerPt := func(corner int, t float64) DisplayPoint {
		return roundedCornerPoint(corner, posX, posY, posX+width, posY+height, rx[corner], ry[corner], t)
	}
	innerPt := func(corner int, t float64) DisplayPoint {
		return roundedCornerPoint(corner, ix0, iy0, ix1, iy1, irx[corner], iry[corner], t)
	}

	splitTL := cornerSplitRatio(lW, tW)
	splitTR := cornerSplitRatio(tW, rW)
	splitBR := cornerSplitRatio(rW, bW)
	splitBL := cornerSplitRatio(bW, lW)

	ops := growChromeOps(dst, 4)

	if tW > 0 && !bTop.Transparent {
		pts := buildRoundedBorderSidePoly(outerPt, innerPt, 0, splitTL, 1, splitTR)
		if op, ok := roundedBorderPolyOp(pts, bTop.Color); ok {
			ops = append(ops, op.withBorderAlpha(bTop))
		}
	}
	if rW > 0 && !bRight.Transparent {
		pts := buildRoundedBorderSidePoly(outerPt, innerPt, 1, splitTR, 2, splitBR)
		if op, ok := roundedBorderPolyOp(pts, bRight.Color); ok {
			ops = append(ops, op.withBorderAlpha(bRight))
		}
	}
	if bW > 0 && !bBottom.Transparent {
		pts := buildRoundedBorderSidePoly(outerPt, innerPt, 2, splitBR, 3, splitBL)
		if op, ok := roundedBorderPolyOp(pts, bBottom.Color); ok {
			ops = append(ops, op.withBorderAlpha(bBottom))
		}
	}
	if lW > 0 && !bLeft.Transparent {
		pts := buildRoundedBorderSidePoly(outerPt, innerPt, 3, splitBL, 0, splitTL)
		if op, ok := roundedBorderPolyOp(pts, bLeft.Color); ok {
			ops = append(ops, op.withBorderAlpha(bLeft))
		}
	}

	return ops
}

func sideSolidBorderWidth(e *engine, side border) float64 {
	if side.Style != solidKeyword || side.Width <= 0 {
		return 0
	}

	return e.scalePt(borderPaint(side))
}

func cornerSplitRatio(prevW, nextW float64) float64 {
	sum := prevW + nextW
	if sum <= 0 {
		return 0.5
	}

	return prevW / sum
}

func roundedCornerPoint(corner int, x0, y0, x1, y1, rx, ry, t float64) DisplayPoint {
	a := t * (math.Pi / 2)
	s, c := math.Sin(a), math.Cos(a)

	switch corner {
	case 0: // TL: left -> top
		if rx <= 0 || ry <= 0 {
			return DisplayPoint{X: x0, Y: y0}
		}
		return DisplayPoint{X: x0 + rx*(1-c), Y: y0 + ry*(1-s)}
	case 1: // TR: top -> right
		if rx <= 0 || ry <= 0 {
			return DisplayPoint{X: x1, Y: y0}
		}
		return DisplayPoint{X: x1 - rx + rx*s, Y: y0 + ry*(1-c)}
	case 2: // BR: right -> bottom
		if rx <= 0 || ry <= 0 {
			return DisplayPoint{X: x1, Y: y1}
		}
		return DisplayPoint{X: x1 - rx + rx*c, Y: y1 - ry + ry*s}
	default: // BL: bottom -> left
		if rx <= 0 || ry <= 0 {
			return DisplayPoint{X: x0, Y: y1}
		}
		return DisplayPoint{X: x0 + rx*(1-s), Y: y1 - ry + ry*c}
	}
}

func appendArcSamples(
	dst []DisplayPoint,
	eval func(corner int, t float64) DisplayPoint,
	corner int, t0, t1 float64,
) []DisplayPoint {
	steps := roundedBorderArcSteps
	if math.Abs(t1-t0) < 1e-6 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := t0 + (t1-t0)*float64(i)/float64(steps)
		pt := eval(corner, t)
		if len(dst) > 0 && math.Abs(dst[len(dst)-1].X-pt.X) < 1e-6 && math.Abs(dst[len(dst)-1].Y-pt.Y) < 1e-6 {
			continue
		}
		dst = append(dst, pt)
	}

	return dst
}

func buildRoundedBorderSidePoly(
	outerPt, innerPt func(corner int, t float64) DisplayPoint,
	c0 int, c0Start float64,
	c1 int, c1End float64,
) []DisplayPoint {
	pts := make([]DisplayPoint, 0, 4*roundedBorderArcSteps+4)
	pts = appendArcSamples(pts, outerPt, c0, c0Start, 1)
	pts = appendArcSamples(pts, outerPt, c1, 0, c1End)
	pts = appendArcSamples(pts, innerPt, c1, c1End, 0)
	pts = appendArcSamples(pts, innerPt, c0, 1, c0Start)

	return pts
}

func roundedBorderPolyOp(pts []DisplayPoint, clr [3]float64) (Op, bool) {
	if len(pts) < 3 {
		return Op{}, false
	}

	minX, minY := pts[0].X, pts[0].Y
	maxX, maxY := minX, minY
	for _, pt := range pts[1:] {
		if pt.X < minX {
			minX = pt.X
		}
		if pt.Y < minY {
			minY = pt.Y
		}
		if pt.X > maxX {
			maxX = pt.X
		}
		if pt.Y > maxY {
			maxY = pt.Y
		}
	}
	w, h := maxX-minX, maxY-minY
	if w <= 0 || h <= 0 {
		return Op{}, false
	}

	op := Op{
		Kind:  OpPath,
		X:     minX,
		Y:     minY,
		W:     w,
		H:     h,
		R:     clr[0],
		G:     clr[1],
		B:     clr[2],
		Alpha: 1,
	}
	op.setCornerPath(cornerShapePathCommands(pts), false)

	return op, true
}
