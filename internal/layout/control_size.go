package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Intrinsic sizes of the native controls, in CSS px, as headless Chrome draws
// them at the 13.333px control font. A control keeps these when the author
// gives it no width or height.
const (
	controlCharPx           = 8   // average character advance
	textInputExtraPx        = 37  // Chrome's widest-glyph allowance on a text field
	textInputDefaultSize    = 20  // size attribute
	textareaDefaultCols     = 20  // cols attribute
	textareaScrollbarPx     = 16  // reserved scrollbar gutter
	rangeWidthPx            = 129 // slider track
	rangeHeightPx           = 16
	controlLineHeightPx     = 15   // one line in a text field or button
	maxControlColumnsAuthor = 1000 // cap for hostile size and cols values
)

// controlColumns reads a positive size or cols attribute.
func controlColumns(node *html.Node, attr string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(node.Attribute(attr)))
	if err != nil || n <= 0 {
		return fallback
	}

	return min(n, maxControlColumnsAuthor)
}

// controlContentWidth is the content-box width of a control whose width is
// auto. It reports false for any other element, and for an authored width.
func (e *engine) controlContentWidth(node *html.Node, sty *ResolvedStyle) (float64, bool) {
	// A vertical control that is not turned sizes its width from its columns.
	if node == nil || sty == nil || sty.Width >= 0 || sty.WidthPercent >= 0 ||
		isVerticalWritingMode(sty.positioning().WritingMode) {
		return 0, false
	}

	fitContent := sty.declared().FieldSizing == "content"

	switch {
	case isInputButton(node):
		return e.controlTextWidth(buttonLabel(node), sty), true
	case isTextInput(node) && fitContent:
		return e.controlTextWidth(controlTextValue(node), sty), true
	case isTextInput(node):
		columns := textInputDefaultSize
		if !strings.EqualFold(node.Attribute("type"), "number") {
			columns = controlColumns(node, "size", textInputDefaultSize)
		}

		return e.scalePt(pxToPt(float64(columns*controlCharPx + textInputExtraPx))), true
	case isInputRange(node):
		return e.scalePt(pxToPt(rangeWidthPx)), true
	case node.Name == htmlSelect:
		return e.selectContentWidth(node, sty), true
	case node.Name == htmlTextarea && !fitContent:
		columns := controlColumns(node, "cols", textareaDefaultCols)

		return e.scalePt(pxToPt(float64(columns*controlCharPx + textareaScrollbarPx))), true
	}

	return 0, false
}

// controlTextWidth measures text at the control font size.
func (e *engine) controlTextWidth(text string, sty *ResolvedStyle) float64 {
	textStyle := *sty
	textStyle.FontSize = formControlFontSizePt

	return e.measureTextFace(text, &textStyle)
}

// controlSizedStyle returns style with an auto control width filled in, so the
// block width rules (min, max, auto margins) apply to it like an authored one.
func (e *engine) controlSizedStyle(node *html.Node, style *ResolvedStyle) *ResolvedStyle {
	width, ok := e.controlContentWidth(node, style)
	if !ok || e.scale <= 0 {
		return style
	}

	sized := *style
	sized.Width = width / e.scale

	if style.geometry().BoxSizing == borderBox {
		sized.Width += style.PaddingLeft + style.PaddingRight +
			style.borders().BorderLeft.Width + style.borders().BorderRight.Width
	}

	return &sized
}

// controlAutoContentBottom is the content-flow endpoint of an auto-height
// text field, button or slider: one control line below the top chrome.
func (e *engine) controlAutoContentBottom(node *html.Node, style *ResolvedStyle, curY float64) float64 {
	if style.Height >= 0 || style.HeightPercent >= 0 {
		return curY
	}

	var linePx float64

	switch {
	case node.Name == htmlSelect && listBoxRows(node) > 0:
		linePx = float64(listBoxRows(node) * listBoxRowPx)
	case isTextInput(node) || isInputButton(node) || node.Name == htmlSelect:
		linePx = controlLineHeightPx
	case isInputRange(node):
		linePx = rangeHeightPx
	default:
		return curY
	}

	top := e.scalePt(style.PaddingTop) + e.scalePt(borderLayoutWidth(style, style.borders().BorderTop))

	return max(curY, top+e.scalePt(pxToPt(linePx)))
}
