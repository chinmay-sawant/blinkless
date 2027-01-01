package layout

import (
	"hash/maphash"
	"math"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// reuseBox is one box of a subtree being copied.
type reuseBox struct {
	old *box
	// node is the node index within the subtree and parent the position of the
	// parent box in the list, -1 for the root.
	node, parent int32
	// oldStyle and style are the styles of the kept box and of its copy.
	oldStyle, style *ResolvedStyle
	// colors maps the text colors of the box's own inline content.
	colors  []reuseColor
	recolor bool
	clone   *box
	// moveX and moveY are how far the position the box was built at moves. An
	// atomic inline is built at the origin and placed afterwards, so its build
	// position never moves.
	moveX, moveY float64
}

type reuseColor struct {
	old, now [3]float64
}

type reuseOverrideKey struct {
	old, base *ResolvedStyle
}

// reuseSubtree copies the kept subtree of the element scope describes, or
// returns nil when anything about it is in doubt. Nothing is changed in e or in
// the previous layout in that case.
func (e *engine) reuseSubtree(node *html.Node, scope *reuseScope) *box {
	state := e.reuse
	if state.prev == nil || state.class[scope.idx] == reuseNone {
		return nil
	}

	from := state.match[scope.idx]
	old, now := &state.prev.nodes[from], &state.nodes[scope.idx]

	if !old.plain || old.rec == 0 {
		return nil
	}

	rec := &state.prev.recs[old.rec-1]
	if !rec.live || rec.env != scope.env || !rec.untouched(len(state.prevOps)) {
		return nil
	}

	current := e.stylePtr(node)
	if (rec.style == nil) != (current == now.style) || rec.style != nil && !equalReuseGeometry(rec.style, current) {
		return nil
	}

	// A grid stretches an item by painting its chrome again at the height of the
	// row, which needs the entry the build of the item leaves behind.
	if scope.env.parentFlexOrGrid && hasPotentialChrome(current, nil) {
		switch e.stylePtr(e.boxParent(node)).Display {
		case displayGrid, displayInlineGrid:
			return nil
		}
	}

	// Only subtrees with equal hashes match, and the hash is of the content the
	// kept layout saw, even if the host edited the old tree since. This rules
	// out a collision.
	if !sameReuseContent(old.node, now.node) || !state.listBoxes(rec.box, from, scope.idx, current) {
		return nil
	}

	kept := state.prevOps[rec.box.opStart : rec.box.opEnd+1]
	for idx := range kept {
		if !reusableOp(&kept[idx]) {
			return nil
		}
	}

	start, counter := len(e.ops), e.nextOpID

	// The position of the box when its build returned, before its parent moved
	// it: the parent runs again and moves the copy the same way.
	moveX, moveY := scope.posX-rec.posX, scope.posY-rec.posY
	deltaX, deltaY := moveX-(rec.box.x-rec.x), moveY-(rec.box.y-rec.y)

	if !exactReuseMove(rec.posX, scope.posX, now.shadow) || !exactReuseMove(rec.posY, scope.posY, now.shadow) ||
		math.Abs(rec.box.y) > maxReusePosition {
		return nil
	}

	e.copyReuseOps(kept, counter-rec.idBase, deltaX, deltaY)

	recolored := false
	if state.class[scope.idx] == reusePaint {
		var ok bool
		if recolored, ok = e.recolorReuse(from, scope.idx, start, deltaX, deltaY); !ok {
			clear(e.ops[start:])
			e.ops = e.ops[:start]

			return nil
		}
	}

	e.nextOpID = counter + rec.ids
	state.moveBuilds(moveX, moveY)
	root := e.cloneReuseBoxes(scope.idx, start, deltaX, deltaY)
	root.x, root.y = rec.x+moveX, rec.y+moveY
	root.firstBaseline, root.lastBaseline = moveBaseline(rec.firstBaseline, moveY), moveBaseline(rec.lastBaseline, moveY)
	state.copyRecords(from, scope.idx, counter-rec.idBase)

	own := &state.recs[now.rec-1]
	own.posX, own.posY = scope.posX, scope.posY

	state.counts.Reused++
	state.counts.Boxes += len(state.boxes)

	if moveX != 0 || moveY != 0 {
		state.counts.Moved++
	}

	if recolored {
		state.counts.Recolored++
	}

	return root
}

// exactReuseMove reports whether layout at the position now gives what moving a
// layout from the position old gives. Shadow layers snap to a grid, so a move
// that is not a multiple of it changes them. Far outside the page, where a
// forced break puts content on a canvas without pages, the coordinates
// themselves are rounded.
func exactReuseMove(old, now float64, shadow bool) bool {
	move := now - old

	return move == 0 || math.Abs(old) < maxReusePosition && math.Abs(now) < maxReusePosition &&
		(!shadow || math.Abs(move-snapShadowCoord(move)) < shadowGridTolerance)
}

const (
	// maxReusePosition keeps the rounding of a coordinate below a millionth of
	// a point.
	maxReusePosition = 1e9
	// shadowGridTolerance leaves room for the rounding of long sums.
	shadowGridTolerance = 1e-9
)

// untouched reports whether the box is still as its build left it, apart from a
// move.
func (rec *boxReuse) untouched(opCount int) bool {
	boxNode := rec.box

	return boxNode.w == rec.w && boxNode.height == rec.h && rec.ops > 0 && boxNode.opStart >= 0 && boxNode.opEnd < opCount &&
		boxNode.opEnd-boxNode.opStart+1 == int(rec.ops)
}

// listBoxes lists the boxes of a kept subtree with their styles. Boxes follow
// document order; a tree that does not, or that holds a box of its own making,
// is left to the normal layout.
func (s *reuseState) listBoxes(root *box, from, idx int32, current *ResolvedStyle) bool {
	s.boxes, s.boxBase = s.boxes[:0], idx
	cursor, end := from, s.prev.nodes[from].end

	var walk func(boxNode *box, parent int32) bool

	walk = func(boxNode *box, parent int32) bool {
		for cursor < end && s.prev.nodes[cursor].node != boxNode.node {
			cursor++
		}

		if cursor >= end || !reusableBox(boxNode) {
			return false
		}

		style := current
		if parent >= 0 {
			style = s.copiedStyle(boxNode.style, s.prev.nodes[cursor].style, s.nodes[idx+cursor-from].style)
		}

		if style == nil {
			return false
		}

		at := reuseIndex(len(s.boxes))
		s.boxes = append(s.boxes, reuseBox{old: boxNode, node: cursor - from, parent: parent, oldStyle: boxNode.style, style: style})
		cursor++

		for _, child := range boxNode.children {
			if child == nil || child.opStart < boxNode.opStart && child.opEnd >= child.opStart ||
				child.opEnd > boxNode.opEnd || !walk(child, at) {
				return false
			}
		}

		return true
	}

	return walk(root, -1)
}

func reusableBox(boxNode *box) bool {
	return !boxNode.clipCut && !boxNode.sticky && boxNode.spacing == nil && boxNode.img == nil && boxNode.posSeq == 0 &&
		boxNode.relDX == 0 && boxNode.relDY == 0 && !boxNode.hasPerspDist && !boxNode.preserveComposed &&
		boxNode.kind != boxKindReplaced
}

// copiedStyle returns the style the copy of a box gets. A box that was built
// with an adjusted copy of its cascade style, such as a flex item with a forced
// size, gets the same adjustment on the new one.
func (s *reuseState) copiedStyle(used, old, now *ResolvedStyle) *ResolvedStyle {
	if used == old {
		return now
	}

	if used == nil || old == nil || now == nil || used.groups != nil || used.Color != old.Color || used.BGColor != old.BGColor ||
		used.backgroundGroup != old.backgroundGroup || used.bordersGroup != old.bordersGroup || used.effectsGroup != old.effectsGroup {
		return nil
	}

	key := reuseOverrideKey{old: used, base: now}
	if kept := s.over[key]; kept != nil {
		return kept
	}

	kept := s.keepStyle(used)
	kept.Color, kept.BGColor, kept.CustomProps = now.Color, now.BGColor, now.CustomProps
	kept.backgroundGroup, kept.bordersGroup, kept.effectsGroup = now.backgroundGroup, now.bordersGroup, now.effectsGroup

	// TextColorWins may differ where no text fill paints.
	if used.inlineTextGroup == old.inlineTextGroup {
		kept.inlineTextGroup = now.inlineTextGroup
	}

	if s.over == nil {
		s.over = map[reuseOverrideKey]*ResolvedStyle{}
	}

	s.over[key] = kept

	return kept
}

// reusableOp reports an operation that a color change and a move describe
// completely: no transform, group, canvas or text paint payload.
func reusableOp(op *Op) bool {
	switch op.Kind {
	case OpFillRect, OpStrokeRect, OpLine, OpText, OpImage, OpLinkURI, OpGridRun:
	case OpUnknown, OpBullet, OpPath, opKindNoop:
		return false
	default:
		return false
	}

	if op.Fixed || op.Pinned || op.StickyID != 0 || op.XformSet || op.RotateDeg != 0 {
		return false
	}

	extra := op.opExtra
	if extra == nil || extra == emptyExtra {
		return true
	}

	return !extra.HasProjective && !extra.HasPath && !extra.HasGlyphBasis && !extra.HasClip &&
		extra.BlendGroup == nil && extra.GroupMark == 0 && extra.CornerPath == nil && extra.BgFixed == nil &&
		extra.Pristine == nil && extra.TextFill == nil && extra.TextStrokeFill == nil && extra.PaintOpacity == 0 &&
		extra.TextFillTint == [4]float64{} && !extra.CanvasBackground && !extra.CanvasLayer && !extra.CanvasFill
}

// copyReuseOps appends the kept operations at their new place, stamped with the
// stacking state around the element and with the IDs a fresh build would give.
func (e *engine) copyReuseOps(kept []Op, idDelta uint64, deltaX, deltaY float64) {
	start := len(e.ops)
	e.ops = append(e.ops, kept...)

	extras := make([]opExtra, countOwnedExtras(kept))
	ctxID, ctxParent := e.stackTopCtx()

	for idx := start; idx < len(e.ops); idx++ {
		op := &e.ops[idx]
		held := e.reuse.prev.isDeferred(op.ID)
		op.ID += idDelta

		if held {
			e.reuse.markDeferred(e.ops[idx : idx+1])
		}

		op.ZIndex, op.ZIndexSet = clampInt32(e.zIndex), e.zIndexSet
		op.Positioned, op.PositionedSeq = e.positioned, clampInt32(e.posSeq)

		if op.opExtra != nil && op.opExtra != emptyExtra {
			cloneOpExtraIntoSharedImage(&extras[0], op.opExtra)
			extras[0].StackCtxID, extras[0].StackCtxParentID = ctxID, ctxParent
			op.opExtra, extras = &extras[0], extras[1:]
		} else {
			op.stampStackCtx(e)
		}

		if op.Grid != nil {
			op.Grid = &GridRun{Segs: append([]GridSeg(nil), op.Grid.Segs...)}
		}

		if deltaX != 0 {
			shiftOpX(op, deltaX)
		}

		if deltaY != 0 {
			shiftOpY(op, deltaY)
		}
	}
}

// moveBuilds sets how far the build position of every listed box moves.
func (s *reuseState) moveBuilds(moveX, moveY float64) {
	s.boxes[0].moveX, s.boxes[0].moveY = moveX, moveY

	for at := 1; at < len(s.boxes); at++ {
		item := &s.boxes[at]
		if parent := &s.boxes[item.parent]; !s.builtInLine(item, parent) {
			item.moveX, item.moveY = parent.moveX, parent.moveY
		}
	}
}

// builtInLine reports a box that inline layout builds at the origin and then
// puts on its line: an atomic inline, or a block inside an inline element, which
// has no box itself.
func (s *reuseState) builtInLine(item, parent *reuseBox) bool {
	// Table rows have no box either, but their cells are placed by the table.
	if item.old.kind != boxKindCell && s.nodes[s.boxBase+item.node].parent != s.boxBase+parent.node {
		return true
	}

	switch item.style.Display {
	case cssDisplayInlineBlock, displayInlineFlex, displayInlineGrid:
		return !isFlexOrGridDisplay(parent.style.Display)
	default:
		return false
	}
}

// cloneReuseBoxes copies the listed boxes and returns the root. delta is how
// far the kept geometry moves. That differs from the move of the build position
// when the parent moved the box after its build.
func (e *engine) cloneReuseBoxes(idx int32, start int, deltaX, deltaY float64) *box {
	state := e.reuse
	shift := start - state.boxes[0].old.opStart
	seqBase := clampInt32(e.posSeqNext)

	for at := range state.boxes {
		item := &state.boxes[at]
		old := item.old
		clone := e.allocBox(nil, nil, old.kind, 0, 0)
		*clone = *old
		clone.node, clone.style = state.nodes[idx+item.node].node, item.style
		clone.x, clone.y = old.x+deltaX, old.y+deltaY
		clone.opStart, clone.opEnd = old.opStart+shift, old.opEnd+shift

		if old.opEnd < old.opStart {
			clone.opStart, clone.opEnd = start, start-1
		}

		clone.posSeq = 0
		if old.posSeqSet {
			clone.posSeqBase = seqBase
		}
		clone.children = e.allocChildSlice(len(old.children))
		clone.deferredChrome, clone.extraDeferredChrome = nil, nil
		clone.preorderRank, clone.chromeStart, clone.chromeEnd, clone.hasChromeSpan = 0, 0, 0, false
		clone.overflowClip, clone.motionParent, clone.stickyPort = nil, nil, nil
		clone.reuseIdx = 0
		clone.firstBaseline = moveBaseline(old.firstBaseline, item.moveY)
		clone.lastBaseline = moveBaseline(old.lastBaseline, item.moveY)

		// The repainter of an equal background paints the same layers: it takes the
		// geometry as an argument, and plain elements load no images.
		if old.repaintBackground != nil && (state.class == nil || state.class[idx+item.node] != reuseSame) {
			clone.repaintBackground = e.backgroundRepainter(item.style, clone.node)
		}

		if len(old.rowTops) > 0 {
			clone.rowTops = append([]float64(nil), old.rowTops...)
			for row := range clone.rowTops {
				clone.rowTops[row] += item.moveY
			}
		}

		item.clone = clone
		if item.parent >= 0 {
			parent := state.boxes[item.parent].clone
			parent.children = append(parent.children, clone)
		}
	}

	for at := range state.boxes {
		if item := &state.boxes[at]; len(item.old.rows) > 0 {
			item.clone.rows = cloneReuseRows(item.old, item.clone)
		}
	}

	return state.boxes[0].clone
}

// cloneReuseRows rebuilds a table's row index over the copied cells.
func cloneReuseRows(old, clone *box) [][]*box {
	cells := make(map[*box]*box, len(old.children))
	for at, child := range old.children {
		cells[child] = clone.children[at]
	}

	rows := make([][]*box, len(old.rows))
	for at, row := range old.rows {
		rows[at] = make([]*box, len(row))
		for cell := range row {
			rows[at][cell] = cells[row[cell]]
		}
	}

	return rows
}

// moveBaseline moves a canvas baseline. Zero means the box has none.
func moveBaseline(baseline, delta float64) float64 {
	if baseline == 0 {
		return 0
	}

	return baseline + delta
}

// copyRecords carries the records of a copied subtree over, so the next layout
// can reuse any part of it.
func (s *reuseState) copyRecords(from, idx int32, idDelta uint64) {
	for at := range s.boxes {
		item := &s.boxes[at]
		s.copyCellRecord(from, idx, item, idDelta)

		oldRec := s.prev.nodes[from+item.node].rec
		if oldRec == 0 {
			continue
		}

		rec := s.prev.recs[oldRec-1]
		if !rec.live || rec.box != item.old {
			continue
		}

		rec.box, rec.live = item.clone, false
		rec.idBase += idDelta
		rec.posX, rec.posY = rec.posX+item.moveX, rec.posY+item.moveY
		rec.x, rec.y = rec.x+item.moveX, rec.y+item.moveY
		rec.firstBaseline = moveBaseline(rec.firstBaseline, item.moveY)
		rec.lastBaseline = moveBaseline(rec.lastBaseline, item.moveY)
		s.record(idx+item.node, rec)
	}
}

// recolorReuse turns the copied operations of a subtree into the ones its new
// colors paint. It reports whether it changed anything, and false when a change
// is not provably one of color alone.
func (e *engine) recolorReuse(from, idx int32, start int, deltaX, deltaY float64) (bool, bool) {
	state := e.reuse
	changed := false
	owners := make([]int32, state.nodes[idx].end-idx)
	next := 0

	for at := range owners {
		offset := reuseIndex(at)
		old, now := state.prev.nodes[from+offset].style, state.nodes[idx+offset].style
		if now == nil {
			continue
		}

		owner, boxed := reuseIndex(next), next < len(state.boxes) && state.boxes[next].node == offset
		if boxed {
			next++
		} else {
			owner = owners[state.nodes[idx+offset].parent-idx]
		}

		// Nothing below a hidden element paints.
		if owner < 0 || now.Display == cssDisplayNone {
			owners[offset] = -1

			continue
		}

		owners[offset] = owner
		target := &state.boxes[owner]
		target.colors = append(target.colors, reuseColor{old: old.Color, now: now.Color})

		if old == now {
			continue
		}

		if old.Color != now.Color {
			if !recolorableText(old) || !recolorableText(now) {
				return false, false
			}

			target.recolor = true
		}

		if reuseChromeChanged(old, now) {
			if !boxed || !e.recolorChrome(target, start, deltaX, deltaY) {
				return false, false
			}

			changed = true
		}
	}

	texts, ok := e.recolorText(start)

	return changed || texts, ok
}

// recolorableText reports an element whose color reaches its glyphs and
// nothing else, except through its chrome, which is painted again.
func recolorableText(style *ResolvedStyle) bool {
	text := style.inlineText()
	props := style.CustomProps

	return text.ColorClear == 0 && !text.TextShadowSet && text.TextStrokeWidth == 0 && !text.TextFillSet &&
		(text.TextDecoration == "" || text.TextDecoration == cssDisplayNone) &&
		(text.TextDecorationLine == "" || text.TextDecorationLine == cssDisplayNone) &&
		!paintsTextFill(style) && props["__emph_style"] == "" && props["__text_shadow_extra"] == "" &&
		!backgroundClipsToText(style)
}

// paintsTextFill reports a style whose glyphs take a fill or stroke paint other
// than the color property.
func paintsTextFill(style *ResolvedStyle) bool {
	declared := style.declared()

	return declared.FillColor != "" || declared.FillImage != "" || declared.StrokeColor != "" || declared.StrokeImage != ""
}

// reuseChromeChanged reports whether the two styles can paint a different
// background, border, shadow or outline.
func reuseChromeChanged(old, now *ResolvedStyle) bool {
	inkChanged := old.Color != now.Color

	if old.BGColor != now.BGColor && (old.BGColor[3] > 0 || now.BGColor[3] > 0) ||
		!styleInternEqualBackground(old.background(), now.background()) ||
		inkChanged && strings.Contains(strings.ToLower(now.background().BackgroundImage), "currentcolor") {
		return true
	}

	before, after := old.effects(), now.effects()
	if before.BoxShadowSet != after.BoxShadowSet || before.BoxShadowRaw != after.BoxShadowRaw ||
		reuseShadowMoved(before, after) || inkChanged && (after.BoxShadowSet || after.BoxShadowRaw != "") {
		return true
	}

	if (outlinePaints(old) || outlinePaints(now)) && (inkChanged || old.borders().OutlineColor != now.borders().OutlineColor ||
		old.borders().OutlineColorSet != now.borders().OutlineColorSet) {
		return true
	}

	left, right := old.borders(), now.borders()

	return reuseSideChanged(left.BorderTop, right.BorderTop, inkChanged) ||
		reuseSideChanged(left.BorderRight, right.BorderRight, inkChanged) ||
		reuseSideChanged(left.BorderBottom, right.BorderBottom, inkChanged) ||
		reuseSideChanged(left.BorderLeft, right.BorderLeft, inkChanged)
}

// reuseShadowMoved reports whether the shadow longhands differ.
func reuseShadowMoved(before, after *styleEffects) bool {
	return before.BoxShadowX != after.BoxShadowX || before.BoxShadowY != after.BoxShadowY ||
		before.BoxShadowBlur != after.BoxShadowBlur || before.BoxShadowSpread != after.BoxShadowSpread ||
		before.BoxShadowColor != after.BoxShadowColor || before.BoxShadowInset != after.BoxShadowInset
}

func reuseSideChanged(old, now border, inkChanged bool) bool {
	if now.Width <= 0 || now.Style == "" || now.Style == cssDisplayNone {
		return false
	}

	return old != now || inkChanged && !now.Explicit
}

// recolorChrome paints the chrome of one block box in its old and its new
// style. The old one has to be what the box kept, and the new one may differ in
// color only. The colors then replace the kept ones.
func (e *engine) recolorChrome(item *reuseBox, start int, deltaX, deltaY float64) bool {
	if item.old.kind != boxKindBlock {
		return false
	}

	was, old := e.paintReuseChrome(item, item.oldStyle, deltaX, deltaY)
	_, now := e.paintReuseChrome(item, item.style, deltaX, deltaY)
	root := e.reuse.boxes[0].old
	at := start + item.old.opStart - root.opStart

	if len(old) != len(now) || at+len(old) > start+item.old.opEnd-root.opStart+1 || was.outlineInflate != item.old.outlineInflate {
		return false
	}

	for idx := range old {
		if kept := &e.ops[at+idx]; !sameReuseChrome(kept, &old[idx], true) || !sameReuseChrome(kept, &now[idx], false) {
			return false
		}
	}

	for idx := range now {
		kept := &e.ops[at+idx]
		kept.R, kept.G, kept.B, kept.Alpha = now[idx].R, now[idx].G, now[idx].B, now[idx].Alpha
	}

	return true
}

// paintReuseChrome paints a box's chrome at its new place on a scratch engine.
func (e *engine) paintReuseChrome(item *reuseBox, style *ResolvedStyle, deltaX, deltaY float64) (*box, []Op) {
	state := e.reuse
	if state.chrome == nil {
		state.chrome = &engine{
			opts: e.opts, ctx: e.ctx, font: e.font, faces: e.faces, registry: e.registry, styles: e.styles, scale: e.scale,
		}
	}

	probe := &box{
		node: state.nodes[state.boxBase+item.node].node, style: style, kind: item.old.kind,
		x: item.old.x + deltaX, y: item.old.y + deltaY, w: item.old.w, height: item.old.height,
	}
	scratch := state.chrome
	scratch.deferredChrome = scratch.deferredChrome[:0]
	scratch.prependChrome(0, probe, style, probe.x, probe.y, probe.w, probe.height)

	if len(scratch.deferredChrome) == 0 {
		return probe, nil
	}

	return probe, scratch.deferredChrome[0].ops
}

// sameReuseChrome compares two chrome operations of one box.
func sameReuseChrome(left, right *Op, colors bool) bool {
	if left.Kind != right.Kind || left.StrokeMask != right.StrokeMask || left.LineInset != right.LineInset ||
		left.IsBackground != right.IsBackground || left.IsJPEG != right.IsJPEG || left.Grid != nil || right.Grid != nil {
		return false
	}

	if colors && (left.R != right.R || left.G != right.G || left.B != right.B || left.Alpha != right.Alpha) {
		return false
	}

	for _, pair := range [...][2]float64{
		{left.X, right.X}, {left.Y, right.Y}, {left.W, right.W}, {left.H, right.H}, {left.Width, right.Width},
		{left.Radius, right.Radius}, {left.RadiusY, right.RadiusY},
		{left.RadiusTopLeft, right.RadiusTopLeft}, {left.RadiusTopRight, right.RadiusTopRight},
		{left.RadiusBottomRight, right.RadiusBottomRight}, {left.RadiusBottomLeft, right.RadiusBottomLeft},
		{left.RadiusTopLeftY, right.RadiusTopLeftY}, {left.RadiusTopRightY, right.RadiusTopRightY},
		{left.RadiusBottomRightY, right.RadiusBottomRightY}, {left.RadiusBottomLeftY, right.RadiusBottomLeftY},
	} {
		if math.Abs(pair[0]-pair[1]) > fillTolerance {
			return false
		}
	}

	same, _ := left.SameExtra(right)

	return same
}

// recolorText maps the text colors of every box whose inline content changed
// color. Layout joins neighboring runs of one color into one operation, so a
// box is left to the normal layout when two of its colors become one or one
// becomes two.
func (e *engine) recolorText(start int) (bool, bool) {
	boxes := e.reuse.boxes
	found := false

	for at := range boxes {
		if !boxes[at].recolor {
			continue
		}

		found = true

		for left := range boxes[at].colors {
			for right := range left {
				one, two := boxes[at].colors[left], boxes[at].colors[right]
				if (one.old == two.old) != (one.now == two.now) {
					return false, false
				}
			}
		}
	}

	if !found {
		return false, true
	}

	root := boxes[0].old
	owner := make([]int32, len(e.ops)-start)

	// Boxes are in document order, so a child overwrites its parent.
	for at := range boxes {
		for idx := boxes[at].old.opStart; idx <= boxes[at].old.opEnd; idx++ {
			owner[idx-root.opStart] = reuseIndex(at)
		}
	}

	changed := false

	for idx := range owner {
		op, item := &e.ops[start+idx], &boxes[owner[idx]]
		if op.Kind != OpText || !item.recolor {
			continue
		}

		now, ok := item.textColor([3]float64{op.R, op.G, op.B})
		if !ok {
			return false, false
		}

		changed = changed || now != [3]float64{op.R, op.G, op.B}
		op.R, op.G, op.B = now[0], now[1], now[2]
	}

	return changed, true
}

func (item *reuseBox) textColor(old [3]float64) ([3]float64, bool) {
	for idx := range item.colors {
		if item.colors[idx].old == old {
			return item.colors[idx].now, true
		}
	}

	return old, false
}

// sumReuseOps fingerprints what the operations of a layout paint and where, so
// a later layout notices when the host changed one in place.
func sumReuseOps(ops []Op) uint64 {
	sum := uint64(len(ops))

	for idx := range ops {
		op := &ops[idx]
		sum = blockFPMixUint(sum, op.ID^uint64(op.Kind)<<56^uint64(len(op.Text)))

		for _, value := range [...]float64{op.X, op.Y, op.W, op.H, op.R, op.G, op.B, op.Alpha, op.Size, op.Width, op.Radius, op.RadiusY} {
			sum = blockFPMixUint(sum, math.Float64bits(value))
		}

		if op.XformSet {
			sum = blockFPMixUint(sum, 1)
		}

		if extra := op.opExtra; extra != nil && extra != emptyExtra {
			sum = blockFPMixUint(sum, math.Float64bits(extra.PaintOpacity)^maphash.String(reuseSeed, extra.BlendMode))
			sum = blockFPMixUint(sum, math.Float64bits(extra.TextFillTint[3]))
		}
	}

	return sum
}
