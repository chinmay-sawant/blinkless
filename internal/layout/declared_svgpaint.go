package layout

import (
	"strings"
)

// Property names of the svgpaint group: the CSS Fill and Stroke Module 3
// longhands that the pinned SVG spec set does not have (fill-color,
// fill-image, stroke-color, stroke-image and their layer, box and dash
// partners). The engine stores and exports each as computed text on
// Box.Declared. The four paint names also reach the SVG the rasterizer
// reads (see svg_paint_ext.go).
const (
	declPropFillBreak        = "fill-break"
	declPropFillColor        = "fill-color"
	declPropFillImage        = "fill-image"
	declPropFillOrigin       = "fill-origin"
	declPropFillPosition     = "fill-position"
	declPropFillRepeat       = "fill-repeat"
	declPropFillSize         = "fill-size"
	declPropStrokeAlign      = "stroke-align"
	declPropStrokeAlignment  = "stroke-alignment"
	declPropStrokeBreak      = "stroke-break"
	declPropStrokeColor      = "stroke-color"
	declPropStrokeDashCorner = "stroke-dash-corner"
	declPropStrokeDashJust   = "stroke-dash-justify"
	declPropStrokeDashAdjust = "stroke-dashadjust"
	declPropStrokeDashCorn2  = "stroke-dashcorner"
	declPropStrokeImage      = "stroke-image"
	declPropStrokeOrigin     = "stroke-origin"
	declPropStrokePosition   = "stroke-position"
	declPropStrokeRepeat     = "stroke-repeat"
	declPropStrokeSize       = "stroke-size"
)

// declaredGroupSvgPaint names the group.
const declaredGroupSvgPaint = "svgpaint"

// declaredSvgPaintNames lists the stored svgpaint properties. All of them
// inherit, like fill and stroke.
func declaredSvgPaintNames() []string {
	return []string{
		declPropFillBreak, declPropFillColor, declPropFillImage, declPropFillOrigin,
		declPropFillPosition, declPropFillRepeat, declPropFillSize,
		declPropStrokeAlign, declPropStrokeAlignment, declPropStrokeBreak, declPropStrokeColor,
		declPropStrokeDashCorner, declPropStrokeDashJust, declPropStrokeDashAdjust,
		declPropStrokeDashCorn2, declPropStrokeImage, declPropStrokeOrigin,
		declPropStrokePosition, declPropStrokeRepeat, declPropStrokeSize,
	}
}

// declaredSvgPaintProp reports whether prop belongs to the svgpaint group.
func declaredSvgPaintProp(prop string) bool {
	switch prop {
	case declPropFillBreak, declPropFillColor, declPropFillImage, declPropFillOrigin,
		declPropFillPosition, declPropFillRepeat, declPropFillSize,
		declPropStrokeAlign, declPropStrokeAlignment, declPropStrokeBreak, declPropStrokeColor,
		declPropStrokeDashCorner, declPropStrokeDashJust, declPropStrokeDashAdjust,
		declPropStrokeDashCorn2, declPropStrokeImage, declPropStrokeOrigin,
		declPropStrokePosition, declPropStrokeRepeat, declPropStrokeSize:
		return true
	}

	return false
}

// declaredSvgPaintField returns the stored field of a svgpaint property.
func declaredSvgPaintField(store *declaredStyle, prop string) *string {
	if field := declaredSvgPaintFillField(store, prop); field != nil {
		return field
	}

	return declaredSvgPaintStrokeField(store, prop)
}

func declaredSvgPaintFillField(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropFillBreak:
		return &store.FillBreak
	case declPropFillColor:
		return &store.FillColor
	case declPropFillImage:
		return &store.FillImage
	case declPropFillOrigin:
		return &store.FillOrigin
	case declPropFillPosition:
		return &store.FillPosition
	case declPropFillRepeat:
		return &store.FillRepeat
	case declPropFillSize:
		return &store.FillSize
	}

	return nil
}

