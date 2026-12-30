package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// measureFlexItemMaxContent includes block descendants in a flex item's
// intrinsic width. The generic cell measure intentionally stops at nested
// block formatting contexts, which is correct for table-cell line collection
// but makes a wrapper such as a section header measure only its eyebrow and
// collapse the heading into a narrow column.
func (e *engine) measureFlexItemMaxContent(node *html.Node, style *ResolvedStyle) float64 {
	if style.Display == displayFlex || style.Display == displayInlineFlex {
		return e.flexIntrinsicWidth(node, style, false)
	}

	_, maxW := e.measureFlexItemIntrinsic(node, style)
	chrome := e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
		e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width)
	contentW := maxW - chrome
	if contentW < 0 {
		contentW = 0
	}
	if style.Width >= 0 {
		specified := e.flexBoxSized(style, e.scalePt(style.Width), chrome)
		if specified > contentW+chrome {
			contentW = specified - chrome
		}
	}
	rowFlex := style.Display == displayFlex && style.flex().FlexDirection != fxCol && style.flex().FlexDirection != fxColRev
	rowContentW := 0.0
	rowChildCount := 0

	for _, child := range e.kids(node) {
		if child.Type != html.ElementNode {
			continue
		}

		childStyle := e.stylePtr(child)
		if childStyle.Display == cssDisplayNone || isOutOfFlowNode(child, childStyle) {
			continue
		}

		childW := e.measureFlexItemMaxContent(child, childStyle)
		if (rowFlex || childStyle.Display != cssDisplayInline) && !isOutOfFlowNode(child, childStyle) {
			childW = max(childW, e.flexSpecifiedMinWidth(childStyle, -1))
		}

		childW += e.scalePt(childStyle.MarginLeft) + e.scalePt(childStyle.MarginRight)
		if rowFlex {
			rowContentW += childW
			rowChildCount++
		} else if childW > contentW {
			contentW = childW
		}
	}

	if rowFlex {
		_, columnGap := e.styleGaps(style)
		if rowChildCount > 1 {
			rowContentW += columnGap * float64(rowChildCount-1)
		}

		if rowContentW > contentW {
			contentW = rowContentW
		}
	}

	return contentW + chrome
}

// flexIntrinsicWidth returns the border-box width contribution of a flex
// container. Row containers sum their item contributions; column containers
// use the largest contribution because their items share the cross axis.
func (e *engine) flexIntrinsicWidth(node *html.Node, style *ResolvedStyle, minContent bool) float64 {
	rowFlex := style.flex().FlexDirection != fxCol && style.flex().FlexDirection != fxColRev
	chrome := e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
		e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width)
	isFlexItems := style.Display == displayFlex || style.Display == displayInlineFlex

	if minContent {
		if minIntrinsicZeroesContent(style) {
			return chrome
		}

		if !isFlexItems {
			minW, _ := e.measureCellMinMax(node, style)

			return minW
		}
	}

	contentW := 0.0
	if !rowFlex {
		_, maxW := e.measureFlexItemIntrinsic(node, style)
		contentW = maxW - chrome
		if contentW < 0 {
			contentW = 0
		}
	}

	childW := 0.0
	childCount := 0
	// Bare text forms anonymous flex items in layout (flexChildren); the
	// intrinsic sum must count the same items, or a pill with an orb and a
	// text run shrink-wraps to the orb alone and the text overflows the box.
	// Non-flex callers (block width:max-content) keep the historical element
	// walk so their line formation does not gain flex gaps.
	var run *cellMeasure
	nowrap := style.WhiteSpace == cssWhiteSpaceNowrap || style.WhiteSpace == cssWhiteSpacePre
	flushRun := func() {
		if run == nil {
			return
		}
		w := run.lineW
		run = nil
		if w <= 0 || !rowFlex || !isFlexItems {
			return
		}
		childW += w
		childCount++
	}
	for _, child := range e.kids(node) {
		if child.Type == html.TextNode {
			if !isFlexItems || !rowFlex || strings.TrimSpace(child.Text) == "" {
				continue
			}
			if run == nil {
				run = &cellMeasure{engine: e, em: style.FontSize, root: node}
			}

			run.measureText(child.Text, style, nowrap)

			continue
		}
		if child.Type != html.ElementNode {
			continue
		}
		flushRun()

		childW, childCount = e.accumulateIntrinsicElementWidth(child, rowFlex, childW, childCount)
	}
	flushRun()

	contentW = e.applyIntrinsicGapsAndMax(style, rowFlex, childW, childCount, contentW)

	return contentW + chrome
}

// applyIntrinsicGapsAndMax folds the row gap total into childW and returns
// the winning content width. Split from flexIntrinsicWidth so the intrinsic
// pass stays within the statement budget.
func (e *engine) applyIntrinsicGapsAndMax(
	style *ResolvedStyle, rowFlex bool, childW float64, childCount int, contentW float64,
) float64 {
	if rowFlex {
		_, columnGap := e.styleGaps(style)
		if childCount > 1 {
			childW += columnGap * float64(childCount-1)
		}
	}

	if childW > contentW {
		contentW = childW
	}

	return contentW
}

