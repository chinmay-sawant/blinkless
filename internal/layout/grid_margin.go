package layout

// Grid item margins (css-grid-1 section 6.4). Item margins never collapse: they
// take room inside the grid area, and an auto margin takes the free space on
// its side before justify-self or align-self get any.

// gridMargins are an item's used margins in points; an auto margin is zero
// here and flagged.
type gridMargins struct {
	left, right, top, bottom                 float64
	autoLeft, autoRight, autoTop, autoBottom bool
}

func (e *engine) gridItemMargins(sty *ResolvedStyle) gridMargins {
	geom := sty.geometry()
	used := func(margin float64, auto bool) float64 {
		if auto {
			return 0
		}

		return e.scalePt(margin)
	}

	return gridMargins{
		left: used(sty.MarginLeft, geom.MarginLeftAuto), right: used(sty.MarginRight, geom.MarginRightAuto),
		top: used(sty.MarginTop, geom.MarginTopAuto), bottom: used(sty.MarginBottom, geom.MarginBottomAuto),
		autoLeft: geom.MarginLeftAuto, autoRight: geom.MarginRightAuto,
		autoTop: geom.MarginTopAuto, autoBottom: geom.MarginBottomAuto,
	}
}

// offsetX is the distance from the area's left edge to the item's border box.
func (m gridMargins) offsetX(justify string, areaW, itemW float64) float64 {
	return gridMarginOffset(justify, areaW, itemW, m.left, m.right, m.autoLeft, m.autoRight)
}

// offsetY is the distance from the area's top edge to the item's border box.
func (m gridMargins) offsetY(align string, areaH, itemH float64) float64 {
	return gridMarginOffset(align, areaH, itemH, m.top, m.bottom, m.autoTop, m.autoBottom)
}

func gridMarginOffset(value string, area, item, before, after float64, autoBefore, autoAfter bool) float64 {
	free := max(area-item-before-after, 0)

	switch {
	case autoBefore && autoAfter:
		return free / two
	case autoBefore:
		return free
	case autoAfter:
		return before
	}

	return before + gridAlignOffset(value, area-before-after, item)
}
