package layout

import (
	"strings"
	"unicode"
	"unicode/utf8"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// joinedForm returns Arabic text as it will be drawn, so it is measured with
// the advances of its joined glyphs rather than the wider isolated letters.
// It shapes with the face that draws the letters, which is a fallback face
// when the primary one has no Arabic. Other text comes back unchanged.
func (e *engine) joinedForm(text string, sty *ResolvedStyle, primary *pdf.Font) string {
	at := strings.IndexFunc(text, isArabicRune)
	if at < 0 {
		return text
	}

	face := primary

	if r, _ := utf8.DecodeRuneInString(text[at:]); primary.GlyphID(r) == 0 {
		if fallback := e.faceForRuneFallback(sty, r, primary); fallback != nil {
			face = fallback
		}
	}

	return pdf.ShapeTextFont(text, face)
}

func isArabicRune(r rune) bool {
	if r < 0x0600 {
		return false
	}

	return unicode.Is(unicode.Arabic, r)
}

// joinedAwareRunWidth is primaryRunWidth for paint, except that Arabic is
// measured joined, as layout measured it, not letter by letter.
func (e *engine) joinedAwareRunWidth(primary *pdf.Font, text string, sty *ResolvedStyle, size float64) float64 {
	if strings.ContainsFunc(text, isArabicRune) {
		return e.measurePlainTextWidth(text, sty, primary, size)
	}

	return e.primaryRunWidth(primary, text, sty, size)
}

// letterSpacingFor returns the letter-spacing a run takes. Arabic is cursive,
// so spacing would break its joins and Chrome leaves it out.
func (e *engine) letterSpacingFor(text string, sty *ResolvedStyle) float64 {
	if strings.ContainsFunc(text, isArabicRune) {
		return 0
	}

	return sty.inlineText().LetterSpacing * e.scale
}

// joinedRunWidths gives the Arabic runs of a face split their joined widths;
// the split itself adds up isolated letters.
func (e *engine) joinedRunWidths(runs []faceRun, sty *ResolvedStyle) []faceRun {
	for i := range runs {
		if strings.ContainsFunc(runs[i].text, isArabicRune) {
			runs[i].w = e.measurePlainTextWidth(runs[i].text, sty, runs[i].face, sty.FontSize*e.scale)
		}
	}

	return runs
}
