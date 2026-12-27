package layout

import (
	"strings"
	"unicode/utf8"
)

// text-spacing-trim: normal (and trim-all) also trim between two adjacent
// fullwidth punctuation marks: a closing bracket or stop followed by
// another bracket or stop keeps only half its advance, and an opening
// bracket followed by another opening bracket does too. Each mark that
// loses half an em is split into an item of its own whose letter-spacing is
// minus half the font size. Layout measurement, line breaking and every
// paint backend already honour letter-spacing, so no backend needs to know
// about the trim.

func textSpacingTrimAdjacent(trim string) bool {
	return trim == contentNormal || trim == trimAllKeyword
}

func isFullwidthStop(r rune) bool {
	switch r {
	case '、', '。', '，', '．', '､', '｡':
		return true
	default:
		return false
	}
}

// trimsBeforeNext reports whether prev loses half its advance because next
// follows it.
func trimsBeforeNext(prev, next rune) bool {
	switch {
	case isFullwidthOpenPunct(prev):
		return isFullwidthOpenPunct(next)
	case isFullwidthClosePunct(prev) || isFullwidthStop(prev):
		return isFullwidthOpenPunct(next) || isFullwidthClosePunct(next) || isFullwidthStop(next)
	default:
		return false
	}
}

// splitTextSpacingTrim rewrites the text items appended since start so every
// adjacent-pair trim becomes its own negative letter-spaced item.
func (e *engine) splitTextSpacingTrim(out *[]inlineItem, start int) {
	if start >= len(*out) {
		return
	}

	// Copy the items only once one of them splits; most text never does.
	var rebuilt []inlineItem

	changed := false

	for idx := start; idx < len(*out); idx++ {
		pieces, split := e.trimPieces((*out)[idx])

		switch {
		case split:
			if !changed {
				changed = true
				rebuilt = append(rebuilt, (*out)[start:idx]...)
			}

			rebuilt = append(rebuilt, pieces...)
		case changed:
			rebuilt = append(rebuilt, (*out)[idx])
		}
	}

	if changed {
		*out = append((*out)[:start], rebuilt...)
	}
}

func (e *engine) trimPieces(item inlineItem) ([]inlineItem, bool) {
	if item.style == nil || item.img || item.svgBox != nil || item.blockBox != nil || item.noSplit ||
		item.rubyAnnot || item.text == "" || !textSpacingTrimAdjacent(item.style.inlineText().TextSpacingTrim) {
		return nil, false
	}

	// Only full-width punctuation trims, so ASCII text needs no rune slice.
	if !strings.ContainsFunc(item.text, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return nil, false
	}

	runes := []rune(item.text)
	if len(runes) < 2 {
		return nil, false
	}

	var pieces []inlineItem

	begin := 0

	emit := func(text string, style *ResolvedStyle) {
		piece := item
		built := e.textItem(text, style)
		piece.text, piece.w, piece.style = built.text, built.w, style
		pieces = append(pieces, piece)
	}

	for idx := 0; idx+1 < len(runes); idx++ {
		if !trimsBeforeNext(runes[idx], runes[idx+1]) {
			continue
		}

		if idx > begin {
			emit(string(runes[begin:idx]), item.style)
		}

		trimmed := *item.style
		trimmed.editInlineText().LetterSpacing -= item.style.FontSize * textSpacingTrimRatio
		emit(string(runes[idx]), &trimmed)

		begin = idx + 1
	}

	if len(pieces) == 0 {
		return nil, false
	}

	if begin < len(runes) {
		emit(string(runes[begin:]), item.style)
	}

	return pieces, true
}
