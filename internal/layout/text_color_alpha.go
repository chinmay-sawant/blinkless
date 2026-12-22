package layout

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

// withColorAlpha applies the element's color alpha to a text op.
func (op Op) withColorAlpha(style *ResolvedStyle) Op {
	return op.withTextAlpha(1 - style.inlineText().ColorClear)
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

// bindPaint prepares an op for emission: a decoration line takes the alpha of
// its color.
func (e *engine) bindPaint(op *Op) {
	op.bindEmptyExtra()

	if op.Kind == OpLine && e.lineClear > 0 {
		*op = op.withTextAlpha(1 - e.lineClear)
	}
}

// decorationPaint returns the color of a run's decoration lines and sets their
// alpha until restore is called. An explicit text-decoration-color is opaque.
func (e *engine) decorationPaint(style *ResolvedStyle, runColor [3]float64) ([3]float64, func()) {
	prev := e.lineClear
	restore := func() { e.lineClear = prev }
	inline := style.inlineText()

	if inline.TextDecorationColorSet {
		e.lineClear = 0

		return inline.TextDecorationColor, restore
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
