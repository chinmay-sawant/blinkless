package layout

import (
	"math"
	"sort"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// PageBreaks returns the page-break metadata for a finished layout: canvas
// Y positions where a new page must start, and canvas [start, end] ranges a
// paginator must keep on one page.
//
// Forced positions come from page-break-before/after: always. Keep ranges
// come from break-inside: avoid boxes, from every table row (a row is
// atomic: it moves whole instead of leaving an empty leading fragment),
// from a heading and the content that follows it, and from single-line
// blocks: a line cannot be split, so a block whose only line cannot stay on
// the current page must move whole and carry its padding, border, and
// background with it. pageH is the page content height the layout was
// produced for (the layout viewport height); a non-positive value skips the
// page-relative single-line ranges. All values are canvas points.
func PageBreaks(res *Result, pageH float64) ([]float64, [][2]float64) {
	if res == nil || res.root == nil {
		return nil, nil
	}

	collector := &breakCollector{ops: res.Ops}

	var walk func(boxNode *box, insideTable, outOfFlow bool)

	walk = func(boxNode *box, insideTable, outOfFlow bool) {
		if boxNode == nil {
			return
		}

		collector.add(boxNode, res.Height)
		collector.addHeadingKeeps(boxNode)

		insideTable = insideTable || boxNode.kind == boxKindTable || boxNode.kind == boxKindCell
		outOfFlow = outOfFlow || boxOutOfFlow(boxNode.style)

		collector.addSingleLineKeep(res, pageH, boxNode, insideTable, outOfFlow)

		for _, child := range boxNode.children {
			walk(child, insideTable, outOfFlow)
		}
	}
	walk(res.root, false, false)

	forced := collector.forcedOut()

	return forced, collector.keepOut(forced)
}

// PageBreaksEqual reports whether two placements produce the same page-break
// metadata at the same page height. It compares only the fields PageBreaks
// reads: the geometry, kind, break styles, table row metadata and operation
// ranges of the element box tree, the operation fields a single-line or row
// keep measures, and the content height. The walk allocates nothing.
//
// A true result is a proof: PageBreaks returns the same forced breaks and keep
// ranges for both placements at any pageH. A false result only means the
// caller must run PageBreaks; the breaks may still be equal.
func PageBreaksEqual(left, right *Result) bool {
	if left == nil || right == nil {
		return left == right
	}

	if left.Height != right.Height || len(left.Ops) != len(right.Ops) {
		return false
	}

	if left.root == nil || right.root == nil {
		return left.root == right.root
	}

	if !sameBreakBoxes(left.root, right.root) {
		return false
	}

	for index := range left.Ops {
		if !sameBreakOp(&left.Ops[index], &right.Ops[index]) {
			return false
		}
	}

	return true
}

// sameBreakBoxes compares the pagination inputs of two box subtrees: geometry,
// kind, operation range, break styles, heading tag, table row metadata, and
// the cell operation ranges a row keep measures. PageBreaks does not descend
// into table rows, so the cells are compared where it reads them and the walk
// follows the children track only.
func sameBreakBoxes(left, right *box) bool {
	if left == nil || right == nil {
		return left == right
	}

	if !sameBreakGeometry(left, right) || !sameBreakStyle(left.style, right.style) ||
		!sameBreakNode(left.node, right.node) {
		return false
	}

	if !sameBreakRows(left, right) {
		return false
	}

	return sameBreakChildren(left, right)
}

// sameBreakGeometry compares the geometry and operation range PageBreaks
// reads on one box.
func sameBreakGeometry(left, right *box) bool {
	return left.y == right.y && left.height == right.height && left.kind == right.kind &&
		left.opStart == right.opStart && left.opEnd == right.opEnd
}

// sameBreakRows compares the table row geometry and cell operation ranges
// PageBreaks reads when it keeps a row together.
func sameBreakRows(left, right *box) bool {
	if len(left.rowTops) != len(right.rowTops) || len(left.rowHeights) != len(right.rowHeights) {
		return false
	}

	for index := range left.rowTops {
		if left.rowTops[index] != right.rowTops[index] ||
			left.rowHeights[index] != right.rowHeights[index] {
			return false
		}
	}

	if len(left.rows) != len(right.rows) {
		return false
	}

	for rowIndex := range left.rows {
		if !sameBreakRowCells(left.rows[rowIndex], right.rows[rowIndex]) {
			return false
		}
	}

	return true
}

// sameBreakRowCells compares two table rows cell by cell.
func sameBreakRowCells(leftRow, rightRow []*box) bool {
	if len(leftRow) != len(rightRow) {
		return false
	}

	for cellIndex := range leftRow {
		if !sameBreakCell(leftRow[cellIndex], rightRow[cellIndex]) {
			return false
		}
	}

	return true
}

// sameBreakCell compares the operation range PageBreaks reads on one cell.
func sameBreakCell(left, right *box) bool {
	if left == nil || right == nil {
		return left == right
	}

	return left.opStart == right.opStart && left.opEnd == right.opEnd
}

// sameBreakChildren compares the child tracks PageBreaks descends into.
func sameBreakChildren(left, right *box) bool {
	if len(left.children) != len(right.children) {
		return false
	}

	for index := range left.children {
		if !sameBreakBoxes(left.children[index], right.children[index]) {
			return false
		}
	}

	return true
}

// sameBreakStyle compares the style fields PageBreaks reads: the three break
// properties, the out-of-flow position and float, and the display value that
// decides whether a box is inline-level.
func sameBreakStyle(left, right *ResolvedStyle) bool {
	if left == nil || right == nil {
		return left == right
	}

	return left.fragmentation().PageBreakBefore == right.fragmentation().PageBreakBefore &&
		left.fragmentation().PageBreakAfter == right.fragmentation().PageBreakAfter &&
		left.fragmentation().PageBreakInside == right.fragmentation().PageBreakInside &&
		left.Position == right.Position &&
		left.Float == right.Float &&
		left.Display == right.Display
}

// sameBreakNode compares the tag PageBreaks reads to recognize a heading.
func sameBreakNode(left, right *html.Node) bool {
	if left == nil || right == nil {
		return left == right
	}

	return left.Name == right.Name
}

// sameBreakOp compares the operation fields PageBreaks measures: the paint
// kind, the baseline or box top, the recorded line height, the face size that
// stands in for a missing line height, and the fixed flag that keeps an op out
// of a row keep.
func sameBreakOp(left, right *Op) bool {
	return left.Kind == right.Kind && left.Y == right.Y &&
		left.H == right.H && left.Size == right.Size && left.Fixed == right.Fixed
}

// boxOutOfFlow reports whether a box fragments under its own rules rather
// than in normal flow: positioned boxes (absolute, fixed, sticky) and
// floats. Single-line keeps do not apply to them or their subtrees.
func boxOutOfFlow(style *ResolvedStyle) bool {
	if style == nil {
		return true
	}

	switch style.Position {
	case positionAbsolute, positionFixed, positionSticky:
		return true
	}

	return style.Float != "" && style.Float != cssDisplayNone
}

// inlineLevelBox reports whether a box is inline-level. An inline-level box
// shares its line with surrounding siblings, so moving it alone would tear
// the line apart.
func inlineLevelBox(style *ResolvedStyle) bool {
	if style == nil {
		return true
	}

	switch style.Display {
	case cssDisplayInline, cssDisplayInlineBlock, displayInlineFlex, displayInlineGrid:
		return true
	default:
		return false
	}
}

// singleLineKeepRangeWithBuf reports whether boxNode formats exactly one line
// of text and that line cannot fit the page containing the box top, and
// returns the canvas range a paginator must keep on one page. The range covers
// the border box, so the line moves with its padding, border, and background
// instead of leaving an empty leading fragment behind. Boxes taller than one
// page cannot be kept whole and split between lines instead.
// singleDistinctBaseline checks whether ops[start:end) contains text/bullet ops
// all belonging to a single formatted line (within orphanLineEpsilonPt of the
// minimum baseline). It exits on the second distinct line and allocates nothing.
func singleDistinctBaseline(ops []Op, start, end int) (float64, bool) {
	if start < 0 {
		start = 0
	}

	if end > len(ops) {
		end = len(ops)
	}

	hasAny := false
	minY := 0.0
	maxY := 0.0

	for k := start; k < end; k++ {
		if ops[k].Kind != OpText && ops[k].Kind != OpBullet {
			continue
		}

		baseY := ops[k].Y

		if !hasAny {
			hasAny = true
			minY = baseY
			maxY = baseY

			continue
		}

		if baseY < minY {
			minY = baseY
		} else if baseY > maxY {
			maxY = baseY
		}

		if maxY-minY >= orphanLineEpsilonPt {
			return 0, false
		}
	}

	return minY, hasAny
}

func singleLineKeepRangeWithBuf(res *Result, boxNode *box, pageH float64, _ []float64) ([2]float64, bool) {
	var none [2]float64

	if boxNode == nil || pageH <= 0 || boxNode.height <= 0 || boxNode.height > pageH+layoutCoordEpsilon {
		return none, false
	}

	if inlineLevelBox(boxNode.style) || boxNode.opEnd < boxNode.opStart {
		return none, false
	}

	baseline, ok := singleDistinctBaseline(res.Ops, boxNode.opStart, boxNode.opEnd+1)
	if !ok {
		return none, false
	}

	if !boxOwnsLine(res, boxNode, baseline) {
		return none, false
	}

	boundary := float64(int(boxNode.y/pageH)+1) * pageH
	if !lineExtendsPast(res.Ops, boxNode, baseline, boundary) {
		return none, false
	}

	return [2]float64{boxNode.y, boxNode.y + boxNode.height}, true
}

// boxOwnsLine reports whether any text or bullet op on the given baseline is
// formatted by boxNode itself rather than by a block-level child. An
// inline-level child shares the parent's line and does not take it away, so
// a row holding an inline-block still owns the line.
func boxOwnsLine(res *Result, boxNode *box, baseline float64) bool {
	for idx := boxNode.opStart; idx <= boxNode.opEnd; idx++ {
		if !opOnBaseline(res.Ops[idx], baseline) {
			continue
		}

		if !opInBlockChild(boxNode, idx) {
			return true
		}
	}

	return false
}

// opOnBaseline reports whether an op paints on a text line baseline. The
// epsilon matches stripLineBaselines so both agree on what one line is.
func opOnBaseline(paintOp Op, baseline float64) bool {
	if paintOp.Kind != OpText && paintOp.Kind != OpBullet {
		return false
	}

	return math.Abs(paintOp.Y-baseline) < orphanLineEpsilonPt
}

// opInBlockChild reports whether opIndex falls inside a block-level child
// box's op range.
func opInBlockChild(boxNode *box, opIndex int) bool {
	for _, child := range boxNode.children {
		if inlineLevelBox(child.style) {
			continue
		}

		if child.opStart <= opIndex && opIndex <= child.opEnd {
			return true
		}
	}

	return false
}

// lineExtendsPast reports whether any op of the line extends past a page
// boundary. Text and bullets carry their resolved line height in H and the
// baseline in Y, so baseline plus line height is the same crossing test the
// paginator uses to snap a text op to the next page. A missing height falls
// back to the face-size line factor generated ops use.
func lineExtendsPast(ops []Op, boxNode *box, baseline, boundary float64) bool {
	for idx := boxNode.opStart; idx <= boxNode.opEnd; idx++ {
		paintOp := ops[idx]
		if !opOnBaseline(paintOp, baseline) {
			continue
		}

		lineH := paintOp.H
		if lineH <= 0 {
			lineH = paintOp.Size * textLineHeightFactor
		}

		if paintOp.Y+lineH > boundary+layoutCoordEpsilon {
			return true
		}
	}

	return false
}

type breakCollector struct {
	ops             []Op
	forced          []float64
	keep            [][2]float64
	baselineScratch []float64
}

func (c *breakCollector) add(boxNode *box, canvasH float64) {
	if c == nil || boxNode == nil || boxNode.style == nil {
		return
	}

	// Table rows are atomic: a row moves whole to the next page when it
	// straddles a boundary, so its top padding and border are never eaten
	// by a page split and no empty leading fragment paints.
	c.addTableRowKeeps(boxNode)

	if boxNode.height <= 0 {
		return
	}

	if boxNode.style.fragmentation().PageBreakBefore == pageBreakAlways && boxNode.y > 0 {
		c.forced = append(c.forced, boxNode.y)
	}

	if boxNode.style.fragmentation().PageBreakAfter == pageBreakAlways && boxNode.y+boxNode.height < canvasH {
		c.forced = append(c.forced, boxNode.y+boxNode.height)
	}

	if boxNode.style.fragmentation().PageBreakInside == avoidKeyword {
		c.keep = append(c.keep, [2]float64{boxNode.y, boxNode.y + boxNode.height})
	}
}

// addSingleLineKeep adds the keep range for a box whose single text line
// cannot stay on the current page. Table contexts and out-of-flow boxes
// fragment under their own rules and are skipped, and a non-positive pageH
// disables page-relative single-line ranges entirely.
func (c *breakCollector) addSingleLineKeep(res *Result, pageH float64, boxNode *box, insideTable, outOfFlow bool) {
	if pageH <= 0 || insideTable || outOfFlow {
		return
	}

	if keepRange, ok := singleLineKeepRangeWithBuf(res, boxNode, pageH, c.baselineScratch); ok {
		c.keep = append(c.keep, keepRange)
	}
}

// addHeadingKeeps emits one KeepTogether range per heading child: a heading
// keeps with the content that follows it, so a paginator that honors keep
// ranges moves the whole opening group to the next page instead of leaving
// the heading and one line dangling at a page bottom. The range starts at
// the heading top and ends after the heading run (following headings, plus
// intro blocks that lead into the next heading) and the first content block
// that closes the run. Ranges that do not fit one page are ignored by the
// paginator, per the Display.KeepTogether contract.
func (c *breakCollector) addHeadingKeeps(parent *box) {
	if c == nil || parent == nil {
		return
	}

	hasHeading := false

	for _, child := range parent.children {
		if isHeadingBox(child) && child.opStart <= child.opEnd {
			hasHeading = true

			break
		}
	}

	if !hasHeading {
		return
	}

	ends := headingGroupEnds(parent.children)

	for idx, child := range parent.children {
		if !isHeadingBox(child) || child.opStart > child.opEnd {
			continue
		}

		end := ends[idx]
		if end <= child.y+child.height {
			continue
		}

		c.keep = append(c.keep, [2]float64{child.y, end})
	}
}

// headingGroupEnds returns, for every heading with operations in siblings, the
// bottom edge of the content it keeps with. The group runs through following
// headings (they open subsections of the same heading) and through intro
// blocks that immediately precede a heading (a lead line before a subsection),
// and closes after the first content block that ends the run. Boxes without
// operations (zero-height break markers, hidden elements) neither extend the
// group nor close it.
//
// One backward pass builds every end: a heading's group is its own bottom, the
// next box's bottom, and the group of the heading that box leads into. Walking
// forward from each heading instead is quadratic in a run of headings. Entries
// for other siblings are unset.
func headingGroupEnds(siblings []*box) []float64 {
	ends := make([]float64, len(siblings))
	// nextOps[i] is the index of the first sibling after i that has
	// operations, or -1.
	nextOps := make([]int, len(siblings))
	following := -1

	for i := len(siblings) - 1; i >= 0; i-- {
		nextOps[i] = following

		if siblings[i].opStart <= siblings[i].opEnd {
			following = i
		}
	}

	for i := len(siblings) - 1; i >= 0; i-- {
		heading := siblings[i]
		if !isHeadingBox(heading) || heading.opStart > heading.opEnd {
			continue
		}

		end := heading.y + heading.height

		if first := nextOps[i]; first >= 0 {
			block := siblings[first]
			end = max(end, block.y+block.height)

			if isHeadingBox(block) {
				end = max(end, ends[first])
			} else if second := nextOps[first]; second >= 0 && isHeadingBox(siblings[second]) {
				// A block right before a heading is intro content for the
				// subsection, so the group continues through that heading.
				end = max(end, ends[second])
			}
		}

		ends[i] = end
	}

	return ends
}

// isHeadingBox reports whether the box is an h1-h6 element.
func isHeadingBox(boxNode *box) bool {
	if boxNode == nil || boxNode.node == nil {
		return false
	}

	switch boxNode.node.Name {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	default:
		return false
	}
}

// addTableRowKeeps exports one keep-together range per non-empty table row.
// The range covers the row band plus the row's crossing-checked ops: a
// paginator measures a text op from its baseline (Y) down by its recorded
// line height (H), which pokes below the band, and snaps any op crossing a
// page boundary on its own. Marking the row as straddling there moves the
// whole row instead, keeping text and chrome on the same page.
func (c *breakCollector) addTableRowKeeps(boxNode *box) {
	if boxNode.kind != boxKindTable {
		return
	}

	for rowIdx, top := range boxNode.rowTops {
		if rowIdx >= len(boxNode.rowHeights) {
			return
		}

		rowH := boxNode.rowHeights[rowIdx]
		if rowH <= layoutCoordEpsilon {
			continue
		}

		end := c.rowKeepEnd(boxNode, rowIdx, top, top+rowH)
		c.keep = append(c.keep, [2]float64{top, end})
	}
}

// rowKeepEnd extends a row's keep end to the lowest bottom of the row's
// snap-eligible ops (text, bullet, image, link) whose baseline lies in the
// row band. Ops of a rowspan cell that sit in a later spanned row are below
// the band and stay out: a break between spanned rows is allowed.
func (c *breakCollector) rowKeepEnd(tbl *box, rowIdx int, top, rowBottom float64) float64 {
	end := rowBottom

	if c == nil || rowIdx < 0 || rowIdx >= len(tbl.rows) {
		return end
	}

	first, last := rowOpRange(tbl.rows[rowIdx])
	if first < 0 {
		return end
	}

	if bottom := rowSnapBottom(c.ops, first, last, top, rowBottom); bottom > end {
		end = bottom
	}

	return end
}

// rowOpRange returns the first and last op index covered by the row's cells,
// or -1, -1 when the row has no ops.
func rowOpRange(cells []*box) (int, int) {
	first, last := -1, -1

	for _, cell := range cells {
		if cell == nil || cell.opStart < 0 || cell.opStart > cell.opEnd {
			continue
		}

		if first < 0 || cell.opStart < first {
			first = cell.opStart
		}

		if cell.opEnd > last {
			last = cell.opEnd
		}
	}

	return first, last
}

// rowSnapBottom returns the lowest snapping bottom of the ops in [first,
// last] whose baseline lies in the row band [top, rowBottom]. Ops outside
// the band (for example a rowspan cell continued in a later row) do not
// count.
func rowSnapBottom(ops []Op, first, last int, top, rowBottom float64) float64 {
	// Same coordinate tolerance the paginator uses at page edges.
	const eps = 0.01

	var bottom float64

	for idx := first; idx <= last && idx < len(ops); idx++ {
		paintOp := &ops[idx]
		if paintOp.Y < top-eps || paintOp.Y > rowBottom+eps {
			continue
		}

		if snapBottom := opSnapBottom(paintOp); snapBottom > bottom {
			bottom = snapBottom
		}
	}

	return bottom
}

// opSnapBottom is the bottom a paginator tests against a page boundary when
// it snaps a crossing op. It mirrors the paginator crossing model: text and
// bullets are measured from the baseline down by the line height when one is
// recorded, and other paint kinds use their own box.
func opSnapBottom(paintOp *Op) float64 {
	if paintOp == nil || paintOp.Fixed {
		return 0
	}

	switch paintOp.Kind {
	case OpText, OpBullet, OpImage, OpLinkURI:
		// Snapping kinds: measured from the baseline down below.
	case OpUnknown, OpFillRect, OpStrokeRect, OpLine, OpGridRun, OpPath, opKindNoop:
		return 0
	}

	ink := paintOp.H
	if ink <= 0 && (paintOp.Kind == OpText || paintOp.Kind == OpBullet) {
		ink = paintOp.Size * textLineHeightFactor
	}

	return paintOp.Y + ink
}

// keepOut drops keep ranges a forced break cuts. The paginator shifts each
// range endpoint at or below a forced break independently, so a range that
// starts above a break and ends on or below it comes back stretched and then
// triggers a bogus keep shift. A forced break wins over keep-together.
func (c *breakCollector) keepOut(forced []float64) [][2]float64 {
	if c == nil || len(c.keep) == 0 {
		return nil
	}

	if len(forced) == 0 {
		return c.keep
	}

	out := c.keep[:0]

	for _, keepRange := range c.keep {
		idx := sort.Search(len(forced), func(i int) bool {
			return keepRange[0] < forced[i]-0.01
		})

		if idx < len(forced) && keepRange[1] >= forced[idx]-0.01 {
			continue
		}

		out = append(out, keepRange)
	}

	return out
}

func (c *breakCollector) forcedOut() []float64 {
	if c == nil {
		return nil
	}

	sort.Float64s(c.forced)

	out := c.forced[:0]
	for _, y := range c.forced {
		if len(out) == 0 || y-out[len(out)-1] > 0.01 {
			out = append(out, y)
		}
	}

	return out
}
