package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// Native controls in a vertical column. Buttons, selects and textareas lay
// their own text out vertically. The controls painted from their value alone
// (text fields, range, progress, meter, input buttons) are laid out
// horizontally and then turned a quarter the way their column reads, as Chrome
// draws them. Checkboxes and radios stay upright.

// turnedControl reports a control that is painted turned.
func turnedControl(node *html.Node) bool {
	return isTextInput(node) || isInputRange(node) || isInputButton(node) ||
		node.Name == htmlMeter || node.Name == "progress"
}

// turnedControlStyle is the horizontal style a turned control is laid out
// with. An authored width and height are physical, so they swap. The default
// size of progress and meter (10em by 1em) is along and across the column.
func turnedControlStyle(node *html.Node, style *ResolvedStyle) *ResolvedStyle {
	flat := horizontalMeasureStyle(style)

	const trackEms = 10

	if (node.Name == htmlMeter || node.Name == "progress") &&
		flat.Width == trackEms*flat.FontSize && flat.Height == flat.FontSize {
		return flat
	}

	flat.Width, flat.Height = flat.Height, flat.Width
	flat.WidthPercent, flat.HeightPercent = flat.HeightPercent, flat.WidthPercent

	return flat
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
	}
}
