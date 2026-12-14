package layout

import "math"

const (
	blockStepEpsilon        = 1e-9
	blockStepCenterFraction = 0.5
)

// applyBlockStep applies CSS Rhythm Level 1 block-step rounding to a built
// normal-flow block child. When block-step-insert is padding-box or
// content-box, the border box height grows (or shrinks down to chrome) and the
// box's content shifts by the start-side share. When block-step-insert is
// margin-box (initial), the border box keeps its height and the extra space is
// returned as additional flow advance while the box shifts down by the
// start-side share.
func (e *engine) applyBlockStep(cblock *box, cstate *ResolvedStyle) float64 {
	if cblock == nil || cstate == nil || cstate.Declared == nil {
		return 0
	}

	margB := e.scalePt(cstate.MarginBottom)
	chrome := e.scalePt(cstate.PaddingTop+cstate.PaddingBottom) +
		e.scalePt(borderLayoutWidth(cstate, cstate.borders().BorderTop)) +
		e.scalePt(borderLayoutWidth(cstate, cstate.borders().BorderBottom))
	outer := cblock.height + e.scalePt(cstate.MarginTop) + margB

	before, after, growth, inside, stepped := e.blockStepPlan(cstate, cblock.height, outer, chrome)
	if !stepped {
		return 0
	}

	if inside {
		cblock.height += growth
		e.shiftBoxContentOnly(cblock, before)
		e.regrowBoxChrome(cblock, cstate, cblock.height)

		return 0
	}

	if before != 0 {
		cblock.y += before
		e.shiftBoxOps(cblock, 0, before)

		if cblock.firstBaseline > 0 {
			cblock.firstBaseline += before
		}
	}

	return before + after
}

// blockStepPlan computes the height adjustment for one block box from its
// block-step-size, block-step-round, block-step-insert, and block-step-align
// declarations.
func (e *engine) blockStepPlan(
	style *ResolvedStyle, boxH, outer, chrome float64,
) (float64, float64, float64, bool, bool) {
	if style == nil || outer < 0 {
		return 0, 0, 0, false, false
	}

	decl := style.declared()
	sizeText := decl.BlockStepSize
	if sizeText == "" || sizeText == cssDisplayNone {
		return 0, 0, 0, false, false
	}

	stepPt, valid := plainLength(sizeText, style.FontSize, 0)
	if !valid || stepPt <= 0 {
		return 0, 0, 0, false, false
	}

	step := e.scalePt(stepPt)
	if step <= 0 {
		return 0, 0, 0, false, false
	}

	rounded := blockStepRounded(outer, step, decl.BlockStepRound)
	delta := rounded - outer
	if math.Abs(delta) < blockStepEpsilon {
		return 0, 0, 0, false, false
	}

	insert := decl.BlockStepInsert
	if insert == "" {
		insert = "margin-box"
	}

	inside := insert != "margin-box"
	align := blockStepAlignFraction(style, decl.BlockStepAlign, insert)
	before := delta * align
	after := delta - before
	growth := 0.0

	if inside {
		growth = delta
		if delta < 0 && boxH+growth < chrome {
			effective := chrome - boxH
			if effective > 0 {
				effective = 0
			}

			scale := effective / delta
			growth = effective
			before = delta * align * scale
			after = growth - before
		}
	}

	return before, after, growth, inside, true
}

// blockStepRounded rounds outer to a multiple of step per block-step-round.
// Empty means the initial value "up". Ties under "nearest" round up.
func blockStepRounded(outer, step float64, round string) float64 {
	ratio := outer / step

	switch round {
	case "down":
		return math.Floor(ratio+blockStepEpsilon) * step
	case "nearest":
		return math.Floor(ratio+blockStepCenterFraction+blockStepEpsilon) * step
	default:
		return math.Ceil(ratio-blockStepEpsilon) * step
	}
}

// blockStepAlignFraction resolves block-step-align to the fraction of delta
// placed on the start side (0 = start, 0.5 = center, 1 = end).
func blockStepAlignFraction(style *ResolvedStyle, alignText, insert string) float64 {
	switch alignText {
	case "start":
		return 0
	case "end":
		return 1
	case "center":
		return blockStepCenterFraction
	}

	if insert == "margin-box" && style != nil {
		switch style.flex().AlignSelf {
		case "start", "flex-start":
			return 0
		case "end", "flex-end":
			return 1
		case "center":
			return blockStepCenterFraction
		}
	}

	return blockStepCenterFraction
}

// shiftBoxContentOnly translates a box's content ops, descendant deferred
// chrome, and child geometry down by deltaY without moving the box's own
// border box or its own deferred chrome.
func (e *engine) shiftBoxContentOnly(boxNode *box, deltaY float64) {
	if deltaY == 0 || boxNode == nil {
		return
	}

	if boxNode.opEnd >= boxNode.opStart {
		for k := boxNode.opStart; k <= boxNode.opEnd && k < len(e.ops); k++ {
			shiftOpY(&e.ops[k], deltaY)
		}
	}

	for _, child := range boxNode.children {
		shiftBoxDeferredChrome(child, 0, deltaY)
		shiftBoxGeometry(child, 0, deltaY)
	}

	if boxNode.firstBaseline > 0 {
		boxNode.firstBaseline += deltaY
	}
}

// regrowBoxChrome rebuilds a box's own deferred chrome (background and borders)
// at newHeight.
func (e *engine) regrowBoxChrome(boxNode *box, style *ResolvedStyle, newHeight float64) bool {
	for idx := len(e.deferredChrome) - 1; idx >= 0; idx-- {
		if e.deferredChrome[idx].b != boxNode {
			continue
		}

		at := e.deferredChrome[idx].at
		e.deferredChrome = append(e.deferredChrome[:idx], e.deferredChrome[idx+1:]...)
		boxNode.deferredChrome = nil
		boxNode.extraDeferredChrome = nil
		e.prependChrome(at, boxNode, style, boxNode.x, boxNode.y, boxNode.w, newHeight)

		return true
	}

	return false
}
