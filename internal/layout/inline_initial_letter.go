package layout

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// initial-letter drop-cap (CSS Inline 3).
//
// Authoring rule: put initial-letter on a real leading element (e.g.
// <span class="drop">T</span>ext...). The CSS selector parser rejects
// :first-letter, so the engine does not synthesize a first-letter box.
//
// Model: the sized letter is taken out of the inline stream and painted at
// the content origin. Body text wraps beside it across the sink lines
// according to initial-letter-wrap:
//   - none: rectangular margin box of the initial letter
//   - first: first line hugs the glyph ink contour (when body text does not
//     start with whitespace); remaining sink lines clear the margin box
//   - all / <length-percentage>: every sink line hugs the glyph ink contour
//     plus margin-right (or the given length/percentage)
//   - grid: rectangular exclusion snapped up to a multiple of the body 1em grid
//
// initial-letter-align picks the vertical metric (alphabetic, hanging,
// leading, ideographic). It needs initial-letter: N on the same element;
// :first-letter is not synthesized.

// A body line puts its cap top initialLetterCapTop of a line below the line
// top and its cap height spans initialLetterBodyCap of a line. The drop cap's
// cap top lines up with the first, and its baseline with the Nth line's.
const (
	initialLetterCapTop  = 0.2
	initialLetterBodyCap = 0.6
)

// prepareInitialLetter extracts and sizes a leading initial-letter run.
// Returns (letter items, remaining items, ok).
func (e *engine) prepareInitialLetter(
	items []inlineItem, blockStyle *ResolvedStyle,
) ([]inlineItem, []inlineItem, bool) {
	start := firstInitialLetterIndex(items)
	if start < 0 {
		return nil, items, false
	}

	sty := items[start].style
	if sty == nil || sty.inlineText().InitialLetterSize < 1 {
		return nil, items, false
	}

	// Lite: one leading inline item (typically a single-letter <span>).
	// Do not consume siblings that share the same computed style, so a
	// block-level initial-letter declaration only drops the first word.
	end := start + 1

	letter := make([]inlineItem, 1)
	copy(letter, items[start:end])
	e.sizeInitialLetterRun(letter, blockStyle, sty)

	rest := make([]inlineItem, 0, len(items)-1)
	rest = append(rest, items[:start]...)
	rest = append(rest, items[end:]...)

	return letter, rest, true
}

func firstInitialLetterIndex(items []inlineItem) int {
	for itemIndex := range items {
		it := items[itemIndex]
		if it.forceBreak || it.img || it.blockBox != nil || it.text == "" {
			continue
		}

		if it.style != nil && it.style.inlineText().InitialLetterSize >= 1 {
			return itemIndex
		}
	}

	return -1
}

func (e *engine) sizeInitialLetterRun(letter []inlineItem, blockStyle, letterStyle *ResolvedStyle) {
	if len(letter) == 0 || letterStyle == nil {
		return
	}

	parentLH := e.surroundingLineHeight(blockStyle, letterStyle) * e.scale
	size := letterStyle.inlineText().InitialLetterSize

	if size < 1 {
		size = 1
	}

	// Cap-height ≈ 0.7em. The cap runs from the first line's cap top to the
	// Nth line's baseline, so size N is (N-1) lines plus a body cap height
	// (initialLetterBodyCap of a line), not N whole lines.
	const capRatio = 0.7

	targetH := size * parentLH
	newFont := ((size-1)*parentLH + initialLetterBodyCap*parentLH) / capRatio / e.scale

	if newFont < letterStyle.FontSize {
		newFont = letterStyle.FontSize * size
	}

	cloned := *letterStyle
	cloned.FontSize = newFont
	// Keep line-height tight so the letter box matches the sink band.
	cloned.LineHeight = targetH / e.scale
	cloned.LineHeightUnitless = 0

	for itemIndex := range letter {
		letter[itemIndex].style = &cloned
		if letter[itemIndex].text == "" {
			continue
		}

		letter[itemIndex].w = e.measureTextFace(
			transformInlineText(letter[itemIndex].text, cloned.inlineText().TextTransform), &cloned,
		)
		letter[itemIndex].h = targetH
	}
}

func (e *engine) surroundingLineHeight(blockStyle, letterStyle *ResolvedStyle) float64 {
	if blockStyle != nil {
		return e.lineHeightOf(blockStyle)
	}

	if letterStyle != nil {
		return e.lineHeightOf(letterStyle)
	}

	return 12 * defaultLineHeightRatio
}

