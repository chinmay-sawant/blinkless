// Break opportunities inside and between CJK runs (UAX 14 lite). Chinese,
// Japanese and Korean text breaks between characters, so a space-delimited
// item is split at the last opportunity that fits, and kinsoku rules keep
// punctuation off a line start or end. The classes follow Chrome 143. Pairs
// with no CJK rune keep the Latin rules.
package layout

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// noStartPunct never starts a line: closing and terminal marks.
	noStartPunct = "，。、．！？：；）］｝」』〉》】〕’”｡｣､‰％…‥°′℃,.!?:;)]}%›»"
	// noStartMarks are the nonstarters line-break:loose also forbids.
	noStartMarks = "〜゠–‐・･ﾞﾟ"
	// noStartIteration may start a line only under line-break:loose.
	noStartIteration = "々〻ゝゞヽヾ"
	// noStartStrict may start a line unless line-break:strict (or keep-all).
	noStartStrict = "ぁぃぅぇぉっゃゅょゎゕゖァィゥェォッャュョヮヵヶㇰㇱㇲㇳㇴㇵㇶㇷㇸㇹㇺㇻㇼㇽㇾㇿー"
	// noEndRunes never end a line: opening marks and prefixes.
	noEndRunes = "（［｛「『〈《【〔‘“｢([{‹«"
	// cjkNoEndRunes are prefixes that hold on to a following CJK rune.
	cjkNoEndRunes = "￥＄£¥$€+\\|"
)

// isCJKRune reports ideographs, kana, Hangul and the East Asian punctuation
// and fullwidth forms: the runes with a break opportunity on each side.
func isCJKRune(r rune) bool {
	return r >= 0x2e80 && r <= 0x9fff || r >= 0xac00 && r <= 0xd7a3 ||
		r >= 0xf900 && r <= 0xfaff || r >= 0xfe30 && r <= 0xfe4f ||
		r >= 0xff00 && r <= 0xffef || r >= 0x20000 && r <= 0x3ffff
}

// hasCJKBreakRune reports a string holding at least one CJK rune.
func hasCJKBreakRune(s string) bool {
	return strings.IndexFunc(s, isCJKRune) >= 0
}

// lineBreakForbidsBefore reports that r may not start a line under the
// line-break value mode.
func lineBreakForbidsBefore(mode string, r rune) bool {
	switch {
	case strings.ContainsRune(noStartPunct, r), strings.ContainsRune(noStartMarks, r):
		return true
	case strings.ContainsRune(noStartIteration, r):
		return mode != "loose"
	default:
		return mode == containValueStrict && strings.ContainsRune(noStartStrict, r)
	}
}

// isLineBreakOpenPunct reports that a break must not land right after r.
func isLineBreakOpenPunct(r rune) bool {
	return strings.ContainsRune(noEndRunes, r)
}

func lineBreakMode(style *ResolvedStyle) string {
	return strings.ToLower(strings.TrimSpace(style.inlineText().LineBreak))
}

