package layout

import (
	"strings"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// kernTextWidth reports whether the author enabled kerning explicitly.
// OwnFrame paints default runs with kerning, but the default Blinkless
// geometry still uses individual glyph advances. Explicit kern settings
// take precedence over font-kerning, as they do when painting.
func kernTextWidth(style *ResolvedStyle) bool {
	if style == nil || style.fontGroup == nil {
		return false
	}

	if style.inlineTextGroup != nil && style.inlineTextGroup.LetterSpacing != 0 {
		return false
	}

	fg := style.fontGroup
	enabled := fg.FontKerning == fontKerningNormal || textShapingFeaturesRequested(style)

	if fg.FontFeatureSettings != "" && strings.Contains(fg.FontFeatureSettings, `"kern"`) {
		for _, part := range splitFontVariationList(fg.FontFeatureSettings) {
			if tag, value, ok := parseFeatureSettingsPart(part); ok && tag == "kern" {
				enabled = value != 0
			}
		}
	}

	return enabled
}

// textKerningAdjustment follows the font and spacing boundaries of replay.
// A glyph cannot kern with a glyph drawn in a separate face or autospace span.
func (e *engine) textKerningAdjustment(
	content string, sty *ResolvedStyle, primary *pdf.Font, size float64, allowFallback bool,
) float64 {
	if !kernTextWidth(sty) {
		return 0
	}

	content = stripSoftHyphens(content)
	settings := fontShapingFeatureSettings(sty)
	lang := fontShapingLanguage(sty)
	full := textShapingFeaturesRequested(sty)
	auto := autospaceForRun(sty)
	face, start := primary, 0

	var (
		prev  rune
		total float64
	)

	for index, current := range content {
		next := e.kerningFace(sty, primary, current, allowFallback)
		if next != face || auto.gap(prev, current, size) != 0 || current == '\t' || prev == '\t' {
			total += shapingOrKerning(face, content[start:index], size, settings, lang, full)
			face, start = next, index
		}

		prev = current
	}

	return total + shapingOrKerning(face, content[start:], size, settings, lang, full)
}

// textShapingFeaturesRequested reports whether the style asks for shaping
// beyond kerning: ligature, variant, feature-setting or language-override
// requests, or a text-rendering hint. These change advances, so measure runs
// the full shaper for them instead of the kern-only delta.
func textShapingFeaturesRequested(style *ResolvedStyle) bool {
	if style == nil || style.fontGroup == nil {
		return false
	}

	if fontShapingLanguage(style) != "" || textRenderingHasShapingRequest(style) {
		return true
	}

	if !fontShapingInputsSet(style.font()) {
		// font-kerning is the only input left, and it contributes only the
		// kern tag. Building the feature string for every text run of an
		// ordinary style allocated a map, a builder and three field slices.
		return false
	}

	return fontShapingNonKernFeatures(fontShapingFeatureSettings(style))
}

// fontShapingInputsSet reports whether any property that
// fontShapingFeatureSettings reads besides font-kerning has a value other
// than its initial one: the variant properties and font-feature-settings.
// text-rendering and font-language-override are checked by the caller.
func fontShapingInputsSet(fg *styleFont) bool {
	for _, value := range [...]string{
		fg.FontVariantCaps, fg.FontVariantLigatures, fg.FontVariantNumeric,
		fg.FontVariantPosition, fg.FontVariantAlternates, fg.FontVariantEastAsian,
		fg.FontFeatureSettings,
	} {
		if value != "" && value != fontVariantNormal {
			return true
		}
	}

	return false
}

// fontShapingNonKernFeatures reports whether a canonical feature string
// carries a tag other than kern.
func fontShapingNonKernFeatures(settings string) bool {
	for _, part := range splitFontVariationList(settings) {
		if tag, _, ok := parseFeatureSettingsPart(part); ok && tag != "kern" {
			return true
		}
	}

	return false
}

func shapingOrKerning(face *pdf.Font, text string, size float64, settings, lang string, full bool) float64 {
	if full {
		return face.ShapingAdjustment(text, size, settings, lang)
	}

	return face.KerningAdjustment(text, size, settings, lang)
}

func (e *engine) kerningFace(sty *ResolvedStyle, primary *pdf.Font, current rune, allowFallback bool) *pdf.Font {
	if !allowFallback || isRuneWhitespace(current) || primary.GlyphID(current) != 0 {
		return primary
	}

	if face := e.faceForRuneFallback(sty, current, primary); face != nil {
		return face
	}

	return e.font
}
