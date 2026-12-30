package layout

// This file keeps the items of a white-space: nowrap element on one line. A
// break between two items is up to the closest element around both, so an image
// or an inline-block follows the text around it, not its own white-space.

// holdNowrapItems marks the items from start on, which one inline element or
// block collected, as belonging on the line of the item before them. An element
// that wraps instead releases its boxes from the nowrap elements around it. Its
// text does not need that, since the style of a text item is that of its parent.
func holdNowrapItems(style *ResolvedStyle, items []inlineItem, start int) {
	if style == nil {
		return
	}

	if !keepsOneLine(style) {
		for idx := start; idx < len(items); idx++ {
			if isReplacedContent(items[idx]) && !items[idx].keepBefore {
				items[idx].wrapsAround = true
			}
		}

		return
	}

	for idx := start + 1; idx < len(items); idx++ {
		if heldByNowrap(&items[idx-1]) && heldByNowrap(&items[idx]) {
			items[idx].keepBefore = true
		}
	}
}

func keepsOneLine(style *ResolvedStyle) bool {
	return style.WhiteSpace == cssWhiteSpaceNowrap || style.WhiteSpace == cssWhiteSpacePre
}

// heldByNowrap reports whether a nowrap element around item forbids the breaks
// next to it.
func heldByNowrap(item *inlineItem) bool {
	if item.forceBreak || item.wrapsAround {
		return false
	}

	return isReplacedContent(*item) || item.style != nil && keepsOneLine(item.style)
}

// heldGroupWidth is the advance of the item at the front of the stream and of
// those kept on its line. It is 0 for an item that stands alone.
func (s *inlineStream) heldGroupWidth(hang itemHang) float64 {
	total, tail, count := 0.0, 0.0, 0

	add := func(item *inlineItem) bool {
		if count > 0 && !item.keepBefore {
			return false
		}

		total += item.marginL + item.w + item.marginR
		tail = hang(item)
		count++

		return true
	}

	for i := len(s.pending) - 1; i >= 0; i-- {
		if !add(&s.pending[i]) {
			break
		}
	}

	if count == len(s.pending) {
		for j := s.srcIdx; j < len(s.src); j++ {
			if !add(&s.src[j]) {
				break
			}
		}
	}

	if count < minInlinePairLen {
		return 0
	}

	return total - tail
}
