package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// Logical edge mapping follows the same conventions as the margin/padding
// handlers in style_logical_box.go: writing-mode chooses which physical
// edges the block and inline axes run along, and direction flips only the
// inline axis. Direction and writing-mode are already resolved when this
// handler runs: applyRestProps applies them first (style_cascade.go
// restShorthandProps), ahead of every border property.

func logicalBlockStartEdge(style *ResolvedStyle) string {
	switch style.positioning().WritingMode {
	case writingModeVerticalRL:
		return "right"
	case writingModeVerticalLR:
		return "left"
	default:
		return "top"
	}
}

func logicalInlineStartEdge(style *ResolvedStyle) string {
	if isVerticalWritingMode(style.positioning().WritingMode) {
		if style.positioning().Direction == cssDirectionRTL {
			return "bottom"
		}

		return "top"
	}

	if style.positioning().Direction == cssDirectionRTL {
		return "right"
	}

	return "left"
}

func logicalOppositeEdge(edge string) string {
	switch edge {
	case "top":
		return "bottom"
	case "bottom":
		return "top"
	case "left":
		return "right"
	default:
		return "left"
	}
}

func logicalRadiusCorner(style *ResolvedStyle, corner string) (*float64, *float64) {
	blockStart := logicalBlockStartEdge(style)
	inlineStart := logicalInlineStartEdge(style)

	var blockEdge, inlineEdge string

	switch corner {
	case "start-start":
		blockEdge, inlineEdge = blockStart, inlineStart
	case "start-end":
		blockEdge, inlineEdge = blockStart, logicalOppositeEdge(inlineStart)
	case "end-start":
		blockEdge, inlineEdge = logicalOppositeEdge(blockStart), inlineStart
	case "end-end":
		blockEdge, inlineEdge = logicalOppositeEdge(blockStart), logicalOppositeEdge(inlineStart)
	default:
		return nil, nil
	}

	return physicalRadiusCorner(style, blockEdge, inlineEdge)
}

// physicalRadiusCorner maps a (block edge, inline edge) pair, which is
// always one horizontal and one vertical physical edge, to the corner
// radius fields for that corner.
func physicalRadiusCorner(style *ResolvedStyle, blockEdge, inlineEdge string) (*float64, *float64) {
	switch {
	case blockEdge == "top" && inlineEdge == "left", blockEdge == "left" && inlineEdge == "top":
		return &style.bordersGroup.BorderRadiusTopLeft, &style.bordersGroup.BorderRadiusTopLeftY
	case blockEdge == "top" && inlineEdge == "right", blockEdge == "right" && inlineEdge == "top":
		return &style.bordersGroup.BorderRadiusTopRight, &style.bordersGroup.BorderRadiusTopRightY
	case blockEdge == "bottom" && inlineEdge == "left", blockEdge == "left" && inlineEdge == "bottom":
		return &style.bordersGroup.BorderRadiusBottomLeft, &style.bordersGroup.BorderRadiusBottomLeftY
	case blockEdge == "bottom" && inlineEdge == "right", blockEdge == "right" && inlineEdge == "bottom":
		return &style.bordersGroup.BorderRadiusBottomRight, &style.bordersGroup.BorderRadiusBottomRightY
	default:
		return nil, nil
	}
}

