package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// Table backgrounds are layers: table, row group, row, cell (CSS 2.1 section
// 17.5.1). A row or row group paints only behind cells, but sizes and places
// its picture against its own box.

// emitTableBackground paints the table's own layer, spacing included.
func (e *engine) emitTableBackground(tableBox *box, sty *ResolvedStyle, rect clipRect) {
	if sty.Visibility == overflowHidden || sty.Visibility == borderCollapseValue {
		return
	}

	// A top caption makes the box taller than the grid, so only a grid that
	// fills the box can be laid out again from the box.
	if e.emitPartBackground(sty, rect, rect) && rect.y == tableBox.y {
		tableBox.repaintBackground = e.backgroundRepainter(sty, tableBox.node)
	}
}

// emitPartBackground paints the colour and picture that sty lays out for area,
// as far as limit. It reports whether a picture was painted.
func (e *engine) emitPartBackground(sty *ResolvedStyle, area, limit clipRect) bool {
	if e.noEmit || !e.backgroundPaintEnabled(sty) {
		return false
	}

	if sty.BGColor[3] > 0 {
		used := usedBGForPaintActive(sty, e.forcedColorsForPaint())
		e.add(Op{
			Kind: OpFillRect, X: limit.x, Y: limit.y, W: limit.w, H: limit.h,
			R: used[0], G: used[1], B: used[2], Alpha: used[3],
		})
	}

	if sty.background().BackgroundImage == "" {
		return false
	}

	layers := e.appendBackgroundImageWithin(nil, sty, area.x, area.y, area.w, area.h, limit)
	for _, op := range layers {
		e.add(op)
	}

	return len(layers) > 0
}

// emitCellBackground paints what shows in one cell, bottom layer first.
func (e *engine) emitCellBackground(cell *box, parts map[*html.Node]clipRect) {
	rect := clipRect{x: cell.x, y: cell.y, w: cell.w, h: cell.height}

	var (
		layers [2]*html.Node // row, then row group
		count  int
	)

	if cell.style.BGColor[3] < 1 && cell.node != nil {
		for node := cell.node.Parent; node != nil && count < len(layers); node = node.Parent {
			if _, ok := parts[node]; !ok {
				break
			}

			layers[count] = node
			count++

			if e.stylePtr(node).BGColor[3] >= 1 {
				break // nothing below an opaque colour shows
			}
		}
	}

	for i := count - 1; i >= 0; i-- {
		e.emitPartBackground(e.stylePtr(layers[i]), parts[layers[i]], rect)
	}

	if e.emitPartBackground(cell.style, rect, rect) {
		cell.repaintBackground = e.backgroundRepainter(cell.style, cell.node)
	}
}

// tablePartRects is the box of every row and row group that holds a cell: the
// union of its cells, as wide as the grid.
func (e *engine) tablePartRects(cellData [][]*box, rowTops, rowHeights []float64) map[*html.Node]clipRect {
	left, right := 0.0, 0.0
	first := true

	for _, row := range cellData {
		for _, cell := range row {
			if first || cell.x < left {
				left = cell.x
			}

			right, first = max(right, cell.x+cell.w), false
		}
	}

	parts := map[*html.Node]clipRect{}

	for idx, row := range cellData {
		for _, cell := range row {
			if cell.node == nil {
				continue
			}

			bottom := max(rowTops[idx]+rowHeights[idx], cell.y+cell.height)

			for node := cell.node.Parent; node != nil && e.isTableRowOrGroup(node); node = node.Parent {
				rect, ok := parts[node]
				if !ok {
					rect = clipRect{x: left, y: rowTops[idx], w: right - left}
				}

				rect.h = max(rect.h, bottom-rect.y)
				parts[node] = rect
			}
		}
	}

	return parts
}

func (e *engine) isTableRowOrGroup(node *html.Node) bool {
	switch e.stylePtr(node).Display {
	case displayTableRow, displayRowGroup, displayHeaderGroup, displayFooterGroup:
		return true
	default:
		return false
	}
}
