package layout

import "math"

// borderBoundaryCornerSteps is how many segments trace one quarter of a
// parent corner curve.
const borderBoundaryCornerSteps = 24

// addBorderBoundary makes every box that declares border-boundary: parent
// follow its parent's rounded corners. Where the child's border box reaches a
// corner curve of the parent, the child's background and border are redrawn on
// the child box clipped to the parent's rounded outline: the clipped shape is
// filled with the background and stroked with the child's border color and
// width, inset by half the width so the stroke sits inside the outline. A
// parent with square corners, a child that stays clear of the curve, and a
// child whose border does not paint keep their ordinary rectangular chrome.
// The value `display` needs a screen outline the engine does not store, so it
// keeps the rectangular border.
func (e *engine) addBorderBoundary(root *box) {
	if len(e.deferredChrome) == 0 {
		return
	}

	var parents map[*box]*box

	for index := range e.deferredChrome {
		entry := &e.deferredChrome[index]
		if entry.b == nil || entry.b.style == nil || entry.b.style.declared().BorderBoundary != "parent" {
			continue
		}

		if parents == nil {
			parents = boxParents(root)
		}

		if parent := parents[entry.b]; parent != nil {
			entry.ops = e.borderBoundaryChrome(entry.b, parent, entry.ops)
		}
	}
}

// boxParents maps every box under root to its parent.
func boxParents(root *box) map[*box]*box {
	out := map[*box]*box{}

	var walk func(node *box)

	walk = func(node *box) {
		for _, child := range node.children {
			if child != nil {
				out[child] = node

				walk(child)
			}
		}
	}

	if root != nil {
		walk(root)
	}

	return out
}

// borderBoundaryChrome returns ops with the child's rectangular background and
// border swapped for the child box clipped to the parent's rounded outline.
// It returns ops unchanged when the child stays inside the outline or its
// border does not paint.
func (e *engine) borderBoundaryChrome(child, parent *box, ops []Op) []Op {
	if parent.style == nil || child.style == nil {
		return ops
	}

	side := child.style.borders().BorderTop
	if !cornerShapePaintBorderSideUsable(side) {
		return ops
	}

	radii, radiiY := usedBorderRadiiXY(parent.style, parent.w, parent.height)
	outline := roundedEllipseOutline(parent.x, parent.y, parent.x+parent.w, parent.y+parent.height, radii, radiiY)

	rect := []DisplayPoint{
		{X: child.x, Y: child.y}, {X: child.x + child.w, Y: child.y},
		{X: child.x + child.w, Y: child.y + child.height}, {X: child.x, Y: child.y + child.height},
	}

	clipped := clipConvexPolygon(rect, outline, 0)
	if len(clipped) < 3 || math.Abs(polygonArea(clipped)-child.w*child.height) < borderEps {
		return ops
	}

	kept := make([]Op, 0, len(ops)+2)

	for _, op := range ops {
		switch {
		case op.Kind == OpLine || op.Kind == OpStrokeRect:
			continue
		case op.Kind == OpFillRect &&
			math.Abs(op.X-child.x) < borderEps && math.Abs(op.Y-child.y) < borderEps &&
			math.Abs(op.W-child.w) < borderEps && math.Abs(op.H-child.height) < borderEps:
			continue
		}

		kept = append(kept, op)
	}

	if bg := usedBGForPaintActive(child.style, e.forcedColorsForPaint()); bg[3] > 0 {
		fill := polygonPathOp(clipped, false)
		fill.R, fill.G, fill.B, fill.Alpha = bg[0], bg[1], bg[2], bg[3]
		kept = append(kept, fill)
	}

	width := e.scalePt(borderPaint(side))
	if inner := shrinkConvexPolygon(clipped, width/2); len(inner) >= 3 {
		stroke := polygonPathOp(inner, true)
		stroke.R, stroke.G, stroke.B, stroke.Width = side.Color[0], side.Color[1], side.Color[2], width
		kept = append(kept, stroke.withBorderAlpha(side))
	}

	return kept
}

