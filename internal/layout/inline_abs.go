package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// An absolute or fixed box inside a line does not break it. Inline collection
// skips the box and notes the item it follows; painting that item gives the
// box its static position (CSS 2.1 section 10.3.7). A positioned inline
// ancestor records its fragments the same way and is the containing block.

// inlineMarks is what painting one inline item has to record.
type inlineMarks struct {
	after    []*html.Node // out-of-flow boxes that sit right after the item
	cbs      []*html.Node // positioned inline ancestors that cover the item
	footnote int          // number of the footnote this item is the call of
}

// inlineAbsState is the engine's bookkeeping for out-of-flow boxes met in
// inline content.
type inlineAbsState struct {
	depth   int          // inline runs being laid out
	edges   runEdges     // where the current run sits in its block
	found   []*html.Node // out-of-flow boxes of those runs, in document order
	statics map[*html.Node]inlinePoint
	rects   map[*html.Node]clipRect   // fragments of positioned inline boxes
	cbOf    map[*html.Node]*html.Node // box to its positioned inline ancestor
}

type inlinePoint struct {
	x, y     float64
	nextLine bool // a block-level box starts below the line, at its left edge
}

func (item *inlineItem) mark() *inlineMarks {
	if item.marks == nil {
		item.marks = &inlineMarks{}
	}

	return item.marks
}

// deferInlineAbs takes an out-of-flow element out of the inline run being
// collected and reports whether it did.
func (e *engine) deferInlineAbs(node *html.Node, sty *ResolvedStyle, out []inlineItem) bool {
	if e.inlineAbs.depth == 0 || !isOutOfFlowNode(node, sty) {
		return false
	}

	e.inlineAbs.found = append(e.inlineAbs.found, node)

	for parent := node.Parent; parent != nil && parent.Type == html.ElementNode; parent = parent.Parent {
		style := e.stylePtr(parent)
		if style.Display != cssDisplayInline {
			break
		}

		if style.Position != positionStatic {
			if e.inlineAbs.cbOf == nil {
				e.inlineAbs.cbOf = make(map[*html.Node]*html.Node)
			}

			e.inlineAbs.cbOf[node] = parent

			break
		}
	}

	if len(out) > 0 {
		marks := out[len(out)-1].mark()
		marks.after = append(marks.after, node)
	}

	return true
}

// markInlineCB tags the items of a positioned inline element that holds an
// out-of-flow box, so painting them measures its containing block.
func markInlineCB(node *html.Node, items []inlineItem) {
	for i := range items {
		marks := items[i].mark()
		marks.cbs = append(marks.cbs, node)
	}
}

// recordInlineMarks notes where one painted item put its marks. startX and
// endX bound the item on the line that starts at lineY.
func (e *engine) recordInlineMarks(marks *inlineMarks, startX, endX, lineY, lineH float64) {
	for _, node := range marks.after {
		point := inlinePoint{x: endX, y: lineY}
		if !inlineLevelDisplay(e.stylePtr(node).Display) {
			point = inlinePoint{y: lineY + lineH, nextLine: true}
		}

		if e.inlineAbs.statics == nil {
			e.inlineAbs.statics = make(map[*html.Node]inlinePoint)
		}

		e.inlineAbs.statics[node] = point
	}

	for _, node := range marks.cbs {
		rect, ok := e.inlineAbs.rects[node]
		if !ok {
			rect = clipRect{x: startX, y: lineY, w: endX - startX, h: lineH}
		} else {
			right := max(rect.x+rect.w, endX)
			rect.x = min(rect.x, startX)
			rect.w = right - rect.x
			rect.h = lineY + lineH - rect.y
		}

		if e.inlineAbs.rects == nil {
			e.inlineAbs.rects = make(map[*html.Node]clipRect)
		}

		e.inlineAbs.rects[node] = rect
	}
}

func inlineLevelDisplay(display string) bool {
	switch display {
	case cssDisplayInline, cssDisplayInlineBlock, displayInlineFlex, displayInlineGrid, "inline-table":
		return true
	}

	return false
}

// placeInlineAbs gives the out-of-flow boxes collected since mark their static
// positions. A box with no item before it stays at the run's origin.
func (e *engine) placeInlineAbs(mark int, contentX, runY float64) []*html.Node {
	if len(e.inlineAbs.found) == mark {
		return nil
	}

	nodes := append([]*html.Node(nil), e.inlineAbs.found[mark:]...)
	e.inlineAbs.found = e.inlineAbs.found[:mark]

	for _, node := range nodes {
		point, ok := e.inlineAbs.statics[node]
		if !ok {
			point = inlinePoint{x: contentX, y: runY}
		}

		if point.nextLine {
			point.x = contentX
		}

		delete(e.inlineAbs.statics, node)
		e.recordAbsStatic(node, point.x, point.y)
	}

	return nodes
}

// buildAbsChild builds one deferred out-of-flow box against the flow's
// containing block, or against its positioned inline ancestor.
func (e *engine) buildAbsChild(node *html.Node, cbW, cbX, cbY float64) *box {
	if ancestor, ok := e.inlineAbs.cbOf[node]; ok {
		if rect, ok := e.inlineAbs.rects[ancestor]; ok {
			e.absCBHeights[node] = rect.h
			e.absCBHeightUnknown = false

			return e.build(node, rect.w, rect.x, rect.y)
		}
	}

	return e.build(node, cbW, cbX, cbY)
}

// loneOutOfFlow returns the out-of-flow boxes of a run that holds only them
// and white space, and nil for any other run.
func (e *engine) loneOutOfFlow(run []*html.Node) []*html.Node {
	var found []*html.Node

	for _, node := range run {
		switch {
		case isOutOfFlowNode(node, e.stylePtr(node)):
			found = append(found, node)
		case node.Type != html.TextNode || !isAllWhitespace(node.Text):
			if node.Type != html.ElementNode || e.stylePtr(node).Display != cssDisplayNone {
				return nil
			}
		}
	}

	return found
}
