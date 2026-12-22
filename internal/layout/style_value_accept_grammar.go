package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// This file continues the accept table with the grammars whose appliers
// change style on bad input: a bad value reaches the applier, which resets or
// zeroes the field instead of ignoring it. Each entry follows the CSS value
// definition for its property so an invalid declaration is dropped before it
// can win the cascade.

// grammarDeclarationValueAccepted reports whether prop has an entry in this
// file and, when it does, whether value matches the property grammar.
func grammarDeclarationValueAccepted(prop, value string) (accepted, handled bool) {
	if accepted, handled := borderLogicalValueAccepted(prop, value); handled {
		return accepted, true
	}

	if accepted, handled := backgroundLonghandValueAccepted(prop, value); handled {
		return accepted, true
	}

	if accepted, handled := columnsValueAccepted(prop, value); handled {
		return accepted, true
	}

	if accepted, handled := borderImageValueAccepted(prop, value); handled {
		return accepted, true
	}

	switch prop {
	case "grid-template-columns", "grid-template-rows":
		return gridTrackListValueAccepted(value), true
	case "-webkit-text-stroke":
		return borderShorthandValueAccepted(value) && textStrokeShorthandValueAccepted(value), true
	case "-webkit-text-stroke-width":
		return textStrokeWidthValueAccepted(value), true
	case "-webkit-text-stroke-color":
		return colorValueAccepted(value), true
	case "white-space-collapse":
		return keywordIn(strings.ToLower(value), "collapse", "preserve", "preserve-breaks",
			"preserve-spaces", "break-spaces"), true
	case "white-space-trim":
		return whiteSpaceTrimValueAccepted(value), true
	case "text-justify":
		return keywordIn(strings.ToLower(value), overflowAuto, cssDisplayNone, "inter-word",
			"inter-character", "distribute"), true
	case "text-wrap-mode":
		return keywordIn(strings.ToLower(value), fxWrap, cssWhiteSpaceNowrap), true
	case "text-overflow":
		return keywordIn(strings.ToLower(value), "clip", "ellipsis", textOverflowFadeKeyword) || isQuotedCSSString(strings.TrimSpace(value)), true
	case "line-break":
		return keywordIn(strings.ToLower(value), "auto", "loose", "normal", "strict", "anywhere"), true
	case "overflow-clip-margin":
		return overflowClipMarginValueAccepted(value, 4), true
	case "overflow-clip-margin-top", "overflow-clip-margin-right", "overflow-clip-margin-bottom",
		"overflow-clip-margin-left", "overflow-clip-margin-inline-start", "overflow-clip-margin-inline-end",
		"overflow-clip-margin-block-start", "overflow-clip-margin-block-end":
		return overflowClipMarginValueAccepted(value, 1), true
	case "overflow-clip-margin-inline", "overflow-clip-margin-block":
		return overflowClipMarginValueAccepted(value, 2), true
	case "color-scheme":
		return colorSchemeValueAccepted(value), true
	case "line-clamp", "-webkit-line-clamp", "max-lines":
		return keywordIn(strings.ToLower(value), cssDisplayNone) || isPositiveInt(value), true
	case "margin-trim":
		return keywordIn(strings.ToLower(value), cssDisplayNone, "block", "inline",
			"block-start", "block-end", "inline-start", "inline-end"), true
	case "empty-cells":
		return keywordIn(strings.ToLower(value), "show", "hide"), true
	case "isolation":
		return keywordIn(strings.ToLower(value), overflowAuto, "isolate"), true
	case "text-decoration-skip-ink":
		return keywordIn(strings.ToLower(value), overflowAuto, cssDisplayNone, "all"), true
	default:
		return false, false
	}
}

// nonNegLengthToken accepts a length or percentage that is not negative.
func nonNegLengthToken(token string) bool {
	if token == "0" {
		return true
	}

	val, _, ok := css.ParseLength(token)

	return ok && val >= 0
}

// textStrokeWidthValueAccepted is <line-width>: a keyword or a length >= 0.
func textStrokeWidthValueAccepted(value string) bool {
	return keywordIn(value, thinKeyword, mediumKeyword, thickKeyword) || nonNegLengthToken(value)
}

// textStrokeShorthandValueAccepted is <line-width> || <color>: at most one of
// each, no other token.
func textStrokeShorthandValueAccepted(value string) bool {
	widths, colors := 0, 0

	for _, token := range splitTopLevelWhitespace(value) {
		switch {
		case textStrokeWidthValueAccepted(token):
			widths++
		case colorValueAccepted(token):
			colors++
		default:
			return false
		}
	}

	return widths <= 1 && colors <= 1 && widths+colors > 0
}

// overflowClipMarginValueAccepted is <visual-box> || <length [0,inf]>, with up
// to maxLengths lengths and at most one box keyword.
func overflowClipMarginValueAccepted(value string, maxLengths int) bool {
	lengths, boxes := 0, 0

	for _, token := range splitTopLevelWhitespace(strings.ToLower(value)) {
		switch {
		case keywordIn(token, "content-box", "padding-box", "border-box", "fill-box", "stroke-box", "view-box"):
			boxes++
		case nonNegLengthToken(token):
			lengths++
		default:
			return false
		}
	}

	return boxes <= 1 && lengths <= maxLengths && boxes+lengths > 0
}

