package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

func isQuotedCSSString(s string) bool {
	if len(s) < 2 {
		return false
	}

	return (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')
}

func unquoteCSSMarkerString(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if !isQuotedCSSString(trimmed) {
		return "", false
	}

	return trimmed[1 : len(trimmed)-1], true
}

func textOverflowMarker(val string) (string, bool) {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" || strings.EqualFold(trimmed, "clip") {
		return "", false
	}

	if strings.EqualFold(trimmed, textOverflowEllipsis) {
		return "...", true
	}

	if unquoted, ok := unquoteCSSMarkerString(trimmed); ok {
		return unquoted, true
	}

	return "", false
}

// applyAdvancedProps handles GCPM bookmarks/paged media, line clamping, text truncation,
// fragmentation, blend modes, and font variation properties.
func applyAdvancedProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	val := strings.ToLower(strings.TrimSpace(value))
	if val == "" {
		return false
	}

	switch prop {
	// Wave B: Text Truncation, Clamping, Margins
	case "text-overflow":
		if val == "clip" || val == "ellipsis" || val == textOverflowFadeKeyword {
			style.editInlineText().TextOverflow = val
			return true
		}

		if raw := strings.TrimSpace(value); isQuotedCSSString(raw) {
			style.editInlineText().TextOverflow = raw
			return true
		}
	case "line-clamp", "-webkit-line-clamp":
		if val == "none" {
			style.editInlineText().LineClamp = 0
			return true
		}
		if n, err := strconv.Atoi(val); err == nil && n > 0 {
			style.editInlineText().LineClamp = n
			// display:-webkit-box maps to flex and forces nowrap; line-clamp
			// needs normal wrapping so the clamp can keep N lines.
			if style.WhiteSpace == cssWhiteSpaceNowrap {
				style.WhiteSpace = "normal"
			}
			return true
		}
	case "max-lines":
		if val == "none" {
			style.editInlineText().MaxLines = 0
			return true
		}
		if n, err := strconv.Atoi(val); err == nil && n > 0 {
			style.editInlineText().MaxLines = n
			return true
		}
	case "margin-trim":
		if val == "none" || val == "block" || val == "inline" ||
			val == "block-start" || val == "block-end" || val == "inline-start" || val == "inline-end" {
			style.editGeometry().MarginTrim = val
			return true
		}
	case "empty-cells":
		if val == "show" || val == "hide" {
			style.editFragmentation().EmptyCells = val
			return true
		}

	// Wave C: Fragmentation
	case "box-decoration-break", "-webkit-box-decoration-break":
		if val == "slice" || val == "clone" {
			style.editBorders().BoxDecorationBreak = val
			return true
		}

	// Wave D: Blend Modes and Text Decoration
	case "mix-blend-mode":
		if mode, ok := normalizeBlendMode(val); ok {
			style.editEffects().MixBlendMode = mode
			return true
		}
	case "background-blend-mode":
		modes := splitCommaLayers(value)
		if len(modes) == 0 {
			return false
		}
		normalized := make([]string, 0, len(modes))
		for index := range modes {
			mode, ok := normalizeBlendMode(modes[index])
			if !ok {
				return false
			}
			normalized = append(normalized, mode)
		}
		style.editBackground().BackgroundBlendMode = strings.Join(normalized, ", ")
		return true
	case "isolation":
		if val == "auto" || val == "isolate" {
			style.editEffects().Isolation = val
			return true
		}
	case "text-decoration-skip-ink":
		if val == "auto" || val == "none" || val == "all" {
			style.editInlineText().TextDecorationSkipInk = val
			return true
		}
	case "overflow-clip-margin-top":
		style.editContainment().OverflowClipMarginTop = parseAdvancedLength(val, fsize)
		return true
	case "overflow-clip-margin-right":
		style.editContainment().OverflowClipMarginRight = parseAdvancedLength(val, fsize)
		return true
	case "overflow-clip-margin-bottom":
		style.editContainment().OverflowClipMarginBottom = parseAdvancedLength(val, fsize)
		return true
	case "overflow-clip-margin-left":
		style.editContainment().OverflowClipMarginLeft = parseAdvancedLength(val, fsize)
		return true
	case "overflow-clip-margin", "overflow-clip-margin-inline",
		"overflow-clip-margin-inline-start", "overflow-clip-margin-inline-end",
		"overflow-clip-margin-block", "overflow-clip-margin-block-start",
		"overflow-clip-margin-block-end":
		vals := parseOverflowClipMarginLengths(val, fsize)
		if len(vals) == 0 {
			return true
		}
		// Shorthand and logical variants map to physical sides for horizontal-tb.
		switch prop {
		case "overflow-clip-margin":
			switch len(vals) {
			case 1:
				style.editContainment().OverflowClipMarginTop = vals[0]
				style.editContainment().OverflowClipMarginRight = vals[0]
				style.editContainment().OverflowClipMarginBottom = vals[0]
				style.editContainment().OverflowClipMarginLeft = vals[0]
			case 2:
				style.editContainment().OverflowClipMarginTop = vals[0]
				style.editContainment().OverflowClipMarginBottom = vals[0]
				style.editContainment().OverflowClipMarginRight = vals[1]
				style.editContainment().OverflowClipMarginLeft = vals[1]
			case 3:
				style.editContainment().OverflowClipMarginTop = vals[0]
				style.editContainment().OverflowClipMarginRight = vals[1]
				style.editContainment().OverflowClipMarginLeft = vals[1]
				style.editContainment().OverflowClipMarginBottom = vals[2]
			default:
				style.editContainment().OverflowClipMarginTop = vals[0]
				style.editContainment().OverflowClipMarginRight = vals[1]
				style.editContainment().OverflowClipMarginBottom = vals[2]
				style.editContainment().OverflowClipMarginLeft = vals[3]
			}
		case "overflow-clip-margin-inline", "overflow-clip-margin-inline-start", "overflow-clip-margin-inline-end",
			"overflow-clip-margin-block", "overflow-clip-margin-block-start", "overflow-clip-margin-block-end":
			applyLogicalOverflowClipMargin(style, prop, vals)
		}
		return true
	}

	return false
}