func initialLetterSinkLines(sty *ResolvedStyle) int {
	if sty == nil {
		return 0
	}

	if sty.inlineText().InitialLetterSink > 0 {
		return sty.inlineText().InitialLetterSink
	}

	if sty.inlineText().InitialLetterSize >= 1 {
		return int(sty.inlineText().InitialLetterSize + 0.5)
	}

	return 0
}

// initialLetterAlignOffset is the extra block-axis shift (positive = lower)
// so alphabetic / hanging / leading / ideographic land on distinct metrics.
// Requires initial-letter: N (the caller already sized the letter).
func initialLetterAlignOffset(align string, letterH, parentLH float64) float64 {
	if parentLH <= 0 {
		parentLH = 12 * defaultLineHeightRatio
	}

	if letterH <= 0 {
		letterH = parentLH
	}

	switch align {
	case initialLetterAlignHanging:
		// Hanging baseline sits near the top of the em (~0.2em from over).
		// Matching first-line hanging to the large letter hanging raises it.
		return 0.2 * (parentLH - letterH)
	case initialLetterAlignLeading:
		// Leading edges include half-leading, so the letter sits lower than
		// a cap-height hang.
		return 0.25 * parentLH
	case initialLetterAlignIdeo:
		// Ideographic face is the em box, not cap-height; center in the
		// N-line band relative to an alphabetic cap hang.
		return 0.12 * parentLH
	default:
		return 0
	}
}

// initialLetterExclusionHeight is the vertical span of the drop-cap exclusion:
// the sink lines it covers.
func initialLetterExclusionHeight(sty *ResolvedStyle, parentLH float64) float64 {
	if sty == nil || parentLH <= 0 {
		return 0
	}

	sink := initialLetterSinkLines(sty)
	if sink < 1 {
		sink = 1
	}

	return float64(sink) * parentLH
}

// placeInitialLetter paints the sized letter at the content origin using the
// chosen align metric, then records a left exclusion shaped according to
// initial-letter-wrap (none / first / all / grid / <length-percentage>).
func (e *engine) placeInitialLetter(
	boxNode *box, blockStyle *ResolvedStyle, letter, rest []inlineItem,
	contentX, lineY, parentLH float64, floats *floatState,
) float64 {
	if len(letter) == 0 {
		return 0
	}

	sty := letter[0].style
	letterW := 0.0

	for i := range letter {
		letterW += letter[i].marginL + letter[i].w + letter[i].marginR
	}

	if parentLH <= 0 {
		parentLH = e.surroundingLineHeight(blockStyle, sty) * e.scale
	}

	align := initialLetterAlignAlpha
	if sty != nil && sty.inlineText().InitialLetterAlign != "" {
		align = sty.inlineText().InitialLetterAlign
	}

	letterTop := lineY + initialLetterAlignOffset(align, letter[0].h, parentLH)
	sinkLines := sty.inlineText().InitialLetterSize
	if sinkLines < 1 {
		sinkLines = 1
	}

	ascent := (initialLetterCapTop + (sinkLines - 1) + initialLetterBodyCap) * parentLH
	baseline := letterTop + ascent

	leftX := contentX
	glyphOriginX := contentX + letter[0].marginL

	for i := range letter {
		leftX += letter[i].marginL
		e.emitLineItems(boxNode, letter[i:i+1], leftX, baseline, parentLH, letterTop, 0)
		leftX += letter[i].w + letter[i].marginR
	}

	bandH := initialLetterExclusionHeight(sty, parentLH)
	if floats != nil && bandH > 0 && letterW > 0 {
		exclusionW, shape := e.initialLetterWrapExclusion(
			blockStyle, sty, letter, rest, contentX, glyphOriginX, lineY, baseline, letterW, bandH, parentLH,
		)
		fbox := &box{
			x: contentX, y: lineY, w: exclusionW, height: bandH,
		}
		floats.place(floatLeft, fbox, floatMargins{}, shape)
	}

	return letterW
}

const initialLetterContourRows = 48

