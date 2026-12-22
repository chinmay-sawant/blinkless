package layout

import "strings"

// Line styles a gap rule paints beyond the outline set.
const (
	ruleStyleGroove = "groove"
	ruleStyleRidge  = "ridge"
	ruleStyleInset  = "inset"
	ruleStyleOutset = "outset"
)

// parseGapRuleStyle accepts every <line-style> a column or row rule takes.
// hidden paints nothing, the same as none.
func parseGapRuleStyle(value string) (string, bool) {
	low := strings.ToLower(strings.TrimSpace(value))

	switch low {
	case borderStyleDouble, ruleStyleGroove, ruleStyleRidge, ruleStyleInset, ruleStyleOutset:
		return low, true
	case overflowHidden:
		return cssDisplayNone, true
	}

	return parseOutlineStyle(low)
}

// gapRuleShorthandStyle returns the line style a rule shorthand names, so the
// styles the outline grammar does not know are kept.
func gapRuleShorthandStyle(value, fallback string) string {
	for start := 0; ; {
		token, next, ok := nextSpaceToken(value, start)
		if !ok {
			return fallback
		}

		if ruleStyle, parsed := parseGapRuleStyle(token); parsed {
			fallback = ruleStyle
		}

		start = next
	}
}

// columnRuleShorthandValueAccepted is the border shorthand grammar plus the
// line styles borders do not take.
func columnRuleShorthandValueAccepted(value string) bool {
	var tokens [4]string

	count := splitSpaceTokens(value, tokens[:])
	if count == 0 || count > len(tokens) {
		return false
	}

	for _, token := range tokens[:count] {
		if _, isStyle := parseGapRuleStyle(token); !isStyle && !borderTokenRecognized(token) && token != "0" {
			return false
		}
	}

	return true
}

// expandColumnRuleDeclaration splits column-rule into its longhands so that
// source order decides between the shorthand and a longhand. A var() value
// stays whole until substitution.
func expandColumnRuleDeclaration(prop, value string) ([]logicalPropDecl, bool) {
	if prop != "column-rule" || containsVarFunc(value) || !columnRuleShorthandValueAccepted(value) {
		return nil, false
	}

	width, ruleStyle, color := mediumKeyword, cssDisplayNone, currentColorKeyword

	for start := 0; ; {
		token, next, ok := nextSpaceToken(value, start)
		if !ok {
			break
		}

		if _, isStyle := parseGapRuleStyle(token); isStyle {
			ruleStyle = token
		} else if _, isWidth := parseOutlineWidth(token, 0); isWidth {
			width = token
		} else {
			color = token
		}

		start = next
	}

	return []logicalPropDecl{
		{prop: "column-rule-width", val: width},
		{prop: "column-rule-style", val: ruleStyle},
		{prop: "column-rule-color", val: color},
	}, true
}

// emitColumnRuleLine paints one vertical column rule stroke centred on posX
// with the rule's used color and alpha.
func (e *engine) emitColumnRuleLine(style *ResolvedStyle, posX, posY, height, width float64) {
	cols := style.columns()

	color, clearAlpha := cols.ColumnRuleColor, cols.ColumnRuleClear
	if !cols.ColumnRuleColorSet {
		color, clearAlpha = style.Color, style.inlineText().ColorClear
	}

	if clearAlpha >= 1 {
		return
	}

	prev := e.lineClear
	e.lineClear = clearAlpha
	e.emitGapRuleLine(posX, posY, 0, height, width, cols.ColumnRuleStyle, color)
	e.lineClear = prev
}

// emitGapRuleLine paints a vertical (boxW 0) or horizontal rule centred on its
// position. double is two strokes of a third of the width; groove, ridge,
// inset and outset are two half strokes in two shades.
func (e *engine) emitGapRuleLine(posX, posY, boxW, boxH, width float64, style string, color [3]float64) {
	if width <= 0 || (boxW <= 0 && boxH <= 0) {
		return
	}

	first, second := color, color

	var offset, stroke float64

	switch style {
	case borderStyleDouble:
		offset, stroke = width/3, width/3
	case ruleStyleGroove, ruleStyleOutset:
		first, second = ruleShades(color)
		offset, stroke = width/4, width/2
	case ruleStyleRidge, ruleStyleInset:
		second, first = ruleShades(color)
		offset, stroke = width/4, width/2
	case solidKeyword:
		stroke = width
	default:
		e.emitBorderLine(posX, posY, boxW, boxH, width, style, color[0], color[1], color[2])

		return
	}

	offX, offY := offset, 0.0
	if boxW > 0 {
		offX, offY = 0, offset
	}

	e.emitRuleStroke(posX-offX, posY-offY, boxW, boxH, stroke, first)

	if offset > 0 {
		e.emitRuleStroke(posX+offX, posY+offY, boxW, boxH, stroke, second)
	}
}

func (e *engine) emitRuleStroke(posX, posY, boxW, boxH, width float64, color [3]float64) {
	e.add(gridSegOp(GridSeg{
		X: posX, Y: posY, W: boxW, H: boxH, Width: width,
		R: color[0], G: color[1], B: color[2], LineInset: LineInsetCaps,
	}))
}

// ruleShades returns the dark and light shades of a 3D line style, matching
// Chrome: the light side is the color itself, except that a near-black color
// is lifted so the two sides stay apart.
func ruleShades(color [3]float64) ([3]float64, [3]float64) {
	const step = 0.33

	peak := max(color[0], color[1], color[2])
	if peak <= step {
		lifted := [3]float64{step, step, step}
		if peak > 0 {
			scale := (peak + step) / peak
			lifted = [3]float64{color[0] * scale, color[1] * scale, color[2] * scale}
		}

		return color, lifted
	}

	scale := (peak - step) / peak

	return [3]float64{color[0] * scale, color[1] * scale, color[2] * scale}, color
}