// applyLogicalRadiusLonghand handles CSS logical corner radii and logical side radii.
func applyLogicalRadiusLonghand(style *ResolvedStyle, prop, value string, fsize float64) bool {
	// Detach the border group once: every pointer below points into it, and a
	// second editBorders call on a style without an arena would copy it again.
	style.editBorders()

	switch prop {
	case "border-start-start-radius":
		dx, dy := logicalRadiusCorner(style, "start-start")
		if dx != nil {
			setCornerRadius(style.bordersGroup, dx, dy, value, fsize)
		}
	case "border-start-end-radius":
		dx, dy := logicalRadiusCorner(style, "start-end")
		if dx != nil {
			setCornerRadius(style.bordersGroup, dx, dy, value, fsize)
		}
	case "border-end-start-radius":
		dx, dy := logicalRadiusCorner(style, "end-start")
		if dx != nil {
			setCornerRadius(style.bordersGroup, dx, dy, value, fsize)
		}
	case "border-end-end-radius":
		dx, dy := logicalRadiusCorner(style, "end-end")
		if dx != nil {
			setCornerRadius(style.bordersGroup, dx, dy, value, fsize)
		}
	case "border-block-start-radius":
		d1x, d1y := logicalRadiusCorner(style, "start-start")
		d2x, d2y := logicalRadiusCorner(style, "start-end")
		if d1x != nil && d2x != nil {
			setCornerRadius(style.bordersGroup, d1x, d1y, value, fsize)
			setCornerRadius(style.bordersGroup, d2x, d2y, value, fsize)
		}
	case "border-block-end-radius":
		d1x, d1y := logicalRadiusCorner(style, "end-start")
		d2x, d2y := logicalRadiusCorner(style, "end-end")
		if d1x != nil && d2x != nil {
			setCornerRadius(style.bordersGroup, d1x, d1y, value, fsize)
			setCornerRadius(style.bordersGroup, d2x, d2y, value, fsize)
		}
	case "border-inline-start-radius":
		d1x, d1y := logicalRadiusCorner(style, "start-start")
		d2x, d2y := logicalRadiusCorner(style, "end-start")
		if d1x != nil && d2x != nil {
			setCornerRadius(style.bordersGroup, d1x, d1y, value, fsize)
			setCornerRadius(style.bordersGroup, d2x, d2y, value, fsize)
		}
	case "border-inline-end-radius":
		d1x, d1y := logicalRadiusCorner(style, "start-end")
		d2x, d2y := logicalRadiusCorner(style, "end-end")
		if d1x != nil && d2x != nil {
			setCornerRadius(style.bordersGroup, d1x, d1y, value, fsize)
			setCornerRadius(style.bordersGroup, d2x, d2y, value, fsize)
		}
	default:
		return false
	}

	return true
}

// logicalBorderSidePtr returns the physical border field for a logical
// side ("block-start", "block-end", "inline-start", or "inline-end").
func logicalBorderSidePtr(style *ResolvedStyle, side string) *border {
	var edge string

	switch side {
	case "block-start":
		edge = logicalBlockStartEdge(style)
	case "block-end":
		edge = logicalOppositeEdge(logicalBlockStartEdge(style))
	case "inline-start":
		edge = logicalInlineStartEdge(style)
	case "inline-end":
		edge = logicalOppositeEdge(logicalInlineStartEdge(style))
	default:
		return nil
	}

	switch edge {
	case "top":
		return &style.bordersGroup.BorderTop
	case "right":
		return &style.bordersGroup.BorderRight
	case "bottom":
		return &style.bordersGroup.BorderBottom
	default:
		return &style.bordersGroup.BorderLeft
	}
}

func validLogicalBorderWidthToken(token string) bool {
	switch token {
	case thinKeyword, mediumKeyword, thickKeyword:
		return true
	}

	length, _, ok := css.ParseLength(token)

	return ok && length >= 0
}

func validLogicalBorderStyleToken(token string) bool {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case solidKeyword, borderStyleDashed, borderStyleDotted, cssDisplayNone, overflowHidden,
		"double", "groove", "ridge", "inset", "outset":
		return true
	default:
		return false
	}
}

// logicalBorderPairTokens splits a 1- or 2-token logical pair value. More
// tokens (or none) report false so the caller leaves every side alone.
func logicalBorderPairTokens(value string) (string, string, bool) {
	var tok [4]string

	count := splitSpaceTokens(value, tok[:])
	if count == 0 || count > 2 {
		return "", "", false
	}

	if count == 1 {
		return tok[0], tok[0], true
	}

	return tok[0], tok[1], true
}

func setLogicalBorderWidth(side *border, token string, fsize float64) {
	side.Width = borderWidth(token, fsize)
	side.PaintWidth = borderPaintWidth(token, fsize)
}

