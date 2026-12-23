package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// Native controls in a vertical column. Buttons and textareas lay their own
// text out vertically. The controls painted from their value alone
// (text fields, selects, range, progress, meter, input buttons) are laid out
// horizontally and then turned a quarter the way their column reads, as Chrome
// draws them. Checkboxes and radios stay upright.

// turnedControl reports a control that is painted turned.
func turnedControl(node *html.Node) bool {
	return isTextInput(node) || isInputRange(node) || isInputButton(node) ||
		node.Name == htmlSelect || node.Name == htmlMeter || node.Name == "progress"
}

// turnedControlStyle is the horizontal style a turned control is laid out
// with. Authored sizes, padding, borders and corners are physical, so they turn
// back a quarter here and land on their own sides once the box is turned. The
// default size of progress (10em by 1em) and meter (5em) is along and across
// the column.
func turnedControlStyle(node *html.Node, style *ResolvedStyle) *ResolvedStyle {
	flat := horizontalMeasureStyle(style)

	upward := style.positioning().WritingMode == writingModeSidewaysLR
	turnChromeBack(flat, style, upward)

	trackEms := 10.0
	if node.Name == htmlMeter {
		trackEms = 5
	}

	if (node.Name == htmlMeter || node.Name == "progress") &&
		flat.Width == trackEms*flat.FontSize && flat.Height == flat.FontSize {
		return flat
	}

	flat.Width, flat.Height = flat.Height, flat.Width
	flat.WidthPercent, flat.HeightPercent = flat.HeightPercent, flat.WidthPercent

	geometry := *style.geometry()
	geometry.MinWidth, geometry.MinHeight = geometry.MinHeight, geometry.MinWidth
	geometry.MaxWidth, geometry.MaxHeight = geometry.MaxHeight, geometry.MaxWidth
	geometry.MinWidthPercent, geometry.MinHeightPercent = geometry.MinHeightPercent, geometry.MinWidthPercent
	geometry.MaxWidthPercent, geometry.MaxHeightPercent = geometry.MaxHeightPercent, geometry.MaxWidthPercent
	flat.geometryGroup = &geometry

	return flat
}

// turnChromeBack gives flat the padding, borders and corner radii that become
// style's own after the quarter turn: clockwise, or the other way when upward.
func turnChromeBack(flat, style *ResolvedStyle, upward bool) {
	borders := *style.borders()
	from := style.borders()

	if upward {
		flat.PaddingTop, flat.PaddingRight, flat.PaddingBottom, flat.PaddingLeft =
			style.PaddingLeft, style.PaddingTop, style.PaddingRight, style.PaddingBottom
		borders.BorderTop, borders.BorderRight, borders.BorderBottom, borders.BorderLeft =
			from.BorderLeft, from.BorderTop, from.BorderRight, from.BorderBottom
		borders.BorderRadiusTopLeft, borders.BorderRadiusTopRight,
			borders.BorderRadiusBottomRight, borders.BorderRadiusBottomLeft =
			from.BorderRadiusBottomLeft, from.BorderRadiusTopLeft,
			from.BorderRadiusTopRight, from.BorderRadiusBottomRight
		borders.BorderRadiusTopLeftY, borders.BorderRadiusTopRightY,
			borders.BorderRadiusBottomRightY, borders.BorderRadiusBottomLeftY =
			from.BorderRadiusBottomLeftY, from.BorderRadiusTopLeftY,
			from.BorderRadiusTopRightY, from.BorderRadiusBottomRightY
	} else {
		flat.PaddingTop, flat.PaddingRight, flat.PaddingBottom, flat.PaddingLeft =
			style.PaddingRight, style.PaddingBottom, style.PaddingLeft, style.PaddingTop
		borders.BorderTop, borders.BorderRight, borders.BorderBottom, borders.BorderLeft =
			from.BorderRight, from.BorderBottom, from.BorderLeft, from.BorderTop
		borders.BorderRadiusTopLeft, borders.BorderRadiusTopRight,
			borders.BorderRadiusBottomRight, borders.BorderRadiusBottomLeft =
			from.BorderRadiusTopRight, from.BorderRadiusBottomRight,
			from.BorderRadiusBottomLeft, from.BorderRadiusTopLeft
		borders.BorderRadiusTopLeftY, borders.BorderRadiusTopRightY,
			borders.BorderRadiusBottomRightY, borders.BorderRadiusBottomLeftY =
			from.BorderRadiusTopRightY, from.BorderRadiusBottomRightY,
			from.BorderRadiusBottomLeftY, from.BorderRadiusTopLeftY
	}

	flat.bordersGroup = &borders
}

