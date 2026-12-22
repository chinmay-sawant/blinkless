package layout

import (
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

const maxPooledMulticolScratch = 4096

var (
	multicolMemoHits      atomic.Int64
	multicolMemoMisses    atomic.Int64
	multicolIntPool       = sync.Pool{}
	multicolIntHdrPool    = sync.Pool{}
	multicolAssignPool    = sync.Pool{}
	multicolAssignHdrPool = sync.Pool{}
)

// multicolColAssign maps one op index to its fragment column (-1 clips).
// Package scope so the anon-column scratch can pool across runs.
type multicolColAssign struct {
	idx int
	col int
}

// getMulticolInts rents a zero-length int scratch for one multicol line.
func getMulticolInts(n int) []int {
	if n <= maxPooledMulticolScratch {
		if hdr, ok := multicolIntPool.Get().(*[]int); ok {
			s := *hdr
			*hdr = nil
			multicolIntHdrPool.Put(hdr)
			if cap(s) >= n {
				return s[:0]
			}
		}
	}

	return make([]int, 0, n)
}

// putMulticolInts returns an int scratch.
func putMulticolInts(s []int) {
	if cap(s) == 0 || cap(s) > maxPooledMulticolScratch {
		return
	}

	hdr, ok := multicolIntHdrPool.Get().(*[]int)
	if !ok {
		hdr = new([]int)
	}

	*hdr = s[:0]
	multicolIntPool.Put(hdr)
}

// getMulticolAssigns rents an op-to-column scratch for anon text split.
func getMulticolAssigns(n int) []multicolColAssign {
	if n <= maxPooledMulticolScratch {
		if hdr, ok := multicolAssignPool.Get().(*[]multicolColAssign); ok {
			s := *hdr
			*hdr = nil
			multicolAssignHdrPool.Put(hdr)
			if cap(s) >= n {
				return s[:0]
			}
		}
	}

	return make([]multicolColAssign, 0, n)
}

// putMulticolAssigns returns an assign scratch. Entries hold no pointers.
func putMulticolAssigns(s []multicolColAssign) {
	if cap(s) == 0 || cap(s) > maxPooledMulticolScratch {
		return
	}

	hdr, ok := multicolAssignHdrPool.Get().(*[]multicolColAssign)
	if !ok {
		hdr = new([]multicolColAssign)
	}

	*hdr = s[:0]
	multicolAssignPool.Put(hdr)
}

const columnSpanAll = "all"

// multicolItem is one in-flow child measured at column width.
type multicolItem struct {
	n *html.Node
	h float64
}

// multicolSeg groups consecutive in-flow multicol children, optionally a
// column-span:all spanner.
type multicolSeg struct {
	spanner bool
	nodes   []*html.Node
}

// buildMulticol lays out a CSS multi-column container (report-engine lite):
// column-count / column-width / columns, column-gap (normal → 1em),
// column-span: none|all, column-fill: balance|auto.
//
// Each multicol line is a row of column boxes that must not straddle a page
// boundary: when remaining page space is exhausted, a new multicol line starts
// on the next page. Nested floats/abspos inside columns use the ordinary BFC
// path (best-effort; not Chrome-balanced with floats).
func (e *engine) buildMulticol(node *html.Node, style ResolvedStyle, availW, x, yPos float64) *box {
	boxNode := e.allocBox(node, e.stylePtr(node), boxKindBlock, x, yPos)
	boxNode.w = resolveUsedWidth(&style, availW, e)
	boxNode.x = x + e.multicolAutoMargin(style, availW, boxNode.w)

	contentX, contentW := e.contentBox(boxNode.x, boxNode.w, &style)
	contentStart := len(e.ops)

	curY := e.scalePt(style.PaddingTop) + e.scalePt(style.borders().BorderTop.Width)
	gap := e.multicolGap(style)
	nCols, colW := usedColumnCountWidth(contentW, gap, style.columns().ColumnWidth, style.columns().ColumnCount)
	// One column: use ordinary block flow. The multicol line/page snap path
	// otherwise reserves a tall empty band before a single wide child
	// (wiki reflist with column-width:30em on a narrow page).
	if nCols <= 1 {
		return e.flowMulticolSingleColumn(boxNode, node, style, contentX, contentW, yPos, curY, contentStart)
	}

	segs := e.collectMulticolSegs(node)
	prevSpannerH := 0.0

	for segIdx, seg := range segs {
		if seg.spanner {
			bandTop := yPos + curY
			curY = e.flowMulticolSpanner(boxNode, seg.nodes, contentW, contentX, yPos, curY)
			bandBottom := yPos + curY
			prevSpannerH = bandBottom - bandTop
			e.emitColumnRuleSpannerContinuation(style, contentX, colW, gap, nCols, bandTop, bandBottom)

			continue
		}

		edges := columnRuleLineEdges{}
		if segIdx > 0 && segs[segIdx-1].spanner {
			edges.topJunction = true
			edges.topCrossSize = prevSpannerH
		}
		if segIdx+1 < len(segs) && segs[segIdx+1].spanner {
			edges.bottomJunction = true
			edges.bottomCrossSize = e.columnRuleSpannerBandHeight(segs[segIdx+1].nodes, contentW)
		}
		prevSpannerH = 0

		curY = e.flowMulticolSegment(boxNode, seg.nodes, style, nCols, colW, gap, contentX, yPos, curY, segIdx+1 < len(segs), edges)
	}

	e.deferFloatsToColumns(boxNode, contentX, colW, gap, nCols)

	curY = clampMulticolHeight(curY, style, e)
	boxNode.height = curY
	e.prependChrome(contentStart, boxNode, &style, boxNode.x, yPos, boxNode.w, boxNode.height)

	return boxNode
}

// multicolAutoMargin resolves the used left margin of a multicol container
// when auto margins are present and the width is definite.
func (e *engine) multicolAutoMargin(style ResolvedStyle, availW, boxW float64) float64 {
	margL := e.scalePt(style.MarginLeft)

	if definiteW := style.Width >= 0 || style.WidthPercent >= 0; definiteW &&
		(style.geometry().MarginLeftAuto || style.geometry().MarginRightAuto) {
		free := availW - boxW
		if free < 0 {
			free = 0
		}

		margR := e.scalePt(style.MarginRight)

		switch {
		case style.geometry().MarginLeftAuto && style.geometry().MarginRightAuto:
			margL = free / 2
		case style.geometry().MarginLeftAuto:
			margL = free - margR
			if margL < 0 {
				margL = 0
			}
		}
	}

	return margL
}

// collectMulticolSegs groups consecutive in-flow multicol children into
// segments, with column-span:all children as standalone spanner segments.
func (e *engine) collectMulticolSegs(n *html.Node) []multicolSeg {
	var segs []multicolSeg

	for _, kid := range multicolKids(n, e) {
		spanAll := kid.Type == html.ElementNode && e.stylePtr(kid).columns().ColumnSpan == columnSpanAll
		if spanAll {
			segs = append(segs, multicolSeg{spanner: true, nodes: []*html.Node{kid}})

			continue
		}

		if len(segs) == 0 || segs[len(segs)-1].spanner {
			segs = append(segs, multicolSeg{nodes: []*html.Node{kid}})
		} else {
			segs[len(segs)-1].nodes = append(segs[len(segs)-1].nodes, kid)
		}
	}

	return segs
}

// multicolKids returns the non-hidden in-flow children of a multicol container.
// Direct non-whitespace text is wrapped in anonymous block boxes (same idea as
// flexChildren) because build() ignores TextNode and measureMulticolItems only
// measures elements. A non-deferred floated element followed directly by inline
// text is bundled with that text into a flow-root anonymous item so text wraps
// beside the float in column 0 and continues into later columns.
func multicolKids(n *html.Node, e *engine) []*html.Node {
	parentStyle := ResolvedStyle{}
	if n != nil {
		parentStyle = e.styleVal(n)
	}

	isBundleFloat := func(c *html.Node) bool {
		if c.Type != html.ElementNode {
			return false
		}

		st := e.stylePtr(c)

		return st.Display != displayNone &&
			st.Float != "" && st.Float != cssDisplayNone &&
			st.declared().FloatDefer == "" &&
			st.columns().ColumnSpan != columnSpanAll
	}

	kids := make([]*html.Node, 0, len(n.Children))

	for idx := 0; idx < len(n.Children); idx++ {
		child := n.Children[idx]
		if isBundleFloat(child) && multicolFloatHasFollowingText(n.Children, idx+1, isBundleFloat) {
			bundle := []*html.Node{child}
			for idx+1 < len(n.Children) {
				next := n.Children[idx+1]
				if next.Type == html.TextNode {
					idx++
					if strings.TrimSpace(next.Text) != "" {
						bundle = append(bundle, next)
					}

					continue
				}

				if isBundleFloat(next) {
					idx++
					bundle = append(bundle, next)

					continue
				}

				break
			}

			anonymous := &html.Node{
				Type: html.ElementNode, Name: "div", Parent: n, Children: bundle,
				Attrs: map[string]string{"data-gowk-anon": "multicol"},
			}
			anonStyle := anonymousMulticolItemStyle(parentStyle)
			anonStyle.Display = displayFlowRoot
			e.setSyntheticStyle(anonymous, &anonStyle)
			kids = append(kids, anonymous)

			continue
		}

		if child.Type == html.ElementNode {
			if e.stylePtr(child).Display == displayNone {
				continue
			}

			kids = append(kids, child)

			continue
		}

		if child.Type != html.TextNode || strings.TrimSpace(child.Text) == "" {
			continue
		}

		textNodes := []*html.Node{child}
		for idx+1 < len(n.Children) && n.Children[idx+1].Type == html.TextNode {
			idx++
			if strings.TrimSpace(n.Children[idx].Text) != "" {
				textNodes = append(textNodes, n.Children[idx])
			}
		}

		anonymous := &html.Node{
			Type: html.ElementNode, Name: "span", Parent: n, Children: textNodes,
			Attrs: map[string]string{"data-gowk-anon": "multicol"},
		}
		anonStyle := anonymousMulticolItemStyle(parentStyle)
		e.setSyntheticStyle(anonymous, &anonStyle)
		kids = append(kids, anonymous)
	}

	return kids
}

func multicolFloatHasFollowingText(children []*html.Node, start int, isBundleFloat func(*html.Node) bool) bool {
	for j := start; j < len(children); j++ {
		next := children[j]
		if next.Type == html.TextNode {
			if strings.TrimSpace(next.Text) != "" {
				return true
			}

			continue
		}

		if isBundleFloat(next) {
			continue
		}

		return false
	}

	return false
}

// anonymousMulticolItemStyle inherits text props from the multicol container
// and resets the box/layout props so the anonymous item is a plain block.
func anonymousMulticolItemStyle(parent ResolvedStyle) ResolvedStyle {
	style := anonymousFlexItemStyle(&parent)
	style.editColumns().ColumnCount = 0
	style.editColumns().ColumnWidth = -1
	style.editColumns().ColumnSpan = ""
	style.editColumns().ColumnFill = ""
	style.editFlex().ColumnGap = 0
	style.editFlex().ColumnGapNormal = false

	return style
}

// flowMulticolSingleColumn lays out a one-column multicol container with the
// ordinary block path (no line/page snapping).
func (e *engine) flowMulticolSingleColumn(
	boxNode *box, node *html.Node, style ResolvedStyle, contentX, contentW, yPos, curY float64, contentStart int,
) *box {
	enclose := e.pushBFCFloats(style, contentX, contentW)
	curY = e.flowChildren(boxNode, e.kids(node), style, contentW, contentX, yPos, curY)

	if enclose && e.bfcFloats != nil {
		curY = e.bfcFloats.extentCy(yPos, curY)
	}

	e.popBFCFloats(enclose)

	boxNode.height = clampMulticolHeight(curY, style, e)
	e.prependChrome(contentStart, boxNode, &style, boxNode.x, yPos, boxNode.w, boxNode.height)

	return boxNode
}

// flowMulticolSpanner lays out column-span:all children across the full
// content width. Returns the advanced content-relative cy.
func (e *engine) flowMulticolSpanner(boxNode *box, nodes []*html.Node, contentW, contentX, yPos, curY float64) float64 {
	for _, kid := range nodes {
		cs := e.stylePtr(kid)
		curY += joinMargins(0, e.scalePt(cs.MarginTop))

		cblock := e.build(kid, contentW, contentX, yPos+curY)
		if cblock == nil {
			continue
		}

		curY += cblock.height
		boxNode.children = append(boxNode.children, cblock)
	}

	return curY
}

// finalizeMulticolLineHeight keeps a Multicol-2 column-height row at the
// authored size when content is short (empty space at the bottom of the row).
func (e *engine) finalizeMulticolLineHeight(style ResolvedStyle, lineH, maxColH float64) float64 {
	if style.columns().ColumnHeight < 0 {
		return lineH
	}

	fixed := e.scalePt(style.columns().ColumnHeight)
	if maxColH > 0 && maxColH < fixed {
		fixed = maxColH
	}

	if lineH < fixed {
		return fixed
	}

	return lineH
}

// clampMulticolHeight applies padding-bottom and min/max height constraints to
// the accumulated content height of a multicol container. A definite height
// both floors and caps the used height so oversized column strips cannot blow
// up table-row pagination into blank pages.
func clampMulticolHeight(curY float64, style ResolvedStyle, eng *engine) float64 {
	// The shared resolver adds bottom padding and border. A definite height
	// caps here (unlike block flow) so an oversized column strip cannot blow
	// up table-row pagination into blank pages.
	curY = eng.borderBoxBottom(&style, curY)

	if h, ok := resolveUsedHeight(&style, -1, eng); ok {
		curY = h
	}

	if style.geometry().MinHeight > 0 && curY < eng.scalePt(style.geometry().MinHeight) {
		curY = eng.scalePt(style.geometry().MinHeight)
	}

	if style.geometry().MaxHeight >= 0 && curY > eng.scalePt(style.geometry().MaxHeight) {
		curY = eng.scalePt(style.geometry().MaxHeight)
	}

	return curY
}

// multicolGap returns the used column-gap for a multicol container.
// column-gap: normal (initial) computes to 1em; flex/grid treat normal as 0.
// Explicit ColumnGap wins over the generic Gap shorthand so the result is
// deterministic even when map iteration order is stable-random (style_cascade
// nondeterminism lives outside this package).
func (e *engine) multicolGap(st ResolvedStyle) float64 {
	if !st.flex().ColumnGapNormal {
		return e.scalePt(st.flex().ColumnGap)
	}

	if st.flex().Gap != 0 {
		return e.scalePt(st.flex().Gap)
	}

	return e.scalePt(st.FontSize)
}

// usedColumnCountWidth resolves used column count and width from container
// content width, gap, and specified column-width / column-count (CSS Multicol §3.3).
func usedColumnCountWidth(avail, gap, colWidth float64, colCount int) (int, float64) {
	if colCount > maxMulticolColumns {
		colCount = maxMulticolColumns
	}

	if colCount < -maxMulticolColumns {
		colCount = -maxMulticolColumns
	}

	switch {
	case colCount <= 0 && colWidth < 0:
		return 1, avail
	case colCount > 0 && colWidth < 0:
		return fitColumnCount(colCount, avail, gap)
	case colCount <= 0 && colWidth >= 0:
		return autoColumnCount(avail, gap, colWidth)
	default:
		return shrinkColumnCount(colCount, avail, gap, colWidth)
	}
}

// fitColumnCount clamps the column count to ≥1 and returns the widths that
// fill avail with gap between columns.
const maxMulticolColumns = 4096

func fitColumnCount(n int, avail, gap float64) (int, float64) {
	if n < 1 {
		n = 1
	}

	if n > maxMulticolColumns {
		n = maxMulticolColumns
	}

	return n, columnWidth(n, avail, gap)
}

// autoColumnCount derives the count from column-width (CSS Multicol §3.3).
func autoColumnCount(avail, gap, colWidth float64) (int, float64) {
	den := colWidth + gap
	if den <= 0 {
		return 1, avail
	}

	return fitColumnCount(int(math.Floor((avail+gap)/den)), avail, gap)
}

// shrinkColumnCount starts from the specified count and reduces it until all
// columns fit avail, then stretches the widths to fill.
func shrinkColumnCount(colCount int, avail, gap, colWidth float64) (int, float64) {
	count := colCount
	if count < 1 {
		count = 1
	}

	if count > maxMulticolColumns {
		count = maxMulticolColumns
	}

	for count > 1 {
		need := float64(count)*colWidth + float64(count-1)*gap
		if need <= avail+1e-6 {
			break
		}

		count--
	}

	return fitColumnCount(count, avail, gap)
}

// columnWidth returns the used column width when n columns of the container's
// content width are separated by gap.
func columnWidth(n int, avail, gap float64) float64 {
	w := (avail - float64(n-1)*gap) / float64(n)
	if w < 0 {
		w = 0
	}

	return w
}

// flowMulticolSegment places in-flow children across column boxes, starting a
// new multicol line on the next page when the current line would cross a page
// boundary. Returns the advanced content-relative cy.
func (e *engine) flowMulticolSegment(
	parent *box, nodes []*html.Node, style ResolvedStyle, nCols int, colW, gap, contentX, yPos, curY float64,
	hasMore bool, edges columnRuleLineEdges,
) float64 {
	if nCols < 1 {
		nCols = 1
	}

	paginated := e.opts.PaginatedPDF && e.inFlowStrip == 0
	pageH := e.opts.Height
	if e.inFlowStrip > 0 {
		pageH = 0
	}

	if pageH > 0 {
		// Record the boundary multicol snapped against so Paint can verify
		// that its own content height owns the same page geometry.
		e.pageSnapHeight = pageH
	} else {
		pageH = 1e12
	}

	items := e.measureMulticolItems(nodes, colW)
	if len(items) == 0 {
		return curY
	}

	balance := style.columns().ColumnFill != overflowAuto
	definiteH := resolveContentHeight(&style, e)
	padTop := e.scalePt(style.PaddingTop) + e.scalePt(style.borders().BorderTop.Width)

	// Several boxes, images or floats on pages fragment as one block flow.
	if nCols > 1 && paginated && e.opts.Height > 0 && definiteH < 0 &&
		style.columns().ColumnHeight < 0 && e.multicolFlows(items) {
		used, handled := e.placeMulticolFlow(parent, nodes, style, nCols, colW, gap, contentX, yPos, curY, pageH,
			balance, hasMore, edges)
		if handled {
			return curY + used
		}
	}

	// A single item of plain text: fragment its line strip across columns.
	if nCols > 1 && len(items) == 1 && e.multicolSplitsLines(items) {
		if !paginated {
			// Continuous canvases use the viewport height for percentage
			// layout, not as a page boundary that fragments multicol lines.
			// Cap only by the container's own definite or column height so a
			// row near the viewport bottom keeps its full balanced text.
			maxColH := e.multicolContinuousCap(style, balance, definiteH, curY, padTop)
			lineTop := yPos + curY
			inline := e.multicolOverflowsInline(style, balance, definiteH, maxColH, curY, padTop)
			lineH, occupied, _ := e.placeMulticolAnonColumns(
				parent, items[0], style, nCols, colW, gap, contentX, yPos, curY, maxColH, balance, false, inline,
			)
			lineH = e.finalizeMulticolLineHeight(style, lineH, maxColH)
			e.emitColumnRules(style, contentX, colW, gap, len(occupied), lineTop, lineH, occupied, hasMore, edges)

			return curY + lineH
		}

		for {
			maxColH, snappedCy, snap := e.multicolColumnHeight(items, 0, style, balance, definiteH, padTop, yPos, curY, pageH)
			if snap {
				curY = snappedCy
				maxColH, _, _ = e.multicolColumnHeight(items, 0, style, balance, definiteH, padTop, yPos, curY, pageH)
			}

			absTop := yPos + curY
			pageIdx := int(absTop / pageH)
			if pageIdx < 0 {
				pageIdx = 0
			}
			pageTop := float64(pageIdx) * pageH
			pageLimited := style.columns().ColumnHeight < 0 && (balance || definiteH < 0)
			canPageSnap := pageLimited && absTop > pageTop+1e-6
			// An authored column-height is the row height wherever the box
			// starts. Clamping it to the page remainder would wrap differently
			// here than in a table cell's measure pass.
			if style.columns().ColumnHeight >= 0 {
				if authored := e.multicolContinuousCap(style, balance, definiteH, curY, padTop); authored <= pageH {
					maxColH = authored
				}
			}
			// Text that does not fit this page's columns continues on the next.
			if pageLimited && definiteH < 0 && e.opts.Height > 0 {
				used, handled, needSnap := e.fragmentMulticolStrip(parent, items[0], style, nCols, colW, gap,
					contentX, yPos, curY, maxColH, pageH, balance, canPageSnap, hasMore, edges)
				if needSnap {
					if nextCy := snapMulticolToPage(curY, absTop, pageTop+pageH, pageH); nextCy > curY {
						curY = nextCy

						continue
					}
				} else if handled {
					return curY + used
				}
			}
			lineTop := absTop
			inline := e.multicolOverflowsInline(style, balance, definiteH, maxColH, curY, padTop)
			lineH, occupied, needSnap := e.placeMulticolAnonColumns(
				parent, items[0], style, nCols, colW, gap, contentX, yPos, curY, maxColH, balance, canPageSnap, inline,
			)
			if needSnap {
				nextCy := snapMulticolToPage(curY, absTop, pageTop+pageH, pageH)

				if nextCy > curY {
					curY = nextCy

					continue
				}
			}
			lineH = e.finalizeMulticolLineHeight(style, lineH, maxColH)
			e.emitColumnRules(style, contentX, colW, gap, len(occupied), lineTop, lineH, occupied, hasMore, edges)

			return curY + lineH
		}
	}

	rowGap := e.multicolRowGap(style, balance, definiteH)
	idx := 0
	// snappedIdle is set when a snap did not consume an item. One more snap
	// would walk pages forever when the font is taller than the page:
	// remain stays under fontSize*1.2 at every page top, so idx never
	// advances. Place on this page instead. Do not cap column height on
	// the balance path; that is what makes fixture-57 page-snap.
	snappedIdle := false
	for idx < len(items) {
		maxColH, snappedCy, snap := e.multicolColumnHeight(
			items, idx, style, balance, definiteH, padTop, yPos, curY, pageH,
		)
		if snap && (snappedIdle || !(snappedCy > curY)) {
			snap = false
			if maxColH <= 0 {
				maxColH = pageH
			}
		}

		if snap {
			snappedIdle = true
			curY = snappedCy

			continue
		}

		snappedIdle = false

		startIdx := idx
		lineCols, lineBalance, capacity := nCols, balance, maxColH*float64(nCols)
		// Overflow columns: one row that grows sideways, filled in order.
		if e.multicolOverflowsInline(style, balance, definiteH, maxColH, curY, padTop) &&
			(!balance || multicolColumnsNeeded(items[idx:], maxColH) > nCols) {
			lineCols, lineBalance, capacity = max(nCols, len(items)-idx), false, math.Inf(1)
		}
		batch, nextIdx, totalH := collectMulticolBatch(items, idx, maxColH, capacity)
		idx = nextIdx

		if len(batch) == 0 {
			break
		}

		lineTop := yPos + curY
		lineH, placed, occupied := e.placeMulticolLine(
			parent, batch, style, lineCols, colW, gap, contentX, yPos, curY, maxColH, definiteH, lineBalance, totalH,
		)
		lineH = e.finalizeMulticolLineHeight(style, lineH, maxColH)
		lineEdges := columnRuleLineEdges{}
		if startIdx == 0 {
			lineEdges.topJunction = edges.topJunction
			lineEdges.topCrossSize = edges.topCrossSize
		}
		if idx >= len(items) && placed >= len(batch) {
			lineEdges.bottomJunction = edges.bottomJunction
			lineEdges.bottomCrossSize = edges.bottomCrossSize
		}
		e.emitColumnRules(style, contentX, colW, gap, lineCols, lineTop, lineH, occupied,
			hasMore || idx < len(items) || placed < len(batch), lineEdges)
		curY += lineH

		if placed < len(batch) {
			// Items that did not fit this line continue on the next page.
			idx = startIdx + placed
		}

		if idx < len(items) {
			curY += rowGap
		}
	}

	return curY
}

func isAnonymousMulticolItem(n *html.Node) bool {
	return n != nil && n.Type == html.ElementNode && n.Attribute("data-gowk-anon") == "multicol"
}

// multicolSplitsLines reports a segment whose one item fragments between its
// lines: anonymous text, or a block holding only inline content. A block with
// its own box paint stays whole, because that paint is not sliced.
func (e *engine) multicolSplitsLines(items []multicolItem) bool {
	if len(items) != 1 {
		return false
	}

	node := items[0].n
	if isAnonymousMulticolItem(node) {
		return true
	}

	style := e.stylePtr(node)
	if style.Display != displayBlock || style.Float != cssDisplayNone || style.Position != positionStatic ||
		style.Height >= 0 || style.HeightPercent >= 0 ||
		style.PaddingTop != 0 || style.PaddingBottom != 0 || inlineHasBorderPtr(style) ||
		style.BGColor[3] > 0 || style.background().BackgroundImage != "" ||
		style.fragmentation().PageBreakInside == avoidKeyword ||
		style.fragmentation().PageBreakInside == avoidColumnValue {
		return false
	}

	return !slices.ContainsFunc(node.Children, func(child *html.Node) bool {
		return !e.multicolInlineOnly(child)
	})
}

// multicolInlineOnly reports text, or a plain inline box of the same.
func (e *engine) multicolInlineOnly(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return true
	}

	style := e.stylePtr(node)
	if style.Display == cssDisplayNone || node.Name == "br" {
		return true
	}

	return e.verticalInlineElement(node, style) && !slices.ContainsFunc(node.Children, func(child *html.Node) bool {
		return !e.multicolInlineOnly(child)
	})
}

