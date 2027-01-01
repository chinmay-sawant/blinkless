package layout

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

func (e *engine) buildTable(node *html.Node, style ResolvedStyle, availW, posX, posY float64) *box {
	// flatten row groups into rows: header groups, body, then the footer group.
	// Header detection runs before the footer is appended, so footer <th>
	// rows never become a repeating header.
	head, body, foot := e.collectTableRows(node)
	rows := stripEmptyTableRows(append(head, body...))
	headerRows := resolveHeaderRows(rows, len(head))
	footStart := len(rows)
	rows = append(rows, stripEmptyTableRows(foot)...)

	tableBox := e.allocBox(node, e.stylePtr(node), boxKindTable, posX, posY)
	tableBox.headerRows = headerRows
	// Last, so absolute pseudo-elements paint over the finished grid.
	defer e.paintTableAbsPseudos(tableBox, rows)

	if len(rows) == 0 {
		return tableBox
	}

	placed, nCols := placeTableCells(rows, footStart)
	// A right-to-left table starts its columns at the right. Mirroring the grid
	// positions here keeps widths, spans and collapsed borders in visual order.
	if style.positioning().Direction == cssDirectionRTL {
		for i := range placed {
			placed[i].col = nCols - placed[i].col - placed[i].cSpan
		}
	}
	// A table of spacer rows alone has no columns but still has their height.
	if nCols == 0 && !slices.ContainsFunc(rows, isSpacerRow) {
		return tableBox
	}
	// Every placed cell is appended once while measuring rows. Reserve the
	// exact backing array so large tables do not retain geometric-growth
	// copies of their child pointers.
	tableBox.children = make([]*box, 0, len(placed)+1)

	fixedTable := style.fragmentation().TableLayout == positionFixed
	sides := e.collapsedColumnEdges(tableBox, placed, len(rows), nCols)
	tableBox.borderShiftX = sides.outerLeft
	colW, colMin, colPct, colAbs, cellData := e.measureTableColumns(placed, nCols, fixedTable, sides)
	if e.checkContext() {
		return tableBox
	}

	// Spacer rows after the last row with cells have no entry yet.
	for len(cellData) < len(rows) {
		cellData = append(cellData, nil)
	}

	markFooterCells(cellData, footStart)

	// table width
	// border-collapse: collapse suppresses the separate-border gap so colspan
	// header rows and body cells share edges instead of looking double-lined.
	spacingH := e.tableHSpacing(style)
	spacingV := e.tableVSpacing(style)
	if nCols == 0 {
		spacingH, spacingV = 0, 0
	}

	chrome := spacingH*float64(nCols+1) +
		e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width) +
		e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
		sides.outerLeft + sides.outerRight

	tableHint := e.tableWidthHint(style, availW)
	minTableW, maxTableW := e.tableMinMaxWidth(style, availW)
	margL, margR := e.scalePt(style.MarginLeft), e.scalePt(style.MarginRight)
	// An auto-width table fills what its margins leave. A percentage still
	// resolves against the whole containing block.
	fillW := availW
	if tableHint < 0 {
		fillW = max(availW-margL-margR, 0)
		if maxTableW >= 0 && maxTableW < fillW {
			fillW = maxTableW
		}
	}

	capNode := e.tableCaptionNode(node)

	var capStyle *ResolvedStyle
	if capNode != nil {
		capStyle = e.stylePtr(capNode)
	}

	side := captionSideValue(style, capStyle)
	gridHint, gridAvail, captionW := e.sideCaptionGridBudget(capNode, capStyle, side, tableHint, fillW)
	var colPad []float64

	switch {
	case gridHint >= 0:
		colPad = e.definiteSpanWidths(cellData, colW, colMin, colPct, colAbs, fixedTable)
	case nCols == 0:
		gridHint = chrome
	default:
		e.autoTableWidths(cellData, colW, colMin, gridAvail-chrome)
		tableBox.squeeze = tableSqueezeOf(colW, colMin, chrome, gridAvail)
		if minTableW > 0 {
			sumMax, _ := columnWidthSums(colW, colMin, chrome)
			if sumMax < minTableW {
				gridHint = minTableW
			}
		}
	}

	colW, gridW := sizeTableColumns(tableColumnEnv{
		colMin: colMin, colW: colW, colPct: colPct, colAbs: colAbs,
		colPad: colPad,
		chrome: chrome, availW: gridAvail, tableW: gridHint,
		fixed: fixedTable && gridHint >= 0,
	})
	tableBox.w = gridW

	outerW := gridW
	if captionSideHorizontal(side) {
		outerW += captionW
	}

	posX += e.usedMarginLeft(node, &style, true, outerW, availW, margL, margR)
	tableBox.x = posX

	gridX := posX
	if side == floatLeft && captionW > 0 {
		gridX = posX + captionW
	}

	tableY := posY

	if !captionSideHorizontal(side) && side != cssVerticalAlignBottom {
		if caption := e.attachCaption(tableBox, capNode, gridW, posX, posY); caption != nil {
			tableY = posY + caption.height
		}
	}

	e.layoutTableGrid(tableBox, style, rows, cellData, sides.grid, colW, spacingH, spacingV, nCols, gridX, tableY)
	e.placeTableCaption(tableBox, capNode, side, captionW, gridW, posX, posY)

	return tableBox
}

// tableSqueeze says how the room a parent gave limited an auto-width table.
type tableSqueeze uint8

const (
	tableFits  tableSqueeze = iota // every column has its preferred width
	tableTight                     // the table is as wide as the room
	tableFloor                     // the columns are at their minimum and stick out
)

func tableSqueezeOf(colW, colMin []float64, chrome, availW float64) tableSqueeze {
	sumMax, sumMin := columnWidthSums(colW, colMin, chrome)

	switch {
	case sumMax <= max(availW, sumMin)+relayoutEpsilon:
		return tableFits
	case sumMin < availW-relayoutEpsilon:
		return tableTight
	default:
		return tableFloor
	}
}