// validLogicalBorderShorthand reports whether every token of a border
// shorthand classifies as a style, width, or color. parseBorder alone is
// lenient (an unknown token paints a 1pt solid black edge), so the
// logical handler validates first and leaves the side untouched on junk.
func validLogicalBorderShorthand(style *ResolvedStyle, value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}

	if strings.EqualFold(trimmed, cssDisplayNone) || trimmed == "0" {
		return true
	}

	for start := 0; ; {
		token, next, ok := nextSpaceToken(trimmed, start)
		if !ok {
			return true
		}

		// A token is valid as a border-style keyword (hidden included), a
		// width, or a color; anything else rejects the shorthand.
		if !validLogicalBorderStyleToken(token) && !validLogicalBorderWidthToken(token) {
			if _, parsed := parseUsedColor(token, style.Color); !parsed {
				return false
			}
		}

		start = next
	}
}

// applyLogicalBorderProps handles the logical border edges, their
// width/style/color longhands, and the border-block/border-inline
// shorthands at resolved-style time, when direction and writing-mode are
// known. Pair longhands (border-block-width and kin) take one value for
// both sides or two values in start/end order.
//
// Wiring (integrator, shared files): style_cascade.go expandLogicalBorder
// must stop freezing these to horizontal-ltr physical properties, and
// style_properties.go applyBorderGroup must route them here instead of
// returning false. Until then the cascade expansion wins and this handler
// is unreachable from the public pipeline.
func applyLogicalBorderProps(style *ResolvedStyle, prop, value string, fsize float64) bool {
	// Detach the border group once: every side pointer below points into it.
	style.editBorders()

	switch prop {
	case cssPropBorderBlock, cssPropBorderBlockStart, cssPropBorderBlockEnd,
		cssPropBorderInline, cssPropBorderInlineStart, cssPropBorderInlineEnd:
		if !validLogicalBorderShorthand(style, value) {
			return true
		}

		switch prop {
		case cssPropBorderBlock:
			setBorderSide(style, logicalBorderSidePtr(style, "block-start"), value, fsize)
			setBorderSide(style, logicalBorderSidePtr(style, "block-end"), value, fsize)
		case cssPropBorderBlockStart:
			setBorderSide(style, logicalBorderSidePtr(style, "block-start"), value, fsize)
		case cssPropBorderBlockEnd:
			setBorderSide(style, logicalBorderSidePtr(style, "block-end"), value, fsize)
		case cssPropBorderInline:
			setBorderSide(style, logicalBorderSidePtr(style, "inline-start"), value, fsize)
			setBorderSide(style, logicalBorderSidePtr(style, "inline-end"), value, fsize)
		case cssPropBorderInlineStart:
			setBorderSide(style, logicalBorderSidePtr(style, "inline-start"), value, fsize)
		case cssPropBorderInlineEnd:
			setBorderSide(style, logicalBorderSidePtr(style, "inline-end"), value, fsize)
		}

		return true
	case cssPropBorderBlockWidth, cssPropBorderBlockStartWidth, cssPropBorderBlockEndWidth,
		cssPropBorderInlineWidth, cssPropBorderInlineStartWidth, cssPropBorderInlineEndWidth:
		return applyLogicalBorderWidth(style, prop, value, fsize)
	case cssPropBorderBlockStyle, cssPropBorderBlockStartStyle, cssPropBorderBlockEndStyle,
		cssPropBorderInlineStyle, cssPropBorderInlineStartStyle, cssPropBorderInlineEndStyle:
		return applyLogicalBorderStyle(style, prop, value)
	case cssPropBorderBlockColor, cssPropBorderBlockStartColor, cssPropBorderBlockEndColor,
		cssPropBorderInlineColor, cssPropBorderInlineStartColor, cssPropBorderInlineEndColor:
		return applyLogicalBorderColor(style, prop, value)
	default:
		return false
	}
}

// logicalBorderPairSides returns the start and end side pointers for a
// pair property, or the single side twice handled by the caller. pair
// reports whether prop is the two-side form.
func logicalBorderWidthSides(style *ResolvedStyle, prop string) (start, end *border, pair, handled bool) {
	switch prop {
	case cssPropBorderBlockWidth:
		return logicalBorderSidePtr(style, "block-start"), logicalBorderSidePtr(style, "block-end"), true, true
	case cssPropBorderBlockStartWidth:
		return logicalBorderSidePtr(style, "block-start"), nil, false, true
	case cssPropBorderBlockEndWidth:
		return logicalBorderSidePtr(style, "block-end"), nil, false, true
	case cssPropBorderInlineWidth:
		return logicalBorderSidePtr(style, "inline-start"), logicalBorderSidePtr(style, "inline-end"), true, true
	case cssPropBorderInlineStartWidth:
		return logicalBorderSidePtr(style, "inline-start"), nil, false, true
	case cssPropBorderInlineEndWidth:
		return logicalBorderSidePtr(style, "inline-end"), nil, false, true
	default:
		return nil, nil, false, false
	}
}

