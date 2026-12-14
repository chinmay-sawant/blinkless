package layout

// Group boundary markers and the scope pop for blend, mask and clip-path
// groups. pushZ opens a group in layout.go; these emit and close its markers.

// addGroupMark appends a begin/end boundary op for group and returns its op
// index, or -1 when emission is suppressed.
func (e *engine) addGroupMark(group *BlendGroup, mark uint8) int {
	if group == nil || e.checkContext() || e.noEmit {
		return -1
	}

	e.nextOpID++

	markOp := Op{
		ID:            e.nextOpID,
		Kind:          OpUnknown,
		ZIndex:        clampInt32(e.zIndex),
		ZIndexSet:     e.zIndexSet,
		Positioned:    e.positioned,
		PositionedSeq: clampInt32(e.posSeq),
	}
	markOp.stampStackCtx(e)
	markOp.setGroupMark(group, mark)
	e.ops = append(e.ops, markOp)

	return len(e.ops) - 1
}

// patchGroupMark stamps the owning element's geometry onto a boundary marker.
// Flow scans (table sliver repair, row tops, page buckets) read op Y, so a
// zero-height marker at the canvas origin would move unrelated boxes.
func (e *engine) patchGroupMark(idx int, posX, posY, width, height float64) {
	if idx < 0 || idx >= len(e.ops) {
		return
	}

	e.ops[idx].X = posX
	e.ops[idx].Y = posY
	e.ops[idx].W = width
	e.ops[idx].H = height
}

// popZ restores the scope pushZ saved. When the element created a group, the
// end marker is emitted here so the markers stay balanced even when the
// subtree build emitted no paint operations.
func (e *engine) popZ(scope blendScope, boxNode *box) {
	elided := false

	// A mask-border frame raster is composed here, while the element's box
	// size and its group are both known, so repeat/round/space can tile
	// against the real destination box.
	if boxNode != nil {
		e.refreshMaskGradients(e.blendGroup, boxNode)
		e.composeMaskBorderOnGroup(e.blendGroup, boxNode)

		if scope.beginMark >= 0 {
			e.refreshClipPathMask(e.blendGroup, boxNode)
			elided = e.elideClippedGroup(scope.beginMark, boxNode)
		}
	}

	if scope.beginMark >= 0 && !elided {
		if boxNode != nil {
			e.patchGroupMark(scope.beginMark, boxNode.x, boxNode.y, boxNode.w, boxNode.height)
		}

		endMark := e.addGroupMark(e.blendGroup, groupMarkEnd)

		if boxNode != nil {
			e.patchGroupMark(endMark, boxNode.x, boxNode.y, boxNode.w, boxNode.height)
			// Keep the group's begin/end markers inside boxNode's op range so
			// later parent-level shifts (flex/grid alignment, floats, multicol)
			// translate the backdrop-filter and mask bounds with the box.
			if boxNode.opEnd < boxNode.opStart || scope.beginMark < boxNode.opStart {
				boxNode.opStart = scope.beginMark
			}
			if endMark > boxNode.opEnd {
				boxNode.opEnd = endMark
			}
		}
	}

	e.zIndex = scope.prevZ
	e.zIndexSet = scope.prevZSet
	e.positioned = scope.prevPositioned
	e.posSeq = scope.prevPosSeq
	e.blendMode = scope.prevBlendMode
	e.blendGroup = scope.prevGroup
	e.blendGroupOwner = scope.prevGroupOwner
	e.stampPopZ()
}