func declaredSvgPaintStrokeField(store *declaredStyle, prop string) *string {
	switch prop {
	case declPropStrokeAlign:
		return &store.StrokeAlign
	case declPropStrokeAlignment:
		return &store.StrokeAlignment
	case declPropStrokeBreak:
		return &store.StrokeBreak
	case declPropStrokeColor:
		return &store.StrokeColor
	case declPropStrokeDashCorner:
		return &store.StrokeDashCorner
	case declPropStrokeDashJust:
		return &store.StrokeDashJustify
	case declPropStrokeDashAdjust:
		return &store.StrokeDashAdjust
	case declPropStrokeDashCorn2:
		return &store.StrokeDashCorner2
	case declPropStrokeImage:
		return &store.StrokeImage
	case declPropStrokeOrigin:
		return &store.StrokeOrigin
	case declPropStrokePosition:
		return &store.StrokePosition
	case declPropStrokeRepeat:
		return &store.StrokeRepeat
	case declPropStrokeSize:
		return &store.StrokeSize
	}

	return nil
}

// normalizeSvgPaintDeclared checks and normalizes the value of one svgpaint
// property. It returns the canonical text, or false for an invalid value.
func normalizeSvgPaintDeclared(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}

	boxes := []string{"match-parent", "fill-box", "stroke-box", "content-box", "padding-box", "border-box"}

	switch prop {
	case declPropFillBreak, declPropStrokeBreak:
		return navOneKeyword(text, []string{"bounding-box", "slice", "clone"})
	case declPropFillColor:
		return svgPaintColorText(text)
	case declPropStrokeColor:
		return svgPaintList(text, svgPaintColorText)
	case declPropFillImage, declPropStrokeImage:
		return svgPaintList(text, svgPaintLayer)
	case declPropFillOrigin, declPropStrokeOrigin:
		return navOneKeyword(text, boxes)
	case declPropFillPosition, declPropStrokePosition:
		return svgPaintList(text, svgPaintPosition)
	case declPropFillRepeat, declPropStrokeRepeat:
		return svgPaintList(text, svgPaintRepeat)
	case declPropFillSize, declPropStrokeSize:
		return svgPaintList(text, svgPaintSize)
	case declPropStrokeAlign:
		return navOneKeyword(text, []string{"center", "inset", "outset"})
	case declPropStrokeAlignment:
		return navOneKeyword(text, []string{"center", "inner", "outer"})
	case declPropStrokeDashCorner, declPropStrokeDashCorn2:
		return draftNoneOrLength(text)
	case declPropStrokeDashJust:
		return svgDashJustify(text)
	case declPropStrokeDashAdjust:
		return svgDashAdjust(text)
	}

	return "", false
}

// svgPaintList reads a comma list and normalizes every item with one. An
// empty item makes the whole list invalid.
func svgPaintList(text string, item func(string) (string, bool)) (string, bool) {
	parts := splitCommaRespectParens(text)
	if len(parts) == 0 || topLevelCommas(text) != len(parts)-1 {
		return "", false
	}

	out := make([]string, 0, len(parts))

	for _, part := range parts {
		norm, ok := item(part)
		if !ok {
			return "", false
		}

		out = append(out, norm)
	}

	return strings.Join(out, ", "), true
}

// topLevelCommas counts the commas outside parentheses, so a gradient's own
// arguments do not read as list separators.
func topLevelCommas(text string) int {
	depth, count := 0, 0

	for _, char := range text {
		switch {
		case char == '(':
			depth++
		case char == ')' && depth > 0:
			depth--
		case char == ',' && depth == 0:
			count++
		}
	}

	return count
}

// svgPaintColorText accepts one color the engine can read, kept as written but
// lowercase.
func svgPaintColorText(text string) (string, bool) {
	if _, ok := parseUsedColor(text, [3]float64{}); !ok {
		return "", false
	}

	return strings.ToLower(text), true
}

// svgPaintLayer accepts one <paint>: none, context-fill, context-stroke, a
// CSS gradient, a color, or url(...) with an optional none or color fallback.
func svgPaintLayer(text string) (string, bool) {
	lower := strings.ToLower(text)

	switch lower {
	case "none", "context-fill", "context-stroke":
		return lower, true
	}

	// A CSS gradient is an <image>, which <paint> allows. It paints HTML text
	// (text_fill.go); an SVG shape has no equivalent and keeps its color.
	if isGradientFunc(text) {
		if gradientParses(text) {
			return text, true
		}

		return "", false
	}

	if strings.HasPrefix(lower, "url(") {
		end := strings.Index(text, ")")
		if end < 0 {
			return "", false
		}

		rest := strings.TrimSpace(text[end+1:])
		if rest == "" {
			return text, true
		}

		if fallback, ok := svgPaintLayer(rest); ok && !strings.HasPrefix(fallback, "url(") {
			return text[:end+1] + " " + fallback, true
		}

		return "", false
	}

	return svgPaintColorText(text)
}