// multicolContinuousCap returns the column-height cap for a continuous canvas
// without page fragmentation: the container's own definite height when
// column-fill is auto, and any column-height. Zero means uncapped.
func (e *engine) multicolContinuousCap(
	style ResolvedStyle, balance bool, definiteH, curY, padTop float64,
) float64 {
	capH := 0.0
	hasCap := false

	if !balance && definiteH >= 0 {
		rem := definiteH - (curY - padTop)
		if rem <= 1e-6 {
			rem = definiteH
		}

		if rem < 0 {
			rem = 0
		}

		capH = rem
		hasCap = true
	}

	if style.columns().ColumnHeight >= 0 {
		colH := e.scalePt(style.columns().ColumnHeight)
		if !hasCap || colH < capH {
			capH = colH
		}

		hasCap = true
	}

	if !hasCap {
		return 0
	}

	return capH
}

// placeMulticolAnonColumns lays out one anonymous text item as a single-column
// strip at colW, then shifts line bands into subsequent columns (balance or
// auto fill against maxColH). Returns the used multicol-line height. When the
// balanced strip does not fit the remaining page height and canPageSnap is
// true, it rolls the build back and reports needSnap so the caller can move
// the whole line to the next page instead of clipping lines below maxColH.
func (e *engine) placeMulticolAnonColumns(
	parent *box, item multicolItem, style ResolvedStyle,
	nCols int, colW, gap, contentX, yPos, curY, maxColH float64, balance, canPageSnap, inline bool,
) (float64, []bool, bool) {
	if nCols < 1 {
		nCols = 1
	}

	bmark := e.markBoxes()
	smark := e.markStyles()
	opsStart := len(e.ops)
	// Counting overflow lines needs the text ops, so a measure pass emits a
	// plain text strip too and drops the ops again below.
	measuring := e.noEmit && maxColH > 0
	chromeStart := len(e.deferredChrome)
	if measuring {
		e.noEmit = false
	}
	cblock := e.build(item.n, colW, contentX, yPos+curY)
	// Bundled floats stay in column 0: their text is not part of the line
	// strip and their ops never move to another column.
	floats := multicolFloats(cblock)
	var measured multicolOverflow
	if measuring {
		e.noEmit = true
		kept, tall := splitTallFloats(e.ops, floats, maxColH)
		e.baselineScratch = multicolStripBaselines(e.ops, opsStart, len(e.ops), floats, e.baselineScratch)
		measured = newMulticolOverflow(e.baselineScratch, nCols, maxColH, inline)
		if len(tall) > 0 {
			all := multicolStripBaselines(e.ops, opsStart, len(e.ops), kept, nil)
			measured = newTallFloatOverflow(e.baselineScratch, all, yPos+curY, maxColH, inline)
		}
		e.ops = e.ops[:opsStart]
		// Backgrounds wait in their own queue; drop the measured ones too.
		e.deferredChrome = e.deferredChrome[:chromeStart]
		if cblock != nil {
			cblock.opStart, cblock.opEnd = opsStart, opsStart-1
		}
	}
	if cblock == nil {
		e.resetBoxes(bmark)
		e.resetStyles(smark)

		return 0, nil, false
	}

	top := yPos + curY
	totalH := cblock.height
	if totalH <= 0 {
		if parent != nil {
			parent.children = append(parent.children, cblock)
		}

		return 0, nil, false
	}

	// Balanced auto-height: even split of the strip. When maxColH is finite
	// (definite height or remaining page), never let the band exceed it —
	// otherwise totalH/nCols from a tall single-column strip creates multi-
	// page blank table rows.
	bandH := totalH / float64(nCols)
	if !balance && maxColH > 0 {
		bandH = maxColH
	}
	if canPageSnap && maxColH > 0 && bandH > maxColH+1e-6 {
		e.rollbackMulticolAnonBuild(opsStart, bmark, smark)

		return 0, nil, true
	}
	if maxColH > 0 && bandH > maxColH {
		bandH = maxColH
	}
	if bandH <= 0 {
		bandH = totalH
	}

	// A float with text that is taller than the column fragments with the
	// strip. Other floats stay whole in column 0.
	floats, tall := splitTallFloats(e.ops, floats, maxColH)

	// Orphans: keep at least style.Orphans line rows in the first column.
	// Pure height bands can strand fewer rows above the first boundary, so
	// move the boundary later to the mid-gap after the Nth text baseline.
	// Never past a finite maxColH (definite height or remaining page),
	// where the column box cannot grow. Reference: Chrome 143.0.7499.40
	// keeps orphans lines together before a column break.
	e.baselineScratch = multicolStripBaselines(e.ops, cblock.opStart, cblock.opEnd+1, floats, e.baselineScratch)
	if snapped, ok := snapAnonBandForOrphans(top, totalH, bandH, maxColH,
		e.baselineScratch, style.fragmentation().Orphans); ok {
		bandH = snapped
	}

	if snapped, ok := snapAnonBandToLines(top, bandH, e.baselineScratch, nCols, style.fragmentation().Orphans, balance); ok {
		bandH = snapped
	}
	if canPageSnap && maxColH > 0 && bandH > maxColH+1e-6 {
		e.rollbackMulticolAnonBuild(opsStart, bmark, smark)

		return 0, nil, true
	}
	if parent != nil {
		parent.children = append(parent.children, cblock)
	}

	// Keep any bundled float box intact in column 0 so band cuts cannot slice it.
	minFloatBandH := 0.0
	for _, float := range floats {
		minFloatBandH = max(minFloatBandH, float.y+float.height-top)
	}

	if minFloatBandH > 0 && bandH < minFloatBandH {
		bandH = minFloatBandH
		if maxColH > 0 && bandH > maxColH {
			bandH = maxColH
		}
	}

	// Lines that do not fit nCols columns of maxColH continue in further
	// columns (inline) or further rows of columns; none are dropped.
	over := newMulticolOverflow(e.baselineScratch, nCols, maxColH, inline)
	if len(tall) > 0 {
		strip := multicolStripBaselines(e.ops, cblock.opStart, cblock.opEnd+1, append(tall, floats...), nil)
		over = newTallFloatOverflow(strip, e.baselineScratch, top, maxColH, inline)
	}
	if measuring {
		over = measured
	}
	over.gap = e.multicolRowGap(style, balance, resolveContentHeight(&style, e))
	// A fragmenting float has an overflow record even when it fits the
	// columns; only lines past the last column move the box to the next page.
	if over.cols > 0 {
		if canPageSnap && over.cols > nCols {
			// The box is already attached; detach it with the rollback.
			if parent != nil {
				parent.children = parent.children[:len(parent.children)-1]
			}
			e.rollbackMulticolAnonBuild(opsStart, bmark, smark)

			return 0, nil, true
		}
		bandH = over.bandH
	}
	totalCols := max(nCols, over.cols)

	// Use the box op range: prependChrome may insert before len-at-build-start.
	opStart, opEnd := cblock.opStart, cblock.opEnd
	assigns := getMulticolAssigns(opEnd - opStart + 1)
	defer putMulticolAssigns(assigns)
	// Track ink (text/bullet) tops only. Border/background ops sit at the
	// box top and must not become the alignment anchor, or column 2+ gets
	// pulled through the padding into the border.
	colMinY := rentFloats(totalCols)
	defer returnFloats(colMinY)
	for i := range colMinY {
		colMinY[i] = math.Inf(1)
	}
	for k := opStart; k <= opEnd && k < len(e.ops); k++ {
		if inFloatOps(floats, k) {
			assigns = append(assigns, multicolColAssign{idx: k, col: 0})

			continue
		}
		relY := e.ops[k].Y - top
		if relY < 0 {
			relY = 0
		}
		col := int(relY / bandH)
		if col < 0 {
			col = 0
		}
		if col >= totalCols {
			if over.cols == 0 {
				// Past the last column band: mark for clip (no shift).
				assigns = append(assigns, multicolColAssign{idx: k, col: -1})

				continue
			}
			col = totalCols - 1
		}
		if col > 0 {
			slot, row := over.position(col, nCols)
			shiftOpX(&e.ops[k], float64(slot)*(colW+gap))
			shiftOpY(&e.ops[k], float64(row)*(maxColH+over.gap)-float64(col)*bandH)
		}
		if (e.ops[k].Kind == OpText || e.ops[k].Kind == OpBullet) && e.ops[k].Y < colMinY[col] {
			colMinY[col] = e.ops[k].Y
		}
		assigns = append(assigns, multicolColAssign{idx: k, col: col})
	}
	// Top-align column 2+ to column 0's first ink line. Band cuts leave a
	// mid-line continuation at the top of column 2+ (Chrome keeps it; fixture-61
	// #30/#31 show "repeated." starting column 2). Anchor to column 0's first
	// ink - not the box top - so that continuation stays inside the padding.
	anchor := colMinY[0]
	if math.IsInf(anchor, 1) {
		anchor = top
	}
	if len(tall) > 0 {
		e.fragmentFloatChrome(tall, chromeStart, columnBands{
			top: top, colPitch: colW + gap, maxRow: maxColH + over.gap,
			maxColH: maxColH, nCols: nCols, over: over,
			starts: columnStarts(colMinY, anchor, top, bandH, maxColH+over.gap, nCols, over),
		})
	}
	for _, a := range assigns {
		if a.col < 1 || math.IsInf(colMinY[a.col], 1) {
			continue
		}
		_, row := over.position(a.col, nCols)
		shiftOpY(&e.ops[a.idx], -(colMinY[a.col] - anchor - float64(row)*(maxColH+over.gap)))
	}

	used := bandH
	if balance && maxColH <= 0 {
		// Auto-height balance: column height is the even split (or leftover).
		if rem := totalH - bandH*float64(nCols-1); rem > used {
			used = rem
		}
	}
	if maxColH > 0 && used > maxColH {
		used = maxColH
	}
	if over.cols > 0 {
		used = over.height(nCols, maxColH, style.columns().ColumnHeight >= 0)
	}
	// Drop ink that still sits below the used column height so definite-height
	// demos (fixture-61 #23/#32) do not spill into the next table row.
	// Never blank OpLine/OpStrokeRect here: zeroing with Op{} would turn them
	// into OpFillRect (iota 0), and truncating vertical lines can eat chrome
	// that shares the child op range.
	limit := top + used
	for _, a := range assigns {
		op := &e.ops[a.idx]
		if op.Kind == OpLine || op.Kind == OpStrokeRect || op.Kind == OpGridRun {
			continue
		}
		if inFloatOps(floats, a.idx) {
			continue // whole in column 0; taller content overflows
		}
		if over.cols > 0 && (op.Kind == OpText || op.Kind == OpBullet) {
			continue // every line has a column
		}
		if a.col < 0 || op.Y >= limit-0.01 {
			DeactivateOp(op)
			continue
		}
		if (op.Kind == OpFillRect || op.Kind == OpImage) && op.Y+op.H > limit {
			op.H = limit - op.Y
			if op.H < 0 {
				op.H = 0
			}
		}
	}
	// Child box must not keep the unfragmented strip height; table/pagination
	// walk children and would otherwise reserve blank pages.
	cblock.height = used

	rules := nCols
	if over.inline {
		rules = totalCols
	}
	occupied := make([]bool, rules)
	for i := range colMinY {
		if !math.IsInf(colMinY[i], 1) {
			slot, _ := over.position(i, nCols)
			occupied[slot] = true
		}
	}

	return used, occupied, false
}