// colorSchemeValueAccepted mirrors the applier's normalizeColorScheme, which
// owns the keyword set the engine reads.
func colorSchemeValueAccepted(value string) bool {
	_, ok := normalizeColorScheme(value)

	return ok
}

// gridTrackListValueAccepted is none | subgrid | masonry | <track-list>. The
// track-list part reuses gridTrackListAccepted, which mirrors the parser.
func gridTrackListValueAccepted(value string) bool {
	low := strings.ToLower(strings.TrimSpace(value))
	if low == "masonry" || low == "subgrid" || strings.HasPrefix(low, "subgrid ") {
		return true
	}

	return gridTrackListAccepted(value) && gridTemplateFrFactorsFinite(value)
}

// columnsValueAccepted covers the multi-column shorthand and, for the border
// logical family and column-rule shorthand, the border-like grammars.
func columnsValueAccepted(prop, value string) (accepted, handled bool) {
	switch prop {
	case "columns":
		return columnsShorthandValueAccepted(value), true
	case "column-rule":
		return columnRuleShorthandValueAccepted(value), true
	default:
		return false, false
	}
}

// columnsShorthandValueAccepted is <column-width> || <column-count>, where
// either may be auto: one or two tokens, at most one width and one count.
func columnsShorthandValueAccepted(value string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return false
	}

	mainPart, heightPart, hasSlash := strings.Cut(trimmed, "/")
	if hasSlash {
		if strings.Contains(heightPart, "/") {
			return false
		}
		hTok := strings.TrimSpace(heightPart)
		if hTok == "" || (hTok != overflowAuto && (strings.HasSuffix(hTok, "%") || !nonNegLengthToken(hTok))) {
			return false
		}
	}

	tokens := splitTopLevelWhitespace(mainPart)
	if len(tokens) < 1 || len(tokens) > 2 {
		return false
	}

	widths, counts, autos := 0, 0, 0

	for _, token := range tokens {
		switch {
		case token == overflowAuto:
			autos++
		case isPositiveInt(token):
			counts++
		case token != "0" && !strings.HasSuffix(token, "%") && nonNegLengthToken(token) && !zeroLength(token):
			widths++
		default:
			return false
		}
	}

	return widths <= 1 && counts <= 1 && widths+counts+autos == len(tokens) &&
		(len(tokens) < 2 || autos+widths+counts <= 2)
}

func isPositiveInt(token string) bool {
	if token == "" {
		return false
	}

	nonZero := false

	for idx := range len(token) {
		if token[idx] < '0' || token[idx] > '9' {
			return false
		}

		if token[idx] != '0' {
			nonZero = true
		}
	}

	return nonZero
}

func zeroLength(token string) bool {
	val, _, ok := css.ParseLength(token)

	return ok && val == 0
}

// borderLogicalValueAccepted covers border-block and border-inline with their
// -start and -end sides: the shorthand takes <width> || <style> || <color>, and
// the -width, -style and -color forms take that component (a pair for the two
// side forms).
func borderLogicalValueAccepted(prop, value string) (accepted, handled bool) {
	rest, ok := strings.CutPrefix(prop, "border-")
	if !ok {
		return false, false
	}

	var axis string

	switch {
	case strings.HasPrefix(rest, "block"):
		axis = "block"
	case strings.HasPrefix(rest, "inline"):
		axis = "inline"
	default:
		return false, false
	}

	rest = strings.TrimPrefix(rest, axis)
	pair := true

	if side, found := strings.CutPrefix(rest, "-start"); found {
		rest, pair = side, false
	} else if side, found := strings.CutPrefix(rest, "-end"); found {
		rest, pair = side, false
	}

	var token func(string) bool

	switch rest {
	case "":
		return borderShorthandValueAccepted(value), true
	case "-width":
		token = borderWidthValueAccepted
	case "-style":
		token = borderStyleValueAccepted
	case "-color":
		token = colorValueAccepted
	default:
		return false, false
	}

	if pair {
		return logicalPairValueAccepted(value, token), true
	}

	return token(value), true
}

// borderImageValueAccepted covers border-image and its five longhands.
func borderImageValueAccepted(prop, value string) (accepted, handled bool) {
	switch prop {
	case "border-image-source":
		return borderImageSourceAccepted(strings.TrimSpace(value)), true
	case "border-image-slice":
		return borderImageSliceAccepted(value), true
	case "border-image-width":
		return borderImageSidesAccepted(value, true), true
	case "border-image-outset":
		return borderImageSidesAccepted(value, false), true
	case "border-image-repeat":
		return borderImageRepeatAccepted(value), true
	case "border-image":
		return borderImageShorthandAccepted(value), true
	default:
		return false, false
	}
}

func borderImageSourceAccepted(value string) bool {
	low := strings.ToLower(value)

	return low == cssDisplayNone || (strings.Contains(low, "(") && strings.HasSuffix(low, ")"))
}

