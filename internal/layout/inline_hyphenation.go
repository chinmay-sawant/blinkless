package layout

import (
	"strings"
	"unicode"
)

const (
	hyphenationManual      = "manual"
	defaultHyphenateWord   = 5
	defaultHyphenateBefore = 2
	defaultHyphenateAfter  = 2
	hyphenationPercentBase = 100
)

// hyphenationAllowed reports whether soft-hyphen breaks may fire for style.
// hyphens:none suppresses SHY breaks; manual and auto both honor authored SHY
// (true dictionary auto is out of this batch).
func hyphenationAllowed(style *ResolvedStyle) bool {
	if style == nil {
		return true // CSS initial hyphens:manual
	}

	switch style.inlineText().Hyphens {
	case cssDisplayNone:
		return false
	case hyphenationManual, "auto", "":
		return true
	default:
		return true
	}
}

func hyphenateCharacterOf(style *ResolvedStyle) string {
	if style == nil || style.inlineText().HyphenateCharacter == "" || style.inlineText().HyphenateCharacter == "auto" {
		return "-"
	}

	return style.inlineText().HyphenateCharacter
}

func hyphenateLimitWord(style *ResolvedStyle) int {
	if style == nil || style.inlineText().HyphenateLimitMinWord <= 0 {
		return defaultHyphenateWord
	}

	return style.inlineText().HyphenateLimitMinWord
}

func hyphenateLimitBefore(style *ResolvedStyle) int {
	if style == nil || style.inlineText().HyphenateLimitMinBefore <= 0 {
		return defaultHyphenateBefore
	}

	return style.inlineText().HyphenateLimitMinBefore
}

func hyphenateLimitAfter(style *ResolvedStyle) int {
	if style == nil || style.inlineText().HyphenateLimitMinAfter <= 0 {
		return defaultHyphenateAfter
	}

	return style.inlineText().HyphenateLimitMinAfter
}

// hyphenateZoneWidth is the trailing slack that must remain for a SHY break
// to be preferred (hyphenate-limit-zone). Zero means any slack is fine.
func (e *engine) hyphenateZoneWidth(style *ResolvedStyle, lineW float64) float64 {
	if style == nil {
		return 0
	}

	if style.inlineText().HyphenateLimitZonePct >= 0 {
		return lineW * style.inlineText().HyphenateLimitZonePct / hyphenationPercentBase
	}

	if style.inlineText().HyphenateLimitZonePt > 0 {
		return e.scalePt(style.inlineText().HyphenateLimitZonePt)
	}

	return 0
}

// shyBreakIndex picks a soft-hyphen split that fits remainW, honors
// hyphenate-limit-chars, and (when zone > 0) keeps leftover slack inside the
// zone. Returns the rune index of the SHY (exclusive end of left piece) or -1.
func (e *engine) shyBreakIndex(
	text string, style *ResolvedStyle, remainW, lineW float64,
) int {
	if !hyphenationAllowed(style) || text == "" || style == nil {
		return -1
	}

	// No soft hyphen means there is no legal break point, so skip the rune
	// scan and the per-rune face lookup that only looks for one.
	if !strings.ContainsRune(text, softHyphenRune) {
		return -1
	}

	runes := []rune(text)
	hyphen := hyphenateCharacterOf(style)
	hyphenW := 0.0

	for _, r := range hyphen {
		hyphenW += e.measureRuneFace(r, style)
	}

	minWord := hyphenateLimitWord(style)
	minBefore := hyphenateLimitBefore(style)
	minAfter := hyphenateLimitAfter(style)
	zone := e.hyphenateZoneWidth(style, lineW)

	letterCount := countLetters(runes)
	if letterCount < minWord {
		return -1
	}

	best := -1
	width := 0.0

	for runeIndex, candidate := range runes {
		if candidate == softHyphenRune {
			before := countLetters(runes[:runeIndex])
			after := countLetters(runes[runeIndex+1:])

			if before >= minBefore && after >= minAfter {
				leftW := width + hyphenW
				if leftW <= remainW+inlineFitEpsilon {
					slack := remainW - leftW
					if zone <= 0 || slack <= zone+inlineFitEpsilon {
						best = runeIndex
					}
				}
			}
			// SHY itself has zero advance.
			continue
		}

		width += e.measureRuneFace(candidate, style)
		em := style.FontSize * e.scale

		if runeIndex > 0 {
			width += textAutospaceGap(style, runes[runeIndex-1], candidate, em)
		}
	}

	return best
}

