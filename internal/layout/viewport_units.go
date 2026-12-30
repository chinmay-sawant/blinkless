package layout

import (
	"math"
	"strconv"
	"strings"
)

// resolveRawViewportUnits rewrites the viewport units of the cascaded values
// to px, in place. Every applier then takes them wherever it takes a length,
// alone or in a math function. raw is cascade scratch, as in resolveRawVars.
func resolveRawViewportUnits(raw map[string]string, ctx *styleContext) {
	if ctx == nil {
		return
	}

	for prop, val := range raw {
		if strings.HasPrefix(prop, "--") {
			continue // resolves where var() puts it
		}

		if strings.ContainsAny(val, "vV") {
			raw[prop] = usedViewportUnits(prop, val, ctx.viewportW, ctx.viewportH)
		}
	}
}

// usedViewportUnits is value as the applier of prop reads it. The properties
// that are only handed to the host stay as the author wrote them.
func usedViewportUnits(prop, value string, viewportW, viewportH float64) string {
	out, changed := viewportUnitsToPx(value, viewportW, viewportH)
	if !changed || declaredField(&emptyDeclaredStyle, prop) != nil {
		return value
	}

	return out
}

// viewportUnitsToPx replaces each viewport length of value by its px length,
// for a viewport in points. It reports false, and allocates nothing, when
// value has none. Strings and url() keep their text.
func viewportUnitsToPx(value string, viewportW, viewportH float64) (string, bool) {
	if !strings.ContainsAny(value, "vV") {
		return value, false
	}

	var (
		out  strings.Builder
		done int
	)

	for idx := 0; idx < len(value); {
		switch char := value[idx]; {
		case char == '"' || char == '\'':
			idx = skipCSSString(value, idx)
		case isCSSNumberStart(value, idx):
			end := cssNumberEnd(value, idx)
			unitEnd := cssNameEnd(value, end)

			if base, ok := viewportUnitBase(value[end:unitEnd], viewportW, viewportH); ok {
				if number, ok := parseFiniteFloat(value[idx:end]); ok {
					out.WriteString(value[done:idx])
					out.WriteString(strconv.FormatFloat(ptToPx(base*number/oneHundred), 'f', -1, 64))
					out.WriteString("px")

					done = unitEnd
				}
			}

			idx = unitEnd
		case isCSSNameByte(char):
			end := cssNameEnd(value, idx)
			if strings.EqualFold(value[idx:end], "url") && end < len(value) && value[end] == '(' {
				end = skipCSSURL(value, end)
			}

			idx = end
		default:
			idx++
		}
	}

	if done == 0 {
		return value, false
	}

	out.WriteString(value[done:])

	return out.String(), true
}

// viewportUnitBase returns the length 100 of the unit stand for. The small,
// large and dynamic viewports are one size here: no browser UI comes and goes.
func viewportUnitBase(unit string, viewportW, viewportH float64) (float64, bool) {
	const longest = len("svmin")
	if len(unit) < len("vw") || len(unit) > longest {
		return 0, false
	}

	var buf [longest]byte
	for i := range len(unit) {
		buf[i] = unit[i] | asciiLowerBit
	}

	switch string(buf[:len(unit)]) {
	case "vw", "svw", "lvw", "dvw":
		return viewportW, true
	case "vh", "svh", "lvh", "dvh":
		return viewportH, true
	case "vmin", "svmin", "lvmin", "dvmin":
		return math.Min(viewportW, viewportH), true
	case "vmax", "svmax", "lvmax", "dvmax":
		return math.Max(viewportW, viewportH), true
	default:
		return 0, false
	}
}

const asciiLowerBit = 0x20

func isCSSDigit(char byte) bool { return char >= '0' && char <= '9' }

// isCSSNameByte reports a byte that names go on with, escapes included.
func isCSSNameByte(char byte) bool {
	return isCSSDigit(char) || char|asciiLowerBit >= 'a' && char|asciiLowerBit <= 'z' ||
		char == '-' || char == '_' || char == '#' || char == '\\' || char >= 0x80
}

// isCSSNumberStart reports whether a number begins at idx: a digit, or a sign
// or a point ahead of one.
func isCSSNumberStart(value string, idx int) bool {
	if value[idx] == '+' || value[idx] == '-' {
		idx++
	}

	if idx < len(value) && value[idx] == '.' {
		idx++
	}

	return idx < len(value) && isCSSDigit(value[idx])
}

func cssNumberEnd(value string, idx int) int {
	if value[idx] == '+' || value[idx] == '-' {
		idx++
	}

	for idx < len(value) && (isCSSDigit(value[idx]) || value[idx] == '.') {
		idx++
	}

	return idx
}

func cssNameEnd(value string, idx int) int {
	for idx < len(value) && isCSSNameByte(value[idx]) {
		idx++
	}

	return idx
}

// skipCSSString returns the index after the string that opens at idx.
func skipCSSString(value string, idx int) int {
	quote := value[idx]
	for idx++; idx < len(value); idx++ {
		switch value[idx] {
		case '\\':
			idx++
		case quote:
			return idx + 1
		}
	}

	return len(value)
}

// skipCSSURL returns the index after the parenthesis closing the url() whose
// opening one is at idx.
func skipCSSURL(value string, idx int) int {
	for idx++; idx < len(value); idx++ {
		switch value[idx] {
		case '"', '\'':
			idx = skipCSSString(value, idx) - 1
		case '\\':
			idx++
		case ')':
			return idx + 1
		}
	}

	return len(value)
}
