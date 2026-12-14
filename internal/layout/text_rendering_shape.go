package layout

import "strings"

// text-rendering as a shaping hint (CSS Fonts 4 sections 6.3, 6.4 and 7.2).
// The keyword lives in the declared store (canonical camelCase, inherited).
// optimizeLegibility spends the discretion space on kern 1, liga 1 and
// clig 1; optimizeSpeed on kern 0, liga 0, clig 0 and calt 0. An explicit
// font-kerning or font-variant-ligatures value already decided its feature
// and is not overridden; font-feature-settings wins over both because it is
// applied after this hook in fontShapingFeatureSettings. auto and
// geometricPrecision force nothing.

const (
	textRenderingOptimizeSpeed      = "optimizeSpeed"
	textRenderingOptimizeLegibility = "optimizeLegibility"
)

func styleTextRendering(sty *ResolvedStyle) string {
	if sty == nil || sty.Declared == nil {
		return ""
	}

	return sty.Declared.TextRendering
}

// textRenderingHasShapingRequest reports whether text-rendering alone routes
// a run through the shaper.
func textRenderingHasShapingRequest(sty *ResolvedStyle) bool {
	switch styleTextRendering(sty) {
	case textRenderingOptimizeLegibility, textRenderingOptimizeSpeed:
		return true
	default:
		return false
	}
}

// applyTextRenderingFeatures contributes the text-rendering feature values
// through the builder put callback.
func applyTextRenderingFeatures(sty *ResolvedStyle, put func(string, uint32)) {
	mode := styleTextRendering(sty)
	if mode != textRenderingOptimizeLegibility && mode != textRenderingOptimizeSpeed {
		return
	}

	kerning := sty.font().FontKerning
	kerningIsDiscretion := kerning == "" || kerning == fontKerningAuto
	ligaSet, cligSet, caltSet := textRenderingExplicitLigatureTags(sty)

	if mode == textRenderingOptimizeLegibility {
		if kerningIsDiscretion {
			put("kern", 1)
		}

		if !ligaSet {
			put("liga", 1)
		}

		if !cligSet {
			put("clig", 1)
		}

		return
	}

	if kerningIsDiscretion {
		put("kern", 0)
	}

	if !ligaSet {
		put("liga", 0)
	}

	if !cligSet {
		put("clig", 0)
	}

	if !caltSet {
		put("calt", 0)
	}
}

// textRenderingExplicitLigatureTags reports which of liga, clig and calt an
// explicit font-variant-ligatures value already decided. The none token
// decides all three.
func textRenderingExplicitLigatureTags(sty *ResolvedStyle) (bool, bool, bool) {
	var ligaSet, cligSet, caltSet bool

	for _, tok := range strings.Fields(sty.font().FontVariantLigatures) {
		switch tok {
		case fontKerningNone:
			return true, true, true
		case "common-ligatures", "no-common-ligatures":
			ligaSet, cligSet = true, true
		case "contextual", "no-contextual":
			caltSet = true
		}
	}

	return ligaSet, cligSet, caltSet
}
