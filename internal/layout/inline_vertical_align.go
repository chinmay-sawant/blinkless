package layout

import (
	"strconv"
	"strings"
)

// vertical-align keyword spellings and the proportional sub/super shifts. A
// positive shift raises a run from the baseline; every consumer subtracts it.
const (
	verticalAlignSub   = "sub"
	verticalAlignSuper = "super"

	verticalAlignSubRatio   = 0.2
	verticalAlignSuperRatio = 0.4
)

// alignedInlineTop is the canvas Y of an atomic inline box (image or
// inline-block) border box. Keywords match CSS vertical-align; a length shift
// raises (positive) or lowers (negative) a baseline-aligned box. The margin
// box, not the border box, is what the keyword aligns (CSS 2.1 §10.8.1).
func (e *engine) alignedInlineTop(item *inlineItem, lineY, lineH, baseline float64) float64 {
	marginBoxH := item.marginT + item.h + item.marginB

	if item.style == nil {
		return baseline - item.h - item.marginB
	}

	switch item.style.inlineText().VerticalAlign {
	case cssVerticalAlignTop:
		return lineY + item.marginT
	case cssVerticalAlignMiddle:
		halfX := e.scalePt(item.style.FontSize) * 0.25
		return baseline - halfX - marginBoxH/2 + item.marginT
	case cssVerticalAlignBottom:
		return lineY + lineH - item.h - item.marginB
	default:
		ascent := item.marginT + item.h
		if item.marginBaseline {
			ascent += item.marginB
		}

		ascent = applyBaselineSourceAscent(item, ascent)

		return baseline - ascent + item.marginT - e.scalePt(e.effectiveVerticalAlignShift(item.style))
	}
}

// effectiveVerticalAlignShiftInBox resolves vertical-align, alignment-baseline,
// and baseline-shift for an inline run inside boxNode. For an inline child
// with alignment-baseline: hanging, CSS Inline Layout 3 aligns the child's
// hanging baseline with the parent's hanging baseline (0.8 * ascent above
// alphabetic): larger children hang down from the parent's hanging baseline,
// smaller children rise to hang from it, and same-size children stay aligned
// with neighboring text.
func (e *engine) effectiveVerticalAlignShiftInBox(style *ResolvedStyle, boxNode *box) float64 {
	if style == nil {
		return 0
	}

	if boxNode != nil && boxNode.style != nil && boxNode.style != style {
		it := style.inlineText()
		va := strings.ToLower(strings.TrimSpace(it.VerticalAlign))
		if va == "" || va == baselineName {
			if strings.EqualFold(strings.TrimSpace(it.AlignmentBaseline), dominantBaselineHanging) {
				const hangingAscentRatio = 0.8
				parentAscent, _, _ := e.baselineFontMetrics(boxNode.style)
				childAscent, _, _ := e.baselineFontMetrics(style)

				return it.VerticalAlignShift + e.baselineShiftValue(style) +
					hangingAscentRatio*(parentAscent-childAscent)
			}
		}
	}

	// baseline-shift applies to inline-level boxes and does not move direct
	// text of a block container.
	if boxNode != nil && boxNode.style == style {
		return e.verticalAlignShiftBase(style)
	}

	return e.effectiveVerticalAlignShift(style)
}

// effectiveVerticalAlignShift maps vertical-align keywords and lengths to a
// pt shift where positive raises. Handles sub/super and % of line-height
// in addition to plain <length> stored in VerticalAlignShift.
func (e *engine) effectiveVerticalAlignShift(style *ResolvedStyle) float64 {
	if style == nil {
		return 0
	}

	return e.verticalAlignShiftBase(style) + e.baselineShiftValue(style)
}

// baselineShiftValue maps the baseline-shift property of an inline box to a pt
// shift where positive raises: sub and super use the vertical-align ratios, a
// percentage is of the line height, and a length is taken as written.
func (e *engine) baselineShiftValue(style *ResolvedStyle) float64 {
	// CSS Inline 3: baseline-shift applies to inline-level boxes, not block containers.
	switch style.Display {
	case displayBlock, displayFlex, displayGrid, displayTable, displayListItem, displayFlowRoot:
		return 0
	}

	text := strings.ToLower(strings.TrimSpace(style.declared().BaselineShift))

	switch text {
	case "", baselineName:
		return 0
	case verticalAlignSub:
		return style.FontSize * -verticalAlignSubRatio
	case verticalAlignSuper:
		return style.FontSize * verticalAlignSuperRatio
	}

	if strings.HasSuffix(text, "%") {
		if percent, ok := parsePercent(text); ok {
			return e.lineHeightOf(style) * percent / oneHundred
		}

		return 0
	}

	if length, ok := plainLength(text, style.FontSize, 0); ok {
		return length
	}

	return 0
}

// verticalAlignShiftBase is the shift from vertical-align and
// alignment-baseline alone.
func (e *engine) verticalAlignShiftBase(style *ResolvedStyle) float64 {

	it := style.inlineText()
	va := it.VerticalAlign
	if va == "" || va == baselineName {
		if it.AlignmentBaseline == "" && it.DominantBaseline == "" {
			return it.VerticalAlignShift
		}

		return it.VerticalAlignShift + e.alignmentBaselineShift(style)
	}

	trimmed := strings.TrimSpace(va)
	switch strings.ToLower(trimmed) {
	case verticalAlignSub:
		return style.FontSize * -verticalAlignSubRatio
	case verticalAlignSuper:
		return style.FontSize * verticalAlignSuperRatio
	}
	// If VerticalAlign looks like a percent (e.g. "50%"), compute against
	// line-height per CSS spec.
	if strings.HasSuffix(trimmed, "%") {
		if percent, ok := parsePercent(trimmed); ok {
			lineH := e.lineHeightOf(style)

			return lineH * percent / oneHundred
		}
	}

	return it.VerticalAlignShift + e.alignmentBaselineShift(style)
}