// collectTurnedControl lays node out horizontally and turns what it painted.
func (e *engine) collectTurnedControl(node *html.Node, style *ResolvedStyle, out *[]inlineItem) {
	before, opStart := len(*out), len(e.ops)

	e.styleOverrides = append(e.styleOverrides,
		styleOverride{node: node, style: turnedControlStyle(node, style)})
	e.collectInlineElement(node, e.stylePtr(node), out)
	e.popStyleOverrides(1)

	for i := before; i < len(*out); i++ {
		item := &(*out)[i]
		if item.blockBox == nil {
			continue
		}

		turned := item.blockBox
		turn := quarterTurn{
			x: turned.x, y: turned.y, width: turned.w, height: turned.height,
			upward: style.positioning().WritingMode == writingModeSidewaysLR,
		}
		turn.apply(e.ops[opStart:])
		turn.apply(turned.deferredChrome)
		turned.w, turned.height = turned.height, turned.w
		turned.style = style
		item.style = style
		item.w, item.h = item.h, item.w
	}
}

// quarterTurn turns a box at (x, y), width by height before the turn:
// clockwise, or the other way for the upward text of sideways-lr.
type quarterTurn struct {
	x, y, width, height float64
	upward              bool
}

func (turn quarterTurn) apply(ops []Op) {
	for i := range ops {
		op := &ops[i]
		along, across := op.X-turn.x, op.Y-turn.y

		// extentX and extentY are what the op covers before the turn. A turned
		// text run has X on its baseline and Y at the top of its span, and a
		// line's W and H are the way to its end point.
		extentX, extentY := op.W, op.H
		if op.Kind == OpText || op.Kind == OpLine {
			extentY = 0
		}

		if turn.upward {
			op.X, op.Y = turn.x+across, turn.y+turn.width-along-extentX
		} else {
			op.X, op.Y = turn.x+turn.height-across-extentY, turn.y+along
		}

		switch {
		case op.Kind == OpText:
			op.RotateDeg = float32(writingModeRotate(writingModeVerticalRL))
			if turn.upward {
				op.RotateDeg = float32(writingModeRotate(writingModeSidewaysLR))
				*op = placeUpwardRun(*op)
			}
		case op.Kind != OpLine:
			op.W, op.H = op.H, op.W
		case turn.upward:
			// The start point moves; the end is the old vector turned.
			op.Y = turn.y + turn.width - along
			op.W, op.H = op.H, -op.W
		default:
			op.X = turn.x + turn.height - across
			op.W, op.H = -op.H, op.W
		}

		if op.Kind == OpLine && op.LineInset != 0 {
			turnBorderLine(op, turn.upward)
		}
	}
}

// turnBorderLine moves a border stroke's inset side with the turn and keeps
// the stroke running right or down from its start, as painters expect.
func turnBorderLine(op *Op, upward bool) {
	sides := [...]uint8{LineInsetTop, LineInsetRight, LineInsetBottom, LineInsetLeft}

	step := 1
	if upward {
		step = len(sides) - 1
	}

	for i, side := range sides {
		if op.LineInset == side {
			op.LineInset = sides[(i+step)%len(sides)]

			break
		}
	}

	if op.W < 0 {
		op.X, op.W = op.X+op.W, -op.W
	}

	if op.H < 0 {
		op.Y, op.H = op.Y+op.H, -op.H
	}
}
