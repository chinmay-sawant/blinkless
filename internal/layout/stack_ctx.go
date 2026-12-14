package layout

// stackCtxFrame is one pushZ scope in the engine stacking-context stack.
// One frame is pushed per pushZ call; id is 0 when the element creates no
// context, so popping is unconditional and balanced.
type stackCtxFrame struct {
	id     int32
	parent int32
}

// stampPushZ enters one element's stacking scope. A context is created by an
// applicable explicit z-index, a transform, opacity below 1, or a blend group.
func (e *engine) stampPushZ(style *ResolvedStyle, zApplies bool) {
	parent, _ := e.stackTopCtx()
	frame := stackCtxFrame{id: 0, parent: parent}

	if (style.positioning().ZIndexSet && zApplies) || style.effects().HasTransform ||
		style.Opacity < 1 || initiatesBlendGroup(style) {
		e.nextStackCtx++
		frame.id = e.nextStackCtx
	}

	if e.stackCtxs == nil {
		// Typical pages nest a few dozen scopes at most. One allocation here
		// replaces the 1, 2, 4, 8... growth that every layout used to pay.
		e.stackCtxs = make([]stackCtxFrame, 0, stackCtxFrameCap)
	}

	e.stackCtxs = append(e.stackCtxs, frame)
}

// stackCtxFrameCap is the starting capacity of the engine's scope stack.
const stackCtxFrameCap = 32

// stampPopZ leaves the innermost pushZ scope.
func (e *engine) stampPopZ() {
	if n := len(e.stackCtxs); n > 0 {
		e.stackCtxs = e.stackCtxs[:n-1]
	}
}

// stackTopCtx returns the innermost context id and its parent, or zeros at
// page level.
func (e *engine) stackTopCtx() (int32, int32) {
	for idx := len(e.stackCtxs) - 1; idx >= 0; idx-- {
		if e.stackCtxs[idx].id != 0 {
			return e.stackCtxs[idx].id, e.stackCtxs[idx].parent
		}
	}

	return 0, 0
}

// stampStackCtx stamps the engine's innermost context onto the op.
func (op *Op) stampStackCtx(e *engine) {
	ctxID, parent := e.stackTopCtx()
	if ctxID == 0 {
		return
	}

	extra := op.detachExtra()
	extra.StackCtxID = ctxID
	extra.StackCtxParentID = parent
}

// StackCtx returns the op's stamped innermost stacking context and its
// parent (0 at page level).
func (op Op) StackCtx() (int32, int32) {
	if op.opExtra == nil {
		return 0, 0
	}

	return op.opExtra.StackCtxID, op.opExtra.StackCtxParentID
}
