package layout

import "strings"

// inlineStream yields inline items left-to-right while supporting O(1)
// replacement of the front item when soft-hyphen or overflow splitting breaks
// one token into multiple parts. Split remainders sit on a small LIFO stack
// (pending) read before advancing srcIdx, eliminating O(n^2) slice shifts.
type inlineStream struct {
	src     []inlineItem
	srcIdx  int
	pending []inlineItem
	splits  int
	wrapped bool // a line has been packed, so later ones are continuations
}

func newInlineStream(items []inlineItem) inlineStream {
	return inlineStream{src: items}
}

func (s *inlineStream) more() bool {
	return len(s.pending) > 0 || s.srcIdx < len(s.src)
}

func (s *inlineStream) peek() *inlineItem {
	if n := len(s.pending); n > 0 {
		return &s.pending[n-1]
	}

	return &s.src[s.srcIdx]
}

func (s *inlineStream) pop() inlineItem {
	if n := len(s.pending); n > 0 {
		item := s.pending[n-1]
		s.pending = s.pending[:n-1]

		return item
	}

	item := s.src[s.srcIdx]
	s.srcIdx++

	return item
}

// replaceFront replaces the next unread item with parts[0], parts[1], ... in
// order without shifting s.src.
func (s *inlineStream) replaceFront(parts []inlineItem) {
	if n := len(s.pending); n > 0 {
		s.pending = s.pending[:n-1]
	} else {
		s.srcIdx++
	}

	for i := len(parts) - 1; i >= 0; i-- {
		s.pending = append(s.pending, parts[i])
	}

	s.splits++
}

// unread puts items back so they are read next, in order.
func (s *inlineStream) unread(items []inlineItem) {
	for i := len(items) - 1; i >= 0; i-- {
		s.pending = append(s.pending, items[i])
	}
}

// tailFits reports whether the remaining advance up to the next hard break is
// at most limit, bailing early once partial sum minus negBound exceeds limit.
func (s *inlineStream) tailFits(limit, negBound float64) bool {
	rem := 0.0

	for i := len(s.pending) - 1; i >= 0; i-- {
		item := s.pending[i]
		if item.forceBreak {
			return rem <= limit
		}

		rem += item.marginL + item.w + item.marginR
		if rem-negBound > limit {
			return false
		}
	}

	for j := s.srcIdx; j < len(s.src); j++ {
		item := s.src[j]
		if item.forceBreak {
			break
		}

		rem += item.marginL + item.w + item.marginR
		if rem-negBound > limit {
			return false
		}
	}

	return rem <= limit
}

// wrapInsideGroupWidth returns the total advance of the consecutive run of
// avoidInside items starting at the front of the stream. The spaces that end
// the group hang like those of any other word, so hang is taken off the last.
func (s *inlineStream) wrapInsideGroupWidth(hang itemHang) float64 {
	total, tail := 0.0, 0.0

	for i := len(s.pending) - 1; i >= 0; i-- {
		item := s.pending[i]
		if !item.avoidInside {
			return total - tail
		}

		total += item.marginL + item.w + item.marginR
		tail = hang(&item)
	}

	for j := s.srcIdx; j < len(s.src) && s.src[j].avoidInside; j++ {
		item := s.src[j]
		total += item.marginL + item.w + item.marginR
		tail = hang(&item)
	}

	return total - tail
}

// segmentFrom returns a contiguous slice covering prefix followed by all unread
// items up to the next hard break. When prefix and pending are empty it borrows
// directly from s.src without allocating.
func (s *inlineStream) segmentFrom(prefix []inlineItem) []inlineItem {
	if len(prefix) == 0 && len(s.pending) == 0 {
		return s.src[s.srcIdx:inlineSegmentEnd(s.src, s.srcIdx)]
	}

	end := inlineSegmentEnd(s.src, s.srcIdx)
	out := make([]inlineItem, 0, len(prefix)+len(s.pending)+(end-s.srcIdx))
	out = append(out, prefix...)

	for i := len(s.pending) - 1; i >= 0; i-- {
		if s.pending[i].forceBreak {
			return out
		}

		out = append(out, s.pending[i])
	}

	out = append(out, s.src[s.srcIdx:end]...)

	return out
}