func countLetters(runes []rune) int {
	letters := 0

	for _, candidate := range runes {
		if candidate != softHyphenRune && unicode.IsLetter(candidate) {
			letters++
		}
	}

	return letters
}

// lineEndsWithHyphen reports that the packed line finished with a hyphenation
// character (used for hyphenate-limit-lines consecutive tracking).
func lineEndsWithHyphen(line []inlineItem) bool {
	for idx := len(line) - 1; idx >= 0; idx-- {
		text := strings.TrimRight(line[idx].text, " ")
		if text == "" {
			continue
		}

		hyphen := hyphenateCharacterOf(line[idx].style)
		if hyphen != "" && strings.HasSuffix(text, hyphen) {
			return true
		}

		return false
	}

	return false
}

// maybeSplitHyphen splits item at a fitting soft hyphen. Returns nil when the
// item already fits remainW or no break applies.
func (e *engine) maybeSplitHyphen(item inlineItem, remainW, lineW float64) []inlineItem {
	if item.img || item.blockBox != nil || item.forceBreak || item.text == "" || item.noSplit {
		return nil
	}

	if item.marginL+item.w+item.marginR-e.hangingSpaceWidth(&item) <= remainW+inlineFitEpsilon {
		return nil
	}

	idx := e.shyBreakIndex(item.text, item.style, remainW, lineW)
	if idx < 0 {
		return e.maybeSplitAutoHyphen(item, remainW, lineW)
	}

	runes := []rune(item.text)
	hyphen := hyphenateCharacterOf(item.style)
	left := string(runes[:idx]) + hyphen
	right := string(runes[idx+1:])

	if strings.TrimSpace(right) == "" {
		return nil
	}

	return e.chunkParts(item, []string{left, right})
}

// stripSoftHyphens removes U+00AD for paint/measure when hyphens:none (SHY
// must not render and must not create breaks).
func stripSoftHyphens(text string) string {
	if !strings.ContainsRune(text, softHyphenRune) {
		return text
	}

	return strings.Map(func(r rune) rune {
		if r == softHyphenRune {
			return -1
		}

		return r
	}, text)
}

// hangingPunctuationFirstWidth returns the advance of a leading opening
// punctuation mark when hanging-punctuation:first is set.
func (e *engine) hangingPunctuationFirstWidth(style *ResolvedStyle, text string) float64 {
	if style == nil || text == "" {
		return 0
	}

	if !hangingPunctuationHas(style.inlineText().HangingPunctuation, hangingPunctuationFirst) {
		return 0
	}

	r := []rune(text)[0]
	if !isHangingOpenPunct(r) {
		return 0
	}

	return e.measureRuneFace(r, style)
}

func hangingPunctuationHas(val, flag string) bool {
	if val == "" || val == cssDisplayNone {
		return false
	}

	for _, tok := range strings.Fields(val) {
		if tok == flag {
			return true
		}
	}

	return false
}

func isHangingOpenPunct(r rune) bool {
	switch r {
	case '"', '\'', '`', '(', '[', '{', '«', '『', '「', '（', '［', '｛', '｢',
		'‘', '“', '‹', '〈', '《', '【', '〔':
		return true
	default:
		return false
	}
}

