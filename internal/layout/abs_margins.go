package layout

// absAutoMargins places a box pinned on both sides of an axis: its auto
// margins share the space the insets and the box leave (CSS 2.1 sections
// 10.3.7 and 10.6.4). absX and absY are returned unchanged for any other box.
// cbH is zero or less when the containing block height is unknown.
func (e *engine) absAutoMargins(
	sty *ResolvedStyle, boxNode *box, absX, absY, cbX, cbY, cbW, cbH float64,
) (float64, float64) {
	pos, geom := sty.positioning(), sty.geometry()

	if !pos.LeftAuto && !pos.RightAuto && (geom.MarginLeftAuto || geom.MarginRightAuto) {
		left, right := e.scalePt(pos.Left), e.scalePt(pos.Right)
		margL, margR := e.scalePt(sty.MarginLeft), e.scalePt(sty.MarginRight)
		free := cbW - left - right - boxNode.w
		// The containing block's direction decides, taken from the parent.
		rtl := boxNode.node.Parent != nil &&
			e.stylePtr(e.boxParent(boxNode.node)).positioning().Direction == cssDirectionRTL

		switch {
		case geom.MarginLeftAuto && geom.MarginRightAuto:
			// Too wide to center: the start side stays at its inset.
			margL = max(free/two, 0)
			if free < 0 && rtl {
				margL = free
			}
		case geom.MarginLeftAuto:
			margL = free - margR
		}

		if geom.MarginLeftAuto || !rtl {
			absX = cbX + left + margL
		}
	}

	if !pos.TopAuto && !pos.BottomAuto && cbH > 0 && (geom.MarginTopAuto || geom.MarginBottomAuto) {
		top := e.scalePt(pos.Top)
		margT := e.scalePt(sty.MarginTop)
		free := cbH - top - e.scalePt(pos.Bottom) - boxNode.height

		switch {
		case geom.MarginTopAuto && geom.MarginBottomAuto:
			margT = free / two
		case geom.MarginTopAuto:
			margT = free - e.scalePt(sty.MarginBottom)
		}

		absY = cbY + top + margT
	}

	return absX, absY
}