// rollbackMulticolAnonBuild discards a speculative anonymous multicol build
// before the caller retries it on the next page.
func (e *engine) rollbackMulticolAnonBuild(opsStart int, bmark boxMark, smark styleMark) {
	if len(e.ops) > opsStart {
		e.ops = e.ops[:opsStart]
	}

	e.resetBoxes(bmark)
	e.resetStyles(smark)
}

// measureMulticolItems measures each in-flow element child at the column width.
// Anonymous text wrappers from multicolKids are elements, so they are included.
func (e *engine) measureMulticolItems(nodes []*html.Node, colW float64) []multicolItem {
	items := make([]multicolItem, 0, len(nodes))

	for _, kid := range nodes {
		if kid.Type != html.ElementNode {
			continue
		}

		items = append(items, multicolItem{n: kid, h: e.measureMulticolChildHeight(kid, colW)})
	}

	return items
}

// multicolColumnHeight computes the usable column height at the current page
// position. When the remaining page space is too small for the next item, it
// snaps to the next page and reports that via the second return value.
func (e *engine) multicolColumnHeight(
	items []multicolItem, idx int, style ResolvedStyle, balance bool, definiteH, padTop, yPos, curY, pageH float64,
) (float64, float64, bool) {
	absTop := yPos + curY

	pageIdx := int(absTop / pageH)
	if pageIdx < 0 {
		pageIdx = 0
	}

	pageTop := float64(pageIdx) * pageH
	boundary := pageTop + pageH
	remain := boundary - absTop
	minUseful := e.scalePt(style.FontSize) * 1.2
	// Snap to the next page when little room remains. Guard against float
	// edges where absTop/pageH truncates just below an integer and remain
	// is about 0 (a cy += remain update would spin).
	// A font taller than the page leaves remain < minUseful even at the
	// page top. Snapping there never consumes the item, so keep this page
	// and let the caller place it. Do not clamp maxColH for balance;
	// fixture-57 page-snaps when a stretched height is the column cap.
	atPageTop := absTop <= pageTop+1e-6
	if remain < minUseful && !atPageTop {
		return 0, snapMulticolToPage(curY, absTop, boundary, pageH), true
	}

	maxColH := remain

	if !balance && definiteH >= 0 {
		// column-fill:auto fills against the definite height, so the
		// remaining capacity must shrink maxColH.
		//
		// column-fill:balance (initial) must not. Flex stretch rebuilds
		// children with Height set to the line cross-size
		// (forceFlexItemCrossSize). That Height looks like an author
		// height to resolveContentHeight. Capping maxColH to it makes a
		// short probe with column-count:2 (fixture-57 .p-column-count)
		// treat a 16pt child as taller than a 15pt column and page-snap
		// repeatedly (16pt content -> ~1270pt curY -> 37 pages).
		// Author height still wins in clampMulticolHeight (curY = h) and
		// in placeMulticolAnonColumns for the fixture-61 blank-page case.
		rem := definiteH - (curY - padTop)
		if rem <= 1e-6 {
			rem = definiteH
		}
		maxColH = clampMulticolRemainder(maxColH, rem)
	}

	// Multicol-2 column-height: clamp each column box before spilling into
	// more columns / rows. scalePt matches other used lengths.
	if style.columns().ColumnHeight >= 0 {
		maxColH = clampMulticolRemainder(maxColH, e.scalePt(style.columns().ColumnHeight))
	}

	// Oversized atomic items snap to the next page when mid-page. Anonymous
	// multicol text fragments across columns, so a tall measured strip must
	// not force a page snap.
	if items[idx].h > maxColH+1e-6 && absTop > pageTop+1e-6 &&
		!e.multicolSplitsLines(items) {
		return 0, snapMulticolToPage(curY, absTop, boundary, pageH), true
	}

	return maxColH, 0, false
}