// polygonPathOp builds a closed path op whose bounds are the polygon's own
// bounding box (the painter moves the path so its minimum point sits at X,Y).
func polygonPathOp(points []DisplayPoint, stroke bool) Op {
	minX, minY, maxX, maxY := points[0].X, points[0].Y, points[0].X, points[0].Y
	cmds := make([]PathCmd, 0, len(points)+1)

	for index, point := range points {
		minX, maxX = math.Min(minX, point.X), math.Max(maxX, point.X)
		minY, maxY = math.Min(minY, point.Y), math.Max(maxY, point.Y)

		verb := PathLineTo
		if index == 0 {
			verb = PathMoveTo
		}

		cmds = append(cmds, PathCmd{Verb: verb, Pts: [3]DisplayPoint{point}})
	}

	cmds = append(cmds, PathCmd{Verb: PathClose})

	op := Op{Kind: OpPath, X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
	op.setCornerPath(cmds, stroke)

	return op
}

// roundedEllipseOutline traces a rounded rectangle clockwise from the top-left
// corner, with an elliptical arc (radii x, radiiY) at each corner.
func roundedEllipseOutline(x0, y0, x1, y1 float64, radii, radiiY [4]float64) []DisplayPoint {
	points := make([]DisplayPoint, 0, 4*(borderBoundaryCornerSteps+1))

	corner := func(cx, cy, rx, ry, from float64) {
		if rx <= 0 || ry <= 0 {
			points = append(points, DisplayPoint{X: cx, Y: cy})

			return
		}

		for step := 0; step <= borderBoundaryCornerSteps; step++ {
			angle := from + math.Pi/2*float64(step)/borderBoundaryCornerSteps
			points = append(points, DisplayPoint{X: cx + rx*math.Cos(angle), Y: cy + ry*math.Sin(angle)})
		}
	}

	corner(x0+radii[0], y0+radiiY[0], radii[0], radiiY[0], math.Pi)
	corner(x1-radii[1], y0+radiiY[1], radii[1], radiiY[1], 3*math.Pi/2)
	corner(x1-radii[2], y1-radiiY[2], radii[2], radiiY[2], 0)
	corner(x0+radii[3], y1-radiiY[3], radii[3], radiiY[3], math.Pi/2)

	if radii[0] <= 0 || radiiY[0] <= 0 {
		points[0] = DisplayPoint{X: x0, Y: y0}
	}

	return points
}

// clipConvexPolygon clips subject to the inside of a clockwise convex clip
// polygon, each edge pushed inward by inset (Sutherland-Hodgman).
func clipConvexPolygon(subject, clip []DisplayPoint, inset float64) []DisplayPoint {
	out := subject

	for index := range clip {
		from, to := clip[index], clip[(index+1)%len(clip)]
		dx, dy := to.X-from.X, to.Y-from.Y
		length := math.Hypot(dx, dy)

		if length < borderEps {
			continue
		}

		out = clipHalfPlane(out, from, -dy/length, dx/length, inset)
		if len(out) == 0 {
			return nil
		}
	}

	return out
}

// shrinkConvexPolygon moves every edge of a clockwise convex polygon inward.
func shrinkConvexPolygon(points []DisplayPoint, dist float64) []DisplayPoint {
	return clipConvexPolygon(points, points, dist)
}

// clipHalfPlane keeps the part of poly whose signed distance from the line
// through origin, along the unit normal (nx, ny), is at least dist.
func clipHalfPlane(poly []DisplayPoint, origin DisplayPoint, nx, ny, dist float64) []DisplayPoint {
	signed := func(p DisplayPoint) float64 { return (p.X-origin.X)*nx + (p.Y-origin.Y)*ny - dist }

	out := make([]DisplayPoint, 0, len(poly)+2)

	for index, cur := range poly {
		prev := poly[(index+len(poly)-1)%len(poly)]
		dCur, dPrev := signed(cur), signed(prev)

		if (dCur >= 0) != (dPrev >= 0) {
			t := dPrev / (dPrev - dCur)
			out = append(out, DisplayPoint{X: prev.X + (cur.X-prev.X)*t, Y: prev.Y + (cur.Y-prev.Y)*t})
		}

		if dCur >= 0 {
			out = append(out, cur)
		}
	}

	return out
}

// polygonArea returns the absolute area of a simple polygon.
func polygonArea(points []DisplayPoint) float64 {
	area := 0.0

	for index, cur := range points {
		next := points[(index+1)%len(points)]
		area += cur.X*next.Y - next.X*cur.Y
	}

	return math.Abs(area) / 2
}
