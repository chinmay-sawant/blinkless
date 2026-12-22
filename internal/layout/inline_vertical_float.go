package layout

import (
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Floats in a vertical block. In the vertical modes float:left is line-left, so
// it sits at the start of a column (the top, or the foot for sideways-lr) and
// float:right at its end. Columns beside a float are shorter. A floatState
// tracks them with its axes turned: x runs along the column and y across the
// columns, from the block-start side.

// verticalFloat is one float of a vertical block. at is the number of inline
// items that precede it.
type verticalFloat struct {
	node  *html.Node
	style *ResolvedStyle
	at    int
}

// placedFloat is a built float: pos is where its margin box starts along the
// column and off where it starts across the columns.
type placedFloat struct {
	box                    *box
	style                  *ResolvedStyle
	pos, off, length, size float64
}

// squeezeVerticalItems squeezes spaces and keeps each float before the same
// word. Squeezing only drops space items, so the words before a float count it.
func squeezeVerticalItems(items []inlineItem, floats []verticalFloat) []inlineItem {
	if len(floats) == 0 {
		return squeezeInlineSpaces(items)
	}

	solid := func(item *inlineItem) bool {
		return item.img || item.blockBox != nil || item.forceBreak || hasNonHTMLSpace(item.text)
	}
	before := make([]int, len(floats))

	for i := range floats {
		for j := range floats[i].at {
			if solid(&items[j]) {
				before[i]++
			}
		}
	}

	items = squeezeInlineSpaces(items)
	index, count := 0, 0

	for i := range floats {
		for index < len(items) && count < before[i] {
			if solid(&items[index]) {
				count++
			}

			index++
		}

		floats[i].at = index
	}

	return items
}

// verticalMaxContent is the longest column the content could ask for. A block
// with an auto height is no taller, so its end floats stay near the text.
func verticalMaxContent(items []inlineItem, floats []placedFloat) float64 {
	total := 0.0
	for i := range items {
		total += items[i].marginL + items[i].w + items[i].marginR
	}

	for i := range floats {
		total += floats[i].length
	}

	return total
}

// buildVerticalFloat lays out a float at the origin; placeVerticalFloat picks
// its place and moveVerticalFloat takes it there.
func (e *engine) buildVerticalFloat(float verticalFloat, avail float64) placedFloat {
	style := float.style
	if style.Width < 0 && style.WidthPercent < 0 {
		avail = e.floatIntrinsicAvail(float.node, style, avail)
	}

	placed := placedFloat{style: style, box: e.build(float.node, avail, 0, 0)}
	if placed.box != nil {
		placed.length = placed.box.height + e.scalePt(style.MarginTop) + e.scalePt(style.MarginBottom)
		placed.size = placed.box.w + e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
	}

	return placed
}

// placeVerticalFloat puts a float at the column that starts off across the
// block, or past earlier floats when the column has no room for it.
func placeVerticalFloat(state *floatState, placed *placedFloat, off, limit float64) {
	off = state.clearFloats(placed.style.positioning().Clear, 0, off)
	start, room := state.exclusion(0, limit, 0, off)

	for placed.length > room+floatEdgeEpsilon && room < limit {
		off = nextFloatEnd(state, off)
		start, room = state.exclusion(0, limit, 0, off)
	}

	placed.pos, placed.off = start, off
	if placed.style.Float == floatRight {
		placed.pos = start + room - placed.length
	}

	state.place(placed.style.Float,
		&box{x: placed.pos, y: off, w: placed.length, height: placed.size}, floatMargins{}, nil)
}

// nextFloatEnd is the nearest float edge past off, across the columns.
func nextFloatEnd(state *floatState, off float64) float64 {
	next := state.clearY(off)

	for _, end := range [...]float64{state.leftBottom, state.rightBottom} {
		if end > off+floatEdgeEpsilon {
			next = min(next, end)
		}
	}

	return next
}

// moveVerticalFloat moves a built float to its margin box's top left corner and
// hangs it under boxNode.
func (e *engine) moveVerticalFloat(boxNode *box, placed *placedFloat, posX, posY float64) {
	if placed.box == nil {
		return
	}

	posX += e.scalePt(placed.style.MarginLeft)
	posY += e.scalePt(placed.style.MarginTop)
	dx, dy := posX-placed.box.x, posY-placed.box.y
	e.shiftBoxOps(placed.box, dx, dy)
	placed.box.x, placed.box.y = posX, posY
	boxNode.children = append(boxNode.children, placed.box)
}

// snapshot copies a stream so a column can be packed again.
func (s *inlineStream) snapshot() inlineStream {
	copied := *s
	copied.pending = slices.Clone(s.pending)

	return copied
}
