package layout

// box-decoration-break: slice (the initial value) for a wrapping inline.
//
// The element is laid out as if unbroken and then cut at the line breaks, so
// only its first fragment carries the start padding and border and only its
// last fragment carries the end ones. The cut edges also lose their border and
// their rounded corners. clone keeps the full chrome on every fragment and is
// not touched here.
//
// Collection measures every item with its full chrome. markSliceChrome then
// records which items are not the first or last of their element, and
// cutSliceEdges turns those into physical left and right cuts once the line is
// final, shrinking the item width by the chrome that is no longer there.

// sliceEligible reports whether an item takes part in slice chrome.
func sliceEligible(item *inlineItem) bool {
	return item.chrome && item.decorID != 0 && item.style != nil && !item.img &&
		!item.rubyAnnot && !inlineDecorationClone(item.style)
}

// markSliceChrome flags, per owning element, every item that is not that
// element's first (cutStart) or last (cutEnd) item in logical order. It runs
// after whitespace is collapsed and trimmed, so a dropped edge space never
// takes the element's edge chrome with it.
func markSliceChrome(items []inlineItem) {
	var first, last map[int]int

	for i := range items {
		item := &items[i]
		if !sliceEligible(item) {
			continue
		}

		if first == nil {
			first, last = make(map[int]int), make(map[int]int)
		}

		if _, seen := first[item.decorID]; !seen {
			first[item.decorID] = i
		}

		last[item.decorID] = i
	}

	if first == nil {
		return
	}

	for i := range items {
		item := &items[i]
		if !sliceEligible(item) {
			continue
		}

		item.sliceChrome = true
		item.cutStart = first[item.decorID] != i
		item.cutEnd = last[item.decorID] != i
	}
}

// markSplitEdges records that an item cut into pieces by a wrap is no longer
// one fragment: every piece after the first lost its start edge and every
// piece before the last lost its end edge.
func markSplitEdges(parts []inlineItem) {
	for i := range parts {
		if i > 0 {
			parts[i].cutStart = true
		}

		if i < len(parts)-1 {
			parts[i].cutEnd = true
		}
	}
}

// cutSliceEdges turns the logical cuts of a finished line into physical ones
// and removes the cut chrome from each item's width. The start edge is the
// right edge under direction:rtl. It is idempotent per item.
func (e *engine) cutSliceEdges(line []inlineItem) {
	for i := range line {
		item := &line[i]
		if !item.sliceChrome || item.edgesCut || item.style == nil {
			continue
		}

		item.edgesCut = true

		cutLeft, cutRight := item.cutStart, item.cutEnd
		if item.style.positioning().Direction == cssDirectionRTL {
			cutLeft, cutRight = cutRight, cutLeft
		}

		if cutLeft {
			item.noLeft = true
			item.w -= e.inlineChromeLeft(item.style)
		}

		if cutRight {
			item.noRight = true
			item.w -= e.inlineChromeRight(item.style)
		}
	}
}

// itemChromeLR is the left and right chrome an item really carries: the
// style's padding plus border, minus the edges a slice cut removed.
func (e *engine) itemChromeLR(item *inlineItem) (float64, float64) {
	left, right := e.inlineChromeLeft(item.style), e.inlineChromeRight(item.style)

	if item.noLeft {
		left = 0
	}

	if item.noRight {
		right = 0
	}

	return left, right
}

// cutCornerRadii squares the corners on a cut edge: a sliced fragment has no
// rounded corner where the element continues.
func cutCornerRadii(radii, radiiY [4]float64, noLeft, noRight bool) ([4]float64, [4]float64) {
	if noLeft {
		radii[0], radii[3], radiiY[0], radiiY[3] = 0, 0, 0, 0
	}

	if noRight {
		radii[1], radii[2], radiiY[1], radiiY[2] = 0, 0, 0, 0
	}

	return radii, radiiY
}

// cutStrokeMask is the OpStrokeRect side mask that leaves out the cut sides,
// or zero (every side) when nothing is cut.
func cutStrokeMask(noLeft, noRight bool) uint8 {
	if !noLeft && !noRight {
		return 0
	}

	mask := StrokeMaskTop | StrokeMaskBottom
	if !noRight {
		mask |= StrokeMaskRight
	}

	if !noLeft {
		mask |= StrokeMaskLeft
	}

	return mask
}
