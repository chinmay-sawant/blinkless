package layout

// inlineBlockPlacementDelta computes the (dx, dy) translation needed to move a
// built inline-block box onto its line position while preserving any relative
// offset already applied by applyRelativeOffset during collectInlineBlockItem.
func (e *engine) inlineBlockPlacementDelta(
	item *inlineItem, leftX, lineY, lineH, baseline float64,
) (float64, float64) {
	relX, relY := 0.0, 0.0

	if item.blockBox != nil && item.blockBox.style != nil && item.blockBox.style.Position == positionRelative {
		// applyRelativeOffset stamped the resolved offset on the box.
		relX, relY = item.blockBox.relDX, item.blockBox.relDY
	}

	dx := leftX + relX - item.blockBox.x
	dy := e.alignedInlineTop(item, lineY, lineH, baseline) + relY - item.blockBox.y

	return dx, dy
}