func (e *engine) layoutTableGrid(
	tableBox *box, style ResolvedStyle, rows [][]*html.Node, cellData [][]*box,
	grid collapsedGrid, colW []float64, spacingH, spacingV float64, nCols int, posX, tableY float64,
) {
	// A table can end in rows without cells, which cellData leaves out.
	if grid.nRows != len(cellData) || grid.nCols != len(colW) {
		grid = collapsedGrid{}
	}

	padL := e.scalePt(style.PaddingLeft) + e.scalePt(style.borders().BorderLeft.Width) + tableBox.borderShiftX
	rowHeights, rowTops, curY := e.measureTableRows(
		tableBox, rows, cellData, grid, colW, spacingH, spacingV, nCols, posX, tableY, padL,
	)
	if e.checkContext() {
		return
	}

	tableBox.rows = cellData
	tableBox.rowTops, tableBox.rowHeights = rowTops, rowHeights
	tableHeight := e.borderBoxBottom(&style, curY)
	tableBox.height = tableY + tableHeight - tableBox.y

	e.emitTableBackground(tableBox, &style, clipRect{x: posX, y: tableY, w: tableBox.w, h: tableHeight})

	e.emitTableCells(tableBox, style, posX, tableY, tableHeight, padL, colW, rowTops, rowHeights, cellData, grid)
}

func (e *engine) attachCaption(tableBox *box, capNode *html.Node, tableW, posX, posY float64) *box {
	caption := e.buildCaptionAt(capNode, tableW, posX, posY)
	if caption == nil {
		return nil
	}

	tableBox.children = append(tableBox.children, caption)

	return caption
}

func captionSideValue(tableStyle ResolvedStyle, captionStyle *ResolvedStyle) string {
	raw := ""
	if tableStyle.fragmentation().CaptionSide != "" {
		raw = tableStyle.fragmentation().CaptionSide
	} else if captionStyle != nil {
		raw = captionStyle.fragmentation().CaptionSide
	}
	if raw == "" {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "block-start":
		return cssVerticalAlignTop
	case "block-end":
		return cssVerticalAlignBottom
	case "inline-start":
		return floatLeft
	case "inline-end":
		return floatRight
	default:
		return raw
	}
}

func captionSideHorizontal(side string) bool {
	return side == floatLeft || side == floatRight
}

func (e *engine) sideCaptionGridBudget(
	capNode *html.Node, capStyle *ResolvedStyle, side string, tableHint, availW float64,
) (float64, float64, float64) {
	gridHint, gridAvail := tableHint, availW
	if !captionSideHorizontal(side) || capNode == nil {
		return gridHint, gridAvail, 0
	}

	outer := tableHint
	if outer < 0 {
		outer = availW
	}

	captionW := e.sideCaptionUsedWidth(capNode, capStyle, outer)
	if captionW <= 0 {
		return gridHint, gridAvail, 0
	}

	if gridHint >= 0 {
		gridHint -= captionW
		if gridHint < 0 {
			gridHint = 0
		}
	}

	gridAvail -= captionW
	if gridAvail < 0 {
		gridAvail = 0
	}

	return gridHint, gridAvail, captionW
}

func (e *engine) sideCaptionUsedWidth(capNode *html.Node, capStyle *ResolvedStyle, outerW float64) float64 {
	if capNode == nil || outerW <= 0 {
		return 0
	}

	maxW := outerW * 0.4

	if capStyle != nil && capStyle.Width >= 0 {
		used := e.scalePt(capStyle.Width)
		if used > maxW {
			return maxW
		}

		return used
	}

	st := initialStyle()
	if capStyle != nil {
		st = *capStyle
	}

	_, maxC := e.measureCellMinMax(capNode, &st)
	if maxC > maxW {
		return maxW
	}

	return maxC
}

func (e *engine) placeTableCaption(
	tableBox *box, capNode *html.Node, side string, captionW, gridW, posX, posY float64,
) {
	switch {
	case side == cssVerticalAlignBottom:
		if caption := e.attachCaption(tableBox, capNode, tableBox.w, posX, posY+tableBox.height); caption != nil {
			tableBox.height += caption.height
		}
	case captionSideHorizontal(side) && captionW > 0:
		capX := posX
		if side == floatRight {
			capX = posX + gridW
		}

		caption := e.attachCaption(tableBox, capNode, captionW, capX, posY)
		if caption == nil {
			return
		}

		tableBox.w = gridW + captionW
		if caption.height > tableBox.height {
			tableBox.height = caption.height
		}
	}
}

func (e *engine) tableCaptionNode(node *html.Node) *html.Node {
	for _, child := range e.boxChildren(node) {
		if child.Type != html.ElementNode {
			continue
		}

		style := e.stylePtr(child)
		if style.Display != cssDisplayNone &&
			(child.Name == htmlCaption || style.Display == displayTableCaption) {
			return child
		}
	}

	return nil
}

func (e *engine) buildCaptionAt(capNode *html.Node, width, posX, posY float64) *box {
	if capNode == nil {
		return nil
	}

	return e.build(capNode, width, posX, posY)
}

// tableHSpacing is the horizontal inter-cell gap: border-collapse suppresses it.
func (e *engine) tableHSpacing(st ResolvedStyle) float64 {
	if st.fragmentation().BorderCollapse == borderCollapseValue {
		return 0
	}

	return e.scalePt(st.fragmentation().BorderSpacing)
}

// tableVSpacing is the vertical inter-cell gap: border-collapse suppresses it.
func (e *engine) tableVSpacing(style ResolvedStyle) float64 {
	if style.fragmentation().BorderCollapse == borderCollapseValue {
		return 0
	}

	if style.fragmentation().BorderSpacingV != 0 {
		return e.scalePt(style.fragmentation().BorderSpacingV)
	}

	return e.scalePt(style.fragmentation().BorderSpacing)
}

