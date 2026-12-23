package layout

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/bidi"
)

// rtlSpan matches Hebrew or Arabic text up to the next left-to-right letter or
// digit, which is what a text shaper turns around as one run.
var rtlSpan = regexp.MustCompile(`[\p{Hebrew}\p{Arabic}]\p{Mn}*(?:[^\p{L}\p{N}]*[\p{Hebrew}\p{Arabic}]\p{Mn}*)*`)

// forceLTRItems handles a left-to-right override. The shaper always turns
// Hebrew and Arabic around, so the text is handed over already turned and comes
// out in logical order. Vertical text is shaped glyph by glyph and needs none.
func (e *engine) forceLTRItems(sty *ResolvedStyle, items []inlineItem) {
	if isVerticalWritingMode(sty.positioning().WritingMode) {
		return
	}

	for i := range items {
		item := &items[i]
		if item.bidiScoped || item.img || !strings.ContainsFunc(item.text, isStrongRTLLetter) {
			continue
		}

		item.text = rtlSpan.ReplaceAllStringFunc(item.text, reverseClusters)
		item.visualRTL = true
		item.w = e.inlineTextWidth(item.text, item.style, item.chrome)
	}
}

// reverseClusters reverses text, keeping marks after their base and mirroring
// brackets, which the shaper mirrors back.
func reverseClusters(text string) string {
	var clusters []string

	for _, r := range text {
		if last := len(clusters) - 1; last >= 0 && unicode.Is(unicode.Mn, r) {
			clusters[last] += string(r)

			continue
		}

		clusters = append(clusters, mirroredSymbols.Replace(bidi.ReverseString(string(r))))
	}

	slices.Reverse(clusters)

	return strings.Join(clusters, "")
}
