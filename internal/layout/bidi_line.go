package layout

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"
)

// Directional marks that pin the paragraph direction of one line.
const (
	bidiMarkLTR = '\u200e'
	bidiMarkRTL = '\u200f'
)

// bidiUnit is one piece of a line with its resolved embedding level.
type bidiUnit struct {
	item  inlineItem
	level int
	// group holds the units an isolate placeholder stands for.
	group []bidiUnit
}

func isOverrideBidi(mode string) bool {
	return mode == unicodeBidiOverride || mode == unicodeBidiIsolateOverride
}

// reorderBidiLine returns one line's items in visual order (UAX #9 rule L2),
// so a paragraph breaks in logical order and each line reorders on its own.
// Lines without right-to-left letters, and vertical text, are returned as is.
func (e *engine) reorderBidiLine(line []inlineItem, blockStyle *ResolvedStyle) []inlineItem {
	rtl := blockStyle != nil && blockStyle.positioning().Direction == cssDirectionRTL
	if !slices.ContainsFunc(line, hasRTLLetter) && !(rtl && hasIsolate(line)) ||
		blockStyle != nil && isVerticalWritingMode(blockStyle.positioning().WritingMode) {
		return line
	}

	mark := bidiMarkLTR

	switch {
	case blockStyle != nil && blockStyle.inlineText().UnicodeBidi == unicodeBidiPlaintext:
		rtl, mark = firstStrongRTL(line), 0
	case rtl:
		mark = bidiMarkRTL
	}

	units := foldIsolates(e.splitBidiUnits(line))
	if !resolveBidiLevels(units, mark, rtl) {
		return line
	}

	reorderBidiUnits(units)

	return joinBidiUnits(unfoldIsolates(units))
}

func hasRTLLetter(item inlineItem) bool {
	return item.bidiForced || !item.bidiScoped && strings.ContainsFunc(item.text, isStrongRTLLetter)
}

func firstStrongRTL(line []inlineItem) bool {
	for i := range line {
		for _, r := range line[i].text {
			if isStrongRTLLetter(r) {
				return true
			}

			if unicode.IsLetter(r) {
				return false
			}
		}
	}

	return false
}

// splitBidiUnits separates the punctuation and spaces around each word, which
// can resolve to a different direction than the word itself.
func (e *engine) splitBidiUnits(line []inlineItem) []bidiUnit {
	units := make([]bidiUnit, 0, len(line))

	for i := range line {
		item := line[i]
		parts := bidiParts(&item)

		if len(parts) < 2 {
			units = append(units, bidiUnit{item: item})

			continue
		}

		for n, text := range parts {
			piece := item
			piece.text = text
			piece.w = e.inlineTextWidth(text, item.style, item.chrome)

			if n > 0 {
				piece.marginL, piece.marks = 0, nil
			}

			if n < len(parts)-1 {
				piece.marginR = 0
			}

			units = append(units, bidiUnit{item: piece})
		}
	}

	return units
}

// bidiParts cuts a text item into leading space, leading punctuation, word,
// trailing punctuation and trailing space. Items that paint a box stay whole.
func bidiParts(item *inlineItem) []string {
	if staysWhole(item) {
		return nil
	}

	body := strings.TrimRight(item.text, " \t")
	text := body
	// Forced text is reversed here, which moves its spaces on its own.
	if !item.bidiForced {
		text = strings.TrimLeft(body, " \t")
	}

	core := strings.TrimLeftFunc(text, unicode.IsPunct)
	word := strings.TrimRightFunc(core, unicode.IsPunct)
	parts := []string{
		body[:len(body)-len(text)], text[:len(text)-len(core)], word, core[len(word):], item.text[len(body):],
	}

	return slices.DeleteFunc(parts, func(part string) bool { return part == "" })
}

// staysWhole reports items that are not plain text runs.
func staysWhole(item *inlineItem) bool {
	switch {
	case item.img, item.forceBreak, item.chrome, item.rubyAnnot, item.combine, item.bidiScoped && !item.bidiForced:
		return true
	default:
		return item.blockBox != nil || item.style == nil || item.ruby != nil
	}
}

// resolveBidiLevels sets each unit's level from the direction of its first
// character. It reports false when the line cannot be analyzed.
func resolveBidiLevels(units []bidiUnit, mark rune, rtl bool) bool {
	var text strings.Builder

	if mark != 0 {
		text.WriteRune(mark)
	}

	starts := make([]int, len(units))
	count := utf8.RuneCountInString(text.String())

	for i := range units {
		piece := units[i].item.text
		// Only a left-to-right override has placed text before this point.
		if units[i].item.visualRTL {
			piece = strings.Repeat("a", utf8.RuneCountInString(piece))
		}

		if units[i].item.bidiForced {
			// An override makes every character strong right-to-left.
			piece = strings.Repeat("\u05d0", utf8.RuneCountInString(piece))
		}

		if piece == "" {
			piece = string(unicode.ReplacementChar)
		}

		starts[i] = count
		count += utf8.RuneCountInString(piece)

		text.WriteString(piece)
	}

	rightToLeft, ok := bidiDirections(text.String(), count)
	if !ok {
		return false
	}

	afterRTL := rtl

	for i := range units {
		units[i].level = bidiLevel(units[i].item.text, rightToLeft[starts[i]], rtl, afterRTL)
		if units[i].item.bidiForced {
			units[i].level = 1
		}

		afterRTL = units[i].level%2 == 1 || afterRTL && units[i].level == 2
	}

	return true
}

