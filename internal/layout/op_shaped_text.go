package layout

import (
	"strings"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// ShapedText returns the text of a text op as a host painter with no shaper of
// its own should draw it, by cmap and left to right. Hebrew and Arabic come
// back joined and in visual order, through the same shaping the PDF writer
// uses, and so do runs with explicit font features or a language override.
// Other text is returned unchanged. When shaping cannot map every glyph back
// to a code point, the fallback presentation forms or the original text come
// back.
func (op Op) ShapedText() string {
	if op.Text == "" || op.Font == nil {
		return op.Text
	}

	feats, lang := op.FontFeatures(), op.TextLanguage()
	if feats == "" && lang == "" && !strings.ContainsFunc(op.Text, isStrongRTLLetter) {
		return op.Text
	}

	return pdf.ShapeTextFontWithFeaturesLanguage(op.Text, op.Font, pdf.ParseFontFeatureSettings(feats), lang)
}
