package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// Names and small helpers the ported value validators
// (style_font_valid.go, style_decoration_valid.go, style_spacing_valid.go,
// style_linebreak_valid.go, style_counter_valid.go) use. They are the
// property names and keywords those files were written against.

const (
	containValidateFontSize = 16

	hyphenateCharacterProperty    = "hyphenate-character"
	hyphensProperty               = "hyphens"
	lineBreakProperty             = "line-break"
	textAlignAllProperty          = "text-align-all"
	textAlignLastProperty         = "text-align-last"
	textDecorationColorProperty   = "text-decoration-color"
	textDecorationLineProperty    = "text-decoration-line"
	textDecorationStyleProperty   = "text-decoration-style"
	textDecorationThicknessProp   = "text-decoration-thickness"
	textJustifyProperty           = "text-justify"
	textUnderlineOffsetProperty   = "text-underline-offset"
	textUnderlinePositionProperty = "text-underline-position"
	textWrapModeProperty          = "text-wrap-mode"
	textWrapProperty              = "text-wrap"
	textWrapStyleProperty         = "text-wrap-style"
	whiteSpaceCollapseProperty    = "white-space-collapse"
	whiteSpaceTrimProperty        = "white-space-trim"
	wordSpaceTransformProp        = "word-space-transform"

	breakSpacesKeyword       = "break-spaces"
	preserveBreaksKeyword    = "preserve-breaks"
	namedFlowKeywordCollapse = "collapse"
	noEllipsisKeyword        = "no-ellipsis"
	spaceAllKeyword          = "space-all"
	spaceOrTrimKeyword       = "space-or-trim"
	trimAllKeyword           = "trim-all"
	trimEndKeyword           = "trim-end"
	RubyOverhangSpaces       = "spaces"
	RubyPositionUnder        = "under"
)

func tableWideKeyword(text string) bool {
	switch text {
	case inheritKeyword, cssKeywordInitial, cssKeywordUnset, cssKeywordRevert, "revert-layer":
		return true
	default:
		return false
	}
}

func isBlockEllipsisString(text string) bool {
	if len(text) < 2 || (text[0] != '"' && text[0] != '\'') {
		return false
	}

	for i := 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case text[0]:
			return i == len(text)-1
		}
	}

	return false
}

func isEmphasisStyleKeyword(tok string) bool {
	switch tok {
	case "filled", "open", "dot", "circle", "double-circle", "triangle", "sesame":
		return true
	default:
		return false
	}
}

func validLineHeightValue(val string) bool {
	if val == contentNormal {
		return true
	}

	if ratio, ok := css.ParseNumber(val); ok {
		return ratio >= 0
	}

	if number, unit, ok := css.ParseLength(val); ok && number >= 0 {
		if unit == "%" {
			return true
		}

		_, ok := lengthToPt(number, unit, containValidateFontSize)

		return ok
	}

	return false
}