// emitTableCells paints the cell backgrounds/borders and the collapsed grid
// row-by-row so a row's grid segments land in the same op index span as its
// cells (pagination moves them together).
func (e *engine) emitTableCells(
	tableBox *box, sty ResolvedStyle, posX, posY, tableHeight, padL float64,
	colW, rowTops, rowHeights []float64, cellData [][]*box, grid collapsedGrid,
) {
	collapse := sty.fragmentation().BorderCollapse == borderCollapseValue
	// Separate borders: stroke the table box. Collapsed grids include the
	// outer perimeter — stroking both doubles the outer edge and leaves the
	// table chrome behind when only cell ops shift across pages.
	if !collapse && sty.Visibility != overflowHidden && sty.Visibility != borderCollapseValue {
		e.emitBorders(sty, posX, posY, tableBox.w, tableHeight)
	}

	lastNonEmpty := lastNonEmptyRow(rowHeights)
	parts := e.tablePartRects(cellData, rowTops, rowHeights)

	if collapse {
		// Column boundaries and collapsed border edges are the same for every
		// row; precompute both once in O(cells) instead of scanning all cells
		// per edge.
		xList := gridColumnEdges(posX+padL, colW)
		if grid.nRows == 0 {
			grid = buildCollapsedGrid(borderCellsOf(tableBox), len(rowHeights), len(xList)-1, axisHorizontal|axisVertical)
		}

		poll := newCtxPoll(e.ctx)
		for rowIdx, cells := range cellData {
			if poll.poll() {
				e.err = poll.err

				return
			}

			for _, cell := range cells {
				// Skip paint for collapsed empty rows (h≈0); content was
				// ink-less and would only re-inflate phantom bands.
				if cell.height > 0.01 {
					e.emitCell(cell, true, parts)
				}
			}

			if rowHeights[rowIdx] > 0.01 {
				e.emitCollapsedRowGrid(tableBox, &grid, rowIdx, rowIdx == lastNonEmpty, xList, rowTops, rowHeights)
			}
		}

		return
	}

	for _, cell := range tableBox.children {
		if cell.kind != boxKindCell {
			continue
		}
		if cell.height > 0.01 {
			e.emitCell(cell, false, parts)
		}
	}
}

// tcell is one placed table cell: its source node, grid position and spans.
type tcell struct {
	node         *html.Node
	row, col     int
	cSpan, rSpan int
}

// collectTableRows flattens row groups and returns the header-group rows, the
// body rows and the footer-group rows, so the caller can order them as CSS 2.1
// section 17.2 does whatever the source order. Only the first footer group is
// the footer; later ones are ordinary row groups.
func (e *engine) collectTableRows(node *html.Node) ([][]*html.Node, [][]*html.Node, [][]*html.Node) {
	var head, body, foot [][]*html.Node

	footerSeen := false

	var collect func(n *html.Node, dst *[][]*html.Node)
	collect = func(n *html.Node, dst *[][]*html.Node) {
		for _, child := range e.tableKids(n) {
			if child.Type != html.ElementNode {
				continue
			}

			cstate := e.stylePtr(child)
			if cstate.Display == cssDisplayNone || cstate.Visibility == borderCollapseValue {
				continue
			}

			switch {
			case cstate.Display == displayTableRow:
				*dst = append(*dst, rowCellNodes(child, e))
			case cstate.Display == displayHeaderGroup:
				collect(child, &head)
			case cstate.Display == displayFooterGroup && !footerSeen:
				footerSeen = true

				collect(child, &foot)
			case cstate.Display == displayFooterGroup, strings.HasSuffix(cstate.Display, "row-group"):
				collect(child, &body)
			}
		}
	}
	collect(node, &body)

	return head, body, foot
}

// rowCellNodes returns the table-cell children of a <tr>, or the spacer marker
// for a row with a height and no cells.
func rowCellNodes(tr *html.Node, e *engine) []*html.Node {
	children := e.tableKids(tr)
	cells := make([]*html.Node, 0, len(children))

	for _, cell := range children {
		if cell.Type == html.ElementNode && e.stylePtr(cell).Display == displayTableCell {
			cells = append(cells, cell)
		}
	}

	if st := e.stylePtr(tr); len(cells) == 0 && st.Height > 0 && st.HeightPercent < 0 {
		return []*html.Node{tr, nil}
	}

	return cells
}

// resolveHeaderRows fixes up the thead-derived header count after empty rows
// were stripped, falling back to a leading band of <th> cells.
func resolveHeaderRows(rows [][]*html.Node, headerRows int) int {
	if headerRows > len(rows) {
		headerRows = len(rows)
	}
	// If thead contributed only empty rows, fall through to leading-th.
	if headerRows > 0 {
		// Verify leading rows still look like headers (all th); otherwise
		// the count was empty-thead noise.
		if countLeadingTHRows(rows[:headerRows]) != headerRows {
			headerRows = 0
		}
	}

	// Tables without <thead> often still use a leading row of <th> cells as
	// column headers (common HTML pattern). Treat consecutive leading all-th
	// rows as repeating headers for multi-page tables — generic, not site CSS.
	if headerRows == 0 {
		headerRows = countLeadingTHRows(rows)
	}

	return headerRows
}

// markFooterCells flags the cells of the footer group, rows footStart on, so
// pagination metadata can name them (PrintBox.IsTfoot).
func markFooterCells(cellData [][]*box, footStart int) {
	for _, cells := range cellData[min(footStart, len(cellData)):] {
		for _, cell := range cells {
			cell.inFooter = true
		}
	}
}

// placeTableCells assigns each cell a column index honoring rowspan holes and
// discovers the column count. Rows from footStart on are the footer group; a
// rowspan above it stops there. Returns the placed cells and nCols.
func placeTableCells(rows [][]*html.Node, footStart int) ([]tcell, int) {
	placed := make([]tcell, 0, tableCellCount(rows))

	nRows := len(rows)
	occupied := make([][]int, nRows) // per-row remaining coverage counts
	nCols := 0

	var (
		rowCols int
		spare   []int // the counts of a finished row, free for the next one
	)

	for rowI, runic := range rows {
		if isSpacerRow(runic) {
			// No cells to place, but row spans still pass through it.
			runic = nil
		}

		if occupied[rowI] == nil {
			spare = slices.Grow(spare[:0], nCols)[:nCols]
			clear(spare)
			occupied[rowI] = spare
		}

		maxSpan := maxTableSpan
		if rowI < footStart && footStart < nRows {
			maxSpan = footStart - rowI
		}

		placed, rowCols = placeRowCells(occupied, rowI, runic, nRows, maxSpan, placed)

		if rowCols > nCols {
			nCols = rowCols
		}

		if len(occupied[rowI]) > nCols {
			nCols = len(occupied[rowI])
		}

		spare = occupied[rowI]
	}

	return placed, nCols
}

func tableCellCount(rows [][]*html.Node) int {
	count := 0
	for _, row := range rows {
		count += len(row)
	}

	return count
}

