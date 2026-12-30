package layout

// floatRow is what the floats of one side take from the lines beside them,
// from the top of the first to the bottom of the lowest.
type floatRow struct {
	left   bool
	top    float64
	bottom float64
	edge   float64
	shape  *shapeExclusion
}

// setAside keeps the floats of a side for the lines beside them, when the next
// float of that side goes below. Lines are laid out after the floats that come
// before them, so those beside the upper floats are often still to come.
func (f *floatState) setAside(left bool) {
	switch {
	case left && f.hasLeft:
		f.above = append(f.above, f.lastRow(true))
		f.clearLeft(0)
	case !left && f.hasRight:
		f.above = append(f.above, f.lastRow(false))
		f.clearRight(0)
	}
}

// lastRow is the lowest row of a side, which the next float may still join.
func (f *floatState) lastRow(left bool) floatRow {
	if left {
		return floatRow{left: true, top: f.leftTop, bottom: f.leftBottom, edge: f.leftEdge, shape: f.leftShape}
	}

	return floatRow{left: false, top: f.rightTop, bottom: f.rightBottom, edge: f.rightEdge, shape: f.rightShape}
}

// clearForFloat is clearFloats for a box that floats itself: the floats it
// clears still shorten the lines beside them.
func (f *floatState) clearForFloat(clearVal string, posY, curY float64) float64 {
	cleared := *f
	curY = cleared.clearFloats(clearVal, posY, curY)

	if clearVal == floatLeft || clearVal == clearBoth {
		f.setAside(true)
	}

	if clearVal == floatRight || clearVal == clearBoth {
		f.setAside(false)
	}

	return curY
}

// exclude takes the floats of a row from the room between from and to of a line
// at top.
func (f *floatState) exclude(row floatRow, from, to, top float64) (float64, float64) {
	if row.bottom <= top+floatEdgeEpsilon {
		return from, to
	}

	// With floats further down, a line may be above this row altogether. A line
	// that reaches into it is beside it too.
	if len(f.above) > 0 && row.top > top+max(f.band-floatEdgeEpsilon, 0) {
		return from, to
	}

	edge := row.edge

	if row.shape != nil {
		var ok bool
		if row.left {
			edge, ok = row.shape.bandRightEdge(top, f.band)
		} else {
			edge, ok = row.shape.bandLeftEdge(top, f.band)
		}

		if !ok {
			return from, to // no intrusion at this y
		}
	}

	if row.left {
		return max(from, edge), to
	}

	return from, min(to, edge)
}