// hyphenateLimitLastBlocks reports that hyphenation should be suppressed on
// this line because hyphenate-limit-last says so (lite: always blocks the
// last line of the inline formatting context).
func hyphenateLimitLastBlocks(style *ResolvedStyle, lastLine bool) bool {
	if style == nil || !lastLine {
		return false
	}

	switch style.inlineText().HyphenateLimitLast {
	case pageBreakAlways, floatRefColumn, floatRefPage, "spread":
		return true
	default:
		return false
	}
}

// maybeSplitAutoHyphen is the hyphens:auto split for a word with no authored
// soft hyphen. It only acts on a word that does not fit the room left on the
// line, and it breaks at the last syllable boundary (see autoBreakPoints)
// whose left part plus the hyphenation character fits. Returns nil when the
// word fits, is not a plain Latin word, or has no boundary that fits.
func (e *engine) maybeSplitAutoHyphen(item inlineItem, remainW, lineW float64) []inlineItem {
	style := item.style
	if style == nil || style.inlineText().Hyphens != "auto" {
		return nil
	}

	if item.marginL+item.w+item.marginR-e.hangingSpaceWidth(&item) <= remainW+inlineFitEpsilon {
		return nil
	}

	word := strings.TrimRight(item.text, " ")
	trailing := item.text[len(word):]
	runes := []rune(word)

	if len(runes) < hyphenateLimitWord(style) {
		return nil
	}

	hyphen := hyphenateCharacterOf(style)
	hyphenW := 0.0

	for _, r := range hyphen {
		hyphenW += e.measureRuneFace(r, style)
	}

	minBefore, minAfter := hyphenateLimitBefore(style), hyphenateLimitAfter(style)
	zone := e.hyphenateZoneWidth(style, lineW)
	best := -1
	width := 0.0
	cursor := 0

	for _, at := range autoBreakPoints(runes) {
		for ; cursor < at; cursor++ {
			width += e.measureRuneFace(runes[cursor], style)
		}

		if at < minBefore || len(runes)-at < minAfter {
			continue
		}

		leftW := width + hyphenW
		if leftW > remainW+inlineFitEpsilon {
			break
		}

		if zone <= 0 || remainW-leftW <= zone+inlineFitEpsilon {
			best = at
		}
	}

	if best < 0 {
		return nil
	}

	return e.chunkParts(item, []string{string(runes[:best]) + hyphen, string(runes[best:]) + trailing})
}

// autoBreakPoints returns the rune indexes where a plain Latin word may be
// broken for hyphens:auto. There is no dictionary: a break goes before a
// consonant that sits between two vowels (di-nary), or between two consonants
// that have a vowel on each outer side (ex-traor), and never splits a letter
// pair that sounds as one (th, ch, sh, ph, gh, wh, ck). A word with any
// character outside a-z, such as a digit or an accent, gets no breaks.
func autoBreakPoints(runes []rune) []int {
	for _, r := range runes {
		if lower := unicode.ToLower(r); lower < 'a' || lower > 'z' {
			return nil
		}
	}

	vowel := func(i int) bool {
		if i < 0 || i >= len(runes) {
			return false
		}

		switch unicode.ToLower(runes[i]) {
		case 'a', 'e', 'i', 'o', 'u', 'y':
			return true
		}

		return false
	}

	var points []int

	for at := 2; at < len(runes)-1; at++ {
		prev, next := at-1, at

		switch {
		case vowel(prev) && !vowel(next) && vowel(next+1):
			points = append(points, at)
		case !vowel(prev) && !vowel(next) && vowel(prev-1) && vowel(next+1) &&
			!inseparablePair(runes[prev], runes[next]):
			points = append(points, at)
		}
	}

	return points
}

// inseparablePair reports a consonant pair that must stay on one side.
func inseparablePair(a, b rune) bool {
	switch string([]rune{unicode.ToLower(a), unicode.ToLower(b)}) {
	case "th", "ch", "sh", "ph", "gh", "wh", "ck":
		return true
	}

	return false
}
