package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// gridCell is a placed grid item with its resolved grid coordinates.
type gridCell struct {
	n            *html.Node
	col, colSpan int
	row, rowSpan int
}

// gridOccupation tracks placed grid cells so auto-flow items skip overlaps.
type gridOccupation struct {
	nCols int
	// denseRows holds 1 uint64 bitset per row for nCols <= 64 and
	// 0 <= row < maxDenseGridRows, avoiding map and per-row slice allocations.
	denseRows []uint64
	// byRow maps row index to that row's occupancy bitset (nCols bits) for
	// wide (>64 col) or high-index rows. One map entry per row replaces the
	// old per-cell maps; the field name stays because security_caps_test.go
	// reads its length to prove the work budget bounds allocation.
	byRow    map[int][]uint64
	workLeft int
	err      error
}

// maxGridPlacementAttempts bounds implicit-row scanning during auto-placement
// so spanned or impossible dense layouts terminate instead of walking rows
// without end.
const maxGridPlacementAttempts = 1 << 16

// maxDenseGridRows bounds the compact slice-backed occupancy table for grids
// with at most 64 columns; rows beyond this fall back to byRow.
const maxDenseGridRows = 4096

// gridBitsetWord is one occupancy bitset word; a column bit inside it is
// addressed with gridBitsetShift and masked with gridBitsetMask.
const (
	gridBitsetWord  = 64
	gridBitsetShift = 6
	gridBitsetMask  = gridBitsetWord - 1
)

func newGridOccupation(nCols int) *gridOccupation {
	return &gridOccupation{nCols: nCols, workLeft: maxGridChecks}
}

// occWords returns the bitset words per row, at least one so mark on an
// empty grid cannot index a zero-length slice.
func (o *gridOccupation) occWords() int {
	words := (o.nCols + gridBitsetMask) / gridBitsetWord
	if words < 1 {
		return 1
	}

	return words
}

func (o *gridOccupation) ensureDense(row int) {
	if row < len(o.denseRows) {
		return
	}

	need := row + 1
	if need <= cap(o.denseRows) {
		oldLen := len(o.denseRows)
		o.denseRows = o.denseRows[:need]
		clear(o.denseRows[oldLen:])

		return
	}

	nextCap := max(need, len(o.denseRows)*2, 16)
	if nextCap > maxDenseGridRows {
		nextCap = maxDenseGridRows
	}

	grown := rentUint64s(nextCap)
	copy(grown, o.denseRows)

	if o.denseRows != nil {
		returnUint64s(o.denseRows)
	}

	o.denseRows = grown[:need]
}

func (o *gridOccupation) ensure(row int) {
	if o.byRow == nil {
		o.byRow = make(map[int][]uint64)
	}

	if o.byRow[row] != nil {
		return
	}

	o.byRow[row] = rentUint64s(o.occWords())
}

// release returns every rented row bitset to the pool. placeGridItems calls
// it on every exit; placed cells carry their own coordinates.
func (o *gridOccupation) release() {
	if o.denseRows != nil {
		returnUint64s(o.denseRows)
		o.denseRows = nil
	}

	for row, bits := range o.byRow {
		returnUint64s(bits)
		delete(o.byRow, row)
	}
}

func (o *gridOccupation) freeAt(row, col, rowSpan, colSpan int) bool {
	useDense := o.nCols <= gridBitsetWord

	for rowOffset := range rowSpan {
		targetRow := row + rowOffset

		var denseBits uint64

		var wideBits []uint64

		if useDense && targetRow >= 0 && targetRow < maxDenseGridRows {
			if targetRow < len(o.denseRows) {
				denseBits = o.denseRows[targetRow]
			}
		} else if o.byRow != nil {
			wideBits = o.byRow[targetRow]
		}

		for colOffset := range colSpan {
			if o.workLeft == 0 {
				o.err = errGridExtentExceeded
				// Stop the slot search. placeGridItems checks err before
				// using the coordinates or marking any cells.
				return true
			}

			o.workLeft--

			column := col + colOffset
			if column >= o.nCols || column < 0 {
				return false
			}

			if useDense && targetRow >= 0 && targetRow < maxDenseGridRows {
				if (denseBits>>column)&1 != 0 {
					return false
				}
			} else if wideBits != nil && (wideBits[column>>gridBitsetShift]>>(column&gridBitsetMask))&1 != 0 {
				return false
			}
		}
	}

	return true
}