// snapMulticolToPage advances cy to the next usable page boundary when the
// current position is too close to (or past) the page end.
func snapMulticolToPage(curY, absTop, boundary, pageH float64) float64 {
	target := boundary
	if target <= absTop+1e-6 {
		target += pageH
	}

	return curY + target - absTop
}

// clampMulticolRemainder limits the usable column height to the remaining
// definite container height (never negative).
func clampMulticolRemainder(maxColH, left float64) float64 {
	if left < maxColH {
		maxColH = left
	}

	if maxColH < 0 {
		maxColH = 0
	}

	return maxColH
}

// collectMulticolBatch greedily fills one multicol line's worth of items from
// items[idx:]. Returns the batch, the next index, and the total batch height.
func collectMulticolBatch(items []multicolItem, idx int, maxColH, capacity float64) ([]multicolItem, int, float64) {
	var batch []multicolItem

	totalH := 0.0

	for idx < len(items) {
		item := items[idx]
		if len(batch) > 0 && totalH+item.h > capacity+1e-6 {
			break
		}

		batch = append(batch, item)
		totalH += item.h
		idx++

		if item.h > maxColH+1e-6 && len(batch) == 1 {
			break
		}
	}

	return batch, idx, totalH
}

// placeMulticolLine assigns items into columns (balance or auto fill) and
// builds them. Returns the line's used height (max column stack) and the
// number of items placed; items that do not fit the last column continue on
// the next multicol line.
func (e *engine) placeMulticolLine(
	parent *box, items []multicolItem, style ResolvedStyle, nCols int, colW, gap, contentX, yPos, curY, maxColH, definiteH float64,
	balance bool, totalH float64,
) (float64, int, []bool) {
	colX := func(c int) float64 {
		return contentX + float64(c)*(colW+gap)
	}
	// Per-line scratch rents from the pools and returns on exit; column
	// stacks never escape this function.
	colHeights := rentFloats(nCols)
	defer returnFloats(colHeights)
	colLines := getMulticolInts(nCols)
	colLines = colLines[:nCols]
	clear(colLines)
	defer putMulticolInts(colLines)
	widows := multicolWidowsValue(style)
	orphans := multicolOrphansValue(style)
	counts, suffixLines, suffixHeights := multicolWidowsSuffix(e, items)

	target := 0.0
	if balance && nCols > 0 {
		target = totalH / float64(nCols)
		if target > maxColH {
			target = maxColH
		}
	}

	col := 0
	prevAfterAlways := false

	for i, item := range items {
		st := e.stylePtr(item.n)
		if multicolForcedColumnBreak(st, col, colHeights, prevAfterAlways) ||
			advanceMulticolColumn(col, colHeights, item, nCols, maxColH, target, balance) ||
			multicolBreakInsideStraddle(st, col, colHeights, item, nCols, maxColH, target, balance) ||
			multicolWidowsShouldAdvance(col, nCols, colLines, suffixLines, suffixHeights, colHeights, i, len(items), widows, orphans, maxColH, balance) {
			col++
		}

		if col >= nCols {
			return multicolStackHeight(colHeights), i, multicolOccupied(colHeights, nCols)
		}
		// The last column cannot overflow the page remainder or an explicit
		// column-height row: an item that does not fit starts the next
		// multicol line (next page / next column row), except an oversized
		// item that must be placed alone. When bounded only by a fixed
		// container height (no column-height and no page break), keep
		// remaining items in the last column instead of stacking a second
		// row underneath column 0 inside the same box.
		canWrapRow := style.columns().ColumnHeight >= 0 || maxColH < definiteH-1e-6 || definiteH < 0
		if canWrapRow && col == nCols-1 && colHeights[col] > 0 && item.h <= maxColH+1e-6 &&
			colHeights[col]+item.h > maxColH+1e-6 {
			return multicolStackHeight(colHeights), i, multicolOccupied(colHeights, nCols)
		}

		kept := e.keptBreakMargin(st, col, colHeights[col])
		cblock := e.build(item.n, colW, colX(col), yPos+curY+colHeights[col]+kept)
		prevAfterAlways = st.fragmentation().PageBreakAfter == pageBreakAlways
		if cblock == nil {
			continue
		}

		colHeights[col] += cblock.height + kept
		if i >= 0 && i < len(counts) {
			colLines[col] += counts[i]
		}

		if parent != nil {
			parent.children = append(parent.children, cblock)
		}
	}

	return multicolStackHeight(colHeights), len(items), multicolOccupied(colHeights, nCols)
}

