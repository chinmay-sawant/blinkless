package layout

// autoTableCellWidths applies the CSS width of cells in a table with auto
// width. As in Chrome, a column with a given width takes the largest one its
// cells ask for, in place of their max-content width, and never less than its
// min-content width. Percentages and spanning cells are left to the content.
func (e *engine) autoTableCellWidths(placed []tcell, colW, colMin []float64) {
	given := make([]float64, len(colW))

	for _, cell := range placed {
		if cell.cSpan != 1 {
			continue
		}

		style := e.stylePtr(cell.node)
		if style.Width < 0 || style.WidthPercent >= 0 {
			continue
		}

		width := e.scalePt(style.Width)
		if style.geometry().BoxSizing != borderBox {
			width += e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
				e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width)
		}

		given[cell.col] = max(given[cell.col], width)
	}

	for col, width := range given {
		if width > 0 {
			colW[col] = max(width, colMin[col])
		}
	}
}