func (o *gridOccupation) mark(row, col, rowSpan, colSpan int) {
	useDense := o.nCols <= gridBitsetWord

	for r := range rowSpan {
		targetRow := row + r
		if useDense && targetRow >= 0 && targetRow < maxDenseGridRows {
			o.ensureDense(targetRow)

			var mask uint64
			for i := range colSpan {
				column := col + i
				if column >= 0 && column < o.nCols {
					mask |= uint64(1) << column
				}
			}

			o.denseRows[targetRow] |= mask

			continue
		}

		o.ensure(targetRow)

		bits := o.byRow[targetRow]

		for i := range colSpan {
			column := col + i
			bits[column>>gridBitsetShift] |= uint64(1) << (column & gridBitsetMask)
		}
	}
}

// gridPendingItem holds precomputed span info for one child during CSS Grid
// §8.5 multi-pass placement.
type gridPendingItem struct {
	idx      int
	kid      *html.Node
	style    *ResolvedStyle
	rowStart int
	colStart int
	rowSpan  int
	colSpan  int
	definite bool
}

// placeGridItems runs CSS Grid §8.5 auto-placement over the collected kids in
// three passes (definite items, row-locked items, remaining auto/column-locked
// items) while preserving DOM order in the returned slice.
func placeGridItems(
	eng *engine,
	kids []*html.Node,
	areas gridTemplateAreasMap,
	occ *gridOccupation,
	nCols int,
	columnMajor, densePack bool, explicitRows int,
) []gridCell {
	// Implicit row band for column-major auto flow (grid-template-rows empty).
	implicitRows := gridImplicitRowCount(len(kids), nCols, areas.rows, explicitRows)
	minRows := max(implicitRows, 1)

	// Row bitsets rent from the uint64 pool and return here; placement
	// results are coordinates, so nothing escapes.
	defer occ.release()

	pending := make([]gridPendingItem, len(kids))
	for i, kid := range kids {
		style := eng.stylePtr(kid)
		rowStart, colStart, rowSpan, colSpan, definite := gridItemSpansPtr(style, areas, nCols)
		pending[i] = gridPendingItem{
			idx: i, kid: kid, style: style,
			rowStart: rowStart, colStart: colStart,
			rowSpan: rowSpan, colSpan: colSpan, definite: definite,
		}
	}

	placed := make([]gridCell, len(kids))
	cursorRow, cursorCol := 0, 0
	remainingCells := maxGridCells

	placeOne := func(item gridPendingItem, advanceCursor bool) bool {
		if !gridExtentWithinBudget(item.rowStart, item.colStart, item.rowSpan, item.colSpan, remainingCells) {
			eng.err = errGridExtentExceeded

			return false
		}

		row, col, rowSpan, colSpan := planGridItemPlacementResolved(
			item.style, item.rowStart, item.colStart, item.rowSpan, item.colSpan, item.definite,
			occ, nCols, cursorRow, cursorCol, columnMajor, densePack, minRows,
		)

		if occ.err != nil {
			eng.err = occ.err

			return false
		}

		if !gridExtentWithinBudget(row, col, rowSpan, colSpan, remainingCells) {
			eng.err = errGridExtentExceeded

			return false
		}

		remainingCells -= rowSpan * colSpan
		occ.mark(row, col, rowSpan, colSpan)

		cell := gridCell{n: item.kid, col: col, colSpan: colSpan, row: row, rowSpan: rowSpan}
		placed[item.idx] = cell

		if advanceCursor {
			cursorRow, cursorCol = nextGridCursor(cell, columnMajor, implicitRows, nCols)
		}

		return true
	}

	// Pass 1 (CSS Grid §8.5 Step 1): items with a definite row and column.
	for _, item := range pending {
		if !item.definite {
			continue
		}

		if !placeOne(item, false) {
			return nil
		}
	}

	// Pass 2 (CSS Grid §8.5 Step 2): items locked to a definite row with auto column.
	for _, item := range pending {
		if item.definite || item.rowStart < 0 || item.colStart >= 0 {
			continue
		}

		if !placeOne(item, false) {
			return nil
		}
	}

	// Pass 3 (CSS Grid §8.5 Step 4): column-locked and fully auto-placed items.
	for _, item := range pending {
		if item.definite || (item.rowStart >= 0 && item.colStart < 0) {
			continue
		}

		if !placeOne(item, true) {
			return nil
		}
	}

	return placed
}