// multicolOccupied reports which columns received stacked content.
func multicolOccupied(colHeights []float64, nCols int) []bool {
	occupied := make([]bool, nCols)
	for i := range occupied {
		occupied[i] = i < len(colHeights) && colHeights[i] > 0
	}

	return occupied
}

// multicolStackHeight returns the tallest column stack.
func multicolStackHeight(colHeights []float64) float64 {
	lineH := 0.0

	for _, h := range colHeights {
		if h > lineH {
			lineH = h
		}
	}

	return lineH
}

// advanceMulticolColumn reports whether the item must start a new column
// under balance or auto column-fill.
func advanceMulticolColumn(
	col int, colHeights []float64, item multicolItem, nCols int, maxColH, target float64, balance bool,
) bool {
	if col >= nCols-1 || colHeights[col] <= 0 {
		return false
	}

	if balance {
		if colHeights[col]+item.h > maxColH+1e-6 {
			return true
		}

		return colHeights[col]+item.h/2 > target && colHeights[col] >= target*0.85
	}

	return colHeights[col]+item.h > maxColH+1e-6
}

// multicolBreakInsideStraddle reports whether break-inside avoid or
// avoid-column must start this item in the next column. advanceMulticolColumn
// already moves an item whose midpoint passes the balance target. This covers
// the box that starts before that target and ends after it, so placing it
// would straddle the column break. An empty column, the last column, and a
// box that already fits the target stay put. This does not open a new page.
func multicolBreakInsideStraddle(
	st *ResolvedStyle, col int, colHeights []float64, item multicolItem, nCols int, maxColH, target float64, balance bool,
) bool {
	if !balance || target <= 0 || st == nil {
		return false
	}

	if st.fragmentation().PageBreakInside != avoidKeyword && st.fragmentation().PageBreakInside != avoidColumnValue {
		return false
	}

	if col < 0 || col >= nCols-1 || col >= len(colHeights) || colHeights[col] <= 0 {
		return false
	}

	breakAt := target
	if maxColH > 0 && maxColH < breakAt {
		breakAt = maxColH
	}

	start := colHeights[col]

	return start+1e-6 < breakAt && start+item.h > breakAt+1e-6
}

