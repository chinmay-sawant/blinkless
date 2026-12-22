package layout

import (
	"math"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Margin collapsing through a block's edges (CSS 2.1 §8.3.1). A last child's
// bottom margin leaves a parent that has no bottom edge and reaches the next
// sibling: flowChildrenPtr records it on the box, settleEscapedMargin drops it
// when the parent's height rules stop it, and finishBlockChild hands it on.
// absorbChildTopMargin is the matching top side, needed so the two margins
// that meet between siblings collapse and do not add up.

// marginState is what margin collapsing through a box leaves on it.
type marginState struct {
	// absorbedTop is set when a descendant's top margin moved this box down,
	// so a standalone rebuild must zero that margin again.
	absorbedTop bool
	// escapeBottom is the last child's bottom margin that passes through this
	// box's bottom edge to the next sibling.
	escapeBottom float64
}

// keepsChildMargins reports boxes whose children's margins stay inside them:
// formatting context roots that establishesBFC does not list.
func (e *engine) keepsChildMargins(node *html.Node, sty *ResolvedStyle) bool {
	if containsLayout(sty) || containsPaint(sty) || isMulticol(sty) || isTableDisplay(sty.Display) {
		return true
	}

	if sty.Position == positionAbsolute || sty.Position == positionFixed {
		return true
	}

	if overflowClipsPaint(sty.geometry().OverflowX) || overflowClipsPaint(sty.geometry().OverflowY) {
		return true
	}

	return node != nil && (node.Name == "fieldset" || e.parentIsFlexOrGrid(node))
}

// settleEscapedMargin discards the recorded margin when the box's height is
// not the height of its content: a set height or aspect ratio, or a min or max
// height that changed it. Vertical writing modes are left alone.
func settleEscapedMargin(boxNode *box, sty *ResolvedStyle, natural float64) {
	if sty.Height >= 0 || sty.geometry().AspectRatio > 0 ||
		isVerticalWritingMode(sty.positioning().WritingMode) ||
		math.Abs(boxNode.height-natural) > marginEpsilon {
		boxNode.escapeBottom = 0
	}
}

const marginEpsilon = 1e-6

// joinMargins collapses two adjoining margins: the largest positive one plus
// the most negative one.
func joinMargins(first, second float64) float64 {
	return max(first, second, 0) + min(first, second, 0)
}

// absorbChildTopMargin handles a block that follows a bottom margin and has no
// top edge. It zeroes its first child chain's top margins and returns the
// margin the block must be placed with, plus the number of style overrides to
// pop after the build.
func (e *engine) absorbChildTopMargin(
	node *html.Node, sty *ResolvedStyle, prevBottom float64,
) (float64, int) {
	own := e.scalePt(sty.MarginTop)
	if prevBottom == 0 || node.Name == htmlBodyName || node.Name == htmlRootName ||
		(sty.Display != displayBlock && sty.Display != displayListItem) ||
		isVerticalWritingMode(sty.positioning().WritingMode) ||
		e.keepsChildMargins(node, sty) || !e.marginCollapsesThrough(sty, true) {
		return own, 0
	}

	child := e.firstInFlowBlockChild(node)
	if child == nil {
		return own, 0
	}

	chain := e.collapsedTopThrough(child, e.stylePtr(child))
	return max(own, chain), e.pushCollapsedTopOverrides(child)
}

func collapseMargins(acc, boxN float64) float64 {
	if acc <= 0 && boxN <= 0 {
		return acc + boxN
	}

	if acc > boxN {
		return acc
	}

	return boxN
}

// blockHeightStyle returns style unchanged unless an aspect ratio rewrites the
// used height. withAspectRatioHeight copies the whole style record, so only the
// boxes that declare a ratio pay for it; the common path keeps the shared
// style.
func (e *engine) blockHeightStyle(style *ResolvedStyle, contentW float64) *ResolvedStyle {
	if style.geometry().AspectRatio <= 0 {
		return style
	}

	aspectStyle := withAspectRatioHeight(*style, contentW, e)

	return &aspectStyle
}

// relayoutMarginsChanged reports whether the element's margins differ from the
// ones its kept placement was built with. The baseline is the style the last
// layout or patch resolved for the node, because the kept box can carry a
// trimmed or collapsed copy whose margins were zeroed on purpose. Without a
// retained style the kept box's own style stands in, which can only make the
// check refuse more often, never less. An auto margin compares by its flag,
// since its used value comes from the parent's free space.
func relayoutMarginsChanged(prev *Result, kept *box, node *html.Node, fresh *ResolvedStyle) bool {
	if fresh == nil || kept == nil {
		return false
	}

	old := prev.styles[node]
	if old == nil {
		old = kept.style
	}

	if old == nil {
		return false
	}

	return relayoutMarginSideChanged(old.MarginTop, old.geometry().MarginTopAuto, fresh.MarginTop, fresh.geometry().MarginTopAuto) ||
		relayoutMarginSideChanged(old.MarginBottom, old.geometry().MarginBottomAuto, fresh.MarginBottom, fresh.geometry().MarginBottomAuto) ||
		relayoutMarginSideChanged(old.MarginLeft, old.geometry().MarginLeftAuto, fresh.MarginLeft, fresh.geometry().MarginLeftAuto) ||
		relayoutMarginSideChanged(old.MarginRight, old.geometry().MarginRightAuto, fresh.MarginRight, fresh.geometry().MarginRightAuto)
}

// relayoutMarginSideChanged compares one margin side of the old and fresh
// style.
func relayoutMarginSideChanged(oldValue float64, oldAuto bool, freshValue float64, freshAuto bool) bool {
	if oldAuto != freshAuto {
		return true
	}

	return !freshAuto && !relayoutNear(oldValue, freshValue)
}
