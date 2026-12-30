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

	textStyle := style
	textStyle.FontSize = formControlFontSizePt
	alpha := 1.0

	if node.Attribute("value") == "" {
		textStyle, alpha = e.placeholderStyle(node, textStyle)
	}

	face := e.faceFor(&textStyle)
	if face == nil {
		return
	}

	size := e.scalePt(textStyle.FontSize)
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

	text = e.truncateForEllipsis(text, contentW, &textStyle)
	if text == "" {
		return
	}

	textW := e.measureTextFace(text, &textStyle)
	ascent := e.fontAscentFace(face, size)
	descent := e.fontDescentFace(face, size)

	color := textStyle.Color
	op := (Op{
		Kind: OpText, X: contentX,
		Y: contentY + (contentH+ascent-descent)/two, W: textW, H: ascent + descent,
		Text: text, Font: face, Size: size, InkDescent: descent,
		R: color[0], G: color[1], B: color[2],
		Bold: textStyle.FontWeight >= fontWeightBoldValue,
	}).withColorAlpha(&textStyle)

	if alpha < 1 {
		op = op.withTextAlpha(alpha)
	}

	e.add(op)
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

// buttonInputUADecls is the Chrome-like face of the button, submit and reset
// inputs.
var buttonInputUADecls = []css.Declaration{
	{Prop: "display", Value: "inline-block"},
	{Prop: "vertical-align", Value: "middle"},
	{Prop: "padding", Value: "2px 7px"},
	{Prop: "border", Value: "1px solid #767676"},
	{Prop: "background-color", Value: "#efefef"},
	{Prop: "box-sizing", Value: "border-box"},
}

// listBoxUADecls is the face of a select with multiple or size above 1.
var listBoxUADecls = []css.Declaration{
	{Prop: "display", Value: "inline-block"},
	{Prop: "border", Value: "1px solid #767676"},
	{Prop: "background-color", Value: "#ffffff"},
	{Prop: "box-sizing", Value: "border-box"},
}

var rangeInputUADecls = []css.Declaration{
	{Prop: "display", Value: "inline-block"},
	{Prop: "vertical-align", Value: "middle"},
	{Prop: "margin", Value: "2px"},
}

// uaRulesForNode returns the user-agent declarations for node, giving native
// inputs their default faces and anchors their link style only with an href.
func uaRulesForNode(node *html.Node) []css.Declaration {
	switch {
	case isTextInput(node):
		return textInputUADecls
	case isInputButton(node):
		return buttonInputUADecls
	case isInputRange(node):
		return rangeInputUADecls
	case node.Name == htmlSelect && listBoxRows(node) > 0:
		return listBoxUADecls
	case node.Name == "a" && !node.HasAttr("href"):
		// The link color and underline belong to a:any-link.
		return nil
	}

	return uaListRules(node)
}
