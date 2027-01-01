package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// relayoutKeepStickyIDs gives the sticky boxes and the operations of a
// standalone build the identities the page knows them by.
//
// The fresh engine numbers sticky boxes from one, and those numbers belong to
// other boxes of the page. A box whose element was sticky before keeps the
// number it had, so a host comparing the two displays sees the same sticky box.
// A box that is sticky for the first time gets a number above every one the
// page uses.
//
// An operation carries the number of its outermost sticky box, because every
// sticky box stamps its whole range after the boxes inside it did. A sticky box
// above the subtree therefore owns every operation the build emitted.
func relayoutKeepStickyIDs(eng *engine, prev *Result, target *relayoutTarget, newBox *box) {
	if eng.stickySeq > 0 {
		relayoutRenumberSticky(eng.ops, prev, target.box, newBox)
	}

	for _, ancestor := range target.ancestors {
		if !ancestor.sticky {
			continue
		}

		for index := range eng.ops {
			eng.ops[index].StickyID = ancestor.stickyID
		}

		return
	}
}

// relayoutRenumberSticky replaces the numbers the fresh engine handed out in
// newBox's subtree and on ops.
func relayoutRenumberSticky(ops []Op, prev *Result, kept, newBox *box) {
	keptIDs := make(map[*html.Node][]int)

	walkStickyBoxes(kept, func(boxNode *box) {
		keptIDs[boxNode.node] = append(keptIDs[boxNode.node], boxNode.stickyID)
	})

	renamed := make(map[int]int)
	highest := 0

	walkStickyBoxes(newBox, func(boxNode *box) {
		fresh := boxNode.stickyID

		if ids := keptIDs[boxNode.node]; len(ids) > 0 {
			boxNode.stickyID, keptIDs[boxNode.node] = ids[0], ids[1:]
		} else {
			if highest == 0 {
				highest = highestStickyID(prev)
			}

			highest++
			boxNode.stickyID = highest
		}

		renamed[fresh] = boxNode.stickyID
	})

	for index := range ops {
		ops[index].StickyID = renamed[ops[index].StickyID]
	}
}

// highestStickyID returns the largest sticky number the page uses. The box tree
// is read instead of the flat box list, which a paint-only splice leaves stale.
func highestStickyID(prev *Result) int {
	highest := 0

	walkStickyBoxes(prev.boxTreeRoot(), func(boxNode *box) {
		highest = max(highest, boxNode.stickyID)
	})

	return highest
}

// walkStickyBoxes calls visit for every sticky box of a subtree in document
// order. Table cells hang off children too, so rows are not followed.
func walkStickyBoxes(boxNode *box, visit func(*box)) {
	if boxNode == nil {
		return
	}

	if boxNode.sticky {
		visit(boxNode)
	}

	for _, child := range boxNode.children {
		walkStickyBoxes(child, visit)
	}
}

// sameStickyConstraints reports whether every sticky box of two subtrees
// reports the same constraint. A paint-only patch keeps the previous display's
// boxes, and a constraint holds inputs no box rectangle shows: the insets, the
// borders of the containing block, and whether a scroller sits in between. The
// caller has matched the two box shapes, and the boxes above them are shared.
func sameStickyConstraints(left, right *box, leftScroll, rightScroll placedScrollContext) bool {
	if left == nil || right == nil {
		return left == right
	}

	if left.sticky != right.sticky {
		return false
	}

	if left.sticky && !sameStickyConstraint(placedSticky(left, leftScroll), placedSticky(right, rightScroll)) {
		return false
	}

	if len(left.children) != len(right.children) {
		return false
	}

	leftScroll, rightScroll = childScrollContext(left, leftScroll), childScrollContext(right, rightScroll)

	for index := range left.children {
		if !sameStickyConstraints(left.children[index], right.children[index], leftScroll, rightScroll) {
			return false
		}
	}

	return true
}

func sameStickyConstraint(left, right *StickyConstraint) bool {
	if left.Set != right.Set || left.Viewport != right.Viewport {
		return false
	}

	for index := range left.Insets {
		if !relayoutNear(left.Insets[index], right.Insets[index]) ||
			!relayoutNear(left.Bounds[index], right.Bounds[index]) {
			return false
		}
	}

	return true
}

// stickyScrollAbove returns the scroll context a patch target's box is placed
// in, the one the placed walk reaches it with.
func stickyScrollAbove(target *relayoutTarget, scale float64) placedScrollContext {
	scroll := placedScrollContext{parent: nil, blocked: false, scale: scale}

	for _, ancestor := range target.ancestors {
		scroll = childScrollContext(ancestor, scroll)
	}

	return scroll
}
