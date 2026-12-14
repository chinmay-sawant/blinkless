package layout

import "math"

// clipPathEmptyEpsilon is the area below which a clip shape clips everything.
const clipPathEmptyEpsilon = 1e-9

// emptyOver reports whether the shape has no area over a w by h reference box,
// so a clip-path with it hides the element and everything inside it. An inset
// whose edges meet or cross (the visually-hidden idiom inset(50%)), a circle or
// ellipse with a zero radius, and a polygon with no area all clip everything.
func (s clipPathShape) emptyOver(w, h float64) bool {
	switch s.kind {
	case clipPathInset:
		return w-s.right.resolve(w)-s.left.resolve(w) <= clipPathEmptyEpsilon ||
			h-s.bottom.resolve(h)-s.top.resolve(h) <= clipPathEmptyEpsilon
	case clipPathCircle:
		cx, cy := s.centerX.resolve(w), s.centerY.resolve(h)

		return resolveCircleRadius(s.radius, cx, cy, w, h) <= 0
	case clipPathEllipse:
		cx, cy := s.centerX.resolve(w), s.centerY.resolve(h)
		rx, ry := resolveEllipseRadii(s.radiusX, s.radiusY, cx, cy, w, h)

		return rx <= 0 || ry <= 0
	case clipPathPolygon:
		return clipPolygonArea(s.points, w, h) <= clipPathEmptyEpsilon
	default:
		return false
	}
}

// clipPolygonArea is the absolute shoelace area of the polygon in reference-box
// coordinates. Fewer than three points enclose nothing.
func clipPolygonArea(points []clipPathPoint, w, h float64) float64 {
	if len(points) < 3 {
		return 0
	}

	sum := 0.0
	prev := len(points) - 1

	for i := range points {
		xi, yi := points[i].x.resolve(w), points[i].y.resolve(h)
		xj, yj := points[prev].x.resolve(w), points[prev].y.resolve(h)
		sum += xj*yi - xi*yj
		prev = i
	}

	return math.Abs(sum) / 2
}

// elideClippedGroup drops the compositing group of an element whose clip-path
// clips everything. Nothing inside can paint, so the ops it emitted from
// beginMark on are deactivated and every group boundary and group link on them
// is removed, which leaves no mask group around content that never shows. It
// reports whether the group was elided, in which case the caller must not
// emit the end marker. Only a group made for the clip-path alone is elided: a
// blend mode, filter or backdrop filter on the same element keeps its group.
func (e *engine) elideClippedGroup(beginMark int, boxNode *box) bool {
	group := e.blendGroup
	if group == nil || boxNode == nil || boxNode.style == nil || boxNode.w <= 0 || boxNode.height <= 0 ||
		beginMark < 0 || beginMark >= len(e.ops) || e.noEmit {
		return false
	}

	if !clipPathGroupRequested(boxNode.style) || nonNormalBlendMode(group.Mode) != "" ||
		group.Filter != "" || hasBackdropFilter(group.BackdropFilter) {
		return false
	}

	shape, ok := parseClipPathShape(boxNode.style.effects().ClipPath, boxNode.style.FontSize)
	if !ok || !shape.emptyOver(boxNode.w, boxNode.height) {
		return false
	}

	for i := beginMark; i < len(e.ops); i++ {
		DeactivateOp(&e.ops[i])
		e.ops[i].setGroupMark(nil, 0)
	}

	return true
}