// placeRowCells assigns one row's cells to columns, honoring rowspan holes.
func placeRowCells(
	occupied [][]int,
	rowI int,
	runic []*html.Node,
	nRows, maxSpan int,
	placed []tcell,
) ([]tcell, int) {
	nCols := 0
	cidx := 0

	for _, cellNode := range runic {
		cstate, rowS := colSpan(cellNode), min(cellRowSpan(cellNode), maxSpan)
		if cstate < 1 {
			cstate = 1
		}

		if rowS < 1 {
			rowS = 1
		}

		for cidx < len(occupied[rowI]) && occupied[rowI][cidx] > 0 {
			cidx++
		}

		for len(occupied[rowI]) < cidx+cstate {
			occupied[rowI] = append(occupied[rowI], 0)
		}

		for k := range cstate {
			occupied[rowI][cidx+k] = rowS // covered for rs rows including this one
		}

		markRowspanCoverage(occupied, rowI, cidx, cstate, rowS, nRows)

		placed = append(placed, tcell{node: cellNode, row: rowI, col: cidx, cSpan: cstate, rSpan: rowS})

		if end := cidx + cstate; end > nCols {
			nCols = end
		}

		cidx += cstate
	}

	return placed, nCols
}

// markRowspanCoverage records that a rowspan cell covers columns
// [cidx, cidx+cstate) for rowS rows below rowI.
func markRowspanCoverage(occupied [][]int, rowI, cidx, cstate, rowS, nRows int) {
	for rowR := 1; rowR < rowS && rowI+rowR < nRows; rowR++ {
		for len(occupied[rowI+rowR]) < cidx+cstate {
			occupied[rowI+rowR] = append(occupied[rowI+rowR], 0)
		}

		for k := range cstate {
			if occupied[rowI+rowR][cidx+k] < rowS-rowR {
				occupied[rowI+rowR][cidx+k] = rowS - rowR
			}
		}
	}
}

// measureTableColumns measures each cell's min/max-content width; colspan
// cells contribute their content width evenly across the spanned columns
// (min floor per col). Returns column hints and the per-row cell boxes.
func (e *engine) measureTableColumns(
	placed []tcell, nCols int, fixedTable bool, sides colEdges,
) ([]float64, []float64, []float64, []float64, [][]*box) {
	colW := make([]float64, nCols)   // preferred = max-content
	colMin := make([]float64, nCols) // shrink floor = min-content
	colPct := make([]float64, nCols) // >=0 means width:% of table; -1 = auto
	colAbs := make([]float64, nCols) // >=0 means absolute width pt; -1 = auto

	for i := range colPct {
		colPct[i] = -1
		colAbs[i] = -1
	}

	nRows := 0
	for _, p := range placed {
		if p.row+1 > nRows {
			nRows = p.row + 1
		}
	}

	rowCounts := make([]int, nRows)
	for _, p := range placed {
		rowCounts[p.row]++
	}

	cellData := make([][]*box, nRows)
	for i := range cellData {
		cellData[i] = make([]*box, 0, rowCounts[i])
	}

	poll := newCtxPoll(e.ctx)
	for _, page := range placed {
		if poll.poll() {
			e.err = poll.err

			return nil, nil, nil, nil, nil
		}

		cell := e.buildCell(page.node, page.col, page.cSpan)
		cell.row, cell.rowSpan = page.row, page.rSpan
		e.shareCellSideBorders(cell, sides)
		cellData[page.row] = append(cellData[page.row], cell)
		cstate := e.styleVal(page.node)
		allowHint := !fixedTable || page.row == 0

		switch {
		case page.cSpan == 1:
			applySingleCellColumn(cell, cstate, colW, colMin, colPct, colAbs, page.col, e, allowHint)
		case page.cSpan > 1:
			distributeSpanColumns(cell, page, colW, colMin, nCols)
		}
	}

	return colW, colMin, colPct, colAbs, cellData
}

// applySingleCellColumn folds one non-spanning cell's width contribution and
// width hints into its column.
func applySingleCellColumn(
	cell *box, cstate ResolvedStyle, colW, colMin, colPct, colAbs []float64, col int, eng *engine,
	allowHint bool,
) {
	if cell.contentW > colW[col] {
		colW[col] = cell.contentW
	}

	if cell.contentMin > colMin[col] {
		colMin[col] = cell.contentMin
	}

	if allowHint && cstate.WidthPercent >= 0 && colPct[col] < 0 {
		colPct[col] = cstate.WidthPercent
	}

	if allowHint && cstate.Width >= 0 && colAbs[col] < 0 {
		colAbs[col] = eng.scalePt(cstate.Width)
	}
}

// distributeSpanColumns spreads a colspan cell's width evenly across the
// spanned columns (min floor per col).
func distributeSpanColumns(cell *box, page tcell, colW, colMin []float64, nCols int) {
	var sumMax, sumMin float64
	for k := 0; k < page.cSpan && page.col+k < nCols; k++ {
		sumMax += colW[page.col+k]
		sumMin += colMin[page.col+k]
	}

	if cell.contentW > sumMax {
		extra := (cell.contentW - sumMax) / float64(page.cSpan)
		for k := 0; k < page.cSpan && page.col+k < nCols; k++ {
			colW[page.col+k] += extra
		}
	}

	if cell.contentMin > sumMin {
		extra := (cell.contentMin - sumMin) / float64(page.cSpan)
		for k := 0; k < page.cSpan && page.col+k < nCols; k++ {
			colMin[page.col+k] += extra
		}
	}
}

// tableMinMaxWidth resolves the table's min-width and max-width constraints in
// scaled points. maxW < 0 means no max-width; per CSS 2.1 §10.4, min-width
// wins when minW > maxW.
func (e *engine) tableMinMaxWidth(st ResolvedStyle, availW float64) (minW, maxW float64) {
	g := st.geometry()
	if g.MinWidthPercent >= 0 {
		minW = availW * g.MinWidthPercent / 100
	} else if g.MinWidth > 0 {
		minW = e.scalePt(g.MinWidth)
	}

	maxW = -1
	if g.MaxWidthPercent >= 0 {
		maxW = availW * g.MaxWidthPercent / 100
	} else if g.MaxWidth >= 0 {
		maxW = e.scalePt(g.MaxWidth)
	}

	if maxW >= 0 && minW > maxW {
		maxW = minW
	}

	return minW, maxW
}

// tableWidthHint resolves the definite table border-box width hint (-1 = auto).
func (e *engine) tableWidthHint(st ResolvedStyle, availW float64) float64 {
	var hint float64 = -1 // auto
	if st.WidthPercent >= 0 {
		hint = availW * st.WidthPercent / 100
	} else if st.Width >= 0 {
		hint = e.scalePt(st.Width)
		if hint > availW && availW > 0 {
			hint = availW
		}
	}

	if hint >= 0 {
		minW, maxW := e.tableMinMaxWidth(st, availW)
		if maxW >= 0 && hint > maxW {
			hint = maxW
		}
		if minW > 0 && hint < minW {
			hint = minW
		}
	}

	return hint
}