// svgLengthPercentToken reports whether token is a length or a percentage. A
// bare 0 counts as a length.
func svgLengthPercentToken(token string) bool {
	number, unit, ok := shapesNumberUnit(token)
	if !ok {
		return false
	}

	switch {
	case unit == "":
		return number == 0
	case unit == "%":
		return true
	}

	return shapesLengthUnit(unit)
}

// svgPaintPosition accepts one to four position tokens: keywords, lengths and
// percentages.
func svgPaintPosition(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 0 || len(fields) > 4 {
		return "", false
	}

	for _, token := range fields {
		if !isOneOf(token, "left", "right", "top", "bottom", "center") && !svgLengthPercentToken(token) {
			return "", false
		}
	}

	return strings.Join(fields, " "), true
}

// svgPaintRepeat accepts one <repeat-style>: repeat-x, repeat-y, or one or
// two of repeat, space, round and no-repeat.
func svgPaintRepeat(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))

	switch len(fields) {
	case 1:
		if isOneOf(fields[0], "repeat-x", "repeat-y", "repeat", "space", "round", "no-repeat") {
			return fields[0], true
		}
	case 2:
		for _, token := range fields {
			if !isOneOf(token, "repeat", "space", "round", "no-repeat") {
				return "", false
			}
		}

		return strings.Join(fields, " "), true
	}

	return "", false
}

// svgPaintSize accepts one <bg-size>: cover, contain, or one or two of auto,
// non-negative lengths and percentages.
func svgPaintSize(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))

	if len(fields) == 1 && isOneOf(fields[0], "cover", "contain") {
		return fields[0], true
	}

	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	for _, token := range fields {
		if token == "auto" {
			continue
		}

		if number, _, ok := shapesNumberUnit(token); !ok || number < 0 || !svgLengthPercentToken(token) {
			return "", false
		}
	}

	return strings.Join(fields, " "), true
}

// svgDashJustify accepts none, or stretch | compress and dashes | gaps in
// either order, each group at most once.
func svgDashJustify(text string) (string, bool) {
	lower := strings.ToLower(text)
	if lower == "none" {
		return lower, true
	}

	var mode, target string

	for _, token := range strings.Fields(lower) {
		switch {
		case isOneOf(token, "stretch", "compress") && mode == "":
			mode = token
		case isOneOf(token, "dashes", "gaps") && target == "":
			target = token
		default:
			return "", false
		}
	}

	parts := make([]string, 0, 2)

	for _, part := range []string{mode, target} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " "), len(parts) > 0
}

// svgDashAdjust accepts none, or stretch | compress with an optional
// dashes | gaps.
func svgDashAdjust(text string) (string, bool) {
	fields := strings.Fields(strings.ToLower(text))

	switch {
	case len(fields) == 1 && isOneOf(fields[0], "none", "stretch", "compress"):
		return fields[0], true
	case len(fields) == 2 && isOneOf(fields[0], "stretch", "compress") && isOneOf(fields[1], "dashes", "gaps"):
		return fields[0] + " " + fields[1], true
	}

	return "", false
}

// svgPaintFirst returns the first item of a stored comma list.
func svgPaintFirst(text string) string {
	parts := splitCommaRespectParens(text)
	if len(parts) == 0 {
		return ""
	}

	return strings.TrimSpace(parts[0])
}

// svgPaintAttrAlpha turns one stored paint item into the value of an SVG fill
// or stroke attribute, or "" when the rasterizer has no equivalent, plus the
// alpha of a color item. Only a same-document url(#id) reference can paint: the
// rasterizer loads no external image for a paint server.
//
// The attribute value is always a hex color the rasterizer reads (the engine's
// color syntaxes, space-separated rgb() and hsl() among them, are resolved
// here); the alpha travels as the fill-opacity or stroke-opacity attribute,
// which the rasterizer honors. It is 1 for everything that is not a color.
func svgPaintAttrAlpha(item string) (string, float64) {
	switch {
	case item == "", strings.HasPrefix(item, "context-"):
		return "", 1
	case item == "none", strings.HasPrefix(item, "url(#"):
		return item, 1
	case strings.HasPrefix(item, "url("):
		return "", 1
	}

	color, alpha, ok := parseUsedColorAlpha(item, [3]float64{})
	if !ok {
		return "", 1
	}

	return cssColorHex(color), alpha
}
