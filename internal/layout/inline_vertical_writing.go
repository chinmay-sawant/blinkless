package layout

import (
	"strings"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// emitVerticalUprightRun paints a rotation-0 text run inside a vertical
// writing column and reports whether it handled the run. Two shapes exist:
//
//   - text-orientation: upright stacks each rune down the column, each glyph
//     upright and centered in the column.
//   - text-combine-upright paints the whole run as one upright cell centered
//     in the column (no scaled cell).
//
// Rotated runs keep the shared face-run path.
func (e *engine) emitVerticalUprightRun(
	item *inlineItem, leftX, baseline, size, ascent, descent float64,
) (float64, bool) {
	style := item.style
	if style == nil || !isVerticalWritingMode(style.positioning().WritingMode) {
		return 0, false
	}

	if inlineRunRotation(style, item.text) != 0 {
		return 0, false
	}

	if strings.EqualFold(strings.TrimSpace(style.inlineText().TextOrientation), textOrientationUpright) ||
		isGlyphOrientationVerticalUpright(style) {
		return e.emitUprightColumn(item, leftX, baseline, size, ascent, descent), true
	}

	// text-combine-upright: one upright cell centered in the column.
	runWidth := e.measureTextFace(transformInlineText(item.text, style.inlineText().TextTransform), style)
	e.emitInlineFaceRuns(item, leftX+(item.w-runWidth)/two, baseline, size, ascent, descent)

	return item.w, true
}

// emitUprightColumn draws one rune per vertical step, centered in the column.
// Per CSS Writing Modes §5.1, upright glyphs without vertical font metrics
// advance by at least 1em (or ascent+descent when taller) so narrow Latin
// glyphs like U and P do not collide vertically.
func (e *engine) emitUprightColumn(
	item *inlineItem, leftX, baseline, size, ascent, descent float64,
) float64 {
	step := baseline
	minAdvance := size
	if em := ascent + descent; em > minAdvance {
		minAdvance = em
	}

	for _, r := range item.text {
		glyph := string(r)
		glyphWidth := e.measureTextFace(transformInlineText(glyph, item.style.inlineText().TextTransform), item.style)
		e.emitGlyphRuns(item, glyph, leftX+(item.w-glyphWidth)/two, step, size, ascent, descent)

		advance := minAdvance
		if glyphWidth > advance {
			advance = glyphWidth
		}
		step += advance
	}

	return item.w
}

// emitTextRunsKnown chooses the vertical upright/combined emitter or the shared
// face-run path with pre-resolved primary face/coverage and returns the updated
// x cursor and the painted span.
func (e *engine) emitTextRunsKnown(
	item *inlineItem, primary *pdf.Font, allPrimary bool, leftX, textBaseline, uprightBaseline, size, ascent, descent float64,
) (float64, float64) {
	if span, ok := e.emitVerticalUprightRun(item, leftX, uprightBaseline, size, ascent, descent); ok {
		return leftX + item.w, span
	}

	return e.emitInlineFaceRunsKnown(item, primary, allPrimary, leftX, textBaseline, size, ascent, descent)
}

// noteRotatedRun records the widest rotated run advance seen in the current
// build subtree and returns the run's rotation for the text op stamp. The
// record keeps verticalWritingHeight correct when noEmit drops the text ops.
func (e *engine) noteRotatedRun(item *inlineItem, run faceRun, width float64) float32 {
	rotation := inlineRunRotation(item.style, run.text)
	if rotation != 0 && width > e.maxRotatedRunW {
		e.maxRotatedRunW = width
	}

	return rotation
}

// verticalWritingHeight returns the auto content-flow bottom for a block in a
// vertical writing mode. Lite vertical-rl/vertical-lr keeps block flow
// horizontal (glyphs are rotated -90deg, see inline_paint), so the block
// reserves enough height for its longest rotated run. maxRotatedRunW carries
// that advance from noteRotatedRun, which keeps measured geometry equal to
// emitted geometry when noEmit drops the ops. Full vertical block progression
// (line stacking along the inline axis) is out of scope for print.
func (e *engine) verticalWritingHeight(current float64, style ResolvedStyle) float64 {
	textWidth := e.maxRotatedRunW
	if textWidth == 0 {
		return current
	}

	// current is a content-flow bottom that already includes the top chrome;
	// the caller adds bottom padding and border through borderBoxBottom, so
	// needed must not include them a second time.
	topChrome := e.scalePt(style.PaddingTop) + e.scalePt(style.borders().BorderTop.Width)

	needed := textWidth + topChrome
	if needed > current {
		return needed
	}

	return current
}

// emitGlyphRuns paints one glyph through the item's primary face or its
// per-face fallback runs.
func (e *engine) emitGlyphRuns(
	item *inlineItem, glyph string, glyphX, baseline, size, ascent, descent float64,
) {
	if run, ok := e.primaryFaceRun(glyph, item.style); ok {
		e.emitInlineTextRun(item, run, glyphX, baseline, size, ascent, descent)

		return
	}

	for _, run := range e.splitTextByFace(glyph, item.style) {
		e.emitInlineTextRun(item, run, glyphX, baseline, size, ascent, descent)
	}
}
