package css

import (
	"strconv"
	"strings"
)

// Space-separated rgb() and hsl() (CSS Color 4): rgb(0 255 0), rgb(0 255 0 /
// 50%), hsl(120 100% 50%), hsl(120deg 100% 50% / .5). The comma form is read
// first (parseRGBColor, parseHSLColor); these functions only run when it
// declines, so every value that parsed before parses the same way.

// parseRGBAny reads rgb()/rgba() in the comma form, then the space form.
func parseRGBAny(val, low string) (int, int, int, float64, bool) {
	if red, green, blue, alpha, ok := parseRGBColor(val, low); ok {
		return red, green, blue, alpha, true
	}

	return parseSpaceColorFunc(val, low, false)
}

// parseHSLAny reads hsl()/hsla() in the comma form, then the space form.
func parseHSLAny(val, low string) (int, int, int, float64, bool) {
	if red, green, blue, alpha, ok := parseHSLColor(val, low); ok {
		return red, green, blue, alpha, true
	}

	return parseSpaceColorFunc(val, low, true)
}

// parseSpaceColorFunc reads a space-separated rgb()/rgba()/hsl()/hsla(). It
// returns RGB in 0..255 and alpha in 0..1.
func parseSpaceColorFunc(val, low string, hsl bool) (int, int, int, float64, bool) {
	open := strings.IndexByte(val, '(')
	closeIdx := strings.LastIndexByte(val, ')')

	if open < 0 || closeIdx < open || strings.TrimSpace(val[closeIdx+1:]) != "" {
		return 0, 0, 0, 0, false
	}

	// The legacy form uses commas; mixing the two is invalid.
	body := val[open+1 : closeIdx]
	if strings.IndexByte(body, ',') >= 0 {
		return 0, 0, 0, 0, false
	}

	name := strings.TrimSpace(low[:open])
	if hsl && name != "hsl" && name != "hsla" || !hsl && name != "rgb" && name != "rgba" {
		return 0, 0, 0, 0, false
	}

	channels, alphaRaw, hasAlpha := strings.Cut(body, "/")
	fields := strings.Fields(channels)

	if len(fields) != 3 || strings.Contains(alphaRaw, "/") {
		return 0, 0, 0, 0, false
	}

	alpha := 1.0

	if hasAlpha {
		var ok bool

		if alpha, ok = parseSpaceAlpha(alphaRaw); !ok {
			return 0, 0, 0, 0, false
		}
	}

	if hsl {
		return parseSpaceHSL(fields, alpha)
	}

	var vals [3]float64

	for idx, field := range fields {
		chVal, ok := parseSpaceChannel(field, parseColorChannel)
		if !ok {
			return 0, 0, 0, 0, false
		}

		vals[idx] = chVal
	}

	return clampByte(vals[0]), clampByte(vals[1]), clampByte(vals[2]), alpha, true
}

// parseSpaceHSL converts the three fields of a space-separated hsl().
func parseSpaceHSL(fields []string, alpha float64) (int, int, int, float64, bool) {
	hue, ok := parseSpaceChannel(fields[0], parseHueChannel)
	if !ok {
		return 0, 0, 0, 0, false
	}

	sat, okSat := parseSpaceChannel(fields[1], parseSpaceHSLAmount)
	light, okLight := parseSpaceChannel(fields[2], parseSpaceHSLAmount)

	if !okSat || !okLight {
		return 0, 0, 0, 0, false
	}

	red, green, blue := hslToRGB(hue, sat, light)

	return red, green, blue, alpha, true
}

// parseSpaceHSLAmount reads a saturation or lightness: a percentage, or a bare
// number that Color 4 treats as the same 0..100 scale.
func parseSpaceHSLAmount(raw string) (float64, bool) {
	if strings.HasSuffix(raw, "%") {
		return parsePercentUnit(raw)
	}

	f, err := strconv.ParseFloat(raw, 64)

	return f, err == nil
}

// parseSpaceChannel reads one channel, where the keyword none is zero.
func parseSpaceChannel(raw string, parse func(string) (float64, bool)) (float64, bool) {
	if strings.EqualFold(raw, "none") {
		return 0, true
	}

	return parse(raw)
}

// parseSpaceAlpha reads the alpha after the slash: a number (0..1) or a
// percentage, or none.
func parseSpaceAlpha(raw string) (float64, bool) {
	raw = strings.TrimSpace(raw)

	switch {
	case strings.EqualFold(raw, "none"):
		return 0, true
	case strings.HasSuffix(raw, "%"):
		pct, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)

		return clampAlpha(pct / percentScale), err == nil
	}

	num, err := strconv.ParseFloat(raw, 64)

	return clampAlpha(num), err == nil
}