// multicolForcedColumnBreak reports whether the item must start in the next
// column because of a forced break: break-before:column/page on the item
// (parsed to PageBreakBefore always at style_properties.go:1680-1681) or
// break-after on the previous batch item (parsed at
// style_properties.go:1693-1694). A forced break into an empty column is
// already satisfied, so it stays a no-op there: break-before on the first
// item of a line and break-after at the end of a line change nothing.
// break-inside avoid is not a forced break. multicolBreakInsideStraddle
// moves a box that would cross the balance target.
func multicolForcedColumnBreak(
	st *ResolvedStyle, col int, colHeights []float64, prevAfterAlways bool,
) bool {
	if col < 0 || col >= len(colHeights) || colHeights[col] <= 0 {
		return false
	}

	if st != nil && st.fragmentation().PageBreakBefore == pageBreakAlways {
		return true
	}

	return prevAfterAlways
}

// measureMulticolChildHeight lays out n at availW without emitting ops. The
// height is a pure function of node, style, and column width for the run, so
// repeats (outer noEmit measure then emit, nested rebuilds) hit the shared
// per-run map under the multicol domain instead of rebuilding the subtree.
func (e *engine) measureMulticolChildHeight(n *html.Node, availW float64) float64 {
	key := flexBaseKey{
		node: n, style: e.stylePtr(n),
		widthBits: math.Float64bits(availW) ^ multicolWidthXor, mainBits: multicolMainTag,
	}

	if !e.testCfg.multicolMemoBypass() {
		if height, ok := e.flexBaseH[key]; ok {
			multicolMemoHits.Add(1)

			return height
		}
	}

	bmark := e.markBoxes()
	smark := e.markStyles()
	prev := e.noEmit
	e.noEmit = true
	start := len(e.ops)
	boxNode := e.build(n, availW, 0, 0)

	if len(e.ops) > start {
		e.ops = e.ops[:start]
	}

	e.noEmit = prev

	h := 0.0
	if boxNode != nil {
		h = boxNode.height
	}
	e.resetBoxes(bmark)
	e.resetStyles(smark)

	if !e.testCfg.multicolMemoBypass() && e.err == nil {
		m := e.ensureFlexBaseH()
		m[key] = h
		multicolMemoMisses.Add(1)
	}

	return h
}

