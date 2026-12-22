package layout

// Vertical table cells. A cell in a vertical writing mode sizes its row from
// its columns of text and its CSS height, as a vertical block does.

// setCellVerticalLimit makes a vertical cell's definite height the column
// length for the cell and its descendants. It returns the state to restore.
func (e *engine) setCellVerticalLimit(style *ResolvedStyle) flowCBState {
	previous := e.flowCB

	if isVerticalWritingMode(style.positioning().WritingMode) {
		if height, ok := e.definiteContentHeight(style); ok {
			e.flowCB.verticalLimit = height
		}
	}

	return previous
}

// layoutVerticalCell measures the height of a vertical cell's content. The
// column path needs a box to lay into, so it gets a scratch one; the caller
// releases it with the other measure boxes.
func (e *engine) layoutVerticalCell(cell *box, width float64) float64 {
	sty := *cell.style
	measure := e.noEmit

	if measure {
		e.beginMeasureFloats()
	}

	previousCB := e.setCellVerticalLimit(&sty)
	previousRun := e.maxRotatedRunW
	e.maxRotatedRunW = 0

	_, contentW := e.contentBox(0, width, &sty)
	curY := e.scalePt(sty.PaddingTop) + e.scalePt(sty.borders().BorderTop.Width)
	enclose := e.pushBFCFloats(sty, 0, contentW)
	scratch := e.allocBox(cell.node, cell.style, boxKindCell, 0, 0)
	curY = e.flowChildren(scratch, cell.node.Children, sty, contentW, 0, 0, curY)

	if enclose && e.bfcFloats != nil {
		curY = e.bfcFloats.extentCy(0, curY)
	}

	e.popBFCFloats(enclose)

	// Text outside the column path is one rotated run per line.
	curY = e.verticalWritingHeight(curY, sty)

	e.maxRotatedRunW = max(e.maxRotatedRunW, previousRun)
	e.flowCB = previousCB

	if measure {
		e.endMeasureFloats()
	}

	return e.borderBoxBottom(&sty, curY)
}