// measureTableRows lays out every cell at its final column width and resolves
// row heights: single-row cells first, then rowspan growth, then final tops
// and cell heights. Returns rowHeights, rowTops and the content height.
func (e *engine) measureTableRows(
	tableBox *box, rows [][]*html.Node, cellData [][]*box, grid collapsedGrid, colW []float64,
	spacingH, spacingV float64, nCols int, posX, posY, padL float64,
) ([]float64, []float64, float64) {
	// Ink flags live on the cell boxes in cellData (recorded once at build
	// time), so the row loop reads flags instead of re-walking each cell.
	// rows names the <tr> of each row for its CSS height.
	nRows := len(cellData)
	rowHeights := make([]float64, nRows)
	rowTops := make([]float64, nRows)
	edges := e.collapsedRowEdges(tableBox, cellData, grid, nRows, len(colW))
	curY := e.scalePt(tableBox.style.PaddingTop) + e.scalePt(tableBox.style.borders().BorderTop.Width) + spacingV +
		edges.outerTop
	// Measure each cell at its final column width; row height from single-row
	// cells first. Rowspan cells enlarge the spanned rows afterward.
	// Rows with no local cells (rowspan holes) or only ink-less cells stay at
	// height 0 until rowspan growth — do not invent a 1pt phantom band.
	poll := newCtxPoll(e.ctx)
	for rowIdx, cells := range cellData {
		if poll.poll() {
			e.err = poll.err

			return rowHeights, rowTops, curY
		}

		rowTops[rowIdx] = posY + curY
		rowH := e.measureRowCells(tableBox, cells, rowIdx, colW, spacingH, nCols, posX, padL, rowTops, edges)
		// Collapse rows whose cells have no ink (only padding/borders of empty
		// th/td). Keep a hairline only when the row has cells that paint
		// borders in separate-border mode and measured some chrome — pure
		// empty content collapses to 0 so border-collapse grids do not draw
		// a phantom empty band above real headers.
		if rowH > 0 && rowCellsHaveNoInk(cells) {
			rowH = 0
		}

		// A CSS height holds even for a row with no ink, as a spacer row.
		rowH = max(rowH, e.minRowHeight(rows[rowIdx], cells))
		rowHeights[rowIdx] = rowH

		if rowH > 0 || spacingV > 0 {
			curY += rowH + spacingV
		}
	}

	e.growRowspanRows(tableBox, nRows, rowHeights, spacingV)
	e.growRowsToTableHeight(tableBox.style, rows, cellData, rowHeights, spacingV)

	// Recompute tops and assign final cell heights after rowspan growth.
	curY = e.scalePt(tableBox.style.PaddingTop) + e.scalePt(tableBox.style.borders().BorderTop.Width) + spacingV +
		edges.outerTop
	for rowIdx := range rowHeights {
		rowTops[rowIdx] = posY + curY
		curY += rowHeights[rowIdx] + spacingV
	}

	assignFinalCellHeights(tableBox, nRows, rowHeights, rowTops, spacingV)

	return rowHeights, rowTops, curY + edges.outerBottom
}

// measureRowCells sizes and measures the cells of one row at their final
// column widths, returning the row height (single-row cells only).
func (e *engine) measureRowCells(
	tableBox *box, cells []*box, rowIdx int, colW []float64,
	spacing float64, nCols int, posX, padL float64, rowTops []float64, edges rowEdges,
) float64 {
	rowH := 0.0

	for _, cell := range cells {
		if cell.rowSpan < 1 {
			cell.rowSpan = 1
		}

		cellW := 0.0
		for k := 0; k < cell.span && cell.col+k < nCols; k++ {
			cellW += colW[cell.col+k]
		}

		cellW += spacing * float64(cell.span-1)
		cell.w = cellW
		cell.x = posX + padL + spacing

		for c := 0; c < cell.col && c < nCols; c++ {
			cell.x += colW[c] + spacing
		}

		cell.y = rowTops[rowIdx]
		e.measureCellHeight(cell, cellW)
		e.shareCellBorders(cell, edges)

		if cell.rowSpan == 1 && cell.contentH > rowH {
			rowH = cell.contentH
		}

		tableBox.children = append(tableBox.children, cell)
	}

	return rowH
}

// growRowspanRows enlarges the spanned rows so rowspan cells fit their
// content across the whole band.
func (e *engine) growRowspanRows(tableBox *box, nRows int, rowHeights []float64, spacing float64) {
	for _, cell := range tableBox.children {
		if cell.kind != boxKindCell {
			continue
		}
		if cell.rowSpan <= 1 {
			continue
		}

		start := cell.row
		if start < 0 {
			continue
		}

		end := start + cell.rowSpan
		if end > nRows {
			end = nRows
		}

		sum := 0.0
		for rowIdx := start; rowIdx < end; rowIdx++ {
			sum += rowHeights[rowIdx]
			if rowIdx+1 < end {
				sum += spacing
			}
		}

		if need := e.cellRowHeight(cell); need > sum {
			extra := (need - sum) / float64(end-start)
			for rowIdx := start; rowIdx < end; rowIdx++ {
				rowHeights[rowIdx] += extra
			}
		}
	}
}

// assignFinalCellHeights sets cell.y/height/rowBoxH from the resolved rows.
func assignFinalCellHeights(tb *box, nRows int, rowHeights, rowTops []float64, spacing float64) {
	for _, cell := range tb.children {
		if cell.kind != boxKindCell {
			continue
		}
		start := cell.row
		if start < 0 {
			continue
		}

		cell.y = rowTops[start]

		rs := cell.rowSpan
		if rs < 1 {
			rs = 1
		}

		end := start + rs
		if end > nRows {
			end = nRows
		}

		height := 0.0
		for ri := start; ri < end; ri++ {
			height += rowHeights[ri]
			if ri+1 < end {
				height += spacing
			}
		}

		cell.height = height
		cell.rowBoxH = rowHeights[start]
	}
}

// lastNonEmptyRow returns the index of the last row with nonzero height.
func lastNonEmptyRow(rowHeights []float64) int {
	last := -1

	for ri := range rowHeights {
		if rowHeights[ri] > 0.01 {
			last = ri
		}
	}

	return last
}

