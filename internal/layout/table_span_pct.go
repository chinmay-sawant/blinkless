package layout

import (
	"cmp"
	"slices"
)

// spanPercentWidths hands the percentage of each colspan cell to the columns
// it spans, as Chrome does for auto tables: what the cell asks for beyond the
// shares those columns already have goes to the ones without a share, in
// proportion to their max-content width. A table with no such cell is left as
// it was.
func (e *engine) spanPercentWidths(cellData [][]*box, share, given, colW, colMin []float64) {
	var spans []*box

	percent := false

	for _, row := range cellData {
		for _, cell := range row {
			if cell.span > 1 {
				spans = append(spans, cell)
				percent = percent || e.stylePtr(cell.node).WidthPercent >= 0
			}
		}
	}

	if !percent {
		return
	}

	// Content widths are redone from the single cells, so that a spanning
	// cell's content follows the shares instead of splitting evenly.
	singleCellWidths(cellData, given, colW, colMin)

	// Narrower spans settle their columns first.
	slices.SortStableFunc(spans, func(a, b *box) int { return cmp.Compare(a.span, b.span) })

	for _, cell := range spans {
		end := min(cell.col+cell.span, len(colW))
		spreadSpanPercent(e.stylePtr(cell.node).WidthPercent/percentDivisor, share[cell.col:end], colW[cell.col:end])

		total := 0.0
		unshared := false

		for _, s := range share[cell.col:end] {
			total += s
			unshared = unshared || s <= 0
		}

		if unshared {
			distributeSpanColumns(cell, tcell{col: cell.col, cSpan: cell.span}, colW, colMin, len(colW))

			continue
		}

		for col := cell.col; col < end; col++ {
			colW[col] = max(colW[col], cell.contentW*share[col]/total)
			colMin[col] = max(colMin[col], cell.contentMin*share[col]/total)
		}
	}
}

// definiteSpanWidths turns the widths of colspan cells into column hints for a
// table of definite width. A fixed table reads its first row and splits the
// cell's width evenly, as Chrome does; an auto one shares out a percentage as
// spanPercentWidths does. For a fixed table it returns, per column, the padding
// and border that a single cell's width leaves out, as noteCellWidth adds them.
func (e *engine) definiteSpanWidths(
	cellData [][]*box, colW, colMin, colPct, colAbs []float64, fixed bool,
) []float64 {
	if !fixed {
		share := make([]float64, len(colW))
		for col, pct := range colPct {
			share[col] = max(pct, 0) / percentDivisor
		}

		e.spanPercentWidths(cellData, share, colAbs, colW, colMin)

		for col, s := range share {
			if s > 0 {
				colPct[col] = s * percentDivisor
			}
		}

		return nil
	}

	if len(cellData) == 0 {
		return nil
	}

	colPad := make([]float64, len(colW))

	for _, cell := range cellData[0] {
		style := e.stylePtr(cell.node)
		if cell.span <= 1 {
			if style.geometry().BoxSizing != borderBox {
				colPad[cell.col] = style.horizontalChrome(e) + cell.borderExtraX
			}

			continue
		}

		for col := cell.col; col < min(cell.col+cell.span, len(colW)); col++ {
			switch {
			case style.WidthPercent >= 0:
				colPct[col] = style.WidthPercent / float64(cell.span)
			case style.Width >= 0:
				colAbs[col] = e.scalePt(style.Width) / float64(cell.span)
			}
		}
	}

	return colPad
}

// singleCellWidths resets the column widths to what the non-spanning cells
// need. A given width replaces the max-content width.
func singleCellWidths(cellData [][]*box, given, colW, colMin []float64) {
	clear(colW)
	clear(colMin)

	for _, row := range cellData {
		for _, cell := range row {
			if cell.span == 1 {
				colW[cell.col] = max(colW[cell.col], cell.contentW)
				colMin[cell.col] = max(colMin[cell.col], cell.contentMin)
			}
		}
	}

	for col, width := range given {
		if width > 0 {
			colW[col] = max(width, colMin[col])
		}
	}
}

// spreadSpanPercent gives the unshared columns of one span the part of pct
// that the shared ones do not cover. A pct below zero does nothing.
func spreadSpanPercent(pct float64, share, colW []float64) {
	surplus, width, free := pct, 0.0, 0

	for col, s := range share {
		surplus -= s

		if s <= 0 {
			width += colW[col]
			free++
		}
	}

	if surplus <= 0 || free == 0 {
		return
	}

	for col, s := range share {
		switch {
		case s > 0:
		case width > 0:
			share[col] = surplus * colW[col] / width
		default:
			share[col] = surplus / float64(free)
		}
	}
}
