package layout

import (
	"fmt"
	"math"
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Positioned boxes of one z-index paint in tree order (CSS 2.1 appendix E,
// step 8). pushZ numbers them as they are built, and an out-of-flow box is
// built after its in-flow siblings, because it needs the finished size of its
// containing block. The functions here put those late numbers where the element
// stands in the tree, and fit the numbers of a standalone relayout between the
// ones the page already has.

// flowSplit answers where a late-built child belongs among the in-flow children
// of one box. Children that are not built in tree order, as in a reversed flex
// line, have no such place for a child that falls between them.
type flowSplit struct {
	domIndex map[*html.Node]int
	parent   *html.Node
	flow     []*box
	// highest is the largest tree index up to each flow child, lowest the
	// smallest from it on.
	highest, lowest []int
}

// beforeFirstChild is the tree index of a ::before box, ahead of every child.
const beforeFirstChild = -1

func newFlowSplit(parent *html.Node, flow []*box) *flowSplit {
	split := &flowSplit{domIndex: make(map[*html.Node]int, len(parent.Children)), parent: parent, flow: flow}
	for index, child := range parent.Children {
		split.domIndex[child] = index
	}

	split.highest = make([]int, len(flow))
	split.lowest = make([]int, len(flow))

	// A box without a place in the tree, such as an anonymous wrapper, takes
	// the one of the child before it.
	index := beforeFirstChild

	for at, child := range flow {
		if child != nil {
			if own, ok := split.indexOf(child.node); ok {
				index = own
			}
		}

		split.lowest[at], split.highest[at] = index, index
		if at > 0 {
			split.highest[at] = max(index, split.highest[at-1])
		}
	}

	for at := len(flow) - 2; at >= 0; at-- {
		split.lowest[at] = min(split.lowest[at], split.lowest[at+1])
	}

	return split
}

// indexOf returns the tree index of the child of parent that holds node.
func (split *flowSplit) indexOf(node *html.Node) (int, bool) {
	for node != nil && node.Parent != split.parent {
		node = node.Parent
	}

	if node == nil {
		return 0, false
	}

	switch node.Name {
	case pseudoBoxBeforeName:
		return beforeFirstChild, true
	case pseudoBoxAfterName:
		return len(split.domIndex), true
	}

	index, ok := split.domIndex[node]

	return index, ok
}

// before returns the position of the first flow child that follows node in the
// tree, or the child count when node stays after all of them.
func (split *flowSplit) before(node *html.Node) int {
	index, ok := split.indexOf(node)
	if !ok {
		return len(split.flow)
	}

	at, _ := slices.BinarySearch(split.highest, index+1)
	if at < len(split.flow) && split.lowest[at] > index {
		return at
	}

	return len(split.flow)
}

// seqRank converts a positioned number to its rank: how many numbers this
// engine gave out before it.
func (e *engine) seqRank(number int) int {
	step := e.posSeqStep
	if step == 0 {
		step = posSeqStride
	}

	return (number - e.posSeqStart) / step
}

// lateSeq is the run of numbers one late-built child took: ranks from first up
// to end.
type lateSeq struct {
	node       *html.Node
	first, end int
}

// orderLateSeqs moves the numbers of the out-of-flow children of parent ahead
// of the in-flow siblings that follow them in the tree. flow holds the in-flow
// children, which took the ranks up to the first late one.
func (e *engine) orderLateSeqs(parent *box, flow []*box, late []lateSeq) {
	if e.noEmit || parent == nil || parent.node == nil || len(flow) == 0 || len(late) == 0 {
		return
	}

	flowEnd, end := late[0].first, late[len(late)-1].end
	if e.firstSeqRank(flow, flowEnd) == flowEnd {
		return // nothing in the flow is positioned
	}

	split := newFlowSplit(parent.node, flow)
	targets := make([]int, len(late))
	start := flowEnd

	for index, run := range late {
		targets[index] = flowEnd
		if at := split.before(run.node); at < len(flow) {
			targets[index] = e.firstSeqRank(flow[at:], flowEnd)
		}

		start = min(start, targets[index])
	}

	if start >= flowEnd {
		return
	}

	for rank := len(e.posSeqOrder); rank < end; rank++ {
		e.posSeqOrder = append(e.posSeqOrder, rank)
	}

	// The ranks a flow child took stay together when its own children move, so
	// a rank is also a position here.
	merged := make([]int, 0, end-start)

	for at := start; at <= flowEnd; at++ {
		for index, run := range late {
			if targets[index] == at {
				merged = append(merged, e.posSeqOrder[run.first:run.end]...)
			}
		}

		if at < flowEnd {
			merged = append(merged, e.posSeqOrder[at])
		}
	}

	copy(e.posSeqOrder[start:end], merged)
}

// firstSeqRank returns the rank the first of the boxes started counting at.
func (e *engine) firstSeqRank(boxes []*box, fallback int) int {
	for _, child := range boxes {
		if child == nil {
			continue
		}

		if child.posSeqSet {
			return min(e.seqRank(int(child.posSeqBase)), fallback)
		}

		if rank := e.firstSeqRank(child.children, fallback); rank < fallback {
			return rank
		}
	}

	return fallback
}

// applySeqOrder rewrites the numbers of a full layout whose late boxes moved.
func (e *engine) applySeqOrder(root *box) {
	if len(e.posSeqOrder) == 0 {
		return
	}

	numbers := make([]int32, e.seqRank(e.posSeqNext))
	for rank := range numbers {
		numbers[rank] = clampInt32(e.posSeqStart + (rank+1)*posSeqStride)
	}

	for at, rank := range e.posSeqOrder {
		numbers[rank] = clampInt32(e.posSeqStart + (at+1)*posSeqStride)
	}

	e.rewriteSeqs(root, numbers)
}

// rewriteSeqs gives every operation and box numbered by this engine the number
// of its rank. Numbers up to posSeqStart belong to the ancestors of a patch.
func (e *engine) rewriteSeqs(root *box, numbers []int32) {
	for index := range e.ops {
		if own := int(e.ops[index].PositionedSeq); own > e.posSeqStart {
			e.ops[index].PositionedSeq = numbers[e.seqRank(own)-1]
		}
	}

	walkSeqs(root, func(node *box) {
		if own := int(node.posSeq); own > e.posSeqStart {
			node.posSeq = numbers[e.seqRank(own)-1]
		}
	})
}

// walkSeqs visits the positioned boxes of a subtree.
func walkSeqs(root *box, visit func(*box)) {
	if root == nil {
		return
	}

	if root.posSeqSet && root.posSeq > 0 {
		visit(root)
	}

	for _, child := range root.children {
		walkSeqs(child, visit)
	}
}

// relayoutPlaceSeqs fits the numbers of a rebuilt subtree into the page. A
// subtree with as many positioned boxes as before takes the numbers of the kept
// one, so an unchanged subtree paints with unchanged keys. Otherwise the boxes
// share the gap between the numbers around the subtree, and a full gap refuses
// the splice: a full layout spaces the numbers out again.
func relayoutPlaceSeqs(eng *engine, prev *Result, target *relayoutTarget, newBox *box) error {
	count := eng.seqRank(eng.posSeqNext)
	if count <= 0 {
		return nil
	}

	for rank := len(eng.posSeqOrder); rank < count; rank++ {
		eng.posSeqOrder = append(eng.posSeqOrder, rank)
	}

	// Measuring takes numbers too. Only the ones something paints with count.
	numbers := make([]int32, count)
	eng.markUsedSeqs(newBox, numbers)

	used := 0

	for _, number := range numbers {
		used += int(number)
	}

	slots, err := relayoutSeqSlots(prev, target, used)
	if err != nil {
		return err
	}

	for _, rank := range eng.posSeqOrder {
		if numbers[rank] != 0 {
			numbers[rank], slots = slots[0], slots[1:]
		}
	}

	eng.rewriteSeqs(newBox, numbers)

	return nil
}

// markUsedSeqs sets the entry of every rank an operation or a box carries.
func (e *engine) markUsedSeqs(root *box, used []int32) {
	for index := range e.ops {
		if own := int(e.ops[index].PositionedSeq); own > e.posSeqStart {
			used[e.seqRank(own)-1] = 1
		}
	}

	walkSeqs(root, func(node *box) {
		if own := int(node.posSeq); own > e.posSeqStart {
			used[e.seqRank(own)-1] = 1
		}
	})
}

// relayoutSeqSlots returns count free numbers for the subtree of target, in
// paint order.
func relayoutSeqSlots(prev *Result, target *relayoutTarget, count int) ([]int32, error) {
	var slots []int32

	walkSeqs(target.box, func(node *box) { slots = append(slots, node.posSeq) })
	slices.Sort(slots)
	slots = slices.Compact(slots)

	if len(slots) >= count {
		return slots[:count], nil
	}

	var lower, upper int32

	if len(slots) > 0 {
		lower, upper = slots[0]-1, nextSeq(prev, target.box, slots[len(slots)-1])
	} else {
		lower, upper = seqNeighbours(target)
	}

	free := int64(upper) - int64(lower) - 1 - int64(count)
	if free < 0 {
		return nil, fmt.Errorf("%w: no paint order numbers are left between the boxes around it", errSubtreeNotSplicable)
	}

	first := lower + 1
	if len(slots) == 0 {
		// Leave room on both sides for a sibling that gains a box next.
		first += clampInt32(int(min(free/2, posSeqStride)))
	}

	slots = slots[:0]
	for index := range count {
		slots = append(slots, first+clampInt32(index))
	}

	return slots, nil
}

// nextSeq returns the lowest number above last outside the kept subtree.
func nextSeq(prev *Result, kept *box, last int32) int32 {
	next := int32(math.MaxInt32)

	// The kept subtree has no number above last, so it needs no exclusion, but
	// its operations can carry one a grid stretch took without a box.
	for index := range prev.Ops {
		if index >= kept.opStart && index <= kept.opEnd {
			continue
		}

		if number := prev.Ops[index].PositionedSeq; number > last {
			next = min(next, number)
		}
	}

	walkSeqs(prev.boxTreeRoot(), func(node *box) {
		if node.posSeq > last {
			next = min(next, node.posSeq)
		}
	})

	return next
}

// seqNeighbours returns the numbers around a kept subtree without positioned
// boxes: the highest one that paints before it and the lowest one after.
func seqNeighbours(target *relayoutTarget) (int32, int32) {
	lower, upper := int32(0), int32(math.MaxInt32)

	for level, ancestor := range target.ancestors {
		child := target.box
		if level+1 < len(target.ancestors) {
			child = target.ancestors[level+1]
		}

		if ancestor.posSeqSet {
			lower = max(lower, ancestor.posSeq)
		}

		before, after := paintSiblings(ancestor, child)

		for _, sibling := range before {
			walkSeqs(sibling, func(node *box) { lower = max(lower, node.posSeq) })
		}

		for _, sibling := range after {
			walkSeqs(sibling, func(node *box) { upper = min(upper, node.posSeq) })
		}
	}

	return lower, upper
}

// paintSiblings splits the siblings of child into the ones numbered before it
// and after it, by the rule orderLateSeqs applies.
func paintSiblings(parent, child *box) ([]*box, []*box) {
	var flow, late []*box

	for _, sibling := range parent.children {
		if sibling != nil && sibling.node != nil && isOutOfFlowNode(sibling.node, sibling.style) {
			late = append(late, sibling)
		} else {
			flow = append(flow, sibling)
		}
	}

	var ordered []*box

	if len(late) == 0 || parent.node == nil {
		ordered = parent.children
	} else {
		split := newFlowSplit(parent.node, flow)
		places := make([]int, len(late))

		for index, sibling := range late {
			places[index] = split.before(sibling.node)
		}

		for at := 0; at <= len(flow); at++ {
			for index, sibling := range late {
				if places[index] == at {
					ordered = append(ordered, sibling)
				}
			}

			if at < len(flow) {
				ordered = append(ordered, flow[at])
			}
		}
	}

	at := slices.Index(ordered, child)
	if at < 0 {
		return ordered, nil
	}

	return ordered[:at], ordered[at+1:]
}
