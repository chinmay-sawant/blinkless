package layout

// The column counterpart of rowEdges: in the collapsing border model each cell
// holds half of the edge it shares with its neighbour, not its two full
// borders, and the table box holds the inner half of its outer edges.

// colEdges holds the collapsed vertical borders of one table. The zero value is
// a separate-border table.
type colEdges struct {
	grid                  collapsedGrid
	outerLeft, outerRight float64
}

func (e *engine) collapsedColumnEdges(table *box, placed []tcell, nRows, nCols int) colEdges {
	if table.style.fragmentation().BorderCollapse != borderCollapseValue {
		return colEdges{}
	}

	all := make([]borderCell, len(placed))
	for idx, p := range placed {
		all[idx] = borderCell{
			borders: e.stylePtr(p.node).borders(),
			row:     p.row, rowSpan: max(p.rSpan, 1), col: p.col, span: p.cSpan,
		}
	}

	// Row sizing and painting read the same grid.
	edges := colEdges{grid: buildCollapsedGrid(all, nRows, nCols, axisHorizontal|axisVertical)}
	if edges.grid.nRows == 0 {
		return edges
	}

	own := table.style.borders()
	if own.BorderLeft.Width == 0 {
		edges.outerLeft = e.scalePt(edges.width(0, 0, nRows)) / 2
	}

	if own.BorderRight.Width == 0 {
		edges.outerRight = e.scalePt(edges.width(nCols, 0, nRows)) / 2
	}

	return edges
}

// width is the widest border on column edge col across rows [from, to).
func (c colEdges) width(col, from, to int) float64 {
	widest := 0.0

	for row := max(from, 0); row < min(to, c.grid.nRows); row++ {
		if edge := c.grid.vEdges[row*(c.grid.nCols+1)+col]; edge.side != nil && borderVisible(*edge.side) {
			widest = max(widest, edge.side.Width)
		}
	}

	return widest
}

// shareCellSideBorders swaps the cell's two full side borders in its intrinsic
// widths for half of each shared edge, and records how its content box moves.
func (e *engine) shareCellSideBorders(cell *box, edges colEdges) {
	if edges.grid.nRows == 0 || cell.style == nil {
		return
	}

	last := cell.row + max(cell.rowSpan, 1)
	left := edges.width(cell.col, cell.row, last)
	right := edges.width(min(cell.col+cell.span, edges.grid.nCols), cell.row, last)
	own := cell.style.borders()

	cell.borderShiftX = e.scalePt(left/2 - own.BorderLeft.Width)
	cell.borderExtraX = e.scalePt((left+right)/2 - own.BorderLeft.Width - own.BorderRight.Width)
	cell.contentW += cell.borderExtraX
	cell.contentMin += cell.borderExtraX
}
