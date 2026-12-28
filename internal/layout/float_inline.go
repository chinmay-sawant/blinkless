package layout

import (
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// A float that follows inline content sits at the top of the current line when
// it still fits beside that content (CSS 2.1 section 9.5.1). The float is
// placed first and the inline content, before and after it, then wraps it.
//
// Lite model: only content that fits on one line before the float counts.
// Otherwise the float starts below the run, as before.

// hoistRunFloats places the floats that follow run and fit on its first line,
// at lineY, and joins the inline content after each one to the run. It returns
// the run and the index of the next child.
func (e *engine) hoistRunFloats(
	parent *box, children []*html.Node, run []*html.Node, next int, sty *ResolvedStyle,
	floats *floatState, contentW, contentX, posY, lineY float64,
) ([]*html.Node, int) {
	for next < len(children) && !isVerticalWritingMode(sty.positioning().WritingMode) {
		node := children[next]
		cstate := e.stylePtr(node)
		clearVal := cstate.positioning().Clear

		if !isFlowFloat(node, cstate) || (clearVal != "" && clearVal != cssDisplayNone) ||
			onlyCollapsibleWS(run) || e.hasHardBreak(run, sty) {
			break
		}

		_, room := floats.exclusion(contentX, contentW, posY, lineY)
		if e.inlineRunWidth(parent, run, sty)+e.floatOuterWidth(node, cstate, contentW) > room+floatEdgeEpsilon {
			break
		}

		attachFlowBox(parent, e.placeFloat(node, cstate, floats, contentW, contentX, posY, lineY), e)

		more, after := collectInlineRun(children, next+1, e)
		run, next = append(slices.Clip(run), more...), after
	}

	return run, next
}

// hasHardBreak reports content that takes more than one line whatever the
// width: a br, or preserved white space.
func (e *engine) hasHardBreak(nodes []*html.Node, sty *ResolvedStyle) bool {
	if sty.WhiteSpace != "" && sty.WhiteSpace != continueNormal && sty.WhiteSpace != cssWhiteSpaceNowrap {
		return true
	}

	for _, node := range nodes {
		if node.Type != html.ElementNode {
			continue
		}

		if node.Name == "br" || e.hasHardBreak(e.boxChildren(node), e.stylePtr(node)) {
			return true
		}
	}

	return false
}

// inlineRunWidth is the max-content width of an inline run.
func (e *engine) inlineRunWidth(parent *box, run []*html.Node, sty *ResolvedStyle) float64 {
	measure := &cellMeasure{engine: e, em: sty.FontSize}
	if parent != nil {
		measure.root = parent.node
	}

	for _, node := range run {
		style := sty
		if node.Type == html.ElementNode {
			style = e.stylePtr(node)
		}

		if !isOutOfFlowNode(node, style) {
			measure.walk(node, style, style.WhiteSpace == cssWhiteSpaceNowrap)
		}
	}

	measure.flushLine()

	return measure.maxW
}

// floatOuterWidth is a float's margin-box width.
func (e *engine) floatOuterWidth(node *html.Node, sty *ResolvedStyle, contentW float64) float64 {
	var width float64

	switch {
	case sty.Width >= 0:
		width = e.scalePt(sty.Width)
	case sty.WidthPercent >= 0:
		width = contentW * sty.WidthPercent / oneHundred
	default:
		return e.floatIntrinsicAvail(node, sty, contentW)
	}

	if sty.geometry().BoxSizing != borderBox {
		width += sty.horizontalChrome(e)
	}

	return width + e.scalePt(sty.MarginLeft) + e.scalePt(sty.MarginRight)
}