// emitColumnRules paints the column rules between columns for one multicol
// line. The rule is centered in the gap and spans lineH, inset by the cap
// ends of column-rule-inset-cap: cap-start moves the top end down, cap-end
// moves the bottom end up. A collapsed segment (start >= end) paints
// nothing.
type columnRuleLineEdges struct {
	topJunction     bool
	bottomJunction  bool
	topCrossSize    float64
	bottomCrossSize float64
}

func (e *engine) columnRuleSpannerBandHeight(nodes []*html.Node, contentW float64) float64 {
	height := 0.0
	for _, kid := range nodes {
		kidStyle := e.stylePtr(kid)
		height += joinMargins(0, e.scalePt(kidStyle.MarginTop))
		height += e.measureMulticolChildHeight(kid, contentW)
	}
	return height
}

func (e *engine) columnRuleEndpointInset(inset ruleInset, junction bool, crossSize float64) float64 {
	switch {
	case inset.OverlapJoin:
		if !junction {
			return 0
		}
		return -(crossSize / 2)
	case inset.Percent:
		if !junction {
			return 0
		}
		return crossSize * inset.Value / gapRuleInsetPercentDivisor
	default:
		return e.scalePt(inset.Value)
	}
}

func (e *engine) emitColumnRuleSpannerContinuation(
	style ResolvedStyle, contentX, colW, gap float64, nCols int, bandTop, bandBottom float64,
) {
	if e == nil || e.noEmit || nCols <= 1 || bandBottom <= bandTop {
		return
	}
	if style.columns().ColumnRuleStyle == "" || style.columns().ColumnRuleStyle == cssDisplayNone {
		return
	}
	if style.columns().ColumnRuleBreak != "intersection" {
		return
	}
	ruleW := e.scalePt(style.columns().ColumnRuleWidth)
	if ruleW <= 0 {
		return
	}
	crossSize := bandBottom - bandTop
	ruleTop := bandTop + e.columnRuleEndpointInset(style.columns().ColumnRuleInsetJunctionStart, true, crossSize)
	ruleEnd := bandBottom - e.columnRuleEndpointInset(style.columns().ColumnRuleInsetJunctionEnd, true, crossSize)
	if ruleTop >= ruleEnd {
		return
	}
	col := style.Color
	if style.columns().ColumnRuleColorSet {
		col = style.columns().ColumnRuleColor
	}
	for i := 0; i < nCols-1; i++ {
		ruleX := contentX + float64(i+1)*(colW+gap) - gap/2
		e.emitBorderLine(ruleX, ruleTop, 0, ruleEnd-ruleTop, ruleW, style.columns().ColumnRuleStyle, col[0], col[1], col[2])
	}
}