// packInlineLineStream packs items from stream into line under the current
// float exclusion, splitting overlong tokens via stream.replaceFront.
func (e *engine) packInlineLineStream(
	stream *inlineStream, line []inlineItem, prevAvoidInside bool,
	lineX, lineW, leftY, contentX, contentW float64,
	floats *floatState, inside *shapeExclusion, allowHyphen, limitLast bool,
) ([]inlineItem, float64, float64, float64) {
	lineAdv := 0.0
	prevAvoid := prevAvoidInside

	for stream.more() {
		item := stream.peek()
		if item.forceBreak {
			break
		}

		remain := lineW - lineAdv
		if remain < 0 {
			remain = 0
		}

		if lineAdv > 0 && item.avoidInside && !prevAvoid {
			groupW := stream.wrapInsideGroupWidth(e.hangingSpaceWidth)
			if groupW <= contentW+inlineFitEpsilon && groupW > remain+inlineFitEpsilon {
				break
			}
		}

		// A group that nowrap holds together goes to the next line as a whole.
		if lineAdv > 0 && !item.keepBefore && stream.heldGroupWidth(e.hangingSpaceWidth) > remain+inlineFitEpsilon {
			break
		}

		// shape-inside: an item the line is too narrow for (or a line that sits
		// outside the contour) moves down to a line where the shape is wide
		// enough, instead of being cut in two or set outside the shape.
		if inside != nil && lineAdv == 0 && item.marginL+item.w+item.marginR > lineW+1e-6 {
			if nY, nX, nW, ok := e.insideFitLine(
				floats, inside, contentX, contentW, lineX, lineW, leftY,
				item.marginL+item.w+item.marginR, maxY(item.h/8, 0.5),
			); ok {
				leftY, lineX, lineW = nY, nX, nW
				remain = lineW
			}
		}

		canHyphen := allowHyphen
		if canHyphen && limitLast {
			_, nextW := e.lineBounds(floats, inside, contentX, contentW, leftY+maxY(item.h, 1))
			if stream.tailFits(nextW+1e-6, 0) {
				canHyphen = false
			}
		}

		// emitLine drops the spaces that start a wrapped line, so they take no
		// room. Right-to-left runs carry the word separator there.
		if lineAdv == 0 && stream.wrapped {
			e.trimLineStartSpace(item)
		}

		if canHyphen {
			if parts := e.maybeSplitHyphen(*item, remain, lineW); len(parts) > 1 {
				stream.replaceFront(parts)
				item = stream.peek()
			} else if parts := e.maybeSplitOverflow(*item, lineW, lineAdv, contentW); len(parts) > 1 {
				stream.replaceFront(parts)
				item = stream.peek()
			}
		} else if parts := e.maybeSplitOverflow(*item, lineW, lineAdv, contentW); len(parts) > 1 {
			stream.replaceFront(parts)
			item = stream.peek()
		}

		adv := item.marginL + item.w + item.marginR
		// The spaces that end a word hang past the edge, so only the rest of
		// its advance has to fit. emitLine trims them.
		fitAdv := adv - e.hangingSpaceWidth(item)
		if lineAdv > 0 && lineAdv+fitAdv > lineW+1e-6 {
			// A collapsible space after the last word or box hangs past the
			// edge. emitLine trims it, so it must not start a line of its own.
			if isHangingSpace(item) {
				line = append(line, stream.pop())
				lineAdv += adv

				continue
			}

			// Hanging-punctuation force-end (text_lines_tail.go): the
			// trailing mark may hang outside the line, so its advance does
			// not force this item to wrap. Allow-end gets no packing credit.
			if stream.forceEndCredit(e, lineAdv, fitAdv, lineW) > 0 {
				popped := stream.pop()
				line = append(line, popped)
				prevAvoid = popped.avoidInside
				lineAdv += adv

				continue
			}

			if len(line) > 0 && e.wrapBreakGluesPair(line[len(line)-1], *item, fitAdv) {
				popped := stream.pop()
				line = append(line, popped)
				prevAvoid = popped.avoidInside
				lineAdv += adv

				continue
			}

			if canHyphen {
				if parts := e.maybeSplitHyphen(*item, remain, lineW); len(parts) > 1 {
					stream.replaceFront(parts)
					item = stream.peek()
					adv = item.marginL + item.w + item.marginR

					if lineAdv+adv-e.hangingSpaceWidth(item) <= lineW+1e-6 {
						popped := stream.pop()
						line = append(line, popped)
						prevAvoid = popped.avoidInside
						lineAdv += adv

						continue
					}
				}
			}

			if len(line) > 0 && cjkBoundaryForbidden(&line[len(line)-1], item) {
				if rewound, ok := e.rewindCJKBreak(stream, line); ok {
					line = rewound

					break
				}
			}

			line = e.glueStickyTailStream(stream, line, adv)

			break
		}

		if lineAdv == 0 {
			fitAdv = max(fitAdv, stream.heldGroupWidth(e.hangingSpaceWidth))
			nY, nX, nW, retry := e.clearFloatBelow(lineX, lineW, leftY, fitAdv, contentX, contentW, floats, inside)
			leftY, lineX, lineW = nY, nX, nW

			if retry {
				continue
			}
		}

		popped := stream.pop()
		line = append(line, popped)
		prevAvoid = popped.avoidInside
		lineAdv += adv
	}

	stream.wrapped = stream.wrapped || len(line) > 0

	return line, lineX, lineW, leftY
}

