package layout

import (
	"cmp"
	"math"
	"slices"
)

// flowRow is one text line of one block.
type flowRow struct {
	owner       *box
	base, lineH float64
	size, reach float64
}

// multicolFlowUnits cuts the strip laid out from opsStart, running from top to
// top+height, into unsplittable units.
func (e *engine) multicolFlowUnits(strip *box, opsStart int, top, height float64) flowStrip {
	var (
		boxes []*box
		units []flowUnit
	)

	owners := make([]*box, len(e.ops)-opsStart)

	var walk func(b *box)

	walk = func(b *box) {
		boxes = append(boxes, b)
		inline := b.style != nil && b.style.Display == "inline"

		for k := max(b.opStart, opsStart); !inline && k <= b.opEnd && k < len(e.ops); k++ {
			owners[k-opsStart] = b
		}

		if e.multicolMonolithic(b) {
			if b.height > 0 {
				units = append(units, flowUnit{top: b.y, bottom: b.y + b.height, reach: b.y + b.height})
			}

			return
		}

		for _, child := range b.children {
			walk(child)
		}
	}

	for _, child := range strip.children {
		walk(child)
	}

	rows := flowRows(e.ops[opsStart:], owners)
	for i := range e.ops[opsStart:] {
		op := &e.ops[opsStart+i]
		if op.Kind == OpImage && !op.IsBackground {
			units = append(units, flowUnit{top: op.Y, bottom: op.Y + op.H, reach: op.Y + op.H})
		}
	}

	units = append(units, e.flowRowUnits(rows)...)
	units = mergeFlowUnits(units)

	if len(units) == 0 {
		return flowStrip{top: top}
	}

	// A box's padding and border go with its first and last units.
	for _, b := range boxes {
		first, end := flowUnitsIn(units, b.y, b.y+b.height)
		if first < end {
			units[first].top = min(units[first].top, max(b.y, top))
			units[end-1].bottom = max(units[end-1].bottom, b.y+b.height)
			units[end-1].reach = max(units[end-1].reach, b.y+b.height)
		}
	}

	// The margin under the last child stays inside the column box.
	tail := max(top+height-units[len(units)-1].bottom, 0)
	units[len(units)-1].bottom += tail

	e.applyBreakRules(units, boxes)

	return flowStrip{top: top, units: units, tail: tail}
}

// multicolMonolithic reports a box that no column break may cut.
func (e *engine) multicolMonolithic(b *box) bool {
	if b.style == nil {
		return false
	}

	switch b.style.Display {
	case displayFlex, displayInlineFlex, displayGrid, displayInlineGrid, displayTableRow, cssDisplayInlineBlock:
		return true
	}

	if columns := b.style.columns(); columns.ColumnCount > 0 || columns.ColumnWidth >= 0 {
		return true
	}

	return len(b.children) == 0 && b.opEnd < b.opStart
}

// flowRows groups the text ops into the lines of their blocks, in order.
func flowRows(ops []Op, owners []*box) []flowRow {
	var rows []flowRow

	for i := range ops {
		op := &ops[i]
		if op.Kind != OpText && op.Kind != OpBullet {
			continue
		}

		lineH := op.H
		if lineH <= 0 {
			lineH = op.Size * textLineHeightFactor
		}

		rows = append(rows, flowRow{owner: owners[i], base: op.Y, lineH: lineH, size: op.Size, reach: op.Y + lineBoxBelow(op)})
	}

	slices.SortStableFunc(rows, func(a, b flowRow) int {
		return cmp.Compare(a.base, b.base)
	})

	out := rows[:0]
	for _, row := range rows {
		if n := len(out); n > 0 && out[n-1].owner == row.owner && row.base-out[n-1].base < row.lineH/2 {
			out[n-1].base = max(out[n-1].base, row.base)
			out[n-1].lineH = max(out[n-1].lineH, row.lineH)
			out[n-1].reach = max(out[n-1].reach, row.reach)

			continue
		}

		out = append(out, row)
	}

	return out
}