func applyLogicalBorderWidth(style *ResolvedStyle, prop, value string, fsize float64) bool {
	startSide, endSide, pair, handled := logicalBorderWidthSides(style, prop)
	if !handled {
		return false
	}

	if pair {
		startTok, endTok, ok := logicalBorderPairTokens(value)
		if !ok || !validLogicalBorderWidthToken(startTok) || !validLogicalBorderWidthToken(endTok) {
			return true
		}

		setLogicalBorderWidth(startSide, startTok, fsize)
		setLogicalBorderWidth(endSide, endTok, fsize)

		return true
	}

	token := strings.TrimSpace(value)
	if !validLogicalBorderWidthToken(token) {
		return true
	}

	setLogicalBorderWidth(startSide, token, fsize)

	return true
}

func applyLogicalBorderStyle(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case cssPropBorderBlockStyle:
		startTok, endTok, ok := logicalBorderPairTokens(value)
		if !ok || !validLogicalBorderStyleToken(startTok) || !validLogicalBorderStyleToken(endTok) {
			return true
		}

		setBorderStyleSide(logicalBorderSidePtr(style, "block-start"), startTok)
		setBorderStyleSide(logicalBorderSidePtr(style, "block-end"), endTok)
	case cssPropBorderBlockStartStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "block-start"), value)
		}
	case cssPropBorderBlockEndStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "block-end"), value)
		}
	case cssPropBorderInlineStyle:
		startTok, endTok, ok := logicalBorderPairTokens(value)
		if !ok || !validLogicalBorderStyleToken(startTok) || !validLogicalBorderStyleToken(endTok) {
			return true
		}

		setBorderStyleSide(logicalBorderSidePtr(style, "inline-start"), startTok)
		setBorderStyleSide(logicalBorderSidePtr(style, "inline-end"), endTok)
	case cssPropBorderInlineStartStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "inline-start"), value)
		}
	case cssPropBorderInlineEndStyle:
		if validLogicalBorderStyleToken(value) {
			setBorderStyleSide(logicalBorderSidePtr(style, "inline-end"), value)
		}
	default:
		return false
	}

	return true
}

func applyLogicalBorderPairColor(style *ResolvedStyle, startKind, endKind, value string) bool {
	startTok, endTok, ok := logicalBorderPairTokens(value)
	if !ok {
		return true
	}

	if _, _, parsed := parseUsedColorAlpha(startTok, style.Color); !parsed {
		return true
	}

	if _, _, parsed := parseUsedColorAlpha(endTok, style.Color); !parsed {
		return true
	}

	setBorderColor(logicalBorderSidePtr(style, startKind), startTok, style.Color)
	setBorderColor(logicalBorderSidePtr(style, endKind), endTok, style.Color)

	return true
}

func applyLogicalBorderOneColor(style *ResolvedStyle, kind, value string) bool {
	token := strings.TrimSpace(value)
	if _, _, parsed := parseUsedColorAlpha(token, style.Color); parsed {
		setBorderColor(logicalBorderSidePtr(style, kind), token, style.Color)
	}

	return true
}

func applyLogicalBorderColor(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case cssPropBorderBlockColor:
		return applyLogicalBorderPairColor(style, "block-start", "block-end", value)
	case cssPropBorderBlockStartColor:
		return applyLogicalBorderOneColor(style, "block-start", value)
	case cssPropBorderBlockEndColor:
		return applyLogicalBorderOneColor(style, "block-end", value)
	case cssPropBorderInlineColor:
		return applyLogicalBorderPairColor(style, "inline-start", "inline-end", value)
	case cssPropBorderInlineStartColor:
		return applyLogicalBorderOneColor(style, "inline-start", value)
	case cssPropBorderInlineEndColor:
		return applyLogicalBorderOneColor(style, "inline-end", value)
	default:
		return false
	}
}
