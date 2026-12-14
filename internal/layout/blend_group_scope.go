package layout

// Group boundary markers and the scope pop for blend, mask and clip-path
// groups. pushZ opens a group and popZ closes it; addGroupMark emits the markers.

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

	if boxNode != nil {
		boxNode.posSeqBase, boxNode.posSeq, boxNode.posSeqSet = clampInt32(scope.seqBase), clampInt32(scope.ownSeq), true
	}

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

// posSeqStride is the gap a full layout leaves between the numbers of two
// positioned elements. A standalone relayout numbers its subtree one apart
// inside the gap that follows its base, so the elements it splices in sort
// after every earlier untouched element and before every later one, even when
// the subtree gains or loses positioned elements.
const posSeqStride = 256

// blendScope captures the state pushZ overrides for one element so popZ can
// restore it and close the element's group.
type blendScope struct {
	prevZ          int
	prevZSet       bool
	prevPositioned bool
	prevPosSeq     int
	prevBlendMode  string
	prevGroup      *BlendGroup
	prevGroupOwner *ResolvedStyle
	// beginMark is the op index of this element's begin marker, -1 when the
	// element creates no group.
	beginMark int
	// seqBase is the positioned counter before this element numbered itself,
	// and ownSeq its own number, 0 when the element is not positioned. popZ
	// copies both onto the box so a later standalone relayout can reuse them.
	seqBase, ownSeq int
}

// pushZ enters one element's stacking and compositing scope, emitting the
// group begin marker when masking, blending, isolation, or backdrop filtering creates a group.
// style is the element's resolved style; pushZ reads it without copying the
// record, and owner is the same pointer that identifies the element.
func (e *engine) pushZ(style *ResolvedStyle, owner *ResolvedStyle) blendScope {
	prev := blendScope{
		prevZ:          e.zIndex,
		prevZSet:       e.zIndexSet,
		prevPositioned: e.positioned,
		prevPosSeq:     e.posSeq,
		prevBlendMode:  e.blendMode,
		prevGroup:      e.blendGroup,
		prevGroupOwner: e.blendGroupOwner,
		beginMark:      -1,
		seqBase:        e.posSeqNext,
	}
	if style.Position == positionAbsolute || style.Position == positionFixed ||
		style.Position == positionRelative || style.Position == positionSticky {
		e.positioned = true

		step := e.posSeqStep
		if step == 0 {
			step = posSeqStride
		}

		e.posSeqNext += step
		e.posSeq = e.posSeqNext
		prev.ownSeq = e.posSeq
	}

	zApplies := style.Position != "" && style.Position != positionStatic || e.zItemOK
	e.zItemOK = false

	e.enterStackingContext(style, initiatesBlendGroup(style), zApplies)
	e.stampPushZ(style, zApplies)
	e.enterBlendIsolation(style, owner)

	if e.blendGroup != prev.prevGroup {
		prev.beginMark = e.addGroupMark(e.blendGroup, groupMarkBegin)
	}

	return prev
}
