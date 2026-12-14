package layout

// inlineStream yields inline items left-to-right while supporting O(1)
// replacement of the front item when soft-hyphen or overflow splitting breaks
// one token into multiple parts. Split remainders sit on a small LIFO stack
// (pending) read before advancing srcIdx, eliminating O(n^2) slice shifts.
type inlineStream struct {
	src     []inlineItem
	srcIdx  int
	pending []inlineItem
	splits  int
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

// tailRemaining sums the advance of unread items up to the next hard break and
// estimates the line height of the tail.
func (s *inlineStream) tailRemaining() (float64, float64) {
	rem := 0.0
	estLH := 0.0

	for i := len(s.pending) - 1; i >= 0; i-- {
		item := s.pending[i]
		if item.forceBreak {
			return rem, estLH
		}

		rem += item.marginL + item.w + item.marginR
		if estLH <= 0 && item.h > 0 {
			estLH = item.h
		}
	}

	for j := s.srcIdx; j < len(s.src); j++ {
		item := s.src[j]
		if item.forceBreak {
			break
		}

		rem += item.marginL + item.w + item.marginR
		if estLH <= 0 && item.h > 0 {
			estLH = item.h
		}
	}

	return rem, estLH
}

// wrapInsideGroupWidth returns the total advance of the consecutive run of
// avoidInside items starting at the front of the stream.
func (s *inlineStream) wrapInsideGroupWidth() float64 {
	total := 0.0

	for i := len(s.pending) - 1; i >= 0; i-- {
		item := s.pending[i]
		if !item.avoidInside {
			return total
		}

		total += item.marginL + item.w + item.marginR
	}

	for j := s.srcIdx; j < len(s.src) && s.src[j].avoidInside; j++ {
		item := s.src[j]
		total += item.marginL + item.w + item.marginR
	}

	return total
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
			groupW := stream.wrapInsideGroupWidth()
			if groupW <= contentW+inlineFitEpsilon && groupW > remain+inlineFitEpsilon {
				break
			}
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
		if lineAdv > 0 && lineAdv+adv > lineW+1e-6 {
			// Hanging-punctuation force-end (text_lines_tail.go): the
			// trailing mark may hang outside the line, so its advance does
			// not force this item to wrap. Allow-end gets no packing credit.
			if stream.forceEndCredit(e, lineAdv, adv, lineW) > 0 {
				popped := stream.pop()
				line = append(line, popped)
				prevAvoid = popped.avoidInside
				lineAdv += adv

				continue
			}

			if len(line) > 0 && e.wrapBreakGluesPair(line[len(line)-1], *item, adv) {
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

					if lineAdv+adv <= lineW+1e-6 {
						popped := stream.pop()
						line = append(line, popped)
						prevAvoid = popped.avoidInside
						lineAdv += adv

						continue
					}
				}
			}

			line = e.glueStickyTailStream(stream, line, adv)

			break
		}

		if lineAdv == 0 {
			nY, nX, nW, retry := e.clearFloatBelow(lineX, lineW, leftY, adv, contentX, contentW, floats, inside)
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

	return line, lineX, lineW, leftY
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

// preferClearForTailStream drops the current line below active floats when the
// remaining tail fits one full-width line.
func (e *engine) preferClearForTailStream(
	stream *inlineStream, isFirstItem bool,
	lineX, lineW, contentX, contentW, lineY float64,
	floats *floatState, inside *shapeExclusion, negBound float64,
) (float64, float64, float64) {
	if floats == nil || lineW >= contentW-0.5 {
		return lineY, lineX, lineW
	}

	if next, ok := e.preferFloatClearForTailStream(stream, isFirstItem, contentW, lineW, lineY, floats, negBound); ok {
		nextX, nextW := e.lineBounds(floats, inside, contentX, contentW, next)

		return next, nextX, nextW
	}

	return lineY, lineX, lineW
}

// preferFloatClearForTailStream reports whether remaining inline content fits
// one full-width line below the active floats. It bails out in O(items/line)
// via stream.tailFits before calling tailRemaining, avoiding O(n^2) scans on
// long paragraphs beside tall floats.
func (e *engine) preferFloatClearForTailStream(
	stream *inlineStream, isFirstItem bool,
	contentW, lineW, lineY float64, floats *floatState, negBound float64,
) (float64, bool) {
	if floats == nil || !stream.more() || isFirstItem {
		return lineY, false
	}

	next := floats.clearY(lineY)
	if next-lineY <= floatClearEpsilon {
		return lineY, false
	}

	if !stream.tailFits(contentW+1, negBound) {
		return lineY, false
	}

	rem, estLH := stream.tailRemaining()
	if rem <= 0 {
		return lineY, false
	}

	if estLH < 1 {
		estLH = 12
	}

	if rem > contentW+1 {
		return lineY, false
	}

	// Only drop an orphan tail below a float once at least two lines have
	// already wrapped beside it; on short floats (or line 2 of any float),
	// keep wrapping beside the float instead of leaving an empty vertical gap.
	if lineY-floats.activeTop(lineY) < estLH*2-floatClearEpsilon {
		return lineY, false
	}

	maxGap := estLH * tailGapBaseFactor
	if rem > lineW+inlineFitEpsilon {
		maxGap = estLH * tailGapNarrowFactor
	}

	if next-lineY <= maxGap {
		return next, true
	}

	return lineY, false
}
