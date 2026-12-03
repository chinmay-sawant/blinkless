package layout

import (
	"strconv"
	"strings"
)

// mathDepthOf returns the computed math-depth of a style. An element that
// declares none, and has no ancestor that does, sits at depth 0.
func mathDepthOf(style *ResolvedStyle) int {
	text := style.declared().MathDepth
	if text == "" {
		return 0
	}

	n, err := strconv.Atoi(text)
	if err != nil {
		return 0
	}

	return n
}

// resolveMathDepthText turns a normalized math-depth into the computed
// integer, counting from the parent (MathML Core, section 3.1.3):
//
//	<integer>    the number itself
//	add(<n>)     parent depth + n
//	auto-add     parent depth + 1 when the parent math-style is compact,
//	             else parent depth
//
// With no parent the parent depth is 0 and the parent style is normal.
func resolveMathDepthText(text string, parent *ResolvedStyle, hasParent bool) string {
	parentDepth := 0
	parentCompact := false

	if hasParent && parent != nil {
		parentDepth = mathDepthOf(parent)
		parentCompact = parent.declared().MathStyle == mathKeywordCompact
	}

	switch {
	case text == mathKeywordAutoAdd:
		if parentCompact {
			parentDepth++
		}

		return strconv.Itoa(parentDepth)
	case strings.HasPrefix(text, "add("):
		inner := strings.TrimSuffix(strings.TrimPrefix(text, "add("), ")")

		n, err := strconv.Atoi(inner)
		if err != nil {
			return text
		}

		return strconv.Itoa(parentDepth + n)
	}

	return text
}

// flexLineCountOf returns the flex-line-count of a flex container, or 0 when
// the container sets none (any number of lines).
func flexLineCountOf(style *ResolvedStyle) int {
	text := style.declared().FlexLineCount
	if text == "" {
		return 0
	}

	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return 0
	}

	return n
}

// flexAtLineCap reports whether the current flex line is the last one
// flex-line-count allows. closed is the number of lines already closed, so the
// current line is number closed+1. maxLines of 0 means no cap.
func flexAtLineCap(closed, maxLines int) bool {
	return maxLines > 0 && closed+1 >= maxLines
}
