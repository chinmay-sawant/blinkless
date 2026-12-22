package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// An out-of-flow ::before or ::after of a table, row group or row has no place
// in the rows and cells the table walk reads, so it is laid out here once the
// grid has its geometry.

// paintTableAbsPseudos lays out the absolute and fixed pseudo-elements of the
// table and of its row groups and rows. rows are the table's rows with cells.
func (e *engine) paintTableAbsPseudos(tableBox *box, rows [][]*html.Node) {
	if !e.hasPseudoContent() {
		return
	}

	var walk func(host *html.Node)

	walk = func(host *html.Node) {
		if isPseudoBox(host) || e.stylePtr(host).Display == cssDisplayNone {
			return
		}

		for _, pseudoEl := range [...]string{pseudoBefore, pseudoAfter} {
			if node := e.pseudoBox(host, pseudoEl); node != nil && outOfFlowStyle(e.stylePtr(node)) {
				e.buildTableAbsPseudo(tableBox, rows, host, node, pseudoEl == pseudoBefore)
			}
		}

		for _, child := range host.Children {
			if child.Type != html.ElementNode {
				continue
			}

			switch e.stylePtr(child).Display {
			case displayTableRow, displayRowGroup, displayHeaderGroup, displayFooterGroup:
				walk(child)
			}
		}
	}

	walk(tableBox.node)
}

// buildTableAbsPseudo lays out one pseudo-element box of host against the
// nearest positioned box. The static position is the start of the host, or for
// ::after its end: below a table or row group, right of a row.
func (e *engine) buildTableAbsPseudo(
	tableBox *box, rows [][]*html.Node, host, node *html.Node, before bool,
) {
	area := e.tableHostRect(tableBox, rows, host)

	staticX, staticY := area.x, area.y

	switch {
	case before:
		if host == tableBox.node {
			// Header rows come first, ahead of the table's own content.
			staticY = e.tableBodyTop(tableBox, rows, area.y)
		}
	case e.stylePtr(host).Display == displayTableRow:
		staticX += area.w
	default:
		staticY += area.h
		if len(rows) > 0 {
			staticY += e.tableVSpacing(*tableBox.style)
		}
	}

	cbX, cbY, cbW, cbH := e.tableAbsCB(tableBox, rows, host)

	// Percentage heights resolve against the containing block.
	previousCB := e.flowCB
	e.flowCB = flowCBState{height: cbH, set: true}

	defer func() { e.flowCB = previousCB }()

	e.absStaticX, e.absStaticY, e.absStaticSet = staticX, staticY, true
	e.flushDeferredFlowChildren(tableBox, []*html.Node{node}, cbH, cbW, cbX, cbY)
	e.absStaticSet = false
}

// tableAbsCB is the containing block of an absolute pseudo-element of host:
// the nearest positioned box from host up to the table, else an outer one.
func (e *engine) tableAbsCB(tableBox *box, rows [][]*html.Node, host *html.Node) (float64, float64, float64, float64) {
	for node := host; node != nil; node = node.Parent {
		if !establishesAbsCBPtr(e.stylePtr(node)) {
			if node == tableBox.node {
				break
			}

			continue
		}

		if node != tableBox.node {
			r := e.tableHostRect(tableBox, rows, node)

			return r.x, r.y, r.w, r.h
		}

		// The table's padding box, captions included.
		sides := tableBox.style.borders()
		left, top := e.scalePt(sides.BorderLeft.Width), e.scalePt(sides.BorderTop.Width)

		return tableBox.x + left, tableBox.y + top,
			tableBox.w - left - e.scalePt(sides.BorderRight.Width),
			tableBox.height - top - e.scalePt(sides.BorderBottom.Width)
	}

	if frame := e.nearestAbsCB(); frame != nil {
		height := frame.height
		if !frame.known {
			height = tableBox.y + tableBox.height - frame.originY
		}

		return frame.x, frame.originY, frame.w, height
	}

	width := e.opts.Width
	if width <= 0 {
		width = tableBox.w
	}

	return 0, 0, width, e.opts.Height
}

// tableHostRect is the area of host's rows: the grid for the table itself. A
// host without rows gets an empty area at the table's corner.
func (e *engine) tableHostRect(tableBox *box, rows [][]*html.Node, host *html.Node) clipRect {
	left, right, top, bottom := tableBox.x, tableBox.x, tableBox.y, tableBox.y
	found := false

	for i, cells := range tableBox.rows {
		if i >= len(tableBox.rowTops) || !rowInHost(rows[i], host, tableBox.node) {
			continue
		}

		if !found {
			top, found = tableBox.rowTops[i], true
		}

		bottom = tableBox.rowTops[i] + tableBox.rowHeights[i]

		for _, cell := range cells {
			if right == tableBox.x {
				left, right = cell.x, cell.x+cell.w
			}

			left, right = min(left, cell.x), max(right, cell.x+cell.w)
		}
	}

	return clipRect{x: left, y: top, w: right - left, h: bottom - top}
}

// tableBodyTop is the top of the first row outside a header group.
func (e *engine) tableBodyTop(tableBox *box, rows [][]*html.Node, fallback float64) float64 {
	for i := range tableBox.rowTops {
		if len(rows[i]) == 0 || rows[i][0] == nil {
			continue
		}

		header := false

		for node := rows[i][0].Parent; node != nil && node != tableBox.node; node = node.Parent {
			header = header || e.stylePtr(node).Display == displayHeaderGroup
		}

		if !header {
			return tableBox.rowTops[i]
		}
	}

	return fallback
}

// rowInHost reports whether a row of table belongs to host.
func rowInHost(row []*html.Node, host, table *html.Node) bool {
	if host == table {
		return true
	}

	if len(row) == 0 {
		return false
	}

	// A spacer row holds its <tr> itself; a cell sits inside it.
	node := row[0]
	if !isSpacerRow(row) {
		node = node.Parent
	}

	for ; node != nil && node != table; node = node.Parent {
		if node == host {
			return true
		}
	}

	return false
}
