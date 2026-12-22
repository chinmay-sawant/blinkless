package layout

import "math"

// roundedDashedBorder reports whether all four sides are present, dashed or
// dotted in the same style, and equal in width and color, so one stroked
// outline can carry the whole border around the rounded corners.
func roundedDashedBorder(sty *ResolvedStyle) bool {
	top := sty.borders().BorderTop

	if top.Width <= 0 || top.Transparent || (top.Style != borderStyleDashed && top.Style != borderStyleDotted) {
		return false
	}

	for _, side := range []border{sty.borders().BorderRight, sty.borders().BorderBottom, sty.borders().BorderLeft} {
		if side.Width != top.Width || side.Style != top.Style || side.Color != top.Color || side.Transparent {
			return false
		}
	}

	return true
}

// appendRoundedDashedBorderOps paints a dashed or dotted border that follows
// the rounded corners. The dashes are cut from the centerline of the border,
// the rounded box inset by half the border width, so a dash bends round a
// corner instead of stopping at it. They go out as one stroked path of open
// pieces. The dash length and gap come from dashedSegmentMetrics and are
// scaled a little so a whole number of them closes the outline.
func (e *engine) appendRoundedDashedBorderOps(
	dst []Op, sty *ResolvedStyle, posX, posY, width, height float64, radii, radiiY [4]float64,
) []Op {
	side := sty.borders().BorderTop
	lineW := e.scalePt(borderPaint(side))

	if lineW <= 0 || width <= lineW || height <= lineW {
		return dst
	}

	half := lineW / 2

	var inX, inY [4]float64
	for i := range inX {
		inX[i] = math.Max(radii[i]-half, 0)
		inY[i] = math.Max(radiiY[i]-half, 0)
	}

	outline := roundedEllipseOutline(posX+half, posY+half, posX+width-half, posY+height-half, inX, inY)
	if len(outline) < 3 {
		return dst
	}

	outline = append(outline, outline[0])

	total := 0.0
	for i := 1; i < len(outline); i++ {
		total += math.Hypot(outline[i].X-outline[i-1].X, outline[i].Y-outline[i-1].Y)
	}

	dotted := side.Style == borderStyleDotted
	drawLen, gap, _ := dashedSegmentMetrics(total, lineW, dotted)

	// Path strokes paint with round caps of radius lineW/2 on each end, which
	// extends every open dash by lineW. Trim drawLen and grow gap by that cap
	// allowance so the painted ink and clear gap match straight borders, and
	// dotted segments paint as round dots instead of merged pills.
	period := drawLen + gap
	if dotted {
		drawLen = math.Max(lineW*0.05, 0.05)
		gap = math.Max(period-drawLen, lineW)
	} else if drawLen > lineW {
		drawLen -= lineW
		gap += lineW
	}

	count := math.Max(math.Round(total/(drawLen+gap)), 1)
	if count > maxDashSegments {
		count = maxDashSegments
	}

	scale := total / (count * (drawLen + gap))
	drawLen, gap = drawLen*scale, gap*scale

	cmds := roundedDashCommands(outline, drawLen, drawLen+gap)
	if len(cmds) == 0 {
		return dst
	}

	minX, minY, maxX, maxY := cmds[0].Pts[0].X, cmds[0].Pts[0].Y, cmds[0].Pts[0].X, cmds[0].Pts[0].Y
	for i := range cmds {
		point := cmds[i].Pts[0]
		minX, maxX = math.Min(minX, point.X), math.Max(maxX, point.X)
		minY, maxY = math.Min(minY, point.Y), math.Max(maxY, point.Y)
	}

	op := Op{
		Kind: OpPath, X: minX, Y: minY, W: maxX - minX, H: maxY - minY,
		R: side.Color[0], G: side.Color[1], B: side.Color[2], Width: lineW,
	}
	op.setCornerPath(cmds, true)

	return append(dst, op.withBorderAlpha(side))
}

// roundedDashCommands walks the polyline and emits one open contour per dash:
// each starts at a multiple of period and runs for drawLen along the line,
// bending with it.
func roundedDashCommands(line []DisplayPoint, drawLen, period float64) []PathCmd {
	var (
		cmds     []PathCmd
		pos      float64 // arc length at the start of the current segment
		nextDash float64
		inDash   bool
		dashEnd  float64
	)

	for i := 1; i < len(line); i++ {
		from, to := line[i-1], line[i]
		segLen := math.Hypot(to.X-from.X, to.Y-from.Y)

		if segLen <= 0 {
			continue
		}

		at := func(arc float64) DisplayPoint {
			f := (arc - pos) / segLen

			return DisplayPoint{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f}
		}

		segEnd := pos + segLen

		for {
			if !inDash {
				if nextDash >= segEnd {
					break
				}

				cmds = append(cmds, PathCmd{Verb: PathMoveTo, Pts: [3]DisplayPoint{at(nextDash)}})
				inDash, dashEnd = true, nextDash+drawLen
			}

			if dashEnd <= segEnd {
				cmds = append(cmds, PathCmd{Verb: PathLineTo, Pts: [3]DisplayPoint{at(dashEnd)}})
				inDash = false
				nextDash += period

				continue
			}

			cmds = append(cmds, PathCmd{Verb: PathLineTo, Pts: [3]DisplayPoint{to}})

			break
		}

		pos = segEnd
	}

	return cmds
}
