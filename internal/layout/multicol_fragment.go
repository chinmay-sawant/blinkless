package layout

import (
	"math"
	"slices"
	"sort"
)

// Page fragmentation of a multicol text strip. A box that does not fit the
// rest of its page fills that page's columns, then continues on the following
// pages, so text reads down column 1, down column 2, then the next page.
// column-fill:auto fills every column in turn; balance (and any box followed
// by a spanner) evens out the columns on the last page only.

// stripLines is a one-column text strip cut into line rows.
type stripLines struct {
	base []float64 // line baselines, ascending
	top  []float64 // line tops relative to the strip, plus its height
	// reach is how far down each line needs the page to go. Paint moves a
	// line whose baseline plus line height crosses the page edge, so this
	// reaches past the line box.
	reach           []float64
	orphans, widows int
}

// fill returns the end of the column that starts at line start, is at most
// height tall and leaves capH of page. force keeps at least one line, so a full
// page always makes progress.
func (s stripLines) fill(start int, height, capH float64, force bool) int {
	count := len(s.base)
	end := start + sort.Search(count-start, func(i int) bool {
		return s.top[start+i+1]-s.top[start] > height+1e-6 || s.reach[start+i]-s.top[start] > capH+1e-6
	})

	if end < count && count-end < s.widows && count-s.widows-start >= s.orphans {
		end = count - s.widows
	}

	switch {
	case force:
		return max(end, start+1)
	case end < count && end-start < s.orphans:
		return start // too few lines for a partial page
	default:
		return end
	}
}

// columns returns the line range end of each of nCols columns.
func (s stripLines) columns(start, nCols int, height, capH float64, force bool) []int {
	ends := make([]int, 0, min(nCols, len(s.base)-start))

	for len(ends) < nCols && start < len(s.base) {
		end := s.fill(start, height, capH, force)
		if end == start {
			break
		}

		ends = append(ends, end)
		start = end
	}

	return ends
}

// balanced returns the columns of the smallest height, at most capH, that
// holds every line from start on. It reports false when none does.
func (s stripLines) balanced(start, nCols int, capH float64, force bool) ([]int, bool) {
	for end := start + 1; end <= len(s.base); end++ {
		height := s.top[end] - s.top[start]
		if height > capH+1e-6 {
			break
		}

		ends := s.columns(start, nCols, height, capH, false)
		if len(ends) > 0 && ends[len(ends)-1] == len(s.base) {
			return ends, true
		}
	}

	ends := s.columns(start, nCols, capH, capH, force)

	return ends, len(ends) > 0 && ends[len(ends)-1] == len(s.base)
}

// plan cuts the strip into pages of columns. The first page offers firstH,
// later ones pageH. force says the first page is a whole one.
func (s stripLines) plan(nCols int, firstH, pageH float64, force, balance bool) [][]int {
	var pages [][]int

	start, capH := 0, firstH

	for start < len(s.base) {
		var ends []int

		done := false
		if balance {
			ends, done = s.balanced(start, nCols, capH, force)
		}

		if !done {
			ends = s.columns(start, nCols, capH, capH, force)
		}

		pages = append(pages, ends)
		if len(ends) > 0 {
			start = ends[len(ends)-1]
		}

		capH, force = pageH, true
	}

	return pages
}

// newStripLines reads the line rows of a strip. Baselines closer than half a
// line (superscripts) belong to one row.
func newStripLines(ops []Op, top, height, lineH float64, orphans, widows int) stripLines {
	raw := stripLineBaselinesInto(ops, 0, len(ops), nil)
	base := raw[:0]

	for _, y := range raw {
		if len(base) > 0 && y-base[len(base)-1] < lineH/2 {
			base[len(base)-1] = y

			continue
		}

		base = append(base, y)
	}

	tops := make([]float64, len(base)+1)
	for i := 1; i < len(base); i++ {
		tops[i] = base[i] - base[0]
	}

	tops[len(base)] = height
	strip := stripLines{base: base, top: tops, reach: make([]float64, len(base)), orphans: orphans, widows: widows}

	for i := range ops {
		if ops[i].Kind != OpText && ops[i].Kind != OpBullet {
			continue
		}

		row := strip.lineOf(&ops[i], top, lineH)
		tall := lineH
		if ops[i].H > 0 {
			tall = lineBoxBelow(&ops[i])
		}

		strip.reach[row] = max(strip.reach[row], ops[i].Y-top+tall)
	}

	return strip
}

// lineOf returns the line row that owns op in a strip starting at top.
func (s stripLines) lineOf(op *Op, top, lineH float64) int {
	if op.Kind == OpText || op.Kind == OpBullet {
		return max(sort.SearchFloat64s(s.base, op.Y+lineH/2)-1, 0)
	}

	mid := op.Y + op.H/2 - top

	return max(sort.SearchFloat64s(s.top[:len(s.base)], mid)-1, 0)
}

