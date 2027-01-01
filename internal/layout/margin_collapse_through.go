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
	// escapeBottom holds the last child's bottom margins that pass through this
	// box's bottom edge to the next sibling.
	escapeBottom marginStrut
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

	if isScrollContainer(sty) {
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
		boxNode.escapeBottom = marginStrut{}
	}
}

const marginEpsilon = 1e-6

// joinMargins collapses two adjoining margins: the largest positive one plus
// the most negative one.
func joinMargins(first, second float64) float64 {
	return max(first, second, 0) + min(first, second, 0)
}

// marginStrut gathers adjoining margins. They collapse to the largest positive
// one plus the most negative one, over the whole set, so the set is carried
// until a line, edge or clearance ends it.
type marginStrut struct{ pos, neg float64 }

// strutOf is the set holding one margin.
func strutOf(margin float64) marginStrut {
	var strut marginStrut

	strut.add(margin)

	return strut
}

// join is the union of two sets of adjoining margins.
func (s marginStrut) join(other marginStrut) marginStrut {
	return marginStrut{pos: max(s.pos, other.pos), neg: min(s.neg, other.neg)}
}

func (s *marginStrut) add(margin float64) {
	s.pos, s.neg = max(s.pos, margin), min(s.neg, margin)
}

func (s marginStrut) sum() float64 { return s.pos + s.neg }

// sameStrut compares two margin sets for the relayout patch.
func sameStrut(a, b marginStrut) bool {
	return relayoutNear(a.pos, b.pos) && relayoutNear(a.neg, b.neg)
}

// isPlainBlock reports a block or list-item box in a horizontal writing mode.
func isPlainBlock(sty *ResolvedStyle) bool {
	return (sty.Display == displayBlock || sty.Display == displayListItem) &&
		!isVerticalWritingMode(sty.positioning().WritingMode)
}

// topPassesThrough reports whether a first child's top margin leaves this box
// through its top edge.
func (e *engine) topPassesThrough(node *html.Node, sty *ResolvedStyle) bool {
	return isPlainBlock(sty) && !marginTrimTrimsBlockStart(sty.geometry().MarginTrim) &&
		!e.startsAfterForcedBreak(node, sty) && !e.keepsChildMargins(node, sty) && e.marginCollapsesThrough(sty, true)
}

// startsAfterForcedBreak reports a box that a forced page break puts at the top
// of a page. Chrome keeps the margins there, and pagination drops whatever is
// above the box's border edge, so a child's margin has to stay inside it.
func (e *engine) startsAfterForcedBreak(node *html.Node, sty *ResolvedStyle) bool {
	if sty.fragmentation().PageBreakBefore == pageBreakAlways {
		return true
	}

	parent := e.boxParent(node)
	if parent == nil {
		return false
	}

	var prev *html.Node

	for _, sibling := range e.boxChildren(parent) {
		if sibling == node {
			break
		}

		if sibling.Type == html.ElementNode {
			prev = sibling
		}
	}

	return prev != nil && e.stylePtr(prev).fragmentation().PageBreakAfter == pageBreakAlways
}

// isSelfCollapsing reports an empty block whose own top and bottom margins
// adjoin: no padding, border, height or content.
func (e *engine) isSelfCollapsing(node *html.Node, sty *ResolvedStyle) bool {
	geom := sty.geometry()
	if sty.Display != displayBlock || !isPlainBlock(sty) || e.keepsChildMargins(node, sty) ||
		e.startsAfterForcedBreak(node, sty) ||
		!e.marginCollapsesThrough(sty, true) || !e.marginCollapsesThrough(sty, false) ||
		sty.Height > 0 || sty.HeightPercent > 0 || geom.AspectRatio > 0 ||
		(geom.MinHeightSet && geom.MinHeight > 0) {
		return false
	}

	switch node.Name {
	case htmlBodyName, htmlRootName, cssTagImg, "svg", "canvas", "video", "iframe", "object", "embed",
		"input", "textarea", "select", "button", htmlMeter, "progress", "hr", "br":
		return false
	}

	for _, child := range e.kids(node) {
		block, keepScanning := e.inFlowBlockChild(child)
		if !keepScanning || (block != nil && !e.isSelfCollapsing(block, e.stylePtr(block))) {
			return false
		}
	}

	return true
}

// walkTopMargins visits every block whose top margin adjoins the top edge of
// parent: the empty blocks at the start, then the first block with content and
// its own such chain. An empty block's bottom margin adjoins too. A cleared
// block after a float has clearance, and a block after a forced break starts a
// page, so the walk stops before either.
func (e *engine) walkTopMargins(
	parent *html.Node, floated *bool, visit func(node *html.Node, sty *ResolvedStyle, empty bool),
) bool {
	for _, child := range e.kids(parent) {
		block, keepScanning := e.inFlowBlockChild(child)
		if !keepScanning {
			return false
		}

		if block == nil {
			*floated = *floated || (child.Type == html.ElementNode && isFlowFloat(child, e.stylePtr(child)))

			continue
		}

		sty := e.stylePtr(block)
		if e.startsAfterForcedBreak(block, sty) {
			return false
		}

		if clearVal := sty.positioning().Clear; *floated && clearVal != "" && clearVal != cssDisplayNone {
			return false
		}

		empty := e.isSelfCollapsing(block, sty)
		visit(block, sty, empty)

		if empty || e.topPassesThrough(block, sty) {
			if !e.walkTopMargins(block, floated, visit) && !empty {
				return false
			}
		}

		if !empty {
			return false
		}
	}

	return true
}

