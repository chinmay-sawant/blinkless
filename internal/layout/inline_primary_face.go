package layout

import (
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

func (e *engine) primaryFaceRun(cssSheet string, sty *ResolvedStyle) (faceRun, bool) {
	if cssSheet == "" || sty == nil {
		return faceRun{}, false
	}

	primary := e.faceFor(sty)
	if primary == nil {
		primary = e.font
	}

	if !faceRunAllPrimary(cssSheet, primary) {
		return faceRun{}, false
	}

	return e.buildPrimaryFaceRun(cssSheet, sty, primary), true
}

func (e *engine) buildPrimaryFaceRun(cssSheet string, sty *ResolvedStyle, primary *pdf.Font) faceRun {
	size := sty.FontSize * e.scale
	paintText := paintTextOf(cssSheet, sty.inlineText().TextTransform)
	painted := primaryPaintedText(cssSheet, paintText, sty)

	// Paint consults the collect-time width: collect measured the same
	// transformed string through the same cache, so a hit skips the
	// per-rune loop below. The loop stays as the miss fallback.
	if width, ok := e.cachedPaintRunWidth(sty, primary, size, paintText); ok {
		return primaryFaceRunValue(cssSheet, primary, width, painted)
	}

	width := e.joinedAwareRunWidth(primary, paintText, sty, size)

	// The loop width equals the cached measure semantics only when the reuse
	// gate holds; then the fallback result is worth storing for the next
	// identical run. Long strings stay uncached, matching the measure path.
	if len(paintText) <= maxCachedTextLen && paintRunWidthReusable(sty, paintText) {
		key := e.textWidthCacheKey(sty, primary, size, paintText)
		e.storeTextWidth(key, width)
		storeSharedTextWidthFor(key, e.scale, width, e.testCfg.sharedTextBound())
	}

	return primaryFaceRunValue(cssSheet, primary, width, painted)
}

// primaryPaintedText returns the stored paint string. It follows the original
// order (strip, then transform) so it matches what paint derived before:
// transform-then-strip would lose a capitalize trigger after a leading soft
// hyphen.
func primaryPaintedText(cssSheet, paintText string, sty *ResolvedStyle) string {
	if sty.inlineText().TextTransform == "" || sty.inlineText().TextTransform == textTransformNone {
		return paintText
	}

	return transformInlineText(stripSoftHyphens(cssSheet), sty.inlineText().TextTransform)
}

// primaryFaceRunValue builds one primary-face run, carrying the paint string
// only when it differs from the source text.
func primaryFaceRunValue(cssSheet string, primary *pdf.Font, width float64, painted string) faceRun {
	if painted != cssSheet {
		return faceRun{text: cssSheet, face: primary, w: width, paint: painted}
	}

	return faceRun{text: cssSheet, face: primary, w: width, paint: ""}
}

// primaryRunWidth sums the advances, autospace gaps, and letter/word spacing
// of one primary-face run. Synthetic small caps measure each same-scale
// segment at its scaled size so mixed-case geometry matches paint.
func (e *engine) primaryRunWidth(primary *pdf.Font, paintText string, sty *ResolvedStyle, size float64) float64 {
	if runs, active := synthesizeSmallCapsRuns(sty, paintText); active {
		total := 0.0

		for _, run := range runs {
			total += e.primaryPlainRunWidth(primary, run.text, sty, size*run.scale)
		}

		return total
	}

	return e.primaryPlainRunWidth(primary, paintText, sty, size)
}

// primaryPlainRunWidth sums advances for already-transformed text at size.
func (e *engine) primaryPlainRunWidth(primary *pdf.Font, paintText string, sty *ResolvedStyle, size float64) float64 {
	// One autospace read and one scaled-face lookup serve every boundary in this run.
	auto := autospaceForRun(sty)
	primaryScaled := pdf.SharedScaledFace(primary, size)

	if !auto.enabled {
		if width, spaceCount, ok := primaryScaled.MeasureSimpleASCII(paintText); ok {
			return width + sty.inlineText().LetterSpacing*e.scale*float64(len(paintText)) +
				sty.inlineText().WordSpacing*e.scale*float64(spaceCount) +
				e.textKerningAdjustment(paintText, sty, primary, size, false)
		}
	}

	var width float64

	runeCount := 0
	spaceCount := 0

	var prev rune

	for _, runic := range paintText {
		if runic == '\t' {
			width += e.tabStopAdvance(sty, primary, size)
		} else {
			width += primaryScaled.Advance(runic)
		}

		width += auto.gap(prev, runic, size)
		runeCount++

		if runic == ' ' {
			spaceCount++
		}

		prev = runic
	}

	return width + sty.inlineText().LetterSpacing*e.scale*float64(runeCount) +
		sty.inlineText().WordSpacing*e.scale*float64(spaceCount) + e.textKerningAdjustment(paintText, sty, primary, size, false)
}

// paintRunWidthReusable reports whether the collect-time string width may
// stand in for the per-word paint loop: no variation selector (measure
// skips them, the loop advances them) and no emoji candidate under active
// emoji presentation (measure folds the 1em minimum, the loop does not).
func paintRunWidthReusable(sty *ResolvedStyle, paintText string) bool {
	if textHasVariantSelector(paintText) {
		return false
	}

	return !emojiAdvanceActive(sty) || !textHasEmojiCandidate(paintText)
}