// initialLetterWrapExclusion resolves initial-letter-wrap into either a
// rectangular exclusion width (none / grid) or a per-scanline contour mask
// (first / all / <length-percentage>).
func (e *engine) initialLetterWrapExclusion(
	blockStyle, sty *ResolvedStyle, letter, rest []inlineItem,
	contentX, glyphOriginX, lineY, baseline, letterW, bandH, parentLH float64,
) (float64, *shapeExclusion) {
	wrap := initialLetterWrapNone
	if sty != nil && sty.inlineText().InitialLetterWrap != "" {
		wrap = sty.inlineText().InitialLetterWrap
	}

	switch wrap {
	case initialLetterWrapNone:
		return letterW, nil
	case initialLetterWrapGrid:
		step := e.initialLetterGridStep(blockStyle, sty)
		if step > 0 {
			return math.Ceil(letterW/step) * step, nil
		}

		return letterW, nil
	case initialLetterWrapFirst:
		if initialLetterRestStartsWithSpace(rest) {
			return letterW, nil
		}

		shape := e.initialLetterContourShape(
			sty, letter, contentX, glyphOriginX, lineY, baseline, letterW, bandH, parentLH, true, 0,
		)

		return letterW, shape
	case initialLetterWrapAll:
		marginR := letter[len(letter)-1].marginR
		shape := e.initialLetterContourShape(
			sty, letter, contentX, glyphOriginX, lineY, baseline, letterW, bandH, parentLH, false, marginR,
		)

		return letterW, shape
	default:
		// <length-percentage>: contour expanded by the specified distance.
		extra := letter[len(letter)-1].marginR
		if dist, ok := resolveShapeLength(wrap, letterW, sty.FontSize, e.scale); ok && dist >= 0 {
			extra = dist
		}

		shape := e.initialLetterContourShape(
			sty, letter, contentX, glyphOriginX, lineY, baseline, letterW, bandH, parentLH, false, extra,
		)

		return letterW, shape
	}
}

func (e *engine) initialLetterGridStep(blockStyle, letterStyle *ResolvedStyle) float64 {
	if blockStyle != nil && blockStyle.FontSize > 0 {
		return blockStyle.FontSize * e.scale
	}

	if letterStyle != nil && letterStyle.FontSize > 0 {
		return letterStyle.FontSize * e.scale
	}

	return 0
}

func initialLetterRestStartsWithSpace(rest []inlineItem) bool {
	for i := range rest {
		it := rest[i]
		if it.forceBreak || it.img || it.blockBox != nil || it.text == "" {
			continue
		}

		r, _ := utf8.DecodeRuneInString(it.text)

		return unicode.IsSpace(r)
	}

	return false
}

func (e *engine) initialLetterContourShape(
	sty *ResolvedStyle, letter []inlineItem,
	contentX, glyphOriginX, lineY, baseline, letterW, bandH, parentLH float64,
	firstLineOnly bool, extraGap float64,
) *shapeExclusion {
	if sty == nil || len(letter) == 0 || bandH <= 0 {
		return nil
	}

	txt := strings.TrimSpace(transformInlineText(letter[len(letter)-1].text, sty.inlineText().TextTransform))
	if txt == "" {
		return nil
	}

	lastRune, _ := utf8.DecodeLastRuneInString(txt)
	if lastRune == utf8.RuneError {
		return nil
	}

	primary := e.faceFor(sty)
	if primary == nil {
		primary = e.font
	}

	if primary == nil {
		return nil
	}

	sizePt := usedFontSize(sty, primary) * e.scale
	profile, hit := primary.GlyphRightProfile(
		lastRune, sizePt, initialLetterContourRows, baseline-lineY, bandH,
	)

	if len(profile) == 0 {
		return nil
	}

	// Find the fallback ink right edge within line 1 so scanlines above cap-top
	// on line 1 still clear the letter's upper ink rather than collapsing to 0.
	firstLineCutoff := lineY + parentLH*1.05
	firstLineMax := 0.0
	anyHit := false

	for i := range initialLetterContourRows {
		if !hit[i] {
			continue
		}

		anyHit = true
		y := lineY + (float64(i)+0.5)/float64(initialLetterContourRows)*bandH

		if y <= firstLineCutoff && profile[i] > firstLineMax {
			firstLineMax = profile[i]
		}
	}

	if !anyHit {
		return nil
	}

	rows := make([]shapeMaskRow, initialLetterContourRows)
	marginBoxRight := contentX + letterW

	for i := range initialLetterContourRows {
		y := lineY + (float64(i)+0.5)/float64(initialLetterContourRows)*bandH

		if firstLineOnly {
			if y <= firstLineCutoff {
				edge := glyphOriginX + firstLineMax
				if hit[i] {
					edge = glyphOriginX + profile[i]
				}

				rows[i] = shapeMaskRow{left: contentX, right: edge, ok: true}
			} else {
				rows[i] = shapeMaskRow{left: contentX, right: marginBoxRight, ok: true}
			}

			continue
		}

		if hit[i] {
			rows[i] = shapeMaskRow{left: contentX, right: glyphOriginX + profile[i] + extraGap, ok: true}
		}
	}

	return &shapeExclusion{
		kind: shapeKindMask,
		y0:   lineY,
		y1:   lineY + bandH,
		rows: rows,
	}
}