func nextGridCursor(cell gridCell, columnMajor bool, implicitRows, nCols int) (int, int) {
	if columnMajor {
		row, col := cell.row+cell.rowSpan, cell.col
		if implicitRows > 0 && row >= implicitRows {
			return 0, col + 1
		}

		return row, col
	}

	row, col := cell.row, cell.col+cell.colSpan
	if col >= nCols {
		return row + 1, 0
	}

	return row, col
}

func gridImplicitRowCount(itemCount, nCols, areaRows, explicitRows int) int {
	if rows := max(areaRows, explicitRows); rows > 0 {
		return rows
	}

	return (itemCount + nCols - 1) / nCols
}

// gridItemSpans resolves the row/col start (0-based, -1 = auto) and span for
// one item. definite is true when both axes have an explicit or area-derived
// position.
func gridItemSpans(sty ResolvedStyle, areas gridTemplateAreasMap, nCols int) (int, int, int, int, bool) {
	return gridItemSpansPtr(&sty, areas, nCols)
}

// gridItemSpansPtr is the pointer-based span resolver used during placement so
// each item avoids copying ResolvedStyle.
func gridItemSpansPtr(sty *ResolvedStyle, areas gridTemplateAreasMap, nCols int) (int, int, int, int, bool) {
	grid := sty.grid()

	colSpan := grid.GridColumnSpan
	if colSpan < 1 {
		colSpan = 1
	}

	rowSpan := grid.GridRowSpan
	if rowSpan < 1 {
		rowSpan = 1
	}

	colStart := grid.GridColumnStart - 1 // 0-based; -1 = auto
	rowStart := grid.GridRowStart - 1

	colStart, colSpan = resolveGridAxisSpan(colStart, grid.GridColumnEnd, colSpan)
	rowStart, rowSpan = resolveGridAxisSpan(rowStart, grid.GridRowEnd, rowSpan)

	colStart, colSpan = expandGridColumnEndSpan(colStart, colSpan, nCols, grid.GridColumnEnd)

	if grid.GridRowEnd == -1 && rowStart >= 0 {
		// row -1 is best-effort: extend span if definite rows known elsewhere; handled via gridRowCount.
		_ = rowStart
	}

	rowStart, colStart, rowSpan, colSpan, definite := applyGridAreaSpan(
		rowStart, colStart, rowSpan, colSpan, grid.GridArea, areas,
	)

	if colSpan > nCols {
		colSpan = nCols
	}

	if rowStart >= 0 && colStart >= 0 {
		definite = true
	}

	return rowStart, colStart, rowSpan, colSpan, definite
}

// expandGridColumnEndSpan expands a -1 column end (last grid line, nCols+1
// for columns) into the column count it implies.
func expandGridColumnEndSpan(colStart, colSpan, nCols, gridColumnEnd int) (int, int) {
	// -1 means last grid line (nCols+1 for columns). Expand span to end.
	if gridColumnEnd != -1 {
		return colStart, colSpan
	}

	if colStart >= 0 {
		colSpan = nCols - colStart
		if colSpan < 1 {
			colSpan = 1
		}

		return colStart, colSpan
	}

	return 0, nCols
}

