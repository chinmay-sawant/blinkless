package layout

import (
	"cmp"
	"math"
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Fragmentation of a column box with several children, images, floats or a
// definite height, on pages and on continuous canvases.
// The children are laid out once as ordinary block flow in one column-wide
// strip, the strip is cut into units that cannot be split (text lines, images,
// boxes without lines), and the units fill column 1, column 2, then the next
// page. Backgrounds and borders are sliced at the same cuts.

// flowUnit is one unsplittable slice of the strip, in canvas coordinates of the
// unfragmented strip.
type flowUnit struct {
	top, bottom float64
	// reach is how far down the unit needs the page to go. Paint moves a line
	// whose baseline plus line height crosses the page edge.
	reach float64
	// keep forbids a break before the unit; forced demands one. soft marks a
	// keep that only orphans or widows ask for.
	keep, forced, soft bool
	// lines counts the text lines merged into the unit.
	lines int
	// line is the unit's place in its paragraph; widow marks a keep that
	// only widows ask for.
	line  int
	widow bool
	// lead is the margin kept above the unit after a forced break.
	lead float64
}

// flowStrip is the unit list of a strip that starts at top.
type flowStrip struct {
	top   float64
	units []flowUnit
	// tail is the margin under the last child, counted in the last unit.
	tail float64
	// relax lets a column with no other break ignore orphans and widows.
	// splitWidows breaks widows rather than move a whole paragraph on.
	relax, splitWidows bool
}

// trimmed drops the margin under the last child, which the foot of a column of
// definite height truncates.
func (s flowStrip) trimmed() flowStrip {
	if s.tail > 0 {
		s.units = slices.Clone(s.units)
		s.units[len(s.units)-1].bottom -= s.tail
	}

	return s
}

// start is the strip y where a column beginning with unit i starts. The margin
// above a unit is dropped at an unforced break, not at the strip start.
func (s flowStrip) start(i int) float64 {
	if i == 0 {
		return s.top
	}

	return s.units[i].top - s.units[i].lead
}

// fill returns the end of the column that starts at unit first, is at most
// height tall and leaves capH of page. force keeps at least one unit, and
// gives up the break rules when they leave no break at all.
func (s flowStrip) fill(first int, height, capH float64, force bool) int {
	from, end := s.start(first), first
	for ; end < len(s.units); end++ {
		unit := s.units[end]
		if end > first && unit.forced || unit.bottom-from > height+1e-6 || unit.reach-from > capH+1e-6 {
			break
		}
	}

	if end == len(s.units) || s.units[end].forced && end > first {
		return end
	}

	for cut := end; cut > first; cut-- {
		if !s.units[cut].keep {
			// Chrome 143 with column-fill: auto: if the only break left is
			// before the paragraph, though its orphans fit here, it splits
			// the paragraph and leaves too few widows.
			if last := s.units[end]; s.splitWidows && last.widow && last.soft && cut <= end-last.line {
				return end
			}

			return cut
		}
	}

	for cut := end; s.relax && cut > first; cut-- {
		if s.units[cut].soft {
			return cut
		}
	}

	if force {
		return max(end, first+1)
	}

	return first
}

func (s flowStrip) columns(first, nCols int, height, capH float64, force bool) []int {
	var ends []int

	for len(ends) < nCols && first < len(s.units) {
		end := s.fill(first, height, capH, force)
		if end == first {
			break
		}

		ends = append(ends, end)
		first = end
	}

	return ends
}

func (s flowStrip) holdsRest(ends []int) bool {
	return len(ends) > 0 && ends[len(ends)-1] == len(s.units)
}

// balanced returns the columns of the smallest height, at most limit, that hold
// every unit from first on. Like Chrome, it breaks orphans and widows before
// it makes the columns taller.
func (s flowStrip) balanced(first, nCols int, limit, capH float64) ([]int, bool) {
	s.relax = true
	best := s.columns(first, nCols, limit, capH, false)
	if !s.holdsRest(best) {
		return nil, false
	}

	low, high := 0.0, limit
	for high-low > 0.05 {
		mid := (low + high) / 2
		if ends := s.columns(first, nCols, mid, capH, false); s.holdsRest(ends) {
			best, high = ends, mid
		} else {
			low = mid
		}
	}

	return best, true
}

// plan cuts the strip into pages of columns. The first page offers firstH,
// later ones pageH. force says the first page is a whole one. left is what
// remains of a definite height, +Inf without one: the page that uses it up
// takes every remaining unit, in overflow columns past the last one.
func (s flowStrip) plan(nCols int, firstH, pageH, left float64, force, balance bool) [][]int {
	var pages [][]int

	s.splitWidows = !balance
	first, capH := 0, firstH

	for first < len(s.units) {
		var ends []int

		limit, last := min(capH, left), left <= capH+1e-6

		done := false
		if balance {
			ends, done = s.balanced(first, nCols, limit, capH)
		}

		switch {
		case done:
		case last:
			ends = s.trimmed().columns(first, len(s.units), limit, capH, true)
		default:
			ends = s.columns(first, nCols, limit, capH, force)
		}

		pages = append(pages, ends)
		if len(ends) > 0 {
			first = ends[len(ends)-1]
		} else if force {
			break
		}

		left = max(left-capH, 0)
		capH, force = pageH, true
	}

	return pages
}

// rows cuts the strip into rows of columns of height rowH (Multicol-2
// column-height and column-wrap). Only the last row balances: the earlier
// ones cannot hold the rest, so they fill.
func (s flowStrip) rows(nCols int, rowH float64, balance bool) [][]int {
	var rows [][]int

	s.splitWidows = !balance

	for first := 0; first < len(s.units); {
		var ends []int

		done := false
		if balance {
			ends, done = s.balanced(first, nCols, rowH, math.Inf(1))
		}

		if !done {
			ends = s.trimmed().columns(first, nCols, rowH, math.Inf(1), true)
		}

		rows = append(rows, ends)
		first = ends[len(ends)-1]
	}

	return rows
}

// flowShape is the height rules of the column box.
type flowShape struct {
	// stretch carries the last columns down to the end of the height.
	stretch bool
	// rowH is the height of a row of columns, 0 without rows.
	rowH, rowGap float64
}

// bandTops places the pages, or rows of columns, of a strip that starts at
// top. A row that would cross a page edge starts on the next page.
func (f flowShape) bandTops(count int, top, pageH float64) []float64 {
	tops := make([]float64, count)
	boundary := (math.Floor(top/pageH+1e-9) + 1) * pageH

	for i, next := 0, top; i < count; i++ {
		switch {
		case f.rowH > 0:
			pageTop := math.Floor(next/pageH+1e-9) * pageH
			if next+f.rowH > pageTop+pageH+1e-6 && next > pageTop+1e-6 {
				next = pageTop + pageH
			}

			tops[i] = next
			next += f.rowH + f.rowGap
		case i == 0:
			tops[i] = top
		default:
			tops[i] = boundary + float64(i-1)*pageH
		}
	}

	return tops
}

// multicolFlows reports whether a segment is fragmented as a block flow. A
// single run of text keeps the line based paths, unless it holds images or
// floats, which those cannot cut.
func (e *engine) multicolFlows(items []multicolItem) bool {
	if len(items) != 1 || !e.multicolSplitsLines(items) {
		return true
	}

	return e.multicolHasReplaced(items[0].n)
}

func (e *engine) multicolHasReplaced(node *html.Node) bool {
	return slices.ContainsFunc(e.boxChildren(node), func(child *html.Node) bool {
		if child.Type != html.ElementNode {
			return false
		}

		style := e.stylePtr(child)

		return style.Display != displayNone && (child.Name == "img" || child.Name == "svg" ||
			style.Float != "" && style.Float != cssDisplayNone && style.declared().FloatDefer == "" ||
			e.multicolHasReplaced(child))
	})
}

// multicolFlowsSegment reports whether a segment takes the block flow path.
// A lone run of text in rows of columns keeps the older path, and so do empty
// boxes on a continuous canvas or in a definite height: there are no lines to
// split.
func (e *engine) multicolFlowsSegment(
	style ResolvedStyle, items []multicolItem, paginated bool, definiteH float64,
) bool {
	switch {
	case style.columns().ColumnHeight >= 0:
		return e.multicolFlows(items) && e.multicolHasText(items)
	case definiteH >= 0:
		return e.multicolHasText(items)
	case paginated:
		return e.multicolFlows(items)
	default:
		// column-fill: auto with no height fills the first column, which the
		// line strip of a lone paragraph cannot do: it always balances.
		fillsFirst := style.columns().ColumnFill == overflowAuto

		return (e.multicolFlows(items) || fillsFirst) && e.multicolHasText(items)
	}
}

func (e *engine) multicolHasText(items []multicolItem) bool {
	var holds func(node *html.Node) bool

	holds = func(node *html.Node) bool {
		if node.Type == html.TextNode {
			return !isAllWhitespace(node.Text)
		}

		return node.Type == html.ElementNode && e.stylePtr(node).Display != displayNone &&
			slices.ContainsFunc(e.boxChildren(node), holds)
	}

	return slices.ContainsFunc(items, func(item multicolItem) bool { return holds(item.n) })
}

// placeMulticolFlow fragments a segment from curY, moving to the next page
// when not even the first units fit on this one.
func (e *engine) placeMulticolFlow(
	parent *box, nodes []*html.Node, style ResolvedStyle, nCols int, colW, gap, contentX, yPos, curY, pageH float64,
	left float64, balance, hasMore bool, shape flowShape, edges columnRuleLineEdges,
) (float64, bool) {
	skipped := 0.0

	for {
		absTop := yPos + curY + skipped
		pageTop := math.Floor(absTop/pageH+1e-9) * pageH
		canSnap := skipped == 0 && absTop > pageTop+1e-6
		used, handled, needSnap := e.fragmentMulticolFlow(parent, nodes, style, nCols, colW, gap,
			contentX, yPos, curY+skipped, pageTop+pageH-absTop, pageH, max(left-skipped, 0),
			balance, canSnap, hasMore, shape, edges)

		if !needSnap {
			return skipped + used, handled
		}

		skipped += pageTop + pageH - absTop
	}
}

// fragmentMulticolFlow lays out a segment as one strip and cuts it into the
// columns of this and the following pages. It returns the used height from
// curY. handled is false when the segment must take the older paths, and
// needSnap asks the caller to start on the next page. Nothing is kept then.
func (e *engine) fragmentMulticolFlow(
	parent *box, nodes []*html.Node, style ResolvedStyle, nCols int,
	colW, gap, contentX, yPos, curY, firstH, pageH, left float64,
	balance, canPageSnap, hasMore bool, shape flowShape, edges columnRuleLineEdges,
) (used float64, handled, needSnap bool) {
	bmark, smark := e.markBoxes(), e.markStyles()
	opsStart, chromeStart := len(e.ops), len(e.deferredChrome)
	// Units come from the text ops, so a measure pass emits them too.
	noEmit := e.noEmit
	e.noEmit = false
	top := yPos + curY
	strip := e.allocBox(nil, e.stylePtr(parent.node), boxKindBlock, contentX, top)
	strip.w = colW
	enclose := e.pushBFCFloatsForce(style, contentX, colW, true)
	// Nothing inside the strip may snap to the pages it has yet to be cut to.
	e.inFlowStrip++
	cy := e.flowChildren(strip, nodes, style, colW, contentX, top, 0)

	if enclose && e.bfcFloats != nil {
		cy = max(cy, e.bfcFloats.extentCy(top, cy))
	}

	e.popBFCFloats(enclose)
	e.inFlowStrip--
	e.noEmit = noEmit
	discard := func() {
		e.rollbackMulticolAnonBuild(opsStart, bmark, smark)
		e.deferredChrome = e.deferredChrome[:chromeStart]
	}

	flow := e.multicolFlowUnits(strip, opsStart, top, cy)
	if len(flow.units) == 0 || flow.stuck(pageH) {
		discard()

		return 0, false, false
	}

	var pages [][]int
	if shape.rowH > 0 {
		pages = flow.rows(nCols, shape.rowH, balance || hasMore)
	} else {
		pages = flow.plan(nCols, firstH, pageH, left, !canPageSnap, balance || hasMore)
	}

	if len(pages[0]) == 0 {
		discard()

		return 0, true, true
	}

	// Each column: where it starts in the strip and where it goes.
	var cols []flowColumn

	heights := make([]float64, len(pages))
	pageTops := shape.bandTops(len(pages), top, pageH)
	first := 0

	for p, ends := range pages {
		for col, end := range ends {
			from, to := flow.start(first), flow.units[first].bottom
			for _, unit := range flow.units[first:end] {
				to = max(to, unit.bottom)
			}

			heights[p] = max(heights[p], to-from)
			cols = append(cols, flowColumn{
				from: from, to: to, dx: float64(col) * (colW + gap), dy: pageTops[p] - from,
			})
			first = end
		}
	}

	last := len(pages) - 1
	// The last columns of a definite height reach down to its end, and so do
	// their rules. Content before a spanner keeps its own height.
	switch {
	case shape.rowH > 0:
		// Every row keeps its height, however little is in it.
		for p := range heights {
			heights[p] = shape.rowH
		}
	case !hasMore && shape.stretch:
		avail, rest := firstH, left
		for range last {
			rest = max(rest-avail, 0)
			avail = pageH
		}

		heights[last] = min(rest, avail)
	}

	used = pageTops[last] + heights[last] - top

	if noEmit {
		discard()

		return used, true, false
	}

	e.placeFlowColumns(strip, cols, opsStart, chromeStart)

	parent.children = append(parent.children, strip.children...)

	for p, ends := range pages {
		// Overflow columns get rules too.
		occupied := make([]bool, max(nCols, len(ends)))
		for i := range ends {
			occupied[i] = true
		}

		ruleH := heights[p]
		if p < last && shape.rowH <= 0 {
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

		// A rule needs content on both sides, also before a spanner.
		e.emitColumnRules(style, contentX, colW, gap, len(occupied), pageTops[p], ruleH, occupied, false, pageEdges)
	}

	return used, true, false
}

// stuck reports that lines of parallel flows overlap into a unit taller than a
// page, which no column break can then cut.
func (s flowStrip) stuck(pageH float64) bool {
	return slices.ContainsFunc(s.units, func(u flowUnit) bool {
		return u.lines > 1 && u.bottom-u.top > pageH
	})
}

// flowColumn maps the strip from y=from to y=to onto its column.
type flowColumn struct {
	from, to, dx, dy float64
}

// flowColumnAt returns the column that holds strip position y.
func flowColumnAt(cols []flowColumn, y float64) int {
	i, found := slices.BinarySearchFunc(cols, y+0.01, func(c flowColumn, y float64) int {
		return cmp.Compare(c.from, y)
	})
	if found {
		return i
	}

	return max(i-1, 0)
}

// flowLineY returns the strip position that picks a line's column. A bottom
// border on a cut belongs to the column above it.
func flowLineY(op *Op) float64 {
	if op.LineInset == LineInsetBottom {
		return op.Y - 2*clipPointTolerance
	}

	return op.Y + op.H/2
}

// placeFlowColumns moves the strip's ops, backgrounds and boxes into cols.
func (e *engine) placeFlowColumns(strip *box, cols []flowColumn, opsStart, chromeStart int) {
	for k := opsStart; k < len(e.ops); k++ {
		op := &e.ops[k]
		y := op.Y + op.H/2
		if op.Kind == OpText || op.Kind == OpBullet {
			// Y is the baseline.
			y = op.Y - op.H/4
		}

		if op.Kind == OpLine {
			y = flowLineY(op)
		}

		col := cols[flowColumnAt(cols, y)]
		shiftOpX(op, col.dx)
		shiftOpY(op, col.dy)
	}

	for idx := chromeStart; idx < len(e.deferredChrome); idx++ {
		entry := &e.deferredChrome[idx]
		if len(entry.ops) == 0 {
			continue
		}

		cut := cutFlowOps(entry.ops, cols)
		// The box shares the entry's ops, so later moves of the box must
		// reach the fragments.
		entry.b.replaceDeferredChrome(entry.ops, cut)
		entry.ops = cut
	}

	for _, child := range strip.children {
		for boxNode := range markBoxSubtree(child) {
			col := cols[flowColumnAt(cols, boxNode.y)]
			// A sliced box keeps its first fragment, so pagination does not
			// move a box that already fits its page.
			boxNode.height = max(min(boxNode.height, col.to-boxNode.y), 0)
			boxNode.x += col.dx
			boxNode.y += col.dy
			dropForcedBreaks(boxNode)
		}
	}
}

// dropForcedBreaks keeps pagination from acting on a forced break that has
// already started a column.
func dropForcedBreaks(b *box) {
	if b.style == nil {
		return
	}

	rules := b.style.fragmentation()
	if rules.PageBreakBefore != pageBreakAlways && rules.PageBreakAfter != pageBreakAlways {
		return
	}

	// The style is shared by every box of the node, so edit a copy.
	style := *b.style
	style.groups = nil
	edit := style.editFragmentation()
	edit.PageBreakBefore, edit.PageBreakAfter = "", ""
	b.style = &style
}

// cutFlowOps returns the fragments of ops, column by column.
func cutFlowOps(ops []Op, cols []flowColumn) []Op {
	out := make([]Op, 0, len(ops))

	for i := range cols {
		lo, hi := cols[i].from, cols[i].to
		if i == 0 {
			lo = -unboundedEdge
		}

		if i == len(cols)-1 {
			hi = unboundedEdge
		}

		for k := range ops {
			start := len(out)
			// A flat line or a dot has nothing to slice: it moves whole.
			// Clipping would also round a dot into a zero-length stroke.
			if ops[k].Kind == OpLine && ops[k].H <= ops[k].Width {
				if flowColumnAt(cols, flowLineY(&ops[k])) == i {
					out = append(out, ops[k].Clone())
				}
			} else {
				out = appendBandFragment(out, ops[k], lo, hi)
			}

			for j := start; j < len(out); j++ {
				shiftOpX(&out[j], cols[i].dx)
				shiftOpY(&out[j], cols[i].dy)
			}
		}
	}

	return out
}
