package layout

import (
	"strings"
	"unicode/utf8"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// inputTypeURL is the url input type keyword.
const inputTypeURL = "url"

// controlBulletRune masks each password rune. Chrome paints U+2022 BULLET.
const controlBulletRune = '\u2022'

// isTextInput reports whether node is an input whose value paints as one line
// of text. A missing type falls back to text, matching the HTML parser.
// Checkbox, radio, range, button, and the other native widgets keep their own
// faces; unknown types paint nothing.
func isTextInput(node *html.Node) bool {
	if node == nil || node.Name != htmlInput {
		return false
	}

	switch strings.ToLower(node.Attribute("type")) {
	case "", "text", "password", "search", "email", "tel", inputTypeURL, "number":
		return true
	}

	return false
}

// controlTextValue returns the text a text-like input paints: its value, or
// the placeholder when the value is empty. A password masks its value with one
// bullet per rune but keeps the placeholder readable.
func controlTextValue(node *html.Node) string {
	value := node.Attribute("value")
	if value != "" && strings.EqualFold(node.Attribute("type"), "password") {
		value = strings.Repeat(string(controlBulletRune), utf8.RuneCountInString(value))
	}

	if value != "" {
		return value
	}

	return node.Attribute("placeholder")
}

// paintTextInputWidget paints a text-like input's value inside its border box
// at the UA form-control font size. The text starts at the content-box left
// edge, centers vertically in the content box, and truncates so it cannot
// spill past the content-box right edge.
func (e *engine) paintTextInputWidget(
	node *html.Node, style ResolvedStyle, leftX, topY, width, height float64,
) {
	text := controlTextValue(node)
	if text == "" {
		return
	}

	face := e.faceFor(&style)
	if face == nil {
		return
	}

	size := e.scalePt(formControlFontSizePt)
	if size <= 0 {
		return
	}

	contentX, contentW := e.contentBox(leftX, width, &style)
	contentY := topY + e.scalePt(style.borders().BorderTop.Width) + e.scalePt(style.PaddingTop)
	contentH := height - e.scalePt(style.borders().BorderTop.Width+style.borders().BorderBottom.Width) -
		e.scalePt(style.PaddingTop+style.PaddingBottom)

	if contentH < 0 {
		// An auto-height input has no content height; keep the value centered
		// on the content-box line instead of dropping it.
		contentH = 0
	}

	if contentW <= 0 {
		return
	}

	textStyle := style
	textStyle.FontSize = formControlFontSizePt

	text = e.truncateForEllipsis(text, contentW, &textStyle)
	if text == "" {
		return
	}

	textW := e.measureTextFace(text, &textStyle)
	ascent := e.fontAscentFace(face, size)
	descent := e.fontDescentFace(face, size)

	e.add((Op{
		Kind: OpText, X: contentX,
		Y: contentY + (contentH+ascent-descent)/two, W: textW, H: ascent + descent,
		Text: text, Font: face, Size: size, InkDescent: descent,
		R: style.Color[0], G: style.Color[1], B: style.Color[2],
		Bold: style.FontWeight >= fontWeightBoldValue,
	}).withColorAlpha(&style))
}

// fieldSizingContentWidth returns the border-box width of a text input whose
// field-sizing is content and whose width is auto: the painted value (or
// placeholder) at the form-control font size, plus padding and borders. It
// reports false for any other input, which keeps its current width.
func (e *engine) fieldSizingContentWidth(node *html.Node, sty *ResolvedStyle) (float64, bool) {
	if sty == nil || !isTextInput(node) || sty.Width >= 0 || sty.WidthPercent >= 0 ||
		sty.declared().FieldSizing != "content" {
		return 0, false
	}

	textStyle := *sty
	textStyle.FontSize = formControlFontSizePt

	width := e.measureTextFace(controlTextValue(node), &textStyle)

	return width + e.scalePt(sty.PaddingLeft) + e.scalePt(sty.PaddingRight) +
		e.scalePt(sty.borders().BorderLeft.Width) + e.scalePt(sty.borders().BorderRight.Width), true
}

// textInputUADecls gives text-like <input> elements a Chrome-like default face:
// a 2px inset border, white background, and 1px 2px padding. Non-text inputs
// (checkbox, radio, range, button) keep uaDecls[htmlInput] so their native
// widget faces stay borderless.
var textInputUADecls = []css.Declaration{
	{Prop: "display", Value: "inline-block"},
	{Prop: "vertical-align", Value: "middle"},
	{Prop: "padding", Value: "1px 2px"},
	{Prop: "border", Value: "2px inset #767676"},
	{Prop: "background-color", Value: "#ffffff"},
}

// uaRulesForNode returns the user-agent declarations for node, giving
// text-like inputs their default border and white fill.
func uaRulesForNode(node *html.Node) []css.Declaration {
	if isTextInput(node) {
		return textInputUADecls
	}

	return uaRules(node.Name)
}
