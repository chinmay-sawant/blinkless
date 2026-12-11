package layout

import (
	"strconv"
	"strings"
)

// parseFiniteFloat parses a plain CSS number: digits with an optional sign,
// fraction and decimal exponent. strconv.ParseFloat also takes nan, inf,
// infinity and hex floats, none of which are CSS numbers, and a non-finite
// value turns later geometry into NaN. Those spellings and any overflow
// report ok=false.
func parseFiniteFloat(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	if text == "" || strings.Trim(text, "+-.0123456789eE") != "" {
		return 0, false
	}

	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}

	return value, true
}

// parseFiniteFactor is parseFiniteFloat limited to values at or above zero,
// the range of flex-grow, flex-shrink and fr factors.
func parseFiniteFactor(text string) (float64, bool) {
	value, ok := parseFiniteFloat(text)

	return value, ok && value >= 0
}
