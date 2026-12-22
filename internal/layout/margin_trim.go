package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// marginTrimForChild resolves the margin-trimmed style override for a block
// child at a container edge, or nil when no trim applies. Split from
// layoutBlockChild so the child assembly stays within the complexity budget;
// the defer that pops the pushed override stays with the caller.
func (e *engine) marginTrimForChild(
	node *html.Node, parentTrim string, isFirst, isLast bool,
) *ResolvedStyle {
	if !marginTrimApplies(parentTrim, isFirst, isLast) {
		return nil
	}

	return e.marginTrimOverride(node, parentTrim, isFirst, isLast)
}

// marginTrimOverride returns the margin-trimmed style override for a block
// child at a container edge, or nil when no trim applies.
func (e *engine) marginTrimOverride(
	node *html.Node, parentTrim string, isFirst, isLast bool,
) *ResolvedStyle {
	if !marginTrimApplies(parentTrim, isFirst, isLast) {
		return nil
	}

	orig := e.stylePtr(node)

	cpy := *orig
	if !applyMarginTrimSides(&cpy, parentTrim, isFirst, isLast) {
		return nil
	}

	return &cpy
}

// marginTrimApplies reports whether margin-trim lite can affect a block
// child at a container edge.
func marginTrimApplies(parentTrim string, isFirst, isLast bool) bool {
	return parentTrim != "" && parentTrim != cssDisplayNone && (isFirst || isLast)
}

// applyMarginTrimSides zeroes the trimmed margins on cpy. It reports whether
// any side was trimmed.
func applyMarginTrimSides(cpy *ResolvedStyle, parentTrim string, isFirst, isLast bool) bool {
	trimmed := false

	if isFirst && marginTrimTrimsBlockStart(parentTrim) {
		cpy.MarginTop = 0
		trimmed = true
	}

	if isLast && marginTrimTrimsBlockEnd(parentTrim) {
		cpy.MarginBottom = 0
		trimmed = true
	}

	if isFirst && marginTrimTrimsInlineStart(parentTrim) {
		cpy.MarginLeft = 0
		trimmed = true
	}

	if isLast && marginTrimTrimsInlineEnd(parentTrim) {
		cpy.MarginRight = 0
		trimmed = true
	}

	return trimmed
}
