package layout

import (
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// ShapedText returns the text of a text op after OpenType substitution for the
// features and language override the op carries. A host painter with no
// shaper of its own draws this string by cmap. An op with no explicit
// features and no language override returns its text unchanged, so default
// text is never reshaped. When shaping cannot map every glyph back to a
// code point, the original text comes back.
func (op Op) ShapedText() string {
	if op.Text == "" || op.Font == nil {
		return op.Text
	}

	feats, lang := op.FontFeatures(), op.TextLanguage()
	if feats == "" && lang == "" {
		return op.Text
	}

	return pdf.ShapeTextFontWithFeaturesLanguage(op.Text, op.Font, pdf.ParseFontFeatureSettings(feats), lang)
}
