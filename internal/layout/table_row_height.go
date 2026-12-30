package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// CSS height on tables, rows and cells. As in browsers it is the least they may
// be. A percentage on a row or cell is ignored.

// cellCSSHeight is the border-box height a cell's CSS asks for, or zero.
func (e *engine) cellCSSHeight(cell *box) float64 {
	if cell.style == nil {
		return 0
	}

	height, _ := resolveUsedHeight(cell.style, -1, e)

	return height
}

// cellRowHeight is the height a cell asks of the rows it covers. contentH
// stays the content alone, so vertical-align still has the free space.
func (e *engine) cellRowHeight(cell *box) float64 {
	return max(cell.contentH, e.cellCSSHeight(cell))
}

// isSpacerRow reports the marker rowCellNodes leaves for a <tr> with a height
// and no cells: the row itself followed by nil.
func isSpacerRow(row []*html.Node) bool {
	return len(row) == 2 && row[1] == nil
}

// rowNode is the <tr> of a row, or nil for the anonymous row of a CSS table.
func (e *engine) rowNode(row []*html.Node) *html.Node {
	if len(row) == 0 {
		return nil
	}

	if isSpacerRow(row) {
		return row[0]
	}

	if tr := e.boxParent(row[0]); tr != nil && e.stylePtr(tr).Display == displayTableRow {
		return tr
	}

	return nil
}

// minRowHeight is the CSS height of a row and of its cells that cover only it.
func (e *engine) minRowHeight(row []*html.Node, cells []*box) float64 {
	height := 0.0

	for _, cell := range cells {
		if cell.rowSpan == 1 {
			height = max(height, e.cellCSSHeight(cell))
		}
	}

	if tr := e.rowNode(row); tr != nil {
		if st := e.stylePtr(tr); st.Height >= 0 && st.HeightPercent < 0 {
			height = max(height, e.scalePt(st.Height))
		}
	}

	return height
}

// tableBorderBoxHeight is the height a table's CSS asks for, or zero. A table's
// height includes its border and padding whatever box-sizing says, and a
// percentage needs a definite containing block.
func (e *engine) tableBorderBoxHeight(style *ResolvedStyle) float64 {
	if style.HeightPercent >= 0 {
		return max(e.containingBlockHeight(), 0) * style.HeightPercent / oneHundred
	}

	return max(e.scalePt(style.Height), 0)
}

// growRowsToTableHeight shares out what a table's height asks beyond its rows,
// as Chrome does: to body rows without a height of their own, in proportion to
// what they already have; failing those, to all body rows; failing those, to
// the header and footer rows.
func (e *engine) growRowsToTableHeight(
	style *ResolvedStyle, rows [][]*html.Node, cellData [][]*box, rowHeights []float64, spacing float64,
) {
	extra := e.tableBorderBoxHeight(style)
	if extra <= 0 || len(rowHeights) == 0 {
		return
	}

	// Top chrome, then borderBoxBottom adds the bottom chrome.
	extra -= e.borderBoxBottom(style,
		e.scalePt(style.PaddingTop)+e.scalePt(style.borders().BorderTop.Width)+spacing)

	for _, height := range rowHeights {
		if height > 0 || spacing > 0 {
			extra -= height + spacing
		}
	}

	if extra <= 0 {
		return
	}

	var body, auto []int

	for i := range rowHeights {
		if tr := e.rowNode(rows[i]); tr != nil && tr.Parent != nil {
			group := e.stylePtr(tr.Parent).Display
			if group == displayHeaderGroup || group == displayFooterGroup {
				continue
			}
		}

		body = append(body, i)

		if e.minRowHeight(rows[i], cellData[i]) == 0 {
			auto = append(auto, i)
		}
	}

	grow := auto
	if len(grow) == 0 {
		grow = body
	}

	if len(grow) == 0 {
		for i := range rowHeights {
			grow = append(grow, i)
		}
	}

	shareRowHeight(rowHeights, grow, extra)
}

// shareRowHeight adds extra to the rows of grow in proportion to their
// heights, evenly when they have none.
func shareRowHeight(rowHeights []float64, grow []int, extra float64) {
	total := 0.0
	for _, i := range grow {
		total += rowHeights[i]
	}

	for _, i := range grow {
		if total > 0 {
			rowHeights[i] += extra * rowHeights[i] / total

			continue
		}

		rowHeights[i] += extra / float64(len(grow))
	}
}
