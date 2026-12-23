package layout

// sizeFixedTableColumns applies table-layout:fixed column used widths for a
// definite table border box, as Chrome does. A width hint is a content width:
// colPad adds the cell's padding and border. Percentage columns give up room
// when the hints overflow; point columns keep theirs and take any surplus.
// Columns without a hint split what is left; content is ignored.
func sizeFixedTableColumns(colW, colPct, colAbs, colPad []float64, tableW, chrome float64, nCols int) {
	inner := max(tableW-chrome, 0)
	absUsed, pctUsed, autoN := applyFixedColumnHints(colW, colPct, colAbs, colPad, inner)

	if room := max(inner-absUsed, 0); pctUsed > room {
		for idx := range colW {
			if colPct[idx] >= 0 {
				colW[idx] *= room / pctUsed
			}
		}

		pctUsed = room
	}

	fillFixedColumnRemainder(colW, colPct, colAbs, max(inner-absUsed-pctUsed, 0), autoN, nCols)
}

// applyFixedColumnHints sets the hinted columns and returns what the point and
// percentage ones use, and how many columns have no hint.
func applyFixedColumnHints(colW, colPct, colAbs, colPad []float64, inner float64) (float64, float64, int) {
	var (
		absUsed, pctUsed float64
		autoN            int
	)

	pad := func(idx int) float64 {
		if idx < len(colPad) {
			return colPad[idx]
		}

		return 0
	}

	for idx := range colW {
		switch {
		case colPct[idx] >= 0:
			colW[idx] = inner*colPct[idx]/percentDivisor + pad(idx)
			pctUsed += colW[idx]
		case colAbs[idx] >= 0:
			colW[idx] = colAbs[idx] + pad(idx)
			absUsed += colW[idx]
		default:
			autoN++
		}
	}

	return absUsed, pctUsed, autoN
}

// fillFixedColumnRemainder gives the leftover to the columns without a hint,
// else to the point columns, else to the percentage ones, in proportion.
func fillFixedColumnRemainder(
	colW, colPct, colAbs []float64, remain float64, autoN, nCols int,
) {
	if autoN > 0 {
		share := remain / float64(autoN)

		for idx := range colW {
			if colPct[idx] < 0 && colAbs[idx] < 0 {
				colW[idx] = share
			}
		}

		return
	}

	points := func(idx int) bool { return colPct[idx] < 0 }

	total := 0.0

	for idx := range colW {
		if points(idx) {
			total += colW[idx]
		}
	}

	if total <= 0 {
		points = func(int) bool { return true }
		total = sumColWidths(colW)
	}

	for idx := range colW {
		switch {
		case !points(idx):
		case total > 0:
			colW[idx] += remain * colW[idx] / total
		default:
			colW[idx] += remain / float64(nCols)
		}
	}
}