// accumulateIntrinsicElementWidth folds one in-flow element item into the row
// sum or the column max, skipping display:none and out-of-flow nodes.
// Definite widths resolve directly, everything else measures max-content, and
// the item margins join the contribution the row sum adds back. Split from
// flexIntrinsicWidth so the intrinsic pass stays within the complexity
// budget; the arithmetic is unchanged.
func (e *engine) accumulateIntrinsicElementWidth(
	child *html.Node, rowFlex bool, childW float64, childCount int,
) (float64, int) {
	childStyle := e.stylePtr(child)
	if childStyle.Display == cssDisplayNone || isOutOfFlowNode(child, childStyle) {
		return childW, childCount
	}

	var contribution float64

	if childStyle.Width >= 0 && childStyle.WidthPercent < 0 {
		pad := e.scalePt(childStyle.PaddingLeft) + e.scalePt(childStyle.PaddingRight) +
			e.scalePt(childStyle.borders().BorderLeft.Width) + e.scalePt(childStyle.borders().BorderRight.Width)
		contribution = e.flexBoxSized(childStyle, e.scalePt(childStyle.Width), pad)
	} else {
		contribution = e.measureFlexItemMaxContent(child, childStyle)
	}

	contribution = max(contribution, e.flexSpecifiedMinWidth(childStyle, -1))

	contribution += e.scalePt(childStyle.MarginLeft) + e.scalePt(childStyle.MarginRight)

	if rowFlex {
		return childW + contribution, childCount + 1
	}

	if contribution > childW {
		return contribution, childCount
	}

	return childW, childCount
}

// flexSpecifiedBaseWidth resolves a definite flex base size (flex-basis then
// width). Cyclic percentage basis against an indefinite main size falls
// through to the next specified size, then content.
func (e *engine) flexSpecifiedBaseWidth(style *ResolvedStyle, mainSize, pad float64) (float64, bool) {
	switch {
	case style.flex().FlexBasisPercent >= 0 && mainSize >= 0:
		return e.flexBoxSized(style, mainSize*style.flex().FlexBasisPercent/oneHundred, pad), true
	case style.flex().FlexBasis >= 0:
		return e.flexBoxSized(style, e.scalePt(style.flex().FlexBasis), pad), true
	case style.WidthPercent >= 0 && mainSize >= 0:
		return e.flexBoxSized(style, max(0, mainSize*style.WidthPercent/oneHundred+e.scalePt(style.geometry().WidthOffset)), pad), true
	case style.Width >= 0:
		return e.flexBoxSized(style, e.scalePt(style.Width), pad), true
	}

	return 0, false
}

// flexBoxSized converts a content-box size to border-box when BoxSizing says so.
// The style is read through a pointer so intrinsic measurement does not copy
// the record per item.
func (e *engine) flexBoxSized(style *ResolvedStyle, size, pad float64) float64 {
	if style.geometry().BoxSizing != borderBox {
		return size + pad
	}

	return size
}

// flexSpecifiedMinWidth is a row item's specified min-width as a border-box
// size, or 0 when it declares none. Percentages resolve against mainSize.
func (e *engine) flexSpecifiedMinWidth(style *ResolvedStyle, mainSize float64) float64 {
	geometry := style.geometry()

	var size float64

	switch {
	case geometry.MinWidthPercent >= 0 && mainSize >= 0:
		size = mainSize * geometry.MinWidthPercent / oneHundred
	case geometry.MinWidth > 0:
		size = e.scalePt(geometry.MinWidth)
	default:
		return 0
	}

	pad := e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
		e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width)

	return e.flexBoxSized(style, size, pad)
}

// flexSpecifiedMaxWidth is a row item's px max-width as a border-box size,
// and whether it declares one.
func (e *engine) flexSpecifiedMaxWidth(style *ResolvedStyle) (float64, bool) {
	maxWidth := style.geometry().MaxWidth
	if maxWidth < 0 {
		return 0, false
	}

	pad := e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
		e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width)

	return e.flexBoxSized(style, e.scalePt(maxWidth), pad), true
}

// measureFlexItemIntrinsic is measureCellMinMax for a flex item's intrinsic
// size. A percentage width is cyclic while a flex item's size is still being
// found (CSS Sizing 3, 5.2.1), so it resolves as auto: a width:100% image
// contributes its own width, not the viewport. The grid track pass does the
// same through imgCBIndefinite.
func (e *engine) measureFlexItemIntrinsic(node *html.Node, style *ResolvedStyle) (float64, float64) {
	wasIndefinite := e.imgCBIndefinite
	e.imgCBIndefinite = true

	minW, maxW := e.measureCellMinMax(node, style)

	e.imgCBIndefinite = wasIndefinite

	return minW, maxW
}