func (e *engine) emitColumnRules(
	style ResolvedStyle, contentX, colW, gap float64, nCols int, yTop, lineH float64,
	occupied []bool, hasMore bool, edges columnRuleLineEdges,
) {
	if e == nil || e.noEmit || nCols <= 1 || lineH <= 0 {
		return
	}

	if style.columns().ColumnRuleStyle == "" || style.columns().ColumnRuleStyle == cssDisplayNone {
		return
	}

	ruleW := e.scalePt(style.columns().ColumnRuleWidth)
	if ruleW <= 0 {
		return
	}

	brk := style.columns().ColumnRuleBreak
	topJunc := edges.topJunction && brk != cssDisplayNone
	botJunc := edges.bottomJunction && brk != cssDisplayNone

	topInset := style.columns().ColumnRuleInsetCapStart
	if topJunc {
		topInset = style.columns().ColumnRuleInsetJunctionStart
	}
	botInset := style.columns().ColumnRuleInsetCapEnd
	if botJunc {
		botInset = style.columns().ColumnRuleInsetJunctionEnd
	}

	ruleTop := yTop + e.columnRuleEndpointInset(topInset, topJunc, edges.topCrossSize)
	ruleEnd := yTop + lineH - e.columnRuleEndpointInset(botInset, botJunc, edges.bottomCrossSize)
	if ruleTop >= ruleEnd {
		return
	}

	var col [3]float64
	if style.columns().ColumnRuleColorSet {
		col = style.columns().ColumnRuleColor
	} else {
		col = style.Color
	}

	for i := 0; i < nCols-1; i++ {
		if !columnRuleGapPaints(&style, occupied, hasMore, i) {
			continue
		}

		ruleX := contentX + float64(i+1)*(colW+gap) - gap/2
		e.emitBorderLine(ruleX, ruleTop, 0, ruleEnd-ruleTop, ruleW, style.columns().ColumnRuleStyle, col[0], col[1], col[2])
	}
}

// columnRuleGapPaints reports whether the gap between columns i and
// i+1 paints under column-rule-visibility-items: all always paints,
// around when either neighboring column is occupied, and between or
// normal (the multicol initial) only when both are occupied. More
// content in later lines counts as occupied. A nil occupancy slice
// (unknown) paints every gap. Outer content edges are not gaps and
// never paint (css-gaps-1 section 3.4).
func columnRuleGapPaints(style *ResolvedStyle, occupied []bool, hasMore bool, i int) bool {
	if occupied == nil {
		return true
	}

	left := hasMore || i < len(occupied) && occupied[i]
	right := hasMore || i+1 < len(occupied) && occupied[i+1]

	switch style.declared().ColumnRuleVisibilityItems {
	case rowRuleVisibilityAll:
		return true
	case rowRuleVisibilityAround:
		return left || right
	default:
		return left && right
	}
}