// cjkPairRule classifies the boundary between prev and next. ruled is false
// when neither side is CJK, so the Latin rules apply; otherwise ok reports a
// break opportunity.
func cjkPairRule(style *ResolvedStyle, prev, next rune) (ok, ruled bool) {
	if style == nil || !isCJKRune(prev) && !isCJKRune(next) {
		return false, false
	}

	if prev == ' ' || prev == '\u3000' {
		return next != ' ' && next != '\u3000', true
	}

	mode := lineBreakMode(style)

	switch {
	case next == ' ' || next == '\u3000', prev == '"' || prev == '\'' || next == '"' || next == '\'':
		return false, true
	case isLineBreakOpenPunct(prev), strings.ContainsRune(cjkNoEndRunes, prev):
		return false, true
	case lineBreakForbidsBefore(mode, next), next == '-' || next == '/':
		return false, true
	case style.inlineText().WordBreak == "keep-all":
		// keep-all holds letters and digits together; punctuation still breaks.
		return !isWordRune(prev) || !isWordRune(next), true
	default:
		return true, true
	}
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

// cjkBreakOpportunity reports whether a line may break between the adjacent
// runes prev and next. break-all adds every other pair that kinsoku allows.
func cjkBreakOpportunity(style *ResolvedStyle, prev, next rune) bool {
	if style.inlineText().WordBreak == "break-all" {
		return !isLineBreakOpenPunct(prev) && !lineBreakForbidsBefore(lineBreakMode(style), next)
	}

	ok, ruled := cjkPairRule(style, prev, next)

	return ok && ruled || prev == ' '
}

// splitItemAt cuts item before byte offset at. The tail's width is what is
// left of the item's, so a long paragraph is not measured again per line.
func (e *engine) splitItemAt(item inlineItem, at int) []inlineItem {
	head, tail := item, item
	head.text, tail.text = item.text[:at], item.text[at:]
	head.w = e.inlineTextWidth(head.text, item.style, item.chrome)
	tail.w = item.w - head.w
	if item.chrome {
		tail.w += e.inlineChromeLeft(item.style) + e.inlineChromeRight(item.style)
	}

	head.marginR, tail.marginL = 0, 0
	parts := []inlineItem{head, tail}
	markSplitEdges(parts)

	return parts
}

// cjkSplittable reports an item whose break points come from this file.
func cjkSplittable(item *inlineItem) bool {
	return !item.img && item.blockBox == nil && !item.forceBreak && !item.noSplit && item.style != nil &&
		wordBreakOf(item.style) != breakNever && lineBreakMode(item.style) != overflowWrapAnywhere &&
		hasCJKBreakRune(item.text)
}

// splitCJKOverflow splits item at the last opportunity whose head fits room.
// A head too wide for any line is taken only when the item starts its line
// (alone), so it overflows instead of breaking kinsoku. handled is false when
// the item is left to the generic overflow split.
func (e *engine) splitCJKOverflow(item inlineItem, room, fullW float64, alone bool) (parts []inlineItem, handled bool) {
	// A trailing space hangs past the edge: split it off when the rest fits.
	trimmed := strings.TrimRight(item.text, " ")
	spaces := len(item.text) - len(trimmed)

	if spaces > 0 && trimmed != "" && item.marginL+item.w <= room+float64(spaces)*item.style.FontSize*e.scale &&
		item.marginL+e.inlineTextWidth(trimmed, item.style, item.chrome) <= room+inlineFitEpsilon {
		return e.splitItemAt(item, len(trimmed)), true
	}

	best, first, width := 0, 0, item.marginL

	var prev rune

	for at, next := range item.text {
		if at > 0 {
			width += e.measureRuneFace(prev, item.style)
		}

		ok := at > 0 && cjkBreakOpportunity(item.style, prev, next)
		prev = next

		if !ok {
			continue
		}

		if first == 0 {
			first = at
		}

		head := strings.TrimRight(item.text[:at], " ")
		if width > room*2 || item.marginL+e.inlineTextWidth(head, item.style, item.chrome) > room+inlineFitEpsilon {
			break
		}

		best = at
	}

	if best == 0 {
		if !alone {
			return nil, true
		}

		// keep-all never splits its words, so an overlong one overflows.
		if first == 0 || wordBreakOf(item.style) != breakKeepAll &&
			e.inlineTextWidth(item.text[:first], item.style, item.chrome) > fullW+inlineFitEpsilon {
			return nil, false
		}

		best = first
	}

	return e.splitItemAt(item, best), true
}

// lastCJKBreak is the byte offset of the last break point inside text, or 0.
func lastCJKBreak(style *ResolvedStyle, text string) int {
	for at := len(text); at > 0; {
		next, size := utf8.DecodeLastRuneInString(text[:at])
		at -= size

		if prev, _ := utf8.DecodeLastRuneInString(text[:at]); at > 0 && cjkBreakOpportunity(style, prev, next) {
			return at
		}
	}

	return 0
}

// cjkBoundaryForbidden reports that kinsoku or keep-all bars a line break
// between two neighbouring items.
func cjkBoundaryForbidden(prev, next *inlineItem) bool {
	if prev.img || next.img || prev.forceBreak || prev.text == "" || next.text == "" {
		return false
	}

	last, _ := utf8.DecodeLastRuneInString(prev.text)
	head, _ := utf8.DecodeRuneInString(next.text)
	ok, ruled := cjkPairRule(next.style, last, head)

	return ruled && !ok
}

// rewindCJKBreak moves the tail of line back onto stream until the line ends
// at an allowed break before the next item. It leaves line alone when there
// is no such point.
func (e *engine) rewindCJKBreak(stream *inlineStream, line []inlineItem) ([]inlineItem, bool) {
	for keep := len(line); keep > 0; keep-- {
		// The end of the whole line is already known to be forbidden.
		if keep < len(line) && !cjkBoundaryForbidden(&line[keep-1], &line[keep]) {
			stream.unread(line[keep:])

			return line[:keep], true
		}

		last := line[keep-1]
		if !cjkSplittable(&last) {
			continue
		}

		if at := lastCJKBreak(last.style, last.text); at > 0 {
			parts := e.splitItemAt(last, at)
			stream.unread(line[keep:])
			stream.unread(parts[1:])

			return append(line[:keep-1], parts[0]), true
		}
	}

	return line, false
}

// cjkMinContentWidth is the widest run of text between two break points.
func (e *engine) cjkMinContentWidth(text string, style *ResolvedStyle) float64 {
	widest, cur := 0.0, 0.0

	var prev rune

	for at, next := range text {
		if at > 0 && cjkBreakOpportunity(style, prev, next) {
			cur = 0
		}

		cur += e.measureRuneFace(next, style)
		widest = max(widest, cur)
		prev = next
	}

	return widest
}