func borderImageNumberOrPercent(token string) bool {
	if strings.HasSuffix(token, "%") {
		return nonNegLengthToken(token)
	}

	val, ok := css.ParseNumber(token)

	return ok && val >= 0
}

// borderImageSliceAccepted is [<number [0,inf]> | <percentage [0,inf]>]{1,4}
// && fill?.
func borderImageSliceAccepted(value string) bool {
	nums, fills := 0, 0

	for _, token := range splitTopLevelWhitespace(strings.ToLower(value)) {
		switch {
		case token == "fill":
			fills++
		case borderImageNumberOrPercent(token):
			nums++
		default:
			return false
		}
	}

	return nums >= 1 && nums <= 4 && fills <= 1
}

// borderImageSidesAccepted covers border-image-width (length, percentage,
// number or auto) and border-image-outset (length, percentage or number), one to four
// values.
func borderImageSidesAccepted(value string, allowAuto bool) bool {
	tokens := splitTopLevelWhitespace(strings.ToLower(value))
	if len(tokens) < 1 || len(tokens) > 4 {
		return false
	}

	for _, token := range tokens {
		switch {
		case allowAuto && token == overflowAuto:
		case borderImageNumberOrPercent(token), nonNegLengthToken(token):
		default:
			return false
		}
	}

	return true
}

// borderImageRepeatAccepted is [stretch | repeat | round | space]{1,2}.
func borderImageRepeatAccepted(value string) bool {
	tokens := splitTopLevelWhitespace(strings.ToLower(value))
	if len(tokens) < 1 || len(tokens) > 2 {
		return false
	}

	for _, token := range tokens {
		if !keywordIn(token, "stretch", "repeat", "round", "space") {
			return false
		}
	}

	return true
}

// borderImageShorthandAccepted is <source> || <slice> [/ <width>? [/ <outset>]?]?
// || <repeat>. The first section holds source, slice and repeat in any order;
// the optional sections after each slash are width and outset.
func borderImageShorthandAccepted(value string) bool {
	sections := splitTopLevelSlash(value)
	if len(sections) > 3 {
		return false
	}

	repeats := 0

	// The repeat keywords may trail the width or outset section, so they are
	// peeled off before the numeric grammar runs.
	for idx := 1; idx < len(sections); idx++ {
		rest, count := stripBorderImageRepeat(sections[idx])
		repeats += count

		if idx == 1 && len(sections) == 2 && strings.TrimSpace(rest) == "" {
			return false
		}

		if idx == 1 && strings.TrimSpace(rest) == "" {
			continue
		}

		if !borderImageSidesAccepted(rest, idx == 1) {
			return false
		}
	}

	return repeats <= 2 && borderImageHeadAccepted(sections[0])
}

// stripBorderImageRepeat removes the repeat keywords from a section and
// reports how many it removed.
func stripBorderImageRepeat(section string) (string, int) {
	var kept []string

	count := 0

	for _, token := range splitTopLevelWhitespace(strings.ToLower(section)) {
		if keywordIn(token, "stretch", "repeat", "round", "space") {
			count++

			continue
		}

		kept = append(kept, token)
	}

	return strings.Join(kept, " "), count
}

// splitTopLevelSlash splits on "/" outside parentheses and quotes, so a data
// URL or url(a/b) stays whole.
func splitTopLevelSlash(value string) []string {
	var parts []string

	depth, start := 0, 0

	var quote byte

	for idx := range len(value) {
		char := value[idx]

		switch {
		case quote != 0:
			if char == quote {
				quote = 0
			}
		case char == '"' || char == '\'':
			quote = char
		case char == '(':
			depth++
		case char == ')':
			depth = max(depth-1, 0)
		case char == '/' && depth == 0:
			parts = append(parts, value[start:idx])
			start = idx + 1
		}
	}

	return append(parts, value[start:])
}

func borderImageHeadAccepted(head string) bool {
	var slice, repeat []string

	sources := 0

	for _, token := range splitTopLevelWhitespace(strings.ToLower(head)) {
		switch {
		case borderImageSourceAccepted(token):
			sources++
		case keywordIn(token, "stretch", "repeat", "round", "space"):
			repeat = append(repeat, token)
		case token == "fill" || borderImageNumberOrPercent(token):
			slice = append(slice, token)
		default:
			return false
		}
	}

	if sources > 1 || len(repeat) > 2 {
		return false
	}

	return len(slice) == 0 || borderImageSliceAccepted(strings.Join(slice, " "))
}

// whiteSpaceTrimValueAccepted is none | discard-before || discard-after ||
// discard-inner: each keyword at most once.
func whiteSpaceTrimValueAccepted(value string) bool {
	tokens := splitTopLevelWhitespace(strings.ToLower(value))
	if len(tokens) == 1 && tokens[0] == cssDisplayNone {
		return true
	}

	seen := map[string]bool{}

	for _, token := range tokens {
		if !keywordIn(token, "discard-before", "discard-after", "discard-inner") || seen[token] {
			return false
		}

		seen[token] = true
	}

	return len(tokens) > 0
}
