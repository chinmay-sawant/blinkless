package layout

import (
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Atomic boxes (images, inline SVG, inline-blocks) in a vertical column. They
// are not turned: their height runs along the column and their width across it.
// The line breaker measures along its x axis, so the column path breaks them
// with those two sides swapped and swaps them back to paint.

// verticalAtomic reports whether node sits in a column as one unturned box.
func verticalAtomic(node *html.Node, style *ResolvedStyle) bool {
	if style.Float != cssDisplayNone || inlineBlendWork(style) ||
		(style.Position != positionStatic && style.Position != positionRelative) {
		return false
	}

	switch node.Name {
	case cssTagImg, cssTagSVG:
		return style.Display == cssDisplayInline || style.Display == cssDisplayInlineBlock
	case "video", "canvas", "iframe", "object", "embed", "ruby", "rt":
		return false
	}

	switch style.Display {
	case cssDisplayInlineBlock, displayInlineFlex, displayInlineGrid:
		return true
	}

	return false
}

// collectVerticalAtomic appends node's box with its sides swapped.
func (e *engine) collectVerticalAtomic(node *html.Node, style *ResolvedStyle, out *[]inlineItem) {
	before := len(*out)
	if turnedControl(node) {
		e.collectTurnedControl(node, style, out)
	} else {
		e.collectInlineElement(node, style, out)
	}

	for i := before; i < len(*out); i++ {
		item := &(*out)[i]
		if !item.img && item.blockBox == nil {
			continue
		}

		item.w, item.h = item.h, item.w
		// The inline margins are the physical top and bottom; across the column
		// the right margin is on the over side and the left one on the under.
		item.marginL, item.marginR, item.marginT, item.marginB =
			item.marginT, item.marginB, item.marginR, item.marginL
		item.marginBaseline, item.sourceBaselineSet = true, false
	}
}

// verticalCentred reports an atomic box centred across its column rather than
// set on the alphabetic baseline: everything in the upright-baseline vertical
// modes, and inline-blocks always, so their own text lines up.
func verticalCentred(item *inlineItem) bool {
	return item.blockBox != nil || item.img && !isSidewaysWritingMode(item.style.positioning().WritingMode)
}

// verticalCentre is how far the middle of the strut's line box lies from the
// baseline, towards the over side. Centred boxes share it with the text.
func (e *engine) verticalCentre(strut *ResolvedStyle) float64 {
	ascent, descent := e.strutMetrics(strut, false, false)

	return (ascent - descent) / two
}

// verticalLineMetrics is the width and baseline of one column: the text's line
// box, widened to hold the centred boxes.
func (e *engine) verticalLineMetrics(line []inlineItem, strut *ResolvedStyle) (float64, float64) {
	rest := slices.DeleteFunc(slices.Clone(line), func(item inlineItem) bool {
		return verticalCentred(&item)
	})
	width, over := e.lineMetrics(rest, 0, strut, false, false)
	under := width - over
	centre := e.verticalCentre(strut)

	for i := range line {
		if verticalCentred(&line[i]) {
			half := (line[i].marginT + line[i].h + line[i].marginB) / two
			over, under = max(over, half+centre), max(under, half-centre)
		}
	}

	return over + under, over
}

// atomicSpan is the length an atomic box takes along its column.
func atomicSpan(item *inlineItem) float64 { return item.marginL + item.w + item.marginR }

// emitVerticalAtomic paints the box whose span along the column starts at
// spanTop. baseX is the column's baseline.
func (e *engine) emitVerticalAtomic(boxNode *box, item inlineItem, baseX, spanTop float64) {
	// Back to physical sides.
	width, height := item.h, item.w
	top, left, right := spanTop+item.marginL, item.marginB, item.marginT
	item.w, item.h = width, height
	item.marginL, item.marginR, item.marginT, item.marginB = left, right, item.marginL, item.marginR

	// towardsOver is the x direction of the glyph tops.
	towardsOver := 1.0
	if boxNode.style.positioning().WritingMode == writingModeSidewaysLR {
		towardsOver = -1
	}

	var posX float64

	switch {
	case verticalCentred(&item):
		centre := baseX + towardsOver*e.verticalCentre(horizontalMeasureStyle(boxNode.style))
		posX = centre - (width+right-left)/two
	case towardsOver > 0:
		posX = baseX + left
	default:
		posX = baseX - right - width
	}

	if item.blockBox == nil {
		if hidesPaint(item.style) {
			return
		}

		start := len(e.ops)
		e.emitInlineImageAt(boxNode, &item, posX, top)
		e.shiftInlineRelative(item.style, start, true)

		return
	}

	dx, dy := posX-item.blockBox.x, top-item.blockBox.y
	if item.blockBox.style != nil && item.blockBox.style.Position == positionRelative {
		dx, dy = dx+item.blockBox.relDX, dy+item.blockBox.relDY
	}

	e.shiftBoxOps(item.blockBox, dx, dy)
	item.blockBox.x += dx
	item.blockBox.y += dy
	boxNode.children = append(boxNode.children, item.blockBox)
}