// emitCollapsedRowGrid strokes the shared border-collapse grid for one table
// row (top edge + verticals; bottom edge when lastRow). Ops are appended
// immediately after that row's cells and folded into the row's op range.
// xList holds the precomputed column boundary positions (shared across rows).
func (e *engine) emitCollapsedRowGrid(
	tableBox *box, grid *collapsedGrid, rowIdx int, lastRow bool, xList []float64, rowTops, rowHeights []float64,
) {
	if rowIdx < 0 || rowIdx >= len(rowHeights) || rowHeights[rowIdx] <= 0.01 || len(xList) < 2 {
		return
	}

	nCols := len(xList) - 1

	yStart := rowTops[rowIdx]
	yEnd := yStart + rowHeights[rowIdx]
	gridStart := len(e.ops)
	// The row's top edge, verticals, and bottom edge become one OpGridRun in
	// emission order. Skip top segments under rowspan continuations so a
	// multi-row Year cell is not bisected mid-table;
	// paint.capTablePageBreaks re-seals full tops for page fragments where
	// those holes look open.
	stroke := &rowGridStroker{e: e, batch: true, segs: e.gridScratch[:0]}
	emitGridTopEdges(stroke, grid, rowIdx, xList, yStart)
	emitGridVerticals(stroke, grid, rowIdx, nCols, xList, yStart, yEnd)

	if lastRow {
		emitGridBottomEdges(stroke, grid, rowIdx, xList, yEnd)
	}

	e.gridScratch = stroke.segs
	e.addGridRun(stroke.segs)

	gridEnd := len(e.ops) - 1
	if gridEnd >= gridStart && rowIdx < len(tableBox.rows) {
		expandRowOpRange(tableBox.rows[rowIdx], gridStart, gridEnd)
	}
}

// gridColumnEdges returns the x positions of the nCols+1 column boundaries.
func gridColumnEdges(left float64, colW []float64) []float64 {
	nCols := len(colW)
	xList := make([]float64, nCols+1)
	xList[0] = left

	for i := range nCols {
		xList[i+1] = xList[i] + colW[i]
	}

	return xList
}

// emitGridTopEdges strokes the row's top edge, skipping rowspan
// continuations so a multi-row cell is not bisected mid-table.
func emitGridTopEdges(stroke *rowGridStroker, grid *collapsedGrid, rowIdx int, xList []float64, yStart float64) {
	base := rowIdx * grid.nCols
	for cidx := range grid.nCols {
		edge := grid.hEdges[base+cidx]
		if (rowIdx > 0 && edge.covered) || edge.side == nil || !borderVisible(*edge.side) {
			continue
		}

		stroke.hline(xList[cidx], xList[cidx+1], yStart, *edge.side)
	}
}

// emitGridVerticals strokes the row's vertical edges.
func emitGridVerticals(
	stroke *rowGridStroker, grid *collapsedGrid, rowIdx, nCols int, xList []float64, yStart, yEnd float64,
) {
	base := rowIdx * (nCols + 1)
	for cidx := 0; cidx <= nCols; cidx++ {
		edge := grid.vEdges[base+cidx]
		if (cidx > 0 && cidx < nCols && edge.covered) || edge.side == nil || !borderVisible(*edge.side) {
			continue
		}

		stroke.vline(xList[cidx], yStart, yEnd, *edge.side)
	}
}

// emitGridBottomEdges strokes the bottom edge of the last row.
func emitGridBottomEdges(stroke *rowGridStroker, grid *collapsedGrid, rowIdx int, xList []float64, yEnd float64) {
	base := (rowIdx + 1) * grid.nCols
	for ci := range grid.nCols {
		edge := grid.hEdges[base+ci]
		if edge.side == nil || !borderVisible(*edge.side) {
			continue
		}

		stroke.hline(xList[ci], xList[ci+1], yEnd, *edge.side)
	}
}

// rowGridStroker collects one collapsed row's vertical grid segments; when
// batch is false it appends line ops directly (horizontal top/bottom edges,
// which pagination treats per segment).
type rowGridStroker struct {
	e     *engine
	batch bool
	segs  []GridSeg
}

func (s *rowGridStroker) hline(x0, x1, yy float64, side border) {
	if x1-x0 <= 0 || !borderVisible(side) {
		return
	}

	// A grid segment has no alpha, so a translucent side is never batched.
	if !s.batch || side.Clear > 0 {
		s.e.emitBorderSide(x0, yy, x1-x0, 0, s.e.scalePt(side.Width), side)

		return
	}

	s.segs = appendBorderLineSegments(s.segs, x0, yy, x1-x0, 0,
		s.e.scalePt(side.Width), side.Style, side.Color[0], side.Color[1], side.Color[2])
}

func (s *rowGridStroker) vline(xx, ya, yb float64, side border) {
	if yb-ya <= 0.01 || !borderVisible(side) {
		return
	}

	if !s.batch || side.Clear > 0 {
		s.e.emitBorderSide(xx, ya, 0, yb-ya, s.e.scalePt(side.Width), side)

		return
	}

	s.segs = appendBorderLineSegments(s.segs, xx, ya, 0, yb-ya,
		s.e.scalePt(side.Width), side.Style, side.Color[0], side.Color[1], side.Color[2])
}

func borderVisible(side border) bool {
	return side.Width > 0 && side.Style != cssDisplayNone
}

func borderStyleRank(style string) int {
	switch style {
	case "double":
		return 5
	case solidKeyword:
		return 4
	case borderStyleDashed:
		return 3
	case borderStyleDotted:
		return 2
	case "ridge", "outset", "groove", "inset":
		return 1
	default:
		return 0
	}
}

func resolveBorderConflict(firstBorder, secondBorder *border) *border {
	if firstBorder.Style == overflowHidden || secondBorder.Style == overflowHidden {
		return &border{Style: overflowHidden}
	}

	firstVisible := borderVisible(*firstBorder)
	secondVisible := borderVisible(*secondBorder)

	if !firstVisible || !secondVisible {
		return resolveOneVisibleBorder(firstBorder, secondBorder, firstVisible, secondVisible)
	}

	if firstBorder.Width != secondBorder.Width {
		if firstBorder.Width > secondBorder.Width {
			return firstBorder
		}

		return secondBorder
	}

	rank1 := borderStyleRank(firstBorder.Style)
	rank2 := borderStyleRank(secondBorder.Style)

	if rank1 != rank2 {
		if rank1 > rank2 {
			return firstBorder
		}

		return secondBorder
	}

	return secondBorder
}