// applyGridAreaSpan overlays the named grid-area rect when the item names one
// present in areas. It returns the possibly updated spans plus definite.
func applyGridAreaSpan(
	rowStart, colStart, rowSpan, colSpan int, gridArea string, areas gridTemplateAreasMap,
) (int, int, int, int, bool) {
	if areas.names == nil || gridArea == "" {
		return rowStart, colStart, rowSpan, colSpan, false
	}

	name := strings.TrimSpace(gridArea)
	if name == "" {
		return rowStart, colStart, rowSpan, colSpan, false
	}

	rect, ok := resolveNamedGridArea(areas, name)
	if !ok {
		return rowStart, colStart, rowSpan, colSpan, false
	}

	return rect.row, rect.col, rect.rowSpan, rect.colSpan, true
}

func resolveGridAxisSpan(start, end, span int) (int, int) {
	if end <= 0 {
		return start, span
	}

	if start >= 0 && end-1 > start {
		return start, (end - 1) - start
	}

	if start < 0 {
		st := end - 1 - span
		if st < 0 {
			st = 0
		}

		return st, span
	}

	return start, span
}

// planGridItemPlacementResolved plans the row/col and span for one grid item
// using already-resolved spans so gridItemSpansPtr is not computed twice.
func planGridItemPlacementResolved(
	sty *ResolvedStyle,
	rowStart, colStart, rowSpan, colSpan int,
	definite bool,
	occ *gridOccupation,
	nCols, cursorRow, cursorCol int,
	columnMajor, densePack bool,
	minRows int,
) (int, int, int, int) {
	if sty.grid().GridRowEnd == -1 {
		rowStart, rowSpan = resolveGridRowEndSpan(rowStart, minRows)
	}

	var row, col int

	switch {
	case definite:
		row, col = placeGridItemDefinite(occ, rowStart, colStart, rowSpan, colSpan)
	case colStart >= 0:
		row, col = placeGridItemColumnPinned(occ, colStart, cursorRow, densePack, rowSpan, colSpan)
	case rowStart >= 0:
		row, col = placeGridItemRowPinned(occ, rowStart, nCols, rowSpan, colSpan)
	default:
		row, col = placeGridItemAutoFlow(occ, nCols, cursorRow, cursorCol, columnMajor, densePack, rowSpan, colSpan, minRows)
	}

	return row, col, rowSpan, colSpan
}

// resolveGridRowEndSpan expands a -1 row end (last grid line, best-effort)
// against the known implicit row band.
func resolveGridRowEndSpan(rowStart, minRows int) (int, int) {
	if rowStart >= 0 {
		if rowStart < minRows {
			span := minRows - rowStart
			if span < 1 {
				span = 1
			}

			return rowStart, span
		}

		return rowStart, 1
	}

	if minRows < 1 {
		return 0, 1
	}

	return 0, minRows
}

// placeGridItemDefinite drops an explicitly positioned item into its cell,
// pushing down on conflict.
func placeGridItemDefinite(occ *gridOccupation, rowStart, colStart, rowSpan, colSpan int) (int, int) {
	row, col := rowStart, colStart
	if row < 0 {
		row = 0
	}

	if col < 0 {
		col = 0
	}

	attempts := 0

	for !occ.freeAt(row, col, rowSpan, colSpan) {
		row++
		attempts++

		if attempts > maxGridPlacementAttempts {
			break
		}
	}

	return row, col
}

