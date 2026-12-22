package layout

import "strings"

// The alpha of the color property on text. ResolvedStyle.Color holds only the
// channels, so the alpha travels beside it as ColorClear.

// applyTextColor applies one color declaration.
func applyTextColor(style *ResolvedStyle, value string, parent *ResolvedStyle, hasParent bool) {
	if value == inheritKeyword || isCurrentColor(value) {
		if hasParent && parent != nil {
			style.Color = parent.Color
			setColorClear(style, parent.inlineText().ColorClear)
		}

		return
	}

	if color, alpha, ok := parseUsedColorAlpha(value, style.Color); ok {
		style.Color = color
		setColorClear(style, 1-min(max(alpha, 0), 1))
	}
}

// setColorClear writes only on change, so most elements keep the shared group.
func setColorClear(style *ResolvedStyle, transparency float64) {
	if style.inlineText().ColorClear != transparency {
		style.editInlineText().ColorClear = transparency
	}
}

// withColorAlpha paints a text op: its color's alpha, or the color and alpha
// of -webkit-text-fill-color when that is set. An outline that follows
// currentcolor keeps the color.
func (op Op) withColorAlpha(style *ResolvedStyle) Op {
	inline := style.inlineText()
	alpha := 1 - inline.ColorClear

	if !inline.TextFillSet {
		return op.withTextAlpha(alpha).withOutlineAlpha(style, alpha)
	}

	op.R, op.G, op.B = inline.TextFillColor[0], inline.TextFillColor[1], inline.TextFillColor[2]

	return op.withTextAlpha(1-inline.TextFillClear).withOutlineAlpha(style, alpha)
}

const webkitTextFillColorProp = "-webkit-text-fill-color"

// applyTextFillColorProp applies -webkit-text-fill-color. currentcolor and
// initial hand the glyphs back to color.
func applyTextFillColorProp(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, parent *ResolvedStyle, hasParent bool,
) bool {
	if prop != webkitTextFillColorProp {
		return false
	}

	switch keyword := strings.ToLower(strings.TrimSpace(value)); {
	case keyword == inheritKeyword || keyword == "unset" || keyword == "revert":
		if hasParent && parent != nil {
			copyTextFillColor(style, parent)
		}
	case keyword == "initial" || isCurrentColor(keyword):
		if style.inlineText().TextFillSet {
			style.editInlineText().TextFillSet = false
		}
	default:
		if color, alpha, ok := parseUsedColorAlpha(value, style.Color); ok {
			inline := style.editInlineText()
			inline.TextFillColor, inline.TextFillSet = color, true
			inline.TextFillClear = 1 - min(max(alpha, 0), 1)
		}
	}

	return true
}

// copyTextFillColor writes only on change, so most elements keep the shared
// group.
func copyTextFillColor(dst, src *ResolvedStyle) {
	from, to := src.inlineText(), dst.inlineText()
	if from.TextFillSet == to.TextFillSet && from.TextFillColor == to.TextFillColor &&
		from.TextFillClear == to.TextFillClear {
		return
	}

	inline := dst.editInlineText()
	inline.TextFillColor, inline.TextFillClear, inline.TextFillSet = from.TextFillColor, from.TextFillClear, from.TextFillSet
}

// withOutlineAlpha gives an outline that follows currentcolor the color's
// alpha.
func (op Op) withOutlineAlpha(style *ResolvedStyle, alpha float64) Op {
	inline := style.inlineText()
	if alpha >= 1 || inline.TextStrokeWidth <= 0 || inline.TextStrokeColorSet {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextStrokeAlpha = textAlphaValue(alpha)
	op.opExtra = extra

	return op
}

// TextFlatAlpha returns the alpha of the run color painted under a TextFill,
// 1 when opaque. The op's own Alpha does not include it, so a transparent
// color leaves the gradient or image visible.
func (op Op) TextFlatAlpha() float64 {
	if op.opExtra == nil || op.opExtra.TextFlatAlpha <= 0 {
		return 1
	}

	return op.opExtra.TextFlatAlpha
}

// setDecorationColor applies text-decoration-color. currentcolor stays unset
// so the line follows color and its alpha.
func setDecorationColor(style *ResolvedStyle, value string) {
	if isCurrentColor(value) {
		if style.inlineText().TextDecorationColorSet {
			style.editInlineText().TextDecorationColorSet = false
		}

		return
	}

	if color, alpha, ok := parseUsedColorAlpha(value, style.Color); ok {
		inline := style.editInlineText()
		inline.TextDecorationColor, inline.TextDecorationColorSet = color, true
		inline.TextDecorationColorClear = 1 - min(max(alpha, 0), 1)
	}
}

// bindPaint prepares an op for emission: a decoration line takes the alpha of
// its color.
func (e *engine) bindPaint(op *Op) {
	op.bindEmptyExtra()

	if op.Kind == OpLine && e.lineClear > 0 {
		*op = op.withTextAlpha(1 - e.lineClear)
	}
}

// decorationPaint returns the color of a run's decoration lines and sets their
// alpha until restore is called.
func (e *engine) decorationPaint(style *ResolvedStyle, runColor [3]float64) ([3]float64, func()) {
	prev := e.lineClear
	restore := func() { e.lineClear = prev }
	inline := style.inlineText()

	if inline.TextDecorationColorSet {
		e.lineClear = inline.TextDecorationColorClear

		return inline.TextDecorationColor, restore
	}

	// With no color of its own a line takes the glyph fill, as Chrome does.
	if inline.TextFillSet {
		e.lineClear = inline.TextFillClear

		return inline.TextFillColor, restore
	}

	e.lineClear = inline.ColorClear

	return runColor, restore
}

// underlineStrokeWidth returns a light print-friendly underline thickness.
// ~5% em, clamped so small ref text stays visible without dense double-rules.
func underlineStrokeWidth(em float64) float64 {
	uWidth := em * underlineWidthRatio
	if uWidth < underlineMinWidth {
		uWidth = underlineMinWidth
	}

	if uWidth > underlineMaxWidth {
		uWidth = underlineMaxWidth
	}

	return uWidth
}
