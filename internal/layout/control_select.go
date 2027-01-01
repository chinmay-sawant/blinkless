package layout

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Select geometry in CSS px, as headless Chrome draws it.
const (
	selectArrowPx        = 16 // closed control: room for the arrow
	selectArrowWidthPx   = 8
	selectArrowHeightPx  = 4
	selectArrowStrokePx  = 1.5
	listBoxRowPx         = 17
	listBoxTextInsetPx   = 2  // each side of an option
	listBoxGroupIndentPx = 20 // options inside an optgroup
	listBoxScrollbarPx   = 15
	listBoxDefaultRows   = 4
	maxListBoxRows       = 100 // cap for hostile size values
)

// Chrome's greys for placeholder text, disabled options and the selection.
var (
	placeholderColor    = [3]float64{117.0 / 255, 117.0 / 255, 117.0 / 255}
	listBoxSelectedGray = 206.0 / 255
)

type selectOption struct {
	label                             string
	group, grouped, selected, disable bool
}

// selectOptions lists the options and optgroup headings of a select.
func selectOptions(node *html.Node) []selectOption {
	var out []selectOption

	var walk func(parent *html.Node, grouped, disabled bool, depth int)

	walk = func(parent *html.Node, grouped, disabled bool, depth int) {
		for _, child := range parent.Children {
			if child.Type != html.ElementNode {
				continue
			}

			off := disabled || child.HasAttr("disabled")

			switch {
			case child.Name == "option":
				label := child.Attribute("label")
				if label == "" {
					label = strings.Join(strings.Fields(child.TextContent()), " ")
				}

				out = append(out, selectOption{
					label: label, grouped: grouped, selected: child.HasAttr("selected"), disable: off,
				})
			case child.Name == "optgroup":
				out = append(out, selectOption{label: child.Attribute("label"), group: true, disable: off})
				walk(child, true, off, depth+1)
			case depth < 2: // options wrapped in other elements
				walk(child, grouped, off, depth+1)
			}
		}
	}

	walk(node, false, false, 0)

	return out
}

// listBoxRows returns the visible rows of a select that is a list box: one
// with multiple or a size above 1. A closed select reports 0.
func listBoxRows(node *html.Node) int {
	fallback := 1
	if node.HasAttr("multiple") {
		fallback = listBoxDefaultRows
	}

	rows := controlColumns(node, "size", fallback)
	if rows == 1 && !node.HasAttr("multiple") {
		return 0
	}

	return min(rows, maxListBoxRows)
}

// listBoxFirstRow is the option at the top of a list box. Like Chrome it
// scrolls just far enough to show the selection: the first selected option of
// a multiple select, else the last one marked selected.
func listBoxFirstRow(options []selectOption, rows int, multiple bool) int {
	target := -1

	for i, option := range options {
		if option.selected && !option.group {
			target = i
			if multiple {
				break
			}
		}
	}

	return max(target-rows+1, 0)
}

// closedSelectLabel is what a closed select shows: the last option marked
// selected, else the first enabled one.
func closedSelectLabel(options []selectOption) string {
	for _, option := range slices.Backward(options) {
		if option.selected && !option.group {
			return option.label
		}
	}

	for _, option := range options {
		if !option.group && !option.disable {
			return option.label
		}
	}

	return ""
}

// selectContentWidth fits the widest label plus the arrow or the scrollbar.
func (e *engine) selectContentWidth(node *html.Node, sty *ResolvedStyle) float64 {
	list := listBoxRows(node) > 0
	widest := 0.0

	for _, option := range selectOptions(node) {
		width := e.controlTextWidth(option.label, sty)

		if list {
			width += e.scalePt(pxToPt(2 * listBoxTextInsetPx))
			if option.grouped {
				width += e.scalePt(pxToPt(listBoxGroupIndentPx))
			}
		}

		widest = max(widest, width)
	}

	if list {
		return widest + e.scalePt(pxToPt(listBoxScrollbarPx))
	}

	return widest + e.scalePt(pxToPt(selectArrowPx))
}

