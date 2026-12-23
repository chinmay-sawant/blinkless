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

func isArabicRune(r rune) bool { return unicode.Is(unicode.Arabic, r) }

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