// placeGridItemColumnPinned places an item with an explicit column, starting
// at the auto-flow cursor unless dense packing.
func placeGridItemColumnPinned(
	occ *gridOccupation,
	colStart, cursorRow int,
	densePack bool,
	rowSpan, colSpan int,
) (int, int) {
	row := 0
	if !densePack {
		row = cursorRow
	}

	attempts := 0

	for !occ.freeAt(row, colStart, rowSpan, colSpan) {
		row++
		attempts++

		if attempts > maxGridPlacementAttempts {
			break
		}
	}

	return row, colStart
}

// placeGridItemRowPinned places an item with an explicit row, scanning
// columns left-to-right and wrapping to the next row on overflow.
func placeGridItemRowPinned(occ *gridOccupation, rowStart, nCols int, rowSpan, colSpan int) (int, int) {
	row, col := rowStart, 0

	attempts := 0

	for {
		if attempts > maxGridPlacementAttempts {
			break
		}

		attempts++

		if col+colSpan > nCols {
			col = 0
			row++

			continue
		}

		if occ.freeAt(row, col, rowSpan, colSpan) {
			break
		}

		col++
	}

	return row, col
}

// placeGridItemAutoFlow places an item by the grid-auto-flow cursor.
func placeGridItemAutoFlow(
	occ *gridOccupation,
	nCols, cursorRow, cursorCol int,
	columnMajor, densePack bool,
	rowSpan, colSpan, minRows int,
) (int, int) {
	startRow, startCol := cursorRow, cursorCol
	if densePack {
		startRow, startCol = 0, 0
	}

	if columnMajor {
		return findGridSlotColumnMajor(occ, nCols, startRow, startCol, rowSpan, colSpan, minRows)
	}

	return findGridSlotRowMajor(occ, nCols, startRow, startCol, rowSpan, colSpan)
}

// gridRowCount derives the implicit row count from placed items and areas.
func gridRowCount(placed []gridCell, areas gridTemplateAreasMap) int {
	maxRow := 0

	for _, p := range placed {
		end := p.row + p.rowSpan - 1
		if end > maxRow {
			maxRow = end
		}
	}

	numRows := maxRow + 1
	if areas.rows > numRows {
		numRows = areas.rows
	}

	if numRows < 1 {
		numRows = 1
	}

	return numRows
}

// gridAutoFlowMode returns column-major and dense flags from GridAutoFlow.
func gridAutoFlowMode(flow string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(flow)) {
	case fxCol:
		return true, false
	case gridFlowColumnDense:
		return true, true
	case gridFlowDense, gridFlowRowDense:
		return false, true
	default:
		return false, false
	}
}

// findGridSlotRowMajor searches row-major from (startRow, startCol).
func findGridSlotRowMajor(occ *gridOccupation, nCols, startRow, startCol, rowSpan, colSpan int) (int, int) {
	row, col := startRow, startCol

	attempts := 0

	for {
		if attempts > maxGridPlacementAttempts {
			return row, col
		}

		attempts++

		if col+colSpan > nCols {
			col = 0
			row++

			continue
		}

		if occ.freeAt(row, col, rowSpan, colSpan) {
			return row, col
		}

		col++
	}
}

// findGridSlotColumnMajor searches column-major with an expanding implicit
// row limit (needed when grid-template-rows is empty). Sparse callers pass a
// cursor; dense callers pass (0,0). minRows is the initial row band.
func findGridSlotColumnMajor(occ *gridOccupation, nCols, startRow, startCol, rowSpan, colSpan, minRows int) (int, int) {
	if colSpan > nCols {
		colSpan = nCols
	}

	if minRows < rowSpan {
		minRows = rowSpan
	}

	for maxRows := minRows; maxRows < 4096; maxRows++ {
		for col := 0; col+colSpan <= nCols; col++ {
			for row := 0; row+rowSpan <= maxRows; row++ {
				if row < startRow || (row == startRow && col < startCol) {
					continue
				}

				if occ.freeAt(row, col, rowSpan, colSpan) {
					return row, col
				}
			}
		}
	}

	return findGridSlotRowMajor(occ, nCols, startRow, startCol, rowSpan, colSpan)
}
