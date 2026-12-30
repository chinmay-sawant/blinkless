package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// placeReplacedBlock moves a block-level img or svg to its used left margin.
// Their builders know the width of the box only once it is built, so auto
// margins and the direction of the container are applied here. slotW is the
// width the box was offered, its margins included.
func (e *engine) placeReplacedBlock(node *html.Node, sty *ResolvedStyle, built *box, slotW float64) {
	if node.Name != cssTagImg && node.Name != cssTagSVG {
		return
	}

	switch sty.Display {
	case displayBlock, displayFlowRoot, displayFlex, displayGrid, displayListItem:
	default:
		return
	}

	if sty.Float != cssDisplayNone || isOutOfFlowNode(node, sty) || slotW >= indefiniteContentCap ||
		justifySelfUsesFitContentPtr(sty) {
		return
	}

	margL := e.scalePt(sty.MarginLeft)
	shift := e.usedMarginLeft(node, sty, true, built.w, slotW, margL, e.scalePt(sty.MarginRight))

	// insetImageMargins has placed an img after its margin already.
	if node.Name == cssTagImg {
		shift -= margL
	}

	if shift != 0 {
		built.x += shift
		e.shiftBoxOps(built, shift, 0)
	}
}
