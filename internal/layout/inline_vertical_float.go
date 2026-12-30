package layout

import (
	"image"
	"image/color"
	"slices"
	"strings"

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

// verticalShape is the float's shape-outside contour with its axes turned like
// the floatState: x along the column, y across the columns. The shape is
// resolved against the physical margin box, then mapped.
func (e *engine) verticalShape(placed *placedFloat, mode string) *shapeExclusion {
	sty := *placed.style
	raw := strings.TrimSpace(sty.positioning().ShapeOutside)

	if raw == "" || raw == shapeOutsideNone {
		return nil
	}

	width, height := placed.size, placed.length
	// along and across map a point of the physical margin box.
	along := func(y float64) float64 {
		if mode == writingModeSidewaysLR {
			return placed.pos + height - y
		}

		return placed.pos + y
	}
	across := func(x float64) float64 {
		if isBlockRightToLeft(mode) {
			return placed.off + width - x
		}

		return placed.off + x
	}

	if isGradientFunc(raw) || strings.HasPrefix(raw, "url(") {
		img := e.shapeSourceImage(sty, width, height, raw)
		if img == nil {
			return nil
		}

		return e.shapeMaskFromImage(sty, &box{x: placed.pos, y: placed.off, w: height, height: width}, 0, 0,
			turnedImage{img, mode == writingModeSidewaysLR, isBlockRightToLeft(mode)})
	}

	shape := buildShapeExclusion(sty, &box{w: width, height: height}, 0, 0, e.scale)
	if shape == nil {
		return nil
	}

	turned := *shape
	turned.cx, turned.cy, turned.rx, turned.ry = along(shape.cy), across(shape.cx), shape.ry, shape.rx
	turned.x0, turned.x1 = min(along(shape.y0), along(shape.y1)), max(along(shape.y0), along(shape.y1))
	turned.y0, turned.y1 = min(across(shape.x0), across(shape.x1)), max(across(shape.x0), across(shape.x1))
	turned.poly = make([][2]float64, len(shape.poly))

	for i, point := range shape.poly {
		turned.poly[i] = [2]float64{along(point[1]), across(point[0])}
	}

	return &turned
}

// turnedImage is an image with its x along the source's y and its y along the
// source's x, either of them reversed.
type turnedImage struct {
	image.Image
	reverseAlong, reverseAcross bool
}

func (t turnedImage) Bounds() image.Rectangle {
	b := t.Image.Bounds()

	return image.Rect(0, 0, b.Dy(), b.Dx())
}

func (t turnedImage) At(x, y int) color.Color {
	b := t.Image.Bounds()
	if t.reverseAlong {
		x = b.Dy() - 1 - x
	}

	if t.reverseAcross {
		y = b.Dx() - 1 - y
	}

	return t.Image.At(b.Min.X+y, b.Min.Y+x)
}

// placeVerticalFloat puts a float at the column that starts off across the
// block, or past earlier floats when the column has no room for it.
func (e *engine) placeVerticalFloat(state *floatState, placed *placedFloat, mode string, off, limit float64) {
	// Floats stack by their margin boxes; contours only shorten text.
	rects := *state
	rects.leftShape, rects.rightShape = nil, nil
	off = rects.clearFloats(placed.style.positioning().Clear, 0, off)
	start, room := rects.exclusion(0, limit, 0, off)

	for placed.length > room+floatEdgeEpsilon && room < limit {
		off = nextFloatEnd(&rects, off)
		start, room = rects.exclusion(0, limit, 0, off)
	}

	placed.pos, placed.off = start, off
	if placed.style.Float == floatRight {
		placed.pos = start + room - placed.length
	}

	state.place(placed.style.Float,
		&box{x: placed.pos, y: off, w: placed.length, height: placed.size}, floatMargins{}, e.verticalShape(placed, mode))
}

// nextFloatEnd is the nearest float edge past off, across the columns.
func nextFloatEnd(state *floatState, off float64) float64 {
	next := state.clearY(off)

	for _, end := range [...]float64{state.leftBottom, state.rightBottom} {
		if end > off+floatEdgeEpsilon {
			next = min(next, end)
		}
	}

	for _, row := range state.above {
		if row.bottom > off+floatEdgeEpsilon {
			next = min(next, row.bottom)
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
