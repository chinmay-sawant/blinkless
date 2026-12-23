// text-combine-upright in a vertical column (css-writing-modes-4 §9.1): the
// text of one node is set horizontally in a 1em cell, squeezed when it is
// wider than the cell. Next to CJK text, kinsoku reads the cell's own
// text, as in Chrome.
package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// combinedText is node's collapsed text when it is combined into one cell.
// The sideways writing modes never combine.
func combinedText(node *html.Node, style *ResolvedStyle) (string, bool) {
	mode := style.positioning().WritingMode
	if !isVerticalWritingMode(mode) || isSidewaysWritingMode(mode) {
		return "", false
	}

	text := strings.TrimSpace(collapseWS(node.Text))

	return text, combinesUpright(style.inlineText().TextCombineUpright, text)
}

// collectDigitCombines appends node's words, setting each run of at most N
// ASCII digits in its own cell under "text-combine-upright: digits N". style
// is the vertical style and flat its measuring copy.
func (e *engine) collectDigitCombines(node *html.Node, style, flat *ResolvedStyle, out *[]inlineItem) {
	limit, digits := strings.CutPrefix(style.inlineText().TextCombineUpright, "digits ")
	most, err := strconv.Atoi(limit)

	if !digits || err != nil || isSidewaysWritingMode(style.positioning().WritingMode) {
		e.collectWrappedTextPtr(node, flat, out)

		return
	}

	text, done := node.Text, 0
	words := func(to int) {
		if to > done {
			part := *node
			part.Text = text[done:to]
			e.collectWrappedTextPtr(&part, flat, out)
		}
	}
	isDigit := func(i int) bool { return text[i] >= '0' && text[i] <= '9' }

	for at := 0; at < len(text); {
		end := at
		for end < len(text) && isDigit(end) {
			end++
		}

		if end > at && end-at <= most {
			words(at)

			*out = append(*out, e.combineItem(text[at:end], flat))
			done = end
		}

		at = max(end, at+1)
	}

	words(len(text))
}

// combineStyle is style without the spacing a combined cell ignores.
func combineStyle(style *ResolvedStyle) *ResolvedStyle {
	out := *style
	text := *style.inlineText()
	text.LetterSpacing, text.WordSpacing = 0, 0
	out.inlineTextGroup = &text

	return &out
}

// combineItem is the 1em cell of text. flat is its measuring style.
func (e *engine) combineItem(text string, flat *ResolvedStyle) inlineItem {
	face := e.faceFor(flat)
	if face == nil {
		face = e.font
	}

	return inlineItem{
		text: text, style: flat, combine: true, noSplit: true,
		w: usedFontSize(flat, face) * e.scale, h: e.lineHeightOf(flat) * e.scale,
	}
}

// emitVerticalCombine paints the cell that starts top down the column whose
// baseline is baseX. item carries the vertical style it paints with.
func (e *engine) emitVerticalCombine(
	item inlineItem, baseX, top, size, ascent, descent float64,
) {
	style := item.style
	text := transformInlineText(item.text, style.inlineText().TextTransform)
	e.emitVerticalBackground(style, baseX-descent, top, ascent+descent, item.w)

	item.style = combineStyle(style)
	natural := e.measureTextFace(text, item.style)
	scale := 1.0
	if natural > item.w {
		scale = item.w / natural
	}

	// As Chrome: the text's ascent and descent are centred in the cell, and
	// the cell on the middle of the line box.
	middle := (ascent - descent) / two
	left := baseX + middle - natural*scale/two
	baseline := top + item.w/two + middle
	start := len(e.ops)
	x := left

	runs := e.splitTextByFace(item.text, item.style)
	if run, ok := e.primaryFaceRun(item.text, item.style); ok {
		runs = []faceRun{run}
	}

	for _, run := range runs {
		e.emitInlineTextRun(&item, run, x, baseline, size, ascent, descent)
		x += run.w
	}

	if scale < 1 {
		squeezeTextOps(e.ops[start:], left, scale)
	}

	e.emitColumnDecorations(style, baseX, top, item.w, size, ascent, descent)
}

// squeezeTextOps narrows the text ops and link rectangles from left by scale.
func squeezeTextOps(ops []Op, left, scale float64) {
	for i := range ops {
		op := &ops[i]
		if op.Kind != OpText && op.Kind != OpLinkURI {
			continue
		}

		op.X = left + (op.X-left)*scale
		op.W *= scale

		if op.Kind == OpText {
			matrix := op.XformValue()
			if matrix.A == 0 {
				matrix = Matrix2D{A: 1, D: 1}
			}

			matrix.A *= scale
			op.setXform(matrix)
		}
	}
}
