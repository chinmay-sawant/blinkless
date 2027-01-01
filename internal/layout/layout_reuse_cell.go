package layout

import (
	"math"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Table cells. A table is one box whose cells depend on each other, so a row
// that comes or goes changes the whole table and it is laid out again. Almost
// all of that work happens inside the cells, and a cell reads three things from
// outside of it: how wide its content may be, and where the content starts.
// So the table algorithm always runs, and asks here for the three results of a
// cell that did not change: its content widths, its height at a column width,
// and the operations of its content. Backgrounds, borders and the collapsed
// grid belong to the table and are always painted again.

// cellReuse is what one layout records about one table cell.
type cellReuse struct {
	box *box

	widthEnv   reuseEnv
	min, max   float64
	widthKnown bool

	heightEnv   reuseEnv
	height      float64
	heightKnown bool

	// The content operations are ops ones in a row inside the cell, with IDs
	// idBase+1 to idBase+ids. contentX and contentY are where they were asked
	// for, and x to h the cell at that time.
	emitEnv                     reuseEnv
	contentX, contentY          float64
	x, y, w, h                  float64
	firstBaseline, lastBaseline float64
	idBase, ids                 uint64
	ops                         int
	indentSpent                 bool
	emitKnown                   bool

	live bool
	// content says whether the cell holds what its match holds.
	content reuseVerdict
}

// reuseVerdict is an answer that is worked out once.
type reuseVerdict uint8

const (
	reuseUnknown reuseVerdict = iota
	reuseEqual
	reuseDiffers
)

// reuseProbe is the engine state a measuring pass has to leave alone.
type reuseProbe struct {
	counters [4]int
	opID     uint64
	stackCtx int32
	ops      int
	chrome   int
}

func (e *engine) reuseProbe() reuseProbe {
	return reuseProbe{e.reuseCounters(), e.nextOpID, e.nextStackCtx, len(e.ops), len(e.deferredChrome)}
}

// openCell starts the record of a cell of a table that is laid out for real.
func (e *engine) openCell(cell *box) {
	state := e.reuse
	if state == nil || e.noEmit {
		return
	}

	lo, hi := int32(0), reuseIndex(len(state.nodes))
	if state.at >= 0 {
		lo, hi = state.at+1, state.nodes[state.at].end
	}

	idx := state.seek(cell.node, lo, hi, state.nextCell)
	if idx < 0 {
		return
	}

	node := &state.nodes[idx]
	state.nextCell = node.end

	if !node.plain || cell.style != node.style {
		return
	}

	if node.cell == 0 {
		state.cells = append(state.cells, cellReuse{})
		state.cellNodes = append(state.cellNodes, idx)
		node.cell = reuseIndex(len(state.cells))
	}

	state.cells[node.cell-1] = cellReuse{box: cell}
	cell.reuseIdx = -node.cell
}

// cellRecords returns the record of a cell, the one the previous layout kept of
// the same cell or nil, and how the two compare.
func (e *engine) cellRecords(cell *box) (*cellReuse, *cellReuse, reuseClass) {
	state := e.reuse
	if state == nil || e.noEmit || cell.reuseIdx >= 0 {
		return nil, nil, reuseNone
	}

	at := -cell.reuseIdx - 1
	rec, idx := &state.cells[at], state.cellNodes[at]

	if state.prev == nil || state.class[idx] == reuseNone {
		return rec, nil, reuseNone
	}

	old := &state.prev.nodes[state.match[idx]]
	if !old.plain || old.cell == 0 {
		return rec, nil, reuseNone
	}

	// A cell is asked for up to four times.
	if rec.content == reuseUnknown {
		rec.content = reuseDiffers
		if sameReuseContent(old.node, cell.node) {
			rec.content = reuseEqual
		}
	}

	if rec.content == reuseDiffers {
		return rec, nil, reuseNone
	}

	kept := &state.prev.cells[old.cell-1]
	if !kept.live {
		return rec, nil, reuseNone
	}

	return rec, kept, state.class[idx]
}

// cellWidths sets the content widths of a cell.
func (e *engine) cellWidths(cell *box) {
	e.openCell(cell)

	rec, kept, _ := e.cellRecords(cell)
	if rec == nil {
		cell.contentMin, cell.contentW = e.measureCellMinMax(cell.node, cell.style)

		return
	}

	env, ok := e.reuseEnvOf(cell.node, 0)
	if ok && kept != nil && kept.widthKnown && kept.widthEnv == env {
		cell.contentMin, cell.contentW = kept.min, kept.max
	} else {
		before := e.reuseProbe()
		cell.contentMin, cell.contentW = e.measureCellMinMax(cell.node, cell.style)
		ok = ok && before == e.reuseProbe()
	}

	rec.widthEnv, rec.min, rec.max, rec.widthKnown = env, cell.contentMin, cell.contentW, ok
}

// keptCellHeight sets the height of a cell whose content had the same width in
// the previous layout.
func (e *engine) keptCellHeight(cell *box, width float64) bool {
	rec, kept, _ := e.cellRecords(cell)
	if rec == nil {
		return false
	}

	rec.heightEnv, rec.heightKnown = e.reuseEnvOf(cell.node, width)
	if !rec.heightKnown || kept == nil || !kept.heightKnown || kept.heightEnv != rec.heightEnv {
		return false
	}

	cell.contentH, rec.height = kept.height, kept.height

	return true
}

// keepCellHeight records a measured height. before is the state the measuring
// started from.
func (e *engine) keepCellHeight(cell *box, before reuseProbe) {
	if rec, _, _ := e.cellRecords(cell); rec != nil {
		rec.height = cell.contentH
		rec.heightKnown = rec.heightKnown && before == e.reuseProbe()
	}
}

// flowCell lays out the content of a placed cell, or copies the operations the
// previous layout has for it. strip is the depth of multi-column strips around
// the table.
func (e *engine) flowCell(cell *box, sty *ResolvedStyle, contentW, contentX, contentY float64, strip int) {
	rec, kept, class := e.cellRecords(cell)
	known := false

	if rec != nil {
		inner := e.inFlowStrip
		e.inFlowStrip = strip
		rec.emitEnv, known = e.reuseEnvOf(cell.node, contentW)
		e.inFlowStrip = inner
	}

	rec0 := e.reuseProbe()
	if known && kept != nil && class == reuseSame && kept.emitKnown && kept.emitEnv == rec.emitEnv &&
		e.copyCell(cell, kept, contentX, contentY) {
		e.reuse.counts.Cells++
	} else {
		e.flowChildrenPtr(cell, e.kids(cell.node), sty, contentW, contentX, 0, contentY)
	}

	if !known {
		return
	}

	after := e.reuseProbe()
	rec.contentX, rec.contentY = contentX, contentY
	rec.x, rec.y, rec.w, rec.h = cell.x, cell.y, cell.w, cell.height
	rec.firstBaseline, rec.lastBaseline, rec.indentSpent = cell.firstBaseline, cell.lastBaseline, cell.indentSpent
	rec.ops, rec.idBase, rec.ids = after.ops-rec0.ops, rec0.opID, after.opID-rec0.opID
	// A cell with boxes in it is laid out again: their records are separate.
	rec.emitKnown = len(cell.children) == 0 && after.counters == rec0.counters &&
		after.stackCtx == rec0.stackCtx && after.chrome == rec0.chrome
}

// copyCell appends the kept content operations of a cell at its new place.
func (e *engine) copyCell(cell *box, kept *cellReuse, contentX, contentY float64) bool {
	old, ops := kept.box, e.reuse.prevOps
	if old.clipCut || math.Abs(old.y) > maxReusePosition || old.w != kept.w || old.height != kept.h || len(old.children) != 0 || old.opStart < 0 || old.opEnd >= len(ops) {
		return false
	}

	// The cell's own chrome comes first and a collapsed grid after it. The IDs
	// tell the content apart.
	from := old.opStart
	for from <= old.opEnd && !kept.owns(&ops[from]) {
		from++
	}

	end := from + kept.ops
	if end > old.opEnd+1 {
		return false
	}

	for idx := from; idx < end; idx++ {
		if !kept.owns(&ops[idx]) || !reusableOp(&ops[idx]) {
			return false
		}
	}

	moveX, moveY := contentX-kept.contentX, contentY-kept.contentY
	deltaX, deltaY := moveX-(old.x-kept.x), moveY-(old.y-kept.y)

	shadow := e.reuse.nodes[e.reuse.cellNodes[-cell.reuseIdx-1]].shadow
	if !exactReuseMove(kept.contentX, contentX, shadow) || !exactReuseMove(kept.contentY, contentY, shadow) {
		return false
	}

	e.copyReuseOps(ops[from:end], e.nextOpID-kept.idBase, deltaX, deltaY)
	e.nextOpID += kept.ids
	cell.firstBaseline = moveBaseline(kept.firstBaseline, moveY)
	cell.lastBaseline = moveBaseline(kept.lastBaseline, moveY)
	cell.indentSpent = kept.indentSpent

	return true
}

// owns reports an operation of the cell's content.
func (c *cellReuse) owns(op *Op) bool {
	return op.ID > c.idBase && op.ID <= c.idBase+c.ids
}

// copyCellRecord carries the record of a cell over when the table around it is
// copied as a whole.
func (s *reuseState) copyCellRecord(from, idx int32, item *reuseBox, idDelta uint64) {
	oldCell := s.prev.nodes[from+item.node].cell
	if oldCell == 0 {
		return
	}

	rec := s.prev.cells[oldCell-1]
	if !rec.live || rec.box != item.old {
		return
	}

	rec.box, rec.live, rec.content = item.clone, false, reuseUnknown
	rec.idBase += idDelta
	rec.contentX, rec.contentY = rec.contentX+item.moveX, rec.contentY+item.moveY
	rec.x, rec.y = rec.x+item.moveX, rec.y+item.moveY
	rec.firstBaseline = moveBaseline(rec.firstBaseline, item.moveY)
	rec.lastBaseline = moveBaseline(rec.lastBaseline, item.moveY)

	node := &s.nodes[idx+item.node]
	if node.cell == 0 {
		s.cells = append(s.cells, rec)
		s.cellNodes = append(s.cellNodes, idx+item.node)
		node.cell = reuseIndex(len(s.cells))
	} else {
		s.cells[node.cell-1] = rec
	}

	item.clone.reuseIdx = -node.cell
}

// reuseSeekWindow is how many nodes seek looks at before it uses the index.
const reuseSeekWindow = 32

// seek returns the index of node between lo and hi, or -1. Layout visits nodes
// almost in document order, so it starts at next.
func (s *reuseState) seek(node *html.Node, lo, hi, next int32) int32 {
	from := min(max(next, lo), hi)
	for idx := from; idx < min(hi, from+reuseSeekWindow); idx++ {
		if s.nodes[idx].node == node {
			return idx
		}
	}

	if s.index == nil {
		s.index = make(map[*html.Node]int32, len(s.nodes))
		for idx := range s.nodes {
			s.index[s.nodes[idx].node] = reuseIndex(idx)
		}
	}

	if idx, ok := s.index[node]; ok && idx >= lo && idx < hi {
		return idx
	}

	return -1
}