// fragmentMulticolStrip lays out a text strip whose columns do not fit the
// firstH left on this page. handled is false when the strip does fit, or holds
// something that cannot be cut by lines (floats, images); nothing is kept
// then. needSnap asks the caller to start on the next page, because not even
// the orphans fit here.
func (e *engine) fragmentMulticolStrip(
	parent *box, item multicolItem, style ResolvedStyle, nCols int, colW, gap, contentX, yPos, curY, firstH, pageH float64,
	balance, canPageSnap, hasMore bool, edges columnRuleLineEdges,
) (used float64, handled, needSnap bool) {
	if nCols < 2 || firstH <= 0 || item.h <= firstH+1e-6 {
		return 0, false, false
	}

	bmark, smark := e.markBoxes(), e.markStyles()
	opsStart, chromeStart := len(e.ops), len(e.deferredChrome)
	// Line rows come from the text ops, so a measure pass emits them too.
	noEmit := e.noEmit
	e.noEmit = false
	cblock := e.build(item.n, colW, contentX, yPos+curY)
	e.noEmit = noEmit
	rollback := func() {
		e.rollbackMulticolAnonBuild(opsStart, bmark, smark)
		e.deferredChrome = e.deferredChrome[:chromeStart]
	}

	if cblock == nil || len(multicolFloats(cblock)) > 0 ||
		slices.ContainsFunc(e.ops[opsStart:], func(op Op) bool { return op.Kind == OpImage }) {
		rollback()

		return 0, false, false
	}

	top := yPos + curY
	itemStyle := e.stylePtr(item.n)
	lineH := e.lineHeightOf(itemStyle) * e.scale
	lines := newStripLines(e.ops[opsStart:], top, cblock.height, lineH,
		multicolOrphansValue(style), multicolWidowsValue(style))

	if len(lines.base) < 2 {
		rollback()

		return 0, false, false
	}

	// Content before a spanner is always balanced.
	pages := lines.plan(nCols, firstH, pageH, !canPageSnap, balance || hasMore)
	if len(pages) < 2 {
		rollback()

		return 0, false, false
	}

	if len(pages[0]) == 0 {
		rollback()

		return 0, true, true
	}

	// Page tops and column heights of each fragment.
	boundary := (math.Floor(top/pageH+1e-9) + 1) * pageH
	lineCol := make([]int, len(lines.base))
	linePage := make([]int, len(lines.base))
	pageTops := make([]float64, len(pages))
	heights := make([]float64, len(pages))
	starts := make([]float64, len(lines.base)) // strip offset of the line's column
	line := 0

	for p, ends := range pages {
		pageTops[p] = top
		if p > 0 {
			pageTops[p] = boundary + float64(p-1)*pageH
		}

		for col, end := range ends {
			first := line
			heights[p] = max(heights[p], lines.top[end]-lines.top[first])

			for ; line < end; line++ {
				linePage[line], lineCol[line], starts[line] = p, col, lines.top[first]
			}
		}
	}

	if !noEmit {
		for k := opsStart; k < len(e.ops); k++ {
			i := lines.lineOf(&e.ops[k], top, lineH)
			shiftOpX(&e.ops[k], float64(lineCol[i])*(colW+gap))
			shiftOpY(&e.ops[k], pageTops[linePage[i]]-starts[i]-top)
		}
	} else {
		e.ops = e.ops[:opsStart]
		e.deferredChrome = e.deferredChrome[:chromeStart]
		cblock.opStart, cblock.opEnd = opsStart, opsStart-1
	}

	last := len(pages) - 1
	used = pageTops[last] + heights[last] - top
	cblock.height = used

	if parent != nil {
		parent.children = append(parent.children, cblock)
	}

	for p, ends := range pages {
		occupied := make([]bool, nCols)
		for i := range ends {
			occupied[i] = true
		}

		ruleH := heights[p]
		if p < last {
			ruleH = pageTops[p+1] - pageTops[p]
			if p == 0 {
				ruleH = firstH
			}
		}

		pageEdges := columnRuleLineEdges{}
		if p == 0 {
			pageEdges.topJunction, pageEdges.topCrossSize = edges.topJunction, edges.topCrossSize
		}

		if p == last {
			pageEdges.bottomJunction, pageEdges.bottomCrossSize = edges.bottomJunction, edges.bottomCrossSize
		}

		e.emitColumnRules(style, contentX, colW, gap, nCols, pageTops[p], ruleH, occupied, hasMore || p < last, pageEdges)
	}

	return used, true, false
}