// flowRowUnits turns lines into units and applies orphans and widows.
func (e *engine) flowRowUnits(rows []flowRow) []flowUnit {
	byOwner := map[*box][]flowRow{}

	var order []*box

	for _, row := range rows {
		if _, ok := byOwner[row.owner]; !ok {
			order = append(order, row.owner)
		}

		byOwner[row.owner] = append(byOwner[row.owner], row)
	}

	units := make([]flowUnit, 0, len(rows))

	for _, owner := range order {
		lines := byOwner[owner]
		orphans, widows := multicolFragmentInitial, multicolFragmentInitial
		shift := 0.0

		// The estimated line top is off by the face's metrics. The first line
		// of a block starts at its content edge, which fixes the rest.
		estimate := func(row flowRow) float64 { return row.base - row.lineH/2 - 0.35*row.size }

		if owner != nil && owner.style != nil {
			orphans, widows = multicolOrphansValue(*owner.style), multicolWidowsValue(*owner.style)
			edge := owner.y + e.scalePt(owner.style.PaddingTop) + e.scalePt(owner.style.borders().BorderTop.Width)

			if delta := estimate(lines[0]) - edge; math.Abs(delta) < lines[0].lineH/2 {
				shift = delta
			}
		}

		for i, row := range lines {
			lineTop := estimate(row) - shift
			held := i > 0 && (i < orphans || len(lines)-i < widows)
			units = append(units, flowUnit{
				top: lineTop, bottom: lineTop + row.lineH, reach: max(row.reach, lineTop+row.lineH), lines: 1,
				keep: held, soft: held, line: i, widow: held && i >= orphans,
			})
		}
	}

	return units
}

// mergeFlowUnits joins units that overlap: a float and the lines beside it.
func mergeFlowUnits(units []flowUnit) []flowUnit {
	slices.SortStableFunc(units, func(a, b flowUnit) int { return cmp.Compare(a.top, b.top) })

	out := units[:0]
	for _, unit := range units {
		if n := len(out); n > 0 && unit.top < out[n-1].bottom-0.5 {
			out[n-1].bottom = max(out[n-1].bottom, unit.bottom)
			out[n-1].reach = max(out[n-1].reach, unit.reach)
			out[n-1].lines += unit.lines

			continue
		}

		out = append(out, unit)
	}

	return out
}

// flowUnitsIn returns the range of sorted units centered between top and bottom.
func flowUnitsIn(units []flowUnit, top, bottom float64) (int, int) {
	first, _ := slices.BinarySearchFunc(units, top, func(u flowUnit, y float64) int {
		return cmp.Compare((u.top+u.bottom)/2, y)
	})
	end := first

	for end < len(units) && (units[end].top+units[end].bottom)/2 < bottom {
		end++
	}

	return first, end
}

// applyBreakRules marks the breaks that the boxes forbid or force.
func (e *engine) applyBreakRules(units []flowUnit, boxes []*box) {
	for _, b := range boxes {
		if b.style == nil {
			continue
		}

		rules := b.style.fragmentation()
		first, end := flowUnitsIn(units, b.y, b.y+b.height)

		if rules.PageBreakInside == avoidKeyword || rules.PageBreakInside == avoidColumnValue {
			for i := first + 1; i < end; i++ {
				units[i].keep, units[i].soft = true, false
			}
		}

		if first > 0 && first < len(units) {
			switch rules.PageBreakBefore {
			case pageBreakAlways:
				units[first].forced = true
				units[first].lead = max(e.scalePt(b.style.MarginTop), 0)
			case avoidKeyword, avoidColumnValue:
				units[first].keep, units[first].soft = true, false
			}
		}

		if end > 0 && end < len(units) {
			switch rules.PageBreakAfter {
			case pageBreakAlways:
				units[end].forced = true
			case avoidKeyword, avoidColumnValue:
				units[end].keep, units[end].soft = true, false
			}
		}
	}
}

// lineBoxBelow is how far a line reaches under its baseline: the line box
// bottom (half the leading under the descent), and never less than the glyph
// descent. A line fits a page when this much fits, as in Chrome. Paint in
// gowkhtmltopdf uses the same rule.
func lineBoxBelow(op *Op) float64 {
	lineH := op.H
	if lineH <= 0 {
		lineH = op.Size * textLineHeightFactor
	}

	if op.Font == nil || op.Font.UnitsPerEm() <= 0 || op.InkDescent <= 0 || op.RotateDeg != 0 {
		return lineH
	}

	ascent := float64(op.Font.Ascent()) * op.Size / float64(op.Font.UnitsPerEm())

	return max(op.InkDescent, (lineH-ascent+op.InkDescent)/2)
}