// hangingSpaceWidth is the advance of the collapsible spaces that end a text
// item. CSS Text lets them hang at the end of a line.
func (e *engine) hangingSpaceWidth(item *inlineItem) float64 {
	if item.img || item.blockBox != nil || item.style == nil {
		return 0
	}

	switch item.style.WhiteSpace {
	case cssWhiteSpacePre, cssWhiteSpacePreWrap, "break-spaces":
		return 0
	}

	spaces := len(item.text) - len(strings.TrimRight(item.text, " "))
	if spaces == 0 {
		return 0
	}

	return float64(spaces) * e.measureRuneFace(' ', item.style)
}

// lineStartSpaceWidth is the advance of the collapsible spaces that start a
// text item, which take no room when the item starts a line.
func (e *engine) lineStartSpaceWidth(item *inlineItem) float64 {
	if item.img || item.blockBox != nil || item.style == nil {
		return 0
	}

	switch item.style.WhiteSpace {
	case cssWhiteSpacePre, cssWhiteSpacePreWrap, "break-spaces":
		return 0
	}

	// A space-only item is already counted whole by hangingSpaceWidth.
	rest := strings.TrimLeft(item.text, " ")
	if rest == "" || rest == item.text {
		return 0
	}

	return float64(len(item.text)-len(rest)) * e.measureRuneFace(' ', item.style)
}

// trimLineStartSpace drops the spaces lineStartSpaceWidth measures.
func (e *engine) trimLineStartSpace(item *inlineItem) {
	if width := e.lineStartSpaceWidth(item); width > 0 {
		item.text = strings.TrimLeft(item.text, " ")
		item.w -= width
	}
}

// isHangingSpace reports a text item that is only collapsible spaces.
func isHangingSpace(item *inlineItem) bool {
	if item.img || item.blockBox != nil || item.style == nil || item.text == "" ||
		item.marginL != 0 || item.marginR != 0 {
		return false
	}

	switch item.style.WhiteSpace {
	case cssWhiteSpacePre, cssWhiteSpacePreWrap, "break-spaces":
		return false
	}

	return strings.TrimLeft(item.text, " ") == ""
}

// glueStickyTailStream attaches trailing punctuation or a nowrap cluster from
// stream onto line when it must not break away from the previous item.
func (e *engine) glueStickyTailStream(stream *inlineStream, line []inlineItem, adv float64) []inlineItem {
	if len(line) == 0 || !stream.more() {
		return line
	}

	prev := line[len(line)-1]
	cur := *stream.peek()
	if !noBreakBefore(prev, cur) {
		return line
	}

	emSize := cur.style.FontSize * e.scale
	if emSize < 1 {
		emSize = 10
	}

	if adv > glueLimit(prev, cur, emSize) {
		return line
	}

	prev = stream.pop()
	line = append(line, prev)

	for stream.more() && !stream.peek().forceBreak && noBreakBefore(prev, *stream.peek()) {
		next := *stream.peek()
		acc := next.marginL + next.w + next.marginR
		if acc > glueLimit(prev, next, emSize) {
			break
		}

		prev = stream.pop()
		line = append(line, prev)
	}

	return line
}