// addTopMargins adds to strut every margin that passes through parent's top
// edge and zeroes those margins with style overrides, because the parent is
// placed with them. It returns the number of overrides to pop after the build.
func (e *engine) addTopMargins(parent *html.Node, floated bool, strut *marginStrut) int {
	pushed := 0

	e.walkTopMargins(parent, &floated, func(node *html.Node, sty *ResolvedStyle, empty bool) {
		strut.add(e.scalePt(sty.MarginTop))

		if empty {
			strut.add(e.scalePt(sty.MarginBottom))
		}

		if sty.MarginTop == 0 && (!empty || sty.MarginBottom == 0) {
			return
		}

		zeroed := *sty
		zeroed.MarginTop = 0

		if empty {
			zeroed.MarginBottom = 0
		}

		e.styleOverrides = append(e.styleOverrides, styleOverride{node: node, style: &zeroed})
		pushed++
	})

	return pushed
}

// absorbChildTopMargin places a block with no top edge on the margin it shares
// with its first children. It returns that margin and the number of overrides
// to pop after the build.
func (e *engine) absorbChildTopMargin(node *html.Node, sty *ResolvedStyle, floats *floatState) (marginStrut, int) {
	own := strutOf(e.scalePt(sty.MarginTop))
	if node.Name == htmlBodyName || node.Name == htmlRootName || !e.topPassesThrough(node, sty) {
		return own, 0
	}

	strut := own
	pushed := e.addTopMargins(node, floats != nil && (floats.hasLeft || floats.hasRight), &strut)

	return strut, pushed
}

// joinedTopMargins is the margin that passes through node's top edge from its
// descendants, without the override side effects.
func (e *engine) joinedTopMargins(node *html.Node) float64 {
	sty := e.stylePtr(node)
	if node.Name == htmlBodyName || node.Name == htmlRootName || !e.topPassesThrough(node, sty) {
		return 0
	}

	var strut marginStrut

	e.popStyleOverrides(e.addTopMargins(node, false, &strut))

	return strut.sum()
}

// relayoutTopMargins zeroes the margins that pass through node's top edge, as
// the full layout did, and reports whether their joined size changed. A change
// moves the box, so only its parent can place it again.
func (e *engine) relayoutTopMargins(prev *Result, node *html.Node) (int, bool) {
	fresh := e.joinedTopMargins(node)

	// The style cache must not carry pointers from one map to the other.
	styles, cache := e.styles, e.styleCache
	e.styles = prev.styles
	clear(e.styleCache[:])
	old := e.joinedTopMargins(node)
	e.styles, e.styleCache = styles, cache

	if !relayoutNear(old, fresh) {
		return 0, true
	}

	if node.Name == htmlBodyName || node.Name == htmlRootName || !e.topPassesThrough(node, e.stylePtr(node)) {
		return 0, false
	}

	var strut marginStrut

	return e.addTopMargins(node, false, &strut), false
}

// relayoutParentMargins returns the style a standalone build of node carries so
// it keeps the margins its parent zeroed: the ones that pass through the
// parent's top edge, and the ones margin-trim removes. Without it the patched
// box reports its cascade margins where a full layout reports zero. The kept
// box holds the zeroed copy and prev.styles the cascade, so a side that is zero
// only on the box is one the parent took. The caller has checked that the
// cascade margins did not change. style is the override the build already
// carries, or nil.
//
// It returns false when node became empty or stopped being empty, because the
// parent takes the bottom margin of an empty block and leaves any other.
func (e *engine) relayoutParentMargins(
	prev *Result, kept *box, node *html.Node, style *ResolvedStyle,
) (*ResolvedStyle, bool) {
	cascade := prev.styles[node]
	if cascade == nil || kept.style == nil || kept.style == cascade {
		return style, true
	}

	top := kept.style.MarginTop == 0 && cascade.MarginTop != 0
	right := kept.style.MarginRight == 0 && cascade.MarginRight != 0
	bottom := kept.style.MarginBottom == 0 && cascade.MarginBottom != 0
	left := kept.style.MarginLeft == 0 && cascade.MarginLeft != 0

	if !top && !right && !bottom && !left {
		return style, true
	}

	if style == nil {
		style = e.styles[node]
	}

	if style == nil {
		return nil, true
	}

	if cascade.MarginBottom != 0 && !e.parentTrimsMargins(prev, node) && bottom != e.isSelfCollapsing(node, style) {
		return nil, false
	}

	zeroed := *style

	if top {
		zeroed.MarginTop = 0
	}

	if right {
		zeroed.MarginRight = 0
	}

	if bottom {
		zeroed.MarginBottom = 0
	}

	if left {
		zeroed.MarginLeft = 0
	}

	return &zeroed, true
}

// parentTrimsMargins reports whether margin-trim on node's parent can zero
// node's margins.
func (e *engine) parentTrimsMargins(prev *Result, node *html.Node) bool {
	parent := e.boxParent(node)
	if parent == nil || prev.styles[parent] == nil {
		return false
	}

	return marginTrimApplies(prev.styles[parent].geometry().MarginTrim, true, true)
}

// selfCollapsedMargin returns the margins an empty block leaves for the next
// sibling: the ones before it, its own two, and its children's.
func (e *engine) selfCollapsedMargin(cblock *box, cstate *ResolvedStyle, adjoining marginStrut) marginStrut {
	adjoining.add(e.scalePt(cstate.MarginBottom))

	return adjoining.join(cblock.escapeBottom)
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
