package layout

import (
	"math"
	"slices"
)

// unboundedEdge stands for an open side of a column's cut window.
const unboundedEdge = 1e9

// columnBands describes where a strip is cut into the columns of a multicol
// line.
type columnBands struct {
	starts           []float64 // strip y at the top of each column
	top              float64
	colPitch, maxRow float64 // distance between columns and between rows
	maxColH          float64
	nCols            int
	over             multicolOverflow
}

// columnStarts returns the strip y where each column begins. A column starts
// where its first line does, set as far below the top as column 0's first
// line (anchor), so the text stays on the backgrounds that are cut with it.
// inkY holds each column's first baseline after the band shift.
func columnStarts(inkY []float64, anchor, top, bandH, maxRow float64, nCols int, over multicolOverflow) []float64 {
	starts := make([]float64, len(inkY))
	starts[0] = top

	for col := 1; col < len(inkY); col++ {
		start := top + float64(col)*bandH
		if !math.IsInf(inkY[col], 1) {
			_, row := over.position(col, nCols)
			start += inkY[col] - anchor - float64(row)*maxRow
		}

		starts[col] = max(start, starts[col-1])
	}

	return starts
}

// fragmentFloatChrome cuts the backgrounds and borders of the floats that
// fragment with the strip into the same columns as their lines, sliced at the
// column edges (box-decoration-break: slice). Their chrome is still deferred,
// so the column pass over e.ops does not see it.
func (e *engine) fragmentFloatChrome(floats []*box, chromeFrom int, bands columnBands) {
	if chromeFrom >= len(e.deferredChrome) {
		return
	}

	inFloat := map[*box]struct{}{}
	for _, float := range floats {
		for boxNode := range markBoxSubtree(float) {
			inFloat[boxNode] = struct{}{}
		}
	}

	for idx := chromeFrom; idx < len(e.deferredChrome); idx++ {
		entry := &e.deferredChrome[idx]
		if _, ok := inFloat[entry.b]; !ok || len(entry.ops) == 0 {
			continue
		}

		cut := bands.cut(entry.ops)
		// The box shares the entry's ops, so later moves of the box must
		// reach the fragments.
		entry.b.replaceDeferredChrome(entry.ops, cut)
		entry.ops = cut
	}
}

// replaceDeferredChrome swaps one deferred chrome slice owned by the box.
func (b *box) replaceDeferredChrome(old, cut []Op) {
	if len(b.deferredChrome) > 0 && &b.deferredChrome[0] == &old[0] {
		b.deferredChrome = cut

		return
	}

	for i, extra := range b.extraDeferredChrome {
		if len(extra) > 0 && &extra[0] == &old[0] {
			b.extraDeferredChrome[i] = cut

			return
		}
	}
}

// cut returns the fragments of ops, column by column.
func (c columnBands) cut(ops []Op) []Op {
	out := make([]Op, 0, len(ops))

	for col, start := range c.starts {
		lo, hi := start, unboundedEdge
		if col == 0 {
			lo = -unboundedEdge
		}

		// The last column keeps whatever is left.
		if col < len(c.starts)-1 {
			hi = c.starts[col+1]
			if c.maxColH > 0 {
				hi = min(hi, start+c.maxColH)
			}
		}

		slot, row := c.over.position(col, c.nCols)
		deltaX := float64(slot) * c.colPitch
		deltaY := c.top + float64(row)*c.maxRow - start

		for i := range ops {
			start := len(out)
			out = appendBandFragment(out, ops[i], lo, hi)

			for k := start; k < len(out); k++ {
				shiftOpX(&out[k], deltaX)
				shiftOpY(&out[k], deltaY)
			}
		}
	}

	return out
}

// appendBandFragment appends the part of op between lo and hi.
func appendBandFragment(dst []Op, op Op, lo, hi float64) []Op {
	frag := op.Clone()
	if frag.Grid != nil {
		grid := *frag.Grid
		grid.Segs = slices.Clone(grid.Segs)
		frag.Grid = &grid
	}

	clip := clipRect{x: -unboundedEdge, y: lo, w: 2 * unboundedEdge, h: hi - lo}
	cutTop, cutBottom := op.Y < lo-clipPointTolerance, op.Y+op.H > hi+clipPointTolerance

	switch op.Kind {
	case OpImage:
		if op.Y >= hi-clipPointTolerance || op.Y+op.H <= lo+clipPointTolerance {
			return dst
		}

		clipOpToPaintArea(&frag, clip)
	case OpPath:
		// A corner-shape path cannot be cut; it stays where it starts.
		if op.Y < lo || op.Y >= hi {
			return dst
		}
	default:
		clipPaintOp(&frag, clip)
	}

	if frag.Kind == opKindNoop {
		return dst
	}

	if (cutTop || cutBottom) && (frag.Kind == OpFillRect || frag.Kind == OpStrokeRect) {
		return appendCutRect(dst, frag, cutTop, cutBottom)
	}

	return append(dst, frag)
}

// appendCutRect squares the corners on the cut edges of a fill or stroke
// rectangle and leaves out the stroke along them.
func appendCutRect(dst []Op, frag Op, cutTop, cutBottom bool) []Op {
	frag.Radius = 0
	if cutTop {
		frag.RadiusTopLeft, frag.RadiusTopRight = 0, 0
		frag.RadiusTopLeftY, frag.RadiusTopRightY = 0, 0
	}

	if cutBottom {
		frag.RadiusBottomLeft, frag.RadiusBottomRight = 0, 0
		frag.RadiusBottomLeftY, frag.RadiusBottomRightY = 0, 0
	}

	if frag.Kind == OpFillRect {
		return append(dst, frag)
	}

	mask := frag.StrokeMask
	if mask == 0 {
		mask = StrokeMaskTop | StrokeMaskRight | StrokeMaskBottom | StrokeMaskLeft
	}

	if cutTop {
		mask &^= StrokeMaskTop
	}

	if cutBottom {
		mask &^= StrokeMaskBottom
	}

	if frag.RadiusTopLeft+frag.RadiusTopRight+frag.RadiusBottomLeft+frag.RadiusBottomRight > 0 {
		frag.StrokeMask = mask

		return append(dst, frag)
	}

	// A square stroke has no side mask: draw the remaining sides as lines.
	for _, side := range []struct {
		mask       uint8
		x, y, w, h float64
	}{
		{StrokeMaskTop, frag.X, frag.Y, frag.W, 0},
		{StrokeMaskRight, frag.X + frag.W, frag.Y, 0, frag.H},
		{StrokeMaskBottom, frag.X, frag.Y + frag.H, frag.W, 0},
		{StrokeMaskLeft, frag.X, frag.Y, 0, frag.H},
	} {
		if mask&side.mask != 0 {
			line := frag.Clone()
			line.Kind, line.StrokeMask = OpLine, 0
			line.X, line.Y, line.W, line.H = side.x, side.y, side.w, side.h
			dst = append(dst, line)
		}
	}

	return dst
}
