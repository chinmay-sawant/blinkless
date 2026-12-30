package layout

import (
	"github.com/chinmay-sawant/blinkless/internal/html"
	"strconv"
	"strings"
)

// posSide names one of the four box offsets.
type posSide int

const (
	posSideTop posSide = iota
	posSideRight
	posSideBottom
	posSideLeft
)

// setInsetSide stores one top/right/bottom/left value. A pure percentage is
// kept as a fraction and resolved in layout against the containing block;
// everything else resolves to points here, as before.
func setInsetSide(p *stylePositioning, side posSide, value string, fsize, ctxW float64) {
	var (
		pt   float64
		auto bool
		frac float64
		isPc bool
	)

	if f, ok := pureInsetPercent(value); ok {
		frac, isPc = f, true
	} else {
		switch resetValue(value) {
		case resetInitial, resetUnset, resetRevert, resetRevertLayer:
			// The offsets are not inherited, and start as auto.
			auto = true
		default:
			pt, auto = marginLenAuto(value, fsize, ctxW)
		}
	}

	switch side {
	case posSideTop:
		p.Top, p.TopAuto, p.TopPct, p.TopIsPct = pt, auto, frac, isPc
	case posSideRight:
		p.Right, p.RightAuto, p.RightPct, p.RightIsPct = pt, auto, frac, isPc
	case posSideBottom:
		p.Bottom, p.BottomAuto, p.BottomPct, p.BottomIsPct = pt, auto, frac, isPc
	case posSideLeft:
		p.Left, p.LeftAuto, p.LeftPct, p.LeftIsPct = pt, auto, frac, isPc
	}
}

// pureInsetPercent parses "10%" or "-2.5%" into a fraction.
func pureInsetPercent(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasSuffix(value, "%") || strings.ContainsAny(value, "( ") {
		return 0, false
	}

	n, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
	if err != nil {
		return 0, false
	}

	return n / 100, true
}

// parentIsFlexOrGrid reports whether node's parent is a flex or grid
// container, the only static parents whose children honor z-index.
func (e *engine) parentIsFlexOrGrid(node *html.Node) bool {
	if node == nil || node.Parent == nil {
		return false
	}

	parent := e.stylePtr(e.boxParent(node))

	return parent != nil && isFlexOrGridDisplay(parent.Display)
}

// inlineInsetSide maps inset-inline-start (end=false) or inset-inline-end
// (end=true) to the physical side for a horizontal writing mode: they swap in
// a right-to-left box.
func inlineInsetSide(p *stylePositioning, end bool) posSide {
	if (p.Direction == cssDirectionRTL) != end {
		return posSideRight
	}

	return posSideLeft
}

// shiftInlineRelative moves the ops an inline item emitted since opsFrom by
// its position:relative offset. The line cursor is not touched, so the
// following content stays where the static flow put it. Percentage offsets
// have no containing-block width here and count as auto.
func (e *engine) shiftInlineRelative(sty *ResolvedStyle, opsFrom int, replaced bool) {
	if sty == nil || sty.Position != positionRelative || opsFrom >= len(e.ops) {
		return
	}

	// Only a box that is itself inline moves with its items. The text of an
	// inline-block or other container carries the container's style, and that
	// box is already shifted by applyRelativeOffset.
	if !replaced && sty.Display != cssDisplayInline && sty.Display != "" {
		return
	}

	sty = e.styleWithResolvedInsets(sty, 0, 0, false)
	pos := sty.positioning()
	deltaX, deltaY := 0.0, 0.0

	if !pos.LeftAuto {
		deltaX = e.scalePt(pos.Left)
	} else if !pos.RightAuto {
		deltaX = -e.scalePt(pos.Right)
	}

	if !pos.TopAuto {
		deltaY = e.scalePt(pos.Top)
	} else if !pos.BottomAuto {
		deltaY = -e.scalePt(pos.Bottom)
	}

	if deltaX == 0 && deltaY == 0 {
		return
	}

	for idx := opsFrom; idx < len(e.ops); idx++ {
		shiftOpX(&e.ops[idx], deltaX)
		shiftOpY(&e.ops[idx], deltaY)
	}
}