// bidiDirections reports, per rune of text, whether it runs right to left.
func bidiDirections(text string, count int) ([]bool, bool) {
	var para bidi.Paragraph
	if _, err := para.SetString(text); err != nil {
		return nil, false
	}

	order, err := para.Order()
	if err != nil {
		return nil, false
	}

	out := make([]bool, count)

	for i := range order.NumRuns() {
		run := order.Run(i)
		start, end := run.Pos()

		for pos := start; pos <= end && pos < count; pos++ {
			out[pos] = run.Direction() == bidi.RightToLeft
		}
	}

	return out, true
}

// bidiLevel maps a direction to an embedding level. The library reports only
// the direction, so numbers inside right-to-left text are raised to level 2
// here to stay with their neighbors.
func bidiLevel(text string, rightToLeft, rtlBase, afterRTL bool) int {
	switch {
	case rightToLeft:
		return 1
	case rtlBase || afterRTL && isNumberOnly(text):
		return 2
	default:
		return 0
	}
}

func isNumberOnly(text string) bool {
	return strings.ContainsFunc(text, unicode.IsDigit) && !strings.ContainsFunc(text, unicode.IsLetter)
}

// reorderBidiUnits applies UAX #9 rule L2: from the highest level down,
// reverse every run at that level or above.
func reorderBidiUnits(units []bidiUnit) {
	for level := 2; level >= 1; level-- {
		for start := 0; start < len(units); start++ {
			end := start
			for end < len(units) && units[end].level >= level {
				end++
			}

			if end > start {
				slices.Reverse(units[start:end])
				start = end
			}
		}
	}
}

// joinBidiUnits turns units back into items. A space goes onto the word now to
// its left, which keeps justification gaps after words.
func joinBidiUnits(units []bidiUnit) []inlineItem {
	out := make([]inlineItem, 0, len(units))

	for i := range units {
		item := units[i].item
		if units[i].level%2 == 1 {
			item.visualRTL = true
			mirrorRTLPiece(&item)
		}

		if last := len(out) - 1; last >= 0 && isSpacePiece(&item) && out[last].text != "" && !out[last].img && !paintsBox(&out[last]) {
			out[last].text += item.text
			out[last].w += item.w
			out[last].marginR += item.marginL + item.marginR

			continue
		}

		out = append(out, item)
	}

	return out
}

// mirroredSymbols are the mirrored characters that are not paired brackets.
var mirroredSymbols = strings.NewReplacer("<", ">", ">", "<", "\u00ab", "\u00bb", "\u00bb", "\u00ab",
	"\u2039", "\u203a", "\u203a", "\u2039", "\u2264", "\u2265", "\u2265", "\u2264")

// mirrorRTLPiece puts a right-to-left piece into display order and mirrors its
// brackets (UAX #9 rule L4). Text with Hebrew or Arabic letters is left to the
// shaper, which does both. Latin letters and digits only turn under an override.
func mirrorRTLPiece(item *inlineItem) {
	if item.chrome && !item.bidiForced {
		// A boxed item stays whole, so its space moves to the other side here.
		body := strings.TrimRight(item.text, " \t")
		item.text = item.text[len(body):] + body
	}

	if item.img || item.bidiScoped && !item.bidiForced || strings.ContainsFunc(item.text, isStrongRTLLetter) {
		return
	}

	if !item.bidiForced && strings.ContainsFunc(item.text, isLetterOrDigit) {
		return
	}

	item.text = mirroredSymbols.Replace(bidi.ReverseString(item.text))
}

func isLetterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// paintsBox reports an inline item with a visible box, which must not swallow a
// neighboring space.
func paintsBox(item *inlineItem) bool {
	if !item.chrome || item.style == nil {
		return false
	}

	borders := item.style.borders()

	return item.style.PaddingLeft+item.style.PaddingRight+borders.BorderLeft.Width+borders.BorderRight.Width > 0 ||
		item.style.BGColor[3] > 0 || item.style.background().BackgroundImage != ""
}

func isSpacePiece(item *inlineItem) bool {
	return item.text != "" && item.marks == nil && strings.Trim(item.text, " \t") == ""
}
