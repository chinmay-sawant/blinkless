package layout

// inlineBlockPlacementDelta computes the (dx, dy) translation needed to move a
// built inline-block box onto its line position while preserving any relative
// offset already applied by applyRelativeOffset during collectInlineBlockItem.
func (e *engine) inlineBlockPlacementDelta(
	item *inlineItem, leftX, lineY, lineH, baseline float64,
) (float64, float64) {
	relX, relY := 0.0, 0.0

	if item.blockBox != nil && item.blockBox.style != nil && item.blockBox.style.Position == positionRelative {
		sty := item.blockBox.style

		if !sty.positioning().LeftAuto {
			relX = e.scalePt(sty.positioning().Left)
		} else if !sty.positioning().RightAuto {
			relX = -e.scalePt(sty.positioning().Right)
		}

		if !sty.positioning().TopAuto {
			relY = e.scalePt(sty.positioning().Top)
		} else if !sty.positioning().BottomAuto {
			relY = -e.scalePt(sty.positioning().Bottom)
		}
	}

	dx := leftX + relX - item.blockBox.x
	dy := e.alignedInlineTop(item, lineY, lineH, baseline) + relY - item.blockBox.y

	return dx, dy
}