func resolveOneVisibleBorder(firstBorder, secondBorder *border, firstVisible, secondVisible bool) *border {
	if !firstVisible && !secondVisible {
		return nil
	}

	if !firstVisible {
		return secondBorder
	}

	return firstBorder
}

type collapsedEdge struct {
	side    *border // nil without a border
	covered bool
}

type collapsedGrid struct {
	nRows  int
	nCols  int
	hEdges []collapsedEdge // (nRows+1) * nCols
	vEdges []collapsedEdge // nRows * (nCols+1)
}

func mergeCollapsedEdge(edge *collapsedEdge, cand *border) {
	if !borderVisible(*cand) {
		return
	}

	if edge.side == nil {
		edge.side = cand

		return
	}

	edge.side = resolveBorderConflict(edge.side, cand)
}

// buildCollapsedGrid resolves every horizontal and vertical collapsed table
// border and interior rowspan/colspan cover flag in linear passes over the
// table's cells. Only the edges want names are filled in.
func buildCollapsedGrid(cells []borderCell, nRows, nCols int, want borderAxis) collapsedGrid {
	if nRows <= 0 || nCols <= 0 {
		return collapsedGrid{}
	}

	grid := collapsedGrid{
		nRows: nRows,
		nCols: nCols,
	}

	if want&axisHorizontal != 0 {
		grid.hEdges = make([]collapsedEdge, (nRows+1)*nCols)
		for idx := range cells {
			grid.addHorizontal(&cells[idx])
		}
	}

	if want&axisVertical != 0 {
		grid.vEdges = make([]collapsedEdge, nRows*(nCols+1))
		for idx := range cells {
			grid.addVertical(&cells[idx])
		}
	}

	return grid
}

// borderAxis selects the edges buildCollapsedGrid resolves.
type borderAxis uint8

const (
	axisHorizontal borderAxis = 1 << iota
	axisVertical
)

// borderCell is what the collapsed grid reads of a cell.
type borderCell struct {
	borders                 *styleBorders
	row, rowSpan, col, span int
}

func borderCellOf(cell *box) borderCell {
	return borderCell{borders: cell.style.borders(), row: cell.row, rowSpan: cell.rowSpan, col: cell.col, span: cell.span}
}

// borderCellsOf lists the cells of a built table.
func borderCellsOf(tableBox *box) []borderCell {
	cells := make([]borderCell, 0, len(tableBox.children))

	for _, cell := range tableBox.children {
		if cell.kind == boxKindCell {
			cells = append(cells, borderCellOf(cell))
		}
	}

	return cells
}

// addHorizontal merges the top and bottom borders of one cell.
func (grid *collapsedGrid) addHorizontal(cell *borderCell) {
	cStart := max(0, cell.col)
	cEnd := min(grid.nCols, cell.col+cell.span)

	if cell.row >= 0 && cell.row <= grid.nRows && borderVisible(cell.borders.BorderTop) {
		base := cell.row * grid.nCols
		for c := cStart; c < cEnd; c++ {
			mergeCollapsedEdge(&grid.hEdges[base+c], &cell.borders.BorderTop)
		}
	}

	if endRow := cell.row + cell.rowSpan; endRow >= 0 && endRow <= grid.nRows && borderVisible(cell.borders.BorderBottom) {
		base := endRow * grid.nCols
		for c := cStart; c < cEnd; c++ {
			mergeCollapsedEdge(&grid.hEdges[base+c], &cell.borders.BorderBottom)
		}
	}

	if cell.rowSpan > 1 && cell.row >= 0 {
		bEnd := min(grid.nRows, cell.row+cell.rowSpan)
		for b := max(1, cell.row+1); b < bEnd; b++ {
			base := b * grid.nCols
			for c := cStart; c < cEnd; c++ {
				grid.hEdges[base+c].covered = true
			}
		}
	}
}

// addVertical merges the left and right borders of one cell.
func (grid *collapsedGrid) addVertical(cell *borderCell) {
	rStart := max(0, cell.row)
	rEnd := min(grid.nRows, cell.row+cell.rowSpan)

	if cell.col >= 0 && cell.col <= grid.nCols && borderVisible(cell.borders.BorderLeft) {
		for r := rStart; r < rEnd; r++ {
			mergeCollapsedEdge(&grid.vEdges[r*(grid.nCols+1)+cell.col], &cell.borders.BorderLeft)
		}
	}

	if endCol := cell.col + cell.span; endCol >= 0 && endCol <= grid.nCols && borderVisible(cell.borders.BorderRight) {
		for r := rStart; r < rEnd; r++ {
			mergeCollapsedEdge(&grid.vEdges[r*(grid.nCols+1)+endCol], &cell.borders.BorderRight)
		}
	}

	if cell.span > 1 && cell.row >= 0 {
		rs := max(1, cell.rowSpan)
		rowEnd := min(grid.nRows, cell.row+rs)
		bStart := max(1, cell.col+1)
		bEnd := min(grid.nCols, cell.col+cell.span)

		for r := cell.row; r < rowEnd; r++ {
			base := r * (grid.nCols + 1)
			for b := bStart; b < bEnd; b++ {
				grid.vEdges[base+b].covered = true
			}
		}
	}
}

// expandRowOpRange includes [start,end] paint ops in every cell of the row so
// pagination shifts that use the row's op span also move the collapsed grid.
func expandRowOpRange(row []*box, start, end int) {
	if start > end || len(row) == 0 {
		return
	}

	for _, cell := range row {
		if cell == nil {
			continue
		}

		if cell.opStart > cell.opEnd {
			// Cell emitted nothing (empty); claim the grid ops alone.
			cell.opStart, cell.opEnd = start, end

			continue
		}

		if start < cell.opStart {
			cell.opStart = start
		}

		if end > cell.opEnd {
			cell.opEnd = end
		}
	}
}

// buildCell measures a table cell's min/max-content width (no ops emitted).
// Height is not final here: layoutCell must run again with the real column
// width after column sizing, or narrow max-content widths force false wraps
// and inflate row heights (empty bands under single-line cell text).
func (e *engine) buildCell(node *html.Node, col, span int) *box {
	cellStyle := e.stylePtr(node)
	cellBox := e.allocBox(node, cellStyle, boxKindCell, 0, 0)
	cellBox.col = col
	cellBox.span = span
	// A cell of a row without height is never painted and owns no operations.
	cellBox.opEnd = -1
	cellBox.hasInk = nodeHasTableInk(node) || e.pseudoInk(node) || e.nodeHasSizedBox(node)
	e.cellWidths(cellBox)

	return cellBox
}

