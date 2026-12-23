package layout

// physicalAlign maps the logical text-align keywords onto left and right for
// the direction of style. Start and end stay logical in the cascade, so an
// inherited value follows the inheriting box's own direction (CSS Text 3).
// Other values are returned unchanged.
func physicalAlign(style *ResolvedStyle, align string) string {
	if align != fxStart && align != fxEnd {
		return align
	}

	rtl := style != nil && style.positioning().Direction == cssDirectionRTL
	if (align == fxEnd) != rtl {
		return floatRight
	}

	return floatLeft
}

// rtlLastLineShift moves the unjustified last line of a right-to-left
// justified block to its start edge, the right one.
func rtlLastLineShift(align string, free float64, lastLine bool, line []inlineItem, block *ResolvedStyle) float64 {
	if align != cssTextAlignJustify || block == nil || block.positioning().Direction != cssDirectionRTL ||
		justifyLineEligible(lastLine, line, block) {
		return 0
	}

	return max(free, 0)
}
