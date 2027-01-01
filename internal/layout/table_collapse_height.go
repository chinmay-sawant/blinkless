package layout

// In the collapsing border model neighbouring cells share one border, half of
// it on each side of the row edge (CSS 2.1 section 17.6.2). Cell measurement
// counts both of a cell's own borders in full, so rows are corrected to the
// shared edges here. Counting them in full made every bordered row one border
// too tall and pushed rows off the page foot that Chrome keeps.

// rowEdges holds the collapsed horizontal borders of one table. The zero value
// is a separate-border table.
type rowEdges struct {
	grid collapsedGrid
	// outerTop and outerBottom are the halves of the outer borders that lie
	// inside the table box when the table has no border of its own.
	outerTop, outerBottom float64
}

func (e *engine) collapsedRowEdges(tableBox *box, cellData [][]*box, grid collapsedGrid, nRows, nCols int) rowEdges {
	if tableBox.style.fragmentation().BorderCollapse != borderCollapseValue {
		return rowEdges{}
	}

	for _, cells := range cellData {
		for _, cell := range cells {
			cell.rowSpan = max(cell.rowSpan, 1)
			cell.kind = boxKindCell
		}
	}

	if grid.nRows == 0 {
		count := 0
		for _, cells := range cellData {
			count += len(cells)
		}

		all := make([]borderCell, 0, count)
		for _, cells := range cellData {
			for _, cell := range cells {
				all = append(all, borderCellOf(cell))
			}
		}

		grid = buildCollapsedGrid(all, nRows, nCols, axisHorizontal)
	}

	edges := rowEdges{grid: grid}
	if edges.grid.nRows == 0 {
		return edges
	}

	own := tableBox.style.borders()
	if own.BorderTop.Width == 0 {
		edges.outerTop = e.scalePt(edges.width(0, 0, nCols)) / 2
	}

	if own.BorderBottom.Width == 0 {
		edges.outerBottom = e.scalePt(edges.width(nRows, 0, nCols)) / 2
	}

	return edges
}

// width is the widest border on row edge row across columns [from, to).
func (r rowEdges) width(row, from, to int) float64 {
	widest := 0.0

	for col := max(from, 0); col < min(to, r.grid.nCols); col++ {
		if edge := r.grid.hEdges[row*r.grid.nCols+col]; edge.side != nil && borderVisible(*edge.side) {
			widest = max(widest, edge.side.Width)
		}
	}

	return widest
}

// shareCellBorders swaps the cell's two full borders in its measured height for
// half of each shared edge, and records how far its content moves up.
func (e *engine) shareCellBorders(cell *box, edges rowEdges) {
	cell.borderShift = 0

	if edges.grid.nRows == 0 || cell.style == nil {
		return
	}

	top := edges.width(cell.row, cell.col, cell.col+cell.span)
	bottom := edges.width(min(cell.row+cell.rowSpan, edges.grid.nRows), cell.col, cell.col+cell.span)
	own := cell.style.borders()

	cell.borderShift = e.scalePt(top/2 - own.BorderTop.Width)
	cell.contentH += e.scalePt((top+bottom)/2 - own.BorderTop.Width - own.BorderBottom.Width)
}