// measureCellHeight lays out the cell at width (border-box) without emitting
// paint ops, and stores the result on b.contentH.
func (e *engine) measureCellHeight(boxNode *box, width float64) {
	if e.keptCellHeight(boxNode, width-boxNode.borderExtraX) {
		return
	}

	before := e.reuseProbe()
	bmark := e.markBoxes()
	smark := e.markStyles()
	was := e.noEmit
	e.noEmit = true
	// Preserve the caller's noEmit flag. Nested tables call this during an
	// outer measure pass; restoring false mid-measure leaked ops at wrong
	// positions (fixture-10 nested table borders/text).
	if isVerticalWritingMode(boxNode.style.positioning().WritingMode) {
		boxNode.contentH = e.layoutVerticalCell(boxNode, width-boxNode.borderExtraX)
	} else {
		boxNode.contentH = e.layoutCell(boxNode.node, boxNode.style, width-boxNode.borderExtraX)
	}

	e.noEmit = was
	e.resetBoxes(bmark)
	e.resetStyles(smark)
	e.keepCellHeight(boxNode, before)
}

// emitCell paints a placed cell's background, borders and content.
// skipBorders is set for border-collapse tables whose grid is stroked once
// by the parent table (avoids doubled/gapped per-cell edges).
func (e *engine) emitCell(cell *box, skipBorders bool, parts map[*html.Node]clipRect) {
	sty := cell.style
	start := len(e.ops)

	hideEmpty := isEmptyCellHidden(e, cell, sty)
	hidden := sty.Visibility == overflowHidden || sty.Visibility == borderCollapseValue

	if !hideEmpty && !hidden {
		e.emitCellBackground(cell, parts)
	}

	if !skipBorders && !hideEmpty && !hidden {
		e.emitBorders(*sty, cell.x, cell.y, cell.w, cell.height)
	}

	contentStart := len(e.ops)
	curX, contentW := e.contentBox(cell.x, cell.w, sty)
	curX, contentW = curX+cell.borderShiftX, contentW-cell.borderExtraX
	curY := cell.y + e.scalePt(sty.PaddingTop) + e.scalePt(sty.borders().BorderTop.Width) + cell.borderShift
	curY = cellVerticalAlignOffset(cell, curY)
	// flowChildren advances cy; cell content is rooted at absolute canvas y
	// (pass y=0, contentX=cx, cy=content top) so floats pack inside the cell
	// BFC. Pass the cell as parent so float/block children attach for tests.
	oldMax := e.imgMaxW

	if contentW > 0 {
		e.imgMaxW = contentW
	}

	enclose := e.pushBFCFloatsForcePtr(sty, curX, contentW, false)
	previousCB := e.setCellVerticalLimit(sty)
	// A row that fits a page moves to the next page whole, so columns inside it
	// must not also break at the page edges of the unpaginated canvas.
	strip := e.inFlowStrip
	wholeRow := cell.height <= e.opts.Height
	if wholeRow {
		e.inFlowStrip++
	}
	e.flowCell(cell, sty, contentW, curX, curY, strip)
	if wholeRow {
		e.inFlowStrip--
	}
	e.flowCB = previousCB

	if enclose && e.bfcFloats != nil {
		// Cell border box already sized; floats are clipped to the cell BFC.
		_ = e.bfcFloats.extentCy(0, curY)
	}

	e.popBFCFloats(enclose)

	e.imgMaxW = oldMax
	// Clip background-image layers to the cell padding box. Clipping all
	// content chopped box-shadow / borders that intentionally paint outside
	// the padding edge (fixture-60 row 14 truncation). Transformed ink is
	// clipped to the border box so rotate/translate cannot cross into the
	// neighboring column (fixture-60 -webkit-transform effect cell).
	pad := e.paddingBoxOf(cell)
	cellClip := clipRect{x: cell.x, y: cell.y, w: cell.w, h: cell.height}

	for i := contentStart; i < len(e.ops); i++ {
		if e.ops[i].IsBackground {
			e.clipCellOp(cell, i, pad)
		}
		if e.ops[i].XformSet {
			e.clipCellOp(cell, i, cellClip)
		}
	}

	cell.opStart, cell.opEnd = start, len(e.ops)-1
}

// cellVerticalAlignOffset shifts the content origin within the row box for
// vertical-align middle/bottom table cells.
func cellVerticalAlignOffset(cell *box, curY float64) float64 {
	extra := cell.height - cell.contentH
	// A vertical cell's vertical-align acts across it, not down it.
	if extra <= 0 || isVerticalWritingMode(cell.style.positioning().WritingMode) {
		return curY
	}

	switch cell.style.inlineText().VerticalAlign {
	case cssVerticalAlignMiddle:
		return curY + extra/2
	case cssVerticalAlignBottom:
		return curY + extra
	default:
		return curY
	}
}

func cellHasNonCollapsibleContent(node *html.Node) bool {
	if node == nil {
		return false
	}

	for _, child := range node.Children {
		if child.Type == html.TextNode {
			if strings.Trim(child.Text, " \t\r\n\f") != "" {
				return true
			}
		} else if child.Type == html.ElementNode {
			if cellHasNonCollapsibleContent(child) {
				return true
			}
		}
	}

	return false
}

func isEmptyTableCell(cell *box) bool {
	if cell == nil {
		return false
	}
	if cell.hasInk {
		return false
	}
	if cellHasNonCollapsibleContent(cell.node) {
		return false
	}
	if cell.node != nil && len(cell.node.Children) == 0 {
		return true
	}
	if cell.contentH < 0.5 {
		return true
	}
	return !cell.hasInk
}

func isEmptyCellHidden(e *engine, cell *box, sty *ResolvedStyle) bool {
	if cell == nil || e == nil {
		return false
	}
	isEmpty := isEmptyTableCell(cell)
	if !isEmpty {
		return false
	}
	if sty.fragmentation().EmptyCells == "hide" {
		return true
	}
	if sty.fragmentation().EmptyCells == "show" {
		return false
	}
	if cell.node != nil {
		for n := cell.node.Parent; n != nil; n = n.Parent {
			if n.Name == "table" {
				if ts := e.stylePtr(n); ts != nil && ts.fragmentation().EmptyCells == "hide" {
					return true
				}
				break
			}
		}
	}
	return false
}