// paintSelectWidget paints the selected label and arrow of a closed select,
// or the visible rows of a list box.
func (e *engine) paintSelectWidget(node *html.Node, style ResolvedStyle, boxNode *box, posY float64) {
	face := e.faceFor(&style)
	size := e.scalePt(formControlFontSizePt)
	contentX, contentW := e.contentBox(boxNode.x, boxNode.w, &style)

	if face == nil || size <= 0 || contentW <= 0 {
		return
	}

	top := posY + e.scalePt(style.borders().BorderTop.Width+style.PaddingTop)
	height := boxNode.height -
		e.scalePt(style.borders().BorderTop.Width+style.borders().BorderBottom.Width+
			style.PaddingTop+style.PaddingBottom)
	textStyle := style
	textStyle.FontSize = formControlFontSizePt
	ascent := e.fontAscentFace(face, size)
	descent := e.fontDescentFace(face, size)

	paint := func(option selectOption, left, rowTop, rowHeight, room float64) float64 {
		baseline := rowTop + (rowHeight+ascent-descent)/two

		text := e.truncateForEllipsis(option.label, room, &textStyle)
		if text == "" {
			return baseline
		}

		color := style.Color
		if option.disable {
			color = placeholderColor
		}

		e.add((Op{
			Kind: OpText, X: left, Y: baseline, W: e.measureTextFace(text, &textStyle), H: ascent + descent,
			Text: text, Font: face, Size: size, InkDescent: descent,
			R: color[0], G: color[1], B: color[2],
			Bold: option.group || style.FontWeight >= fontWeightBoldValue,
		}).withColorAlpha(&style))

		return baseline
	}

	options := selectOptions(node)

	rows := listBoxRows(node)
	if rows == 0 {
		arrow := 0.0
		if !style.appearanceNone() {
			arrow = e.scalePt(pxToPt(selectArrowPx))
			e.paintSelectArrow(style, contentX+contentW, top+height/two)
		}

		option := selectOption{label: closedSelectLabel(options), disable: node.HasAttr("disabled")}
		// Both baselines, so an empty label still lines up like a full one.
		boxNode.firstBaseline = paint(option, contentX, top, height, contentW-arrow+0.01)
		boxNode.lastBaseline = boxNode.firstBaseline

		return
	}

	rowHeight := e.scalePt(pxToPt(listBoxRowPx))
	rowWidth := contentW - e.scalePt(pxToPt(listBoxScrollbarPx))
	inset := e.scalePt(pxToPt(listBoxTextInsetPx))

	first := listBoxFirstRow(options, rows, node.HasAttr("multiple"))

	for i, option := range options[first:] {
		rowTop := top + float64(i)*rowHeight
		if rowTop+rowHeight > top+height+0.01 {
			break
		}

		left := contentX + inset
		if option.grouped {
			left += e.scalePt(pxToPt(listBoxGroupIndentPx))
		}

		if option.selected && !option.group && rowWidth > 0 {
			gray := listBoxSelectedGray
			e.add(Op{Kind: OpFillRect, X: contentX, Y: rowTop, W: rowWidth, H: rowHeight, R: gray, G: gray, B: gray, Alpha: 1})
		}

		paint(option, left, rowTop, rowHeight, contentX+rowWidth-left+0.01)
	}

	e.paintListBoxScrollbar(contentX+contentW, top, height, rows, first, len(options))
}

// paintSelectArrow strokes the down chevron ending at right.
func (e *engine) paintSelectArrow(style ResolvedStyle, right, middle float64) {
	half := e.scalePt(pxToPt(selectArrowWidthPx)) / two
	drop := e.scalePt(pxToPt(selectArrowHeightPx))
	left, top := right-half*two, middle-drop/two

	for _, stroke := range [...][3]float64{{left, top, drop}, {left + half, top + drop, -drop}} {
		e.add((Op{
			Kind: OpLine, X: stroke[0], Y: stroke[1], W: half, H: stroke[2],
			R: style.Color[0], G: style.Color[1], B: style.Color[2],
			Width: e.scalePt(pxToPt(selectArrowStrokePx)),
		}).withColorAlpha(&style))
	}
}

// textareaPlaceholder is the generated text of an empty textarea's
// placeholder, or nil. It flows like the value would, in placeholder grey.
func (e *engine) textareaPlaceholder(node *html.Node) *html.Node {
	text := node.Attribute("placeholder")
	if node.Name != htmlTextarea || text == "" || node.TextContent() != "" {
		return nil
	}

	key := pseudoContentKey{node: node, pseudo: "::placeholder"}
	if cached, ok := e.pseudoBoxes[key]; ok {
		return cached
	}

	child := &html.Node{Type: html.TextNode, Text: text, Parent: node}
	style, _ := e.placeholderStyle(node, *e.stylePtr(node))
	e.setSyntheticStyle(child, &style)

	if e.pseudoBoxes == nil {
		e.pseudoBoxes = make(map[pseudoContentKey]*html.Node)
	}

	e.pseudoBoxes[key] = child

	return child
}

// memoHintKey is what picks a node's user-agent and hint declarations besides
// its name, so the style memo does not share one face between control kinds.
func memoHintKey(node *html.Node) string {
	if uaHidden(node) {
		return "hidden;" + controlHintKey(node)
	}

	return controlHintKey(node)
}

func controlHintKey(node *html.Node) string {
	switch {
	case node.Name == htmlInput:
		return strings.ToLower(node.Attribute("type"))
	case node.Name == htmlSelect && listBoxRows(node) > 0:
		return "list"
	case node.Name == "a" && !node.HasAttr("href"):
		return "nolink"
	}

	return tableHintKey(node)
}
