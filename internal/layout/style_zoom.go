package layout

import (
	"math"
	"strconv"
	"strings"
)

// applyZoomProps owns the zoom property. A number or percentage at or above
// zero is stored as a factor (0 and 0% become 1, per css-viewport). A negative
// number, a negative percentage, or any other token is ignored so an earlier
// valid factor stays in place. This does not write Options.Zoom.
func applyZoomProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	parent *ResolvedStyle, _ bool,
) bool {
	if prop != "zoom" {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case inheritKeyword:
		if parent != nil {
			style.editGeometry().Zoom = elementZoom(parent)
		}

		return true
	case cssKeywordInitial, cssKeywordUnset, cssKeywordRevert, stringSetRevertLayer:
		style.editGeometry().Zoom = 1

		return true
	}

	factor, ok := parseZoomFactor(value)
	if !ok {
		return true
	}

	style.editGeometry().Zoom = factor

	return true
}

// zoomDeclarationAccepted reports whether value is a legal zoom. Every other
// property keeps the default-accept rule of the cascade gate.
func zoomDeclarationAccepted(prop, value string) bool {
	if prop != "zoom" {
		return true
	}

	_, ok := parseZoomFactor(value)

	return ok
}

// parseZoomFactor accepts one non-negative number or percentage.
// 150% is 1.5. 0 and 0% are 1. Anything else is rejected.
func parseZoomFactor(raw string) (float64, bool) {
	fields := strings.Fields(strings.ToLower(raw))
	if len(fields) != 1 {
		return 0, false
	}

	if fields[0] == "normal" {
		return 1, true
	}

	token := fields[0]
	if before, percent := strings.CutSuffix(token, "%"); percent {
		return zoomNumber(before, true)
	}

	return zoomNumber(token, false)
}

func zoomNumber(raw string, percentage bool) (float64, bool) {
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || number < 0 || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}

	if number == 0 {
		return 1, true
	}

	if percentage {
		return number / oneHundred, true
	}

	return number, true
}

// elementZoom returns the element's own factor. The initial value and a zero
// style are both 1. This is not the document zoom in layout_faces.go.
func elementZoom(style *ResolvedStyle) float64 {
	if style == nil || style.geometry().Zoom <= 0 || math.IsNaN(style.geometry().Zoom) || math.IsInf(style.geometry().Zoom, 0) {
		return 1
	}

	return style.geometry().Zoom
}

// effectiveZoom reads a style's effective factor; nil and unset read as 1.
func effectiveZoom(style *ResolvedStyle) float64 {
	if style == nil {
		return 1
	}

	factor := style.geometry().EffectiveZoom
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return 1
	}

	return factor
}

// applyZoomScaled records the effective zoom and scales the element's plain
// absolute lengths by it. Font size and line height are inherited used
// values that the parent already scaled, so an undeclared one scales by this
// element's own factor only; a declared one scales by the full effective
// factor. Percentages, auto and intrinsic keywords are left alone.
func applyZoomScaled(style, parent *ResolvedStyle, raw map[string]string) {
	own := elementZoom(style)
	effective := effectiveZoom(parent) * own

	if effective == 1 && own == 1 {
		return
	}

	style.editGeometry().EffectiveZoom = effective

	scaleZoomAxis(&style.Width, style.WidthPercent, effective)
	scaleZoomAxis(&style.Height, style.HeightPercent, effective)

	geo := style.editGeometry()
	scaleZoomAxis(&geo.MinWidth, geo.MinWidthPercent, effective)
	scaleZoomAxis(&geo.MinHeight, geo.MinHeightPercent, effective)
	scaleZoomAxis(&geo.MaxWidth, geo.MaxWidthPercent, effective)
	scaleZoomAxis(&geo.MaxHeight, geo.MaxHeightPercent, effective)

	for _, length := range []*float64{
		&style.MarginTop, &style.MarginRight, &style.MarginBottom, &style.MarginLeft,
		&style.PaddingTop, &style.PaddingRight, &style.PaddingBottom, &style.PaddingLeft,
	} {
		*length *= effective
	}

	borders := style.editBorders()
	for _, side := range []*border{&borders.BorderTop, &borders.BorderRight, &borders.BorderBottom, &borders.BorderLeft} {
		side.Width *= effective
		side.PaintWidth *= effective
	}

	style.FontSize *= zoomFontFactor(raw, own, effective, "font-size")
	style.LineHeight *= zoomFontFactor(raw, own, effective, "line-height")
}

func zoomFontFactor(raw map[string]string, own, effective float64, prop string) float64 {
	if _, ok := raw[prop]; ok {
		return effective
	}

	if _, ok := raw["font"]; ok {
		return effective
	}

	return own
}

// scaleZoomAxis scales a plain point length. A non-positive value is auto,
// none or an intrinsic keyword, and a set percent resolves later.
func scaleZoomAxis(length *float64, percent, factor float64) {
	if *length > 0 && percent < 0 {
		*length *= factor
	}
}