// Baseline selector spellings and fallbacks shared by the metric shift
// table below. Alphabetic, ideographic, and middle reuse the existing
// initial-letter and vertical-align constants (same CSS keywords).
const (
	baselineAuto                 = "auto"
	baselineName                 = "baseline"
	baselineCentral              = "central"
	baselineMath                 = "mathematical"
	baselineBeforeEdge           = "text-before-edge"
	baselineBeforeEdgeAlt        = "before-edge"
	baselineAfterEdge            = "text-after-edge"
	baselineAfterEdgeAlt         = "after-edge"
	baselineHalfDivisor          = 2
	baselineFallbackFontSize     = 12
	baselineXHeightFallbackRatio = 0.5
)

// baselineFontMetrics returns the ascent, descent, and x-height behind style
// in style points, with print fallbacks when the face or its metrics are
// missing. Ascent sits above alphabetic, descent below it.
func (e *engine) baselineFontMetrics(style *ResolvedStyle) (float64, float64, float64) {
	size := style.FontSize
	if size <= 0 {
		size = baselineFallbackFontSize
	}

	face := e.faceFor(style)
	if face == nil || face.UnitsPerEm() <= 0 {
		return size * fallbackAscentRatio, size * fallbackDescentRatio, size * baselineXHeightFallbackRatio
	}

	upem := float64(face.UnitsPerEm())
	ascent := float64(face.Ascent()) / upem * size

	if ascent < 0 {
		ascent = 0
	}

	descent := float64(-face.Descent()) / upem * size

	if descent < 0 {
		descent = 0
	}

	xHeight := float64(face.XHeight()) / upem * size

	if xHeight <= 0 {
		xHeight = size * baselineXHeightFallbackRatio
	}

	return ascent, descent, xHeight
}

// baselineShiftFromMetrics maps one baseline selector to a pt shift where
// positive raises above alphabetic. Alphabetic is the zero reference.
// Hanging keeps the fixed Chrome-measured ratio because faces expose no
// hanging metric. Ideographic sits one descent below alphabetic, central
// halves the em box, middle and mathematical halve the x-height, and the
// before/after edges sit at ascent/descent. Selectors outside the table pin
// to alphabetic (0). Reference: Chrome 143.0.7499.40.
func (e *engine) baselineShiftFromMetrics(style *ResolvedStyle, selector string) float64 {
	switch selector {
	case "", baselineAuto, initialLetterAlignAlpha, baselineName:
		return 0
	case dominantBaselineHanging:
		return style.FontSize * dominantBaselineHangingRatio
	}

	ascent, descent, xHeight := e.baselineFontMetrics(style)

	switch selector {
	case initialLetterAlignIdeo:
		return -descent
	case baselineCentral:
		return (ascent - descent) / baselineHalfDivisor
	case cssVerticalAlignMiddle, baselineMath:
		return xHeight / baselineHalfDivisor
	case baselineBeforeEdge, baselineBeforeEdgeAlt:
		return ascent
	case baselineAfterEdge, baselineAfterEdgeAlt:
		return -descent
	default:
		return 0
	}
}

// dominantBaselineHangingRatio is the hanging-baseline rise above alphabetic
// as a fraction of font size. Chrome 143.0.7499.40 aligns a 16px hanging run
// about 5px above alphabetic (5/16 = 0.3125); the engine has no font baseline
// tables, so this fixed ratio stands in for the face hanging metric.
const dominantBaselineHangingRatio = 0.3125

// alignmentBaselineShift maps alignment-baseline the same way. auto and
// baseline defer to the dominant baseline; any other selector wins over it.
// Like the dominant shift it applies only when vertical-align is the
// baseline default. Reference: Chrome 143.0.7499.40.
func (e *engine) alignmentBaselineShift(style *ResolvedStyle) float64 {
	if style == nil {
		return 0
	}

	it := style.inlineText()
	va := it.VerticalAlign
	if va != "" && va != baselineName {
		switch strings.ToLower(strings.TrimSpace(va)) {
		case baselineName, "":
			// Baseline default: the alignment baseline applies.
		default:
			return 0
		}
	}

	ab := it.AlignmentBaseline
	if ab == "" || ab == baselineAuto || ab == baselineName {
		db := it.DominantBaseline
		if db == "" || db == baselineAuto {
			return 0
		}

		return e.baselineShiftFromMetrics(style, strings.ToLower(strings.TrimSpace(db)))
	}

	switch selector := strings.ToLower(strings.TrimSpace(ab)); selector {
	case "", "auto", baselineName:
		return e.baselineShiftFromMetrics(style, strings.ToLower(strings.TrimSpace(it.DominantBaseline)))
	default:
		return e.baselineShiftFromMetrics(style, selector)
	}
}

func parsePercent(value string) (float64, bool) {
	trimmed := strings.TrimSpace(value)
	if !strings.HasSuffix(trimmed, "%") {
		return 0, false
	}

	num := strings.TrimSpace(strings.TrimSuffix(trimmed, "%"))
	parsed, err := strconv.ParseFloat(num, 64)

	if err != nil {
		return 0, false
	}

	return parsed, true
}
