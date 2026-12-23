package layout

import (
	"math"
	"slices"
)

// autoTableWidths applies the CSS widths of cells in a table with auto width,
// as Chrome does. A column with a given width takes the largest one its cells
// ask for, in place of their max-content width. A column with a percentage
// takes that share of the columns, and the table grows until every column fits
// its share, up to avail. Nothing goes under its min-content width. Spanning
// cells are sized from content, or share out their percentage.
func (e *engine) autoTableWidths(cellData [][]*box, colW, colMin []float64, avail float64) {
	given := make([]float64, len(colW))
	share := make([]float64, len(colW))

	for _, row := range cellData {
		for _, cell := range row {
			e.noteCellWidth(cell, given, share)
		}
	}

	for col, width := range given {
		if width > 0 {
			colW[col] = max(width, colMin[col])
		}
	}

	e.spanPercentWidths(cellData, share, given, colW, colMin)
	shareColumnWidths(share, colW, colMin, avail)
}

// noteCellWidth folds one cell's CSS width into its column. In a collapsed
// table borderExtraX swaps the two full side borders for half of each edge.
func (e *engine) noteCellWidth(cell *box, given, share []float64) {
	if cell.span != 1 {
		return
	}

	style := cell.style

	switch {
	case style.WidthPercent >= 0:
		share[cell.col] = max(share[cell.col], style.WidthPercent/percentDivisor)
	case style.Width >= 0:
		width := e.scalePt(style.Width)
		if style.geometry().BoxSizing != borderBox {
			width += style.horizontalChrome(e) + cell.borderExtraX
		}

		given[cell.col] = max(given[cell.col], width)
	}
}

// shareColumnWidths sizes the columns of an auto table that has percentages.
// share is each column's fraction, zero for none; colW holds the max-content
// widths and receives the used ones.
func shareColumnWidths(share, colW, colMin []float64, avail float64) {
	// Shares past 100% are cut off, the later columns first.
	left := 1.0
	for col := range share {
		share[col] = min(share[col], left)
		left -= share[col]
	}

	if !slices.ContainsFunc(share, func(s float64) bool { return s > 0 }) {
		return
	}

	need, sum, rest, restMin, shares, sharedMin := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0

	for col, width := range colW {
		sum += width

		if share[col] > 0 {
			need = max(need, width/share[col])
			shares += share[col]
			sharedMin += colMin[col]
		} else {
			rest += width
			restMin += colMin[col]
		}
	}

	need = max(need, sum)

	switch {
	case rest <= 0:
	case left > layoutCoordEpsilon:
		need = max(need, rest/left)
	default:
		need = math.Inf(1)
	}

	inner := max(min(need, avail), sharedMin+restMin)

	if rest <= 0 && restMin <= 0 {
		for col := range colW {
			colW[col] = max(inner*share[col]/shares, colMin[col])
		}

		return
	}

	used := 0.0

	for col := range colW {
		if share[col] > 0 {
			colW[col] = max(inner*share[col], colMin[col])
			used += colW[col]
		}
	}

	// Shares give up room, above their minimums, to the other columns.
	if over := used - (inner - restMin); over > 0 && used > sharedMin {
		keep := max(1-over/(used-sharedMin), 0)

		for col := range colW {
			if share[col] > 0 {
				colW[col] = colMin[col] + (colW[col]-colMin[col])*keep
			}
		}

		used -= over
	}

	remain := inner - used

	for col := range colW {
		if share[col] > 0 {
			continue
		}

		if remain < rest && rest > restMin {
			colW[col] = colMin[col] + max(remain-restMin, 0)*(colW[col]-colMin[col])/(rest-restMin)
		} else if rest > 0 {
			colW[col] = max(remain*colW[col]/rest, colMin[col])
		}
	}
}
