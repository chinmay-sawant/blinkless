package layout

import (
	"slices"
	"strings"
)

// text-align along vertical columns, and the reordering that lets Hebrew,
// Arabic and bidi-override text use the column path.

// reorderColumnLine returns one broken column in display order, top to bottom:
// an rtl override mirrors the items, other text reorders as a horizontal line
// does (strut is the horizontal copy of the block style).
func (e *engine) reorderColumnLine(line []inlineItem, strut *ResolvedStyle) []inlineItem {
	overridden := func(item inlineItem) bool {
		return item.style != nil && item.style.positioning().Direction == cssDirectionRTL &&
			isOverrideBidi(item.style.inlineText().UnicodeBidi)
	}

	if slices.ContainsFunc(line, overridden) {
		reverseInlineRange(line, 0)

		return line
	}

	return e.reorderBidiLine(line, strut)
}

// columnJustifies reports a block whose columns may stretch their word gaps,
// so their words must stay separate items.
func columnJustifies(block *ResolvedStyle) bool {
	return block.TextAlign == cssTextAlignJustify || block.inlineText().TextAlignLast == cssTextAlignJustify
}

// columnAlign is the alignment of one column: text-align-last, when set, wins
// on the last column of the block or before a forced break.
func columnAlign(block *ResolvedStyle, last bool) string {
	if lastAlign := block.inlineText().TextAlignLast; last && lastAlign != "" && lastAlign != "auto" {
		return lastAlign
	}

	if last && block.TextAlign == cssTextAlignJustify {
		return ""
	}

	return block.TextAlign
}

// columnGapAfter reports a word gap between items i and i+1. A mirrored line
// carries its separator at the front of the following word.
func columnGapAfter(line []inlineItem, i int) bool {
	return i+1 < len(line) &&
		(isJustifyGapAfter(line[i]) ||
			strings.HasPrefix(line[i+1].text, " ") && strings.TrimSpace(line[i+1].text) != "")
}

// justifyColumn stretches the word gaps of col to fill free, under the same
// limits as horizontal justification.
func (e *engine) justifyColumn(col *verticalColumn, block *ResolvedStyle, free float64) {
	mode := textJustifyMode(block)
	if free <= 0 || mode == textJustifyNone || mode == textJustifyInterCharacter {
		return
	}

	gaps := 0

	for i := range col.items {
		if columnGapAfter(col.items, i) {
			gaps++
		}
	}

	if gaps == 0 {
		return
	}

	gap, maxGap := free/float64(gaps), e.justifyMaxGap(col.items)
	if gap > maxGap*two {
		return
	}

	col.gap = min(gap, maxGap)
	col.length += col.gap * float64(gaps)
}

// alignColumn places the text of a column in a box that is boxLength long:
// justified, centered or at the line-right end as text-align says. Under
// direction: rtl the line-right end is also the default.
func (e *engine) alignColumn(col *verticalColumn, block *ResolvedStyle, boxLength float64) {
	textAlign := columnAlign(block, col.last)
	rtl := block.positioning().Direction == cssDirectionRTL
	atEnd := textAlign == floatRight || rtl && textAlign != floatLeft && textAlign != fxCenter
	free := min(col.start+col.room, boxLength) - col.start - col.length

	if textAlign == cssTextAlignJustify {
		e.justifyColumn(col, block, free)
		free = min(col.start+col.room, boxLength) - col.start - col.length
	}

	switch {
	case free <= 0:
	case textAlign == fxCenter:
		col.start += free / two
	case atEnd:
		col.start += free
	}
}