func setOverflowClipMarginSide(style *ResolvedStyle, side string, v float64) {
	switch side {
	case "top":
		style.editContainment().OverflowClipMarginTop = v
	case "right":
		style.editContainment().OverflowClipMarginRight = v
	case "bottom":
		style.editContainment().OverflowClipMarginBottom = v
	case "left":
		style.editContainment().OverflowClipMarginLeft = v
	}
}

func applyLogicalOverflowClipMargin(style *ResolvedStyle, prop string, vals []float64) {
	wm := style.positioning().WritingMode
	rtl := style.positioning().Direction == cssDirectionRTL

	bStart, bEnd := "top", "bottom"
	iStart, iEnd := "left", "right"
	if rtl {
		iStart, iEnd = "right", "left"
	}

	switch wm {
	case "vertical-rl", "sideways-rl":
		bStart, bEnd = "right", "left"
		iStart, iEnd = "top", "bottom"
		if rtl {
			iStart, iEnd = "bottom", "top"
		}
	case "vertical-lr", "sideways-lr":
		bStart, bEnd = "left", "right"
		iStart, iEnd = "top", "bottom"
		if rtl {
			iStart, iEnd = "bottom", "top"
		}
	}

	second := vals[0]
	if len(vals) >= 2 {
		second = vals[1]
	}

	switch prop {
	case "overflow-clip-margin-inline":
		setOverflowClipMarginSide(style, iStart, vals[0])
		setOverflowClipMarginSide(style, iEnd, second)
	case "overflow-clip-margin-inline-start":
		setOverflowClipMarginSide(style, iStart, vals[0])
	case "overflow-clip-margin-inline-end":
		setOverflowClipMarginSide(style, iEnd, vals[0])
	case "overflow-clip-margin-block":
		setOverflowClipMarginSide(style, bStart, vals[0])
		setOverflowClipMarginSide(style, bEnd, second)
	case "overflow-clip-margin-block-start":
		setOverflowClipMarginSide(style, bStart, vals[0])
	case "overflow-clip-margin-block-end":
		setOverflowClipMarginSide(style, bEnd, vals[0])
	}
}

func parseAdvancedLength(val string, fsize float64) float64 {
	if v, ok := parseAdvancedLengthOK(val, fsize); ok {
		return v
	}
	return 0
}

func parseAdvancedLengthOK(val string, fsize float64) (float64, bool) {
	if v, unit, ok := css.ParseLength(val); ok {
		switch unit {
		case "px":
			return v * 0.75, true
		case "pt":
			return v, true
		case "em", "rem":
			return v * fsize, true
		case "in":
			return v * 72.0, true
		case "mm":
			return v * 72.0 / 25.4, true
		case "cm":
			return v * 72.0 / 2.54, true
		default:
			return v, true
		}
	}
	return 0, false
}

func parseOverflowClipMarginLengths(val string, fsize float64) []float64 {
	toks := strings.Fields(val)
	out := make([]float64, 0, 4)
	for _, tok := range toks {
		low := strings.ToLower(tok)
		if low == "content-box" || low == "padding-box" || low == "border-box" ||
			low == "fill-box" || low == "stroke-box" || low == "view-box" {
			continue
		}
		if v, ok := parseAdvancedLengthOK(tok, fsize); ok {
			out = append(out, v)
			if len(out) >= 4 {
				break
			}
		}
	}
	return out
}
