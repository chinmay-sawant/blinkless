package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// absCBFrame is the padding box of a box that is the containing block for
// absolute and fixed descendants (positioned, transformed or contained). The
// engine keeps one per such ancestor on a stack while its children lay out, so
// an absolute box nested in a static wrapper resolves against the nearest
// positioned ancestor instead of the wrapper (CSS 2.1 10.1).
type absCBFrame struct {
	x, w    float64 // padding box left edge and width
	originY float64 // padding box top edge
	// height is the padding box height; known is false when the box has an
	// auto height that is only measured after its children lay out.
	height float64
	known  bool
}

// pushAbsCB records sty's padding box when sty establishes an absolute
// containing block. absTop is the content-box top at flow entry. It returns
// the matching pop, or nil when sty is not a containing block. e.flowCB must
// already describe sty (setFlowCB), which is how a definite height is found.
func (e *engine) pushAbsCB(sty *ResolvedStyle, contentX, contentW, absTop float64) func() {
	if !establishesAbsCBPtr(sty) {
		return nil
	}

	padL, padR := e.scalePt(sty.PaddingLeft), e.scalePt(sty.PaddingRight)
	padT, padB := e.scalePt(sty.PaddingTop), e.scalePt(sty.PaddingBottom)

	frame := absCBFrame{x: contentX - padL, w: contentW + padL + padR, originY: absTop - padT}
	if e.flowCB.set {
		frame.height, frame.known = e.flowCB.height+padT+padB, true
	}

	e.absCBStack = append(e.absCBStack, frame)
	depth := len(e.absCBStack)

	return func() { e.absCBStack = e.absCBStack[:depth-1] }
}

// nearestAbsCB returns the innermost containing-block frame, or nil.
func (e *engine) nearestAbsCB() *absCBFrame {
	if n := len(e.absCBStack); n > 0 {
		return &e.absCBStack[n-1]
	}

	return nil
}

// absCBHeight resolves the containing-block height handed to deferred
// out-of-flow children. parentCBHeight is the height measured from the parent
// itself (used when the parent is the containing block). known reports
// whether a vertical percentage can resolve against the result.
func (e *engine) absCBHeight(
	icb bool, frame *absCBFrame, parentCBHeight, posY, parentHeight float64,
) (float64, bool) {
	switch {
	case icb:
		return e.opts.Height, true
	case frame == nil:
		return parentCBHeight, true
	case frame.known:
		return frame.height, true
	default:
		// An auto-height ancestor is measured later. Use the wrapper's bottom
		// edge as the best estimate, but do not resolve percentages on it.
		return posY + parentHeight - frame.originY, false
	}
}

// styleWithResolvedInsets returns sty with percentage top/right/bottom/left
// turned into points against the containing-block padding box cbW by cbH. A
// vertical percentage with an unknown cbH counts as auto. The result is sty
// itself when nothing needs resolving; otherwise a private copy that must
// not be edited through the group editors.
func (e *engine) styleWithResolvedInsets(sty *ResolvedStyle, cbW, cbH float64, heightKnown bool) *ResolvedStyle {
	pos := sty.positioning()
	if !pos.LeftIsPct && !pos.RightIsPct && !pos.TopIsPct && !pos.BottomIsPct {
		return sty
	}

	resolved := *pos
	scale := e.scale

	if scale <= 0 {
		scale = 1
	}

	set := func(isPct *bool, pct float64, base float64, usable bool, pt *float64, auto *bool) {
		if !*isPct {
			return
		}

		*isPct = false

		if usable {
			*pt, *auto = pct*base/scale, false
		} else {
			*pt, *auto = 0, true
		}
	}

	set(&resolved.LeftIsPct, resolved.LeftPct, cbW, true, &resolved.Left, &resolved.LeftAuto)
	set(&resolved.RightIsPct, resolved.RightPct, cbW, true, &resolved.Right, &resolved.RightAuto)
	set(&resolved.TopIsPct, resolved.TopPct, cbH, heightKnown, &resolved.Top, &resolved.TopAuto)
	set(&resolved.BottomIsPct, resolved.BottomPct, cbH, heightKnown, &resolved.Bottom, &resolved.BottomAuto)

	out := *sty
	out.groups = nil
	out.positioningGroup = &resolved

	return &out
}

// buildReplacedBox builds an img, inline svg or hr box at posX, posY, or
// returns nil for any other element.
func (e *engine) buildReplacedBox(node *html.Node, sty *ResolvedStyle, availW, posX, posY float64) *box {
	switch node.Name {
	case cssTagImg:
		return e.buildImage(node, *sty, posX, posY, true)
	case cssTagSVG:
		return e.buildInlineSVG(node, *sty, posX, posY, true)
	case cssTagIframe:
		return e.buildIframeBox(node, *sty, availW, posX, posY)
	case "hr":
		return e.buildHR(node, *sty, availW, posX, posY)
	}

	return nil
}