// legacyValidCascadeValue routes a declaration of the font, line-breaking,
// decoration, counter and spacing families to the ported value validators.
// handled is false for a property outside those families.
//
//nolint:cyclop,funlen // one switch over the property families
func legacyValidCascadeValue(prop, value string) (valid, handled bool) {
	switch prop {
	case cssPropCounterReset, cssPropCounterIncrement, cssPropCounterSet,
		cssPropQuotes, listStyleTypeProperty, listStylePositionProperty:
		return validCounterCascadeValue(prop, value), true
	case fontProperty, "font-family", "font-size", fontSizeAdjustProperty, "font-style",
		"font-weight", fontWidthProperty, fontStretchProperty,
		fontFeatureSettingsProperty, fontKerningProperty, fontLanguageOverrideProperty,
		fontOpticalSizingProperty, fontPaletteProperty, fontSynthesisProperty,
		fontSynthesisPositionProperty, fontSynthesisSmallCapsProperty,
		fontSynthesisStyleProperty, fontSynthesisWeightProperty,
		fontVariantProperty, fontVariantAlternatesProperty, fontVariantCapsProperty,
		fontVariantEastAsianProperty, fontVariantEmojiProperty, fontVariantLigaturesProperty,
		fontVariantNumericProperty, fontVariantPositionProperty, fontVariationSettingsProperty:
		return validFontCascadeValue(prop, value), true
	case blockEllipsisProperty, hyphensProperty, hyphenateCharacterProperty,
		hyphenateLimitCharsProperty, hyphenateLimitLastProperty, hyphenateLimitLinesProperty,
		hyphenateLimitZoneProperty, "line-clamp", "max-lines", "text-overflow",
		textWrapProperty, textWrapModeProperty, textWrapStyleProperty,
		whiteSpaceProperty, whiteSpaceCollapseProperty, whiteSpaceTrimProperty,
		overflowWrapProperty, wordWrapProperty, wordBreakProperty, lineBreakProperty:
		return validLineBreakCascadeValue(prop, value), true
	case textDecorationProperty, textDecorationLineProperty, textDecorationColorProperty,
		textDecorationStyleProperty, textDecorationThicknessProp, textDecorationInsetProperty,
		textDecorationSkipProperty, textDecorationSkipBoxProperty, "text-decoration-skip-ink",
		textDecorationSkipSelfProperty, textDecorationSkipSpacesProperty,
		"text-emphasis", "text-emphasis-color", "text-emphasis-position",
		"text-emphasis-skip", "text-emphasis-style", "text-shadow",
		textUnderlineOffsetProperty, textUnderlinePositionProperty:
		return validDecorationCascadeValue(prop, value), true
	case hangingPunctuationProperty, letterSpacingProperty, wordSpacingProperty, "tab-size",
		textAlignProperty, textAlignAllProperty, textAlignLastProperty, textAutospaceProperty,
		textGroupAlignProperty, textIndentProperty, textJustifyProperty,
		textSpacingProperty, textSpacingTrimProperty, textTransformProperty, wordSpaceTransformProp, textFitProperty:
		return validSpacingCascadeValue(prop, value), true
	case rubyAlignPropName, rubyMergePropName, rubyOverhangPropName, rubyPositionPropName:
		return validRubyCascadeValue(prop, value), true
	case "text-box", "text-box-trim", "text-box-edge", "initial-letter",
		"initial-letter-align", "initial-letter-wrap":
		return validLineGeometryCascadeValue(prop, value), true
	default:
		return false, false
	}
}

// validLineGeometryCascadeValue rejects malformed text-box, initial-letter
// and line-height declarations before the cascade picks a winner.
func validLineGeometryCascadeValue(prop, value string) bool {
	if containsVarFunc(value) || tableWideKeyword(strings.ToLower(strings.TrimSpace(value))) {
		return true
	}

	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	case "text-box", "initial-letter-align", "initial-letter-wrap":
		var scratch ResolvedStyle

		scratch.FontSize = 16

		if prop == "text-box" {
			return applyTextBoxProps(&scratch, prop, val, containValidateFontSize, nil, nil, false)
		}

		return applyInitialLetterProps(&scratch, prop, val, containValidateFontSize, nil, nil, false)
	case "text-box-trim":
		_, ok := parseTextBoxTrim(val)

		return ok
	case "text-box-edge":
		_, _, ok := parseTextBoxEdge(val)

		return ok
	case "initial-letter":
		if val == "normal" {
			return true
		}

		tokens := strings.Fields(val)
		if len(tokens) == 0 || len(tokens) > 3 {
			return false
		}

		_, _, ok := parseInitialLetterTokens(tokens)

		return ok
	default:
		return true
	}
}

// validRubyCascadeValue rejects a malformed ruby-* declaration before it can
// win, so a later bogus value keeps the earlier valid winner. var() and
// CSS-wide keywords pass.
func validRubyCascadeValue(prop, value string) bool {
	trimmed := strings.TrimSpace(value)
	if cssWideKeyword(trimmed) || strings.Contains(strings.ToLower(trimmed), "var(") {
		return true
	}

	var ok bool

	switch prop {
	case rubyAlignPropName:
		_, ok = parseRubyAlign(trimmed)
	case rubyMergePropName:
		_, ok = parseRubyMerge(trimmed)
	case rubyOverhangPropName:
		_, ok = parseRubyOverhang(trimmed)
	default:
		_, ok = parseRubyPosition(trimmed)
	}

	return ok
}
