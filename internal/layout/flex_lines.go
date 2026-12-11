// Flex line formation: wrapping measured items into lines, the line-fit
// trial, and the per-line order helpers. Extracted from flex.go (module-wise
// split, no behavior change) so the file-size gate stays satisfied; see
// flex.go for the flex layout overview.
package layout

import (
	"slices"
)

// flexWrapLines packs measured items into flex lines, honoring wrap mode and
// reverse direction (item order within each line, then line order). The trial
// line is checked after flex grow/shrink and min/max clamping, because a
// content-based minimum can make a line overflow even when raw flex bases fit.
func (e *engine) flexWrapLines(
	items []flexMeas, wrap, reverse, wrapReverse bool, colGap, contentW float64, style *ResolvedStyle,
) [][]flexMeas {
	if !wrap {
		if reverse {
			reverseFlexMeas(items)
		}

		return [][]flexMeas{items}
	}

	var lines [][]flexMeas

	line := make([]flexMeas, 0, len(items))
	// Trial, width, and frozen scratches are sized once per container. Every
	// wrap trial reuses them instead of allocating a trial line plus width
	// and clamp slices per item.
	trial := getFlexMeas(len(items))[:len(items)]
	defer putFlexMeas(trial)

	widthScratch := rentFloats(len(items))
	defer returnFloats(widthScratch)

	frozenScratch := getFlexBools(len(items))
	defer putFlexBools(frozenScratch)

	maxLines := flexLineCountOf(style)
	run := &flexLineRun{}
	poll := newCtxPoll(e.ctx)
	for _, item := range items {
		if poll.poll() {
			e.err = poll.err

			return nil
		}

		line = e.flexWrapPlaceItem(&lines, line, item, reverse, colGap, contentW, trial, widthScratch, frozenScratch, maxLines, run)
	}

	if len(line) > 0 {
		lines = append(lines, finalizeFlexLine(line, reverse))
	}

	if wrapReverse {
		slices.Reverse(lines)
	}

	return lines
}

// flexWrapPlaceItem places one item on the current flex line, closing the line
// first when wrap-before: flex asks for it or the item does not fit after flex
// grow/shrink, and closing again when wrap-after: flex asks for it. It returns
// the (possibly empty) current line. maxLines is flex-line-count: once the
// current line is the last one allowed, no rule closes it, so the remaining
// items stay on it and flex-shrink or overflow handles them.
func (e *engine) flexWrapPlaceItem(
	lines *[][]flexMeas, line []flexMeas, item flexMeas,
	reverse bool, colGap, contentW float64,
	trial []flexMeas, widthScratch []float64, frozenScratch []bool, maxLines int, run *flexLineRun,
) []flexMeas {
	// wrap-before: flex forces a new flex line even when the item fits
	// (wrap_break.go; nowrap returns before this loop).
	if len(line) > 0 && !flexAtLineCap(len(*lines), maxLines) && e.flexWrapBreakBefore(item) {
		*lines = append(*lines, finalizeFlexLine(line, reverse))
		line = nil
	}

	if len(line) == 0 {
		*run = flexLineRun{simple: true}
	}

	extent, simple := e.flexRunExtent(item, contentW)

	// An open line of rigid, uncapped items fits while its floored sizes plus
	// margins and gaps fit. Nothing then grows, shrinks or clamps, so the
	// trial below would agree and is skipped. This keeps a line of many
	// items linear instead of re-resolving the whole line per item.
	fastFit := len(line) > 0 && run.simple && simple &&
		run.sum+colGap+extent <= contentW+layoutEpsilon

	// The fit trial copies the committed line plus the candidate into the
	// container-owned scratch instead of allocating a trial slice per item.
	if len(line) > 0 && !fastFit && !flexAtLineCap(len(*lines), maxLines) {
		n := copy(trial, line)
		trial[n] = item

		if !e.flexLineFitsInto(trial[:n+1], contentW, colGap, widthScratch[:n+1], frozenScratch[:n+1]) {
			*lines = append(*lines, finalizeFlexLine(line, reverse))
			line = nil
			*run = flexLineRun{simple: true}
		}
	}

	if len(line) > 0 {
		run.sum += colGap
	}

	run.sum += extent
	run.simple = run.simple && simple
	line = append(line, item)

	// wrap-after: flex ends the line after the item.
	if !flexAtLineCap(len(*lines), maxLines) && e.flexWrapBreakAfter(item) {
		*lines = append(*lines, finalizeFlexLine(line, reverse))
		line = nil
	}

	return line
}

// flexLineRun is the running state of the open wrapped line: the sum of each
// item's floored main size plus margins and gaps, and whether every item so
// far is rigid (no flex-grow, no max-width), which is when that sum is exact.
type flexLineRun struct {
	sum    float64
	simple bool
}

// flexRunExtent returns an item's floored main size plus its row margins, and
// whether the item is rigid for the line-run shortcut.
func (e *engine) flexRunExtent(item flexMeas, contentW float64) (float64, bool) {
	size := item.baseW
	if floor := e.flexMinMainSize(item, contentW); floor > size {
		size = floor
	}

	style := e.stylePtr(item.n)
	simple := item.grow <= 0 && style != nil && style.geometry().MaxWidth < 0

	return size + flexRowNormalMargins(e, item), simple
}

func (e *engine) flexLineFitsInto(items []flexMeas, contentW, gap float64, widths []float64, frozen []bool) bool {
	e.flexLineWidthsInto(items, contentW, gap, widths, frozen)
	total := gap * float64(len(widths)-1)

	for idx, width := range widths {
		total += width + flexRowNormalMargins(e, items[idx])
	}

	if total > contentW+layoutEpsilon {
		return false
	}

	// A wrapped line may be a few points over its raw hypothetical sizes when
	// flex-shrink resolves font-metric rounding. Do not use a large shrink to
	// defeat wrapping: that collapses later items into unreadable slivers and
	// also pulls full-width captions into the row. A candidate is therefore
	// accepted only when every positive-base item remains within ten percent of
	// its hypothetical size.
	const maxLineShrink = 0.10

	for idx, item := range items {
		if item.baseW <= layoutEpsilon || item.shrink <= 0 {
			continue
		}

		if widths[idx] < item.baseW*(1-maxLineShrink) {
			return false
		}
	}

	return true
}

func finalizeFlexLine(line []flexMeas, reverse bool) []flexMeas {
	if reverse {
		reverseFlexMeas(line)
	}

	return line
}

func reverseFlexMeas(line []flexMeas) {
	slices.Reverse(line)
}
