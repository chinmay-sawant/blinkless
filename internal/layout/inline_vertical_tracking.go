package layout

// text-justify: inter-character along vertical columns (CSS Text 3). The
// spacing goes between characters, so none is owed after the last one.

// trackColumn spreads free between the characters of col, under the same
// limits as horizontal inter-character justification.
func (e *engine) trackColumn(col *verticalColumn, free float64) {
	_, total := countLineSpacingRunes(col.items)
	if total < two {
		return
	}

	track, ok := capInterCharGap(free, total-1, e.justifyMaxGap(col.items))
	if !ok {
		return
	}

	col.track = track
	col.length += track * float64(total-1)
}

// trackRun widens a run by the column's tracking and returns the style that
// paints it with that spacing.
func (e *engine) trackRun(run *columnRun, style *ResolvedStyle, track float64) *ResolvedStyle {
	if track <= 0 {
		return style
	}

	run.w += track * float64(countSpacingRunes(run.text))

	cloned := *style
	delta := track
	if e.scale > 0 {
		delta /= e.scale
	}

	cloned.editInlineText().LetterSpacing += delta

	return &cloned
}
