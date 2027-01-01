package layout

import (
	"math"
	"slices"
)

// An overflow clip cuts the geometry of the operations it does not contain, so
// a box whose operations were cut does not hold what its own layout emits. The
// clip comes from a box above it, which may have moved or changed by the next
// layout. These wrappers of clipPaintOp mark such boxes for layout reuse.

// clipOpCuts clips op and reports whether that changed it.
func clipOpCuts(op *Op, clip clipRect) bool {
	// A clip that contains the op still recomputes its size from its edges.
	const rounding = 1e-9

	if op.Kind == opKindNoop {
		return false
	}

	before := clipRect{x: op.X, y: op.Y, w: op.W, h: op.H}

	var segs []GridSeg
	if op.Grid != nil {
		segs = append(segs, op.Grid.Segs...)
	}

	clipPaintOp(op, clip)

	moved := func(one, two float64) bool { return math.Abs(one-two) > rounding }

	if op.Kind == opKindNoop || moved(before.x, op.X) || moved(before.y, op.Y) || moved(before.w, op.W) || moved(before.h, op.H) {
		return true
	}

	return op.Grid != nil && !slices.EqualFunc(segs, op.Grid.Segs, func(one, two GridSeg) bool {
		return !moved(one.X, two.X) && !moved(one.Y, two.Y) && !moved(one.W, two.W) && !moved(one.H, two.H)
	})
}

// clipBoxOp clips an operation that belongs to boxNode and to none of its
// children.
func (e *engine) clipBoxOp(boxNode *box, idx int, clip clipRect) {
	if e.reuse == nil {
		clipPaintOp(&e.ops[idx], clip)
	} else if clipOpCuts(&e.ops[idx], clip) {
		boxNode.clipCut = true
	}
}

// clipCellOp clips an operation of a table cell, which may be one of a box in
// the cell.
func (e *engine) clipCellOp(cell *box, idx int, clip clipRect) {
	if e.reuse == nil {
		clipPaintOp(&e.ops[idx], clip)
	} else if !e.reuse.isDeferred(e.ops[idx].ID) && clipOpCuts(&e.ops[idx], clip) {
		cell.markClipCut([]int{idx})
	}
}

// clipBoxContent clips the operations from index from on, which are the content
// of boxNode.
func (e *engine) clipBoxContent(boxNode *box, from int, clip clipRect) {
	if e.reuse == nil || boxNode == nil {
		clipOpsSlice(e.ops[from:], clip)

		return
	}

	if clip.empty() {
		return
	}

	var cut []int

	for idx := from; idx < len(e.ops); idx++ {
		// A copy holds the chrome of its boxes already. Layout adds that after
		// this clip, and the walk over the finished tree clips it.
		if !e.reuse.isDeferred(e.ops[idx].ID) && clipOpCuts(&e.ops[idx], clip) {
			cut = append(cut, idx)
		}
	}

	if len(cut) > 0 {
		boxNode.markClipCut(cut)
	}
}

// markClipCut marks the box and every box below it that holds one of the
// operations in cut, which is sorted.
func (b *box) markClipCut(cut []int) {
	b.clipCut = true

	for _, child := range b.children {
		if child == nil {
			continue
		}

		if at, _ := slices.BinarySearch(cut, child.opStart); at < len(cut) && cut[at] <= child.opEnd {
			child.markClipCut(cut)
		}
	}
}

const reuseWordBits = 64

// markDeferred notes operations layout holds back until the tree is built.
func (s *reuseState) markDeferred(ops []Op) {
	if s == nil {
		return
	}

	for idx := range ops {
		word := ops[idx].ID / reuseWordBits
		for uint64(len(s.deferred)) <= word {
			s.deferred = append(s.deferred, 0)
		}

		s.deferred[word] |= 1 << (ops[idx].ID % reuseWordBits)
	}
}

func (s *reuseState) isDeferred(id uint64) bool {
	word := id / reuseWordBits

	return word < uint64(len(s.deferred)) && s.deferred[word]&(1<<(id%reuseWordBits)) != 0
}
