package layout

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

const (
	fxAround    = "space-around"
	fxAuto      = "auto"
	fxBetween   = "space-between"
	fxCenter    = "center"
	fxCol       = "column"
	fxColRev    = "column-reverse"
	fxEnd       = "end"
	fxEvenly    = "space-evenly"
	fxFlexEnd   = "flex-end"
	fxFlexStart = "flex-start"
	fxRow       = "row"
	fxRowRev    = "row-reverse"
	fxStart     = "start"
	fxStretch   = "stretch"
	fxWrap      = "wrap"
	fxWrapRev   = "wrap-reverse"
)

type flexLinePlace struct {
	startChild int
	endChild   int
	y0         float64
	h          float64
}

type flexPlacedItem struct {
	box   *box
	h     float64
	n     *html.Node
	style *ResolvedStyle
}

func (e *engine) flexPlacedStyle(item flexPlacedItem) *ResolvedStyle {
	if item.style != nil {
		return item.style
	}

	return e.stylePtr(item.n)
}

// Row-path memo domains. The column path stores base heights in e.flexBaseH
// (flexBaseKey) and auto-minimum floors in e.flexMinH (flexMinKey). The row
// path shares those per-run maps so no engine struct change is needed, with
// XOR domain tags on the size bits so a row base width or min floor can never
// collide with a column entry for the same node and sizes. Multicol
// child-height entries (multicol.go) use the third domain in the same map.
const (
	flexRowDomainXor uint64 = 0x9e3779b97f4a7c15
	flexRowBaseTag   uint64 = 0x72006f7700000001
	// flexRowCrossTag holds the simple row's line cross size under the same
	// row domain. It stays out of the base-width and base-height domains so a
	// content height can never stand in for a used size.
	flexRowCrossTag  uint64 = 0x72006f7700000002
	multicolWidthXor uint64 = 0xbf58476d1ce4e5b9
	multicolMainTag  uint64 = 0x4d756c7469000001
)

// maxPooledFlexScratch bounds one pooled flex scratch slice. Larger rents
// allocate directly and larger returns are dropped, matching box_alloc.go.
const maxPooledFlexScratch = 4096

// Initial capacity for pooled flex memo maps: one container's worth of
// entries. It only avoids a first grow.
const flexMemoInitCap = 32

var (
	flexRowBaseHits      atomic.Int64
	flexRowBaseMisses    atomic.Int64
	flexRowMinHits       atomic.Int64
	flexRowMinMisses     atomic.Int64
	simpleFlexHeightHits atomic.Int64
	// simpleFlexCrossBypass and simpleFlexMinBypass are test-only switches
	// that force the full measure for the line-cross and min-content fast
	// paths so differential tests can compare both layouts.
	simpleFlexCrossBypass atomic.Bool
	simpleFlexCrossHits   atomic.Int64
	simpleFlexMinBypass   atomic.Bool
	simpleFlexMinHits     atomic.Int64
	flexLinePlacePool     = newFlexScratchPool[flexLinePlace]()
	flexPlacedPool        = newFlexScratchPool[flexPlacedItem]()
	flexBoolPool          = newFlexScratchPool[bool]()
	flexMeasPool          = newFlexScratchPool[flexMeas]()
	flexColMeasPool       = newFlexScratchPool[flexColMeas]()
	flexBaseMapPool       = sync.Pool{New: func() any { return make(map[flexBaseKey]float64, flexMemoInitCap) }}
	flexMinMapPool        = sync.Pool{New: func() any { return make(map[flexMinKey]float64, flexMemoInitCap) }}
)

// flexScratchPool pairs a backing-slice pool with a header-pointer pool so
// rent and return reuse *[]T headers without boxing or discarding backings.
type flexScratchPool[T any] struct {
	slices sync.Pool
	hdrs   sync.Pool
}

// newFlexScratchPool builds an empty pool for a typed slice header. It has no
// New: an empty pool must fall through to the caller's exact-size make instead
// of allocating a header on every cold rent. The header is created once on the
// first return instead.
func newFlexScratchPool[T any]() flexScratchPool[T] {
	return flexScratchPool[T]{}
}

// rentFlexScratch returns a zero-length scratch with room for size entries,
// reusing a pooled backing when it is large enough.
func rentFlexScratch[T any](pool *flexScratchPool[T], size int) []T {
	if size <= maxPooledFlexScratch {
		if hdr, ok := pool.slices.Get().(*[]T); ok {
			scratch := *hdr
			*hdr = nil

			pool.hdrs.Put(hdr)

			if cap(scratch) >= size {
				return scratch[:0]
			}
		}
	}

	return make([]T, 0, size)
}

// returnFlexScratch puts a scratch back when its backing is worth reusing.
// clearBacking wipes the retained entries first when they hold pointers. The
// stored header is reused from hdrs, so Put does not box the slice header
// into a fresh allocation or discard another pooled backing.
func returnFlexScratch[T any](pool *flexScratchPool[T], scratch []T, clearBacking bool) {
	if cap(scratch) == 0 || cap(scratch) > maxPooledFlexScratch {
		return
	}

	if clearBacking {
		clear(scratch[:cap(scratch)])
	}

	scratch = scratch[:0]

	header, ok := pool.hdrs.Get().(*[]T)
	if !ok {
		header = new([]T)
	}

	*header = scratch
	pool.slices.Put(header)
}

// getFlexMeas rents a zero-length flex-measurement scratch for one flex
// container. The caller owns it until putFlexMeas.
func getFlexMeas(size int) []flexMeas {
	return rentFlexScratch[flexMeas](&flexMeasPool, size)
}

// putFlexMeas returns a flex-measurement scratch. The backing is cleared so
// retained node pointers cannot outlive the layout run.
func putFlexMeas(scratch []flexMeas) {
	returnFlexScratch(&flexMeasPool, scratch, true)
}

// getFlexColMeas rents a zero-length column flex-measurement scratch.
func getFlexColMeas(size int) []flexColMeas {
	return rentFlexScratch[flexColMeas](&flexColMeasPool, size)
}

// putFlexColMeas returns a column flex-measurement scratch.
func putFlexColMeas(scratch []flexColMeas) {
	returnFlexScratch(&flexColMeasPool, scratch, true)
}

func (e *engine) ensureFlexBaseH() map[flexBaseKey]float64 {
	if e.flexBaseH == nil {
		if m, ok := flexBaseMapPool.Get().(map[flexBaseKey]float64); ok {
			clear(m)
			e.flexBaseH = m
		} else {
			e.flexBaseH = make(map[flexBaseKey]float64, flexMemoInitCap)
		}
	}

	return e.flexBaseH
}

func (e *engine) ensureFlexMinH() map[flexMinKey]float64 {
	if e.flexMinH == nil {
		if m, ok := flexMinMapPool.Get().(map[flexMinKey]float64); ok {
			clear(m)
			e.flexMinH = m
		} else {
			e.flexMinH = make(map[flexMinKey]float64, flexMemoInitCap)
		}
	}

	return e.flexMinH
}

// getFlexLinePlaces rents a zero-length placed-line scratch for one flex
// container. The caller owns it until putFlexLinePlaces.
func getFlexLinePlaces(size int) []flexLinePlace {
	return rentFlexScratch[flexLinePlace](&flexLinePlacePool, size)
}

// putFlexLinePlaces returns a placed-line scratch. Entries hold no pointers,
// so no clearing is needed for GC.
func putFlexLinePlaces(scratch []flexLinePlace) {
	returnFlexScratch(&flexLinePlacePool, scratch, false)
}

// getFlexPlacedItems rents a zero-length built-item scratch for one flex line.
// Ownership transfers to the caller of buildRowItems, which must return it
// with putFlexPlacedItems after alignment.
func getFlexPlacedItems(size int) []flexPlacedItem {
	return rentFlexScratch[flexPlacedItem](&flexPlacedPool, size)
}

// putFlexPlacedItems returns a built-item scratch. The backing is cleared so
// retained box and node pointers cannot outlive the layout run.
func putFlexPlacedItems(scratch []flexPlacedItem) {
	returnFlexScratch(&flexPlacedPool, scratch, true)
}

// getFlexBools rents a zeroed bool scratch of length size for clamp phases.
func getFlexBools(size int) []bool {
	s := rentFlexScratch(&flexBoolPool, size)
	bools := s[:size]
	clear(bools)

	return bools
}

// putFlexBools returns a bool scratch. The stored header comes back from the
// header pool so the slice header is not boxed into a fresh allocation.
func putFlexBools(scratch []bool) {
	returnFlexScratch(&flexBoolPool, scratch, false)
}

// buildFlex lays out a flex container with justify, align, gap, grow, and wrap.
//
//nolint:gocritic // dispatch also installs the containing-block scope
func (e *engine) buildFlex(node *html.Node, sty *ResolvedStyle, availW, x, posY float64) *box {
	ml := e.scalePt(sty.MarginLeft)
	boxNode := e.allocBox(node, e.stylePtr(node), boxKindBlock, x+ml, posY)
	boxNode.w = resolveUsedWidth(sty, availW, e)
	if isIntrinsicWidth(sty.Width) {
		boxNode.w = e.flexIntrinsicWidth(node, sty, sty.Width == widthMinContent)
	}

	if sty.flex().IsWebkitBox && sty.Width < 0 && sty.WidthPercent < 0 {
		if intr := e.measureFlexItemMaxContent(node, sty); intr > 0 && intr < boxNode.w {
			boxNode.w = intr
		}
	}

	// margin: auto centers or pushes a flex container as it does a block.
	if geom := sty.geometry(); (geom.MarginLeftAuto || geom.MarginRightAuto) && boxNode.w < availW && availW < indefiniteContentCap {
		boxNode.x = x + e.usedMarginLeft(node, sty, true, boxNode.w, availW, ml, e.scalePt(sty.MarginRight))
	}

	contentX, contentW := e.contentBox(boxNode.x, boxNode.w, sty)
	if sty.geometry().AspectRatio > 0 {
		sty = e.flexAspectRatioStyle(sty, contentW)
	}

	contentStart := len(e.ops)
	curY := e.scalePt(sty.PaddingTop) + e.scalePt(sty.borders().BorderTop.Width)

	kids, pKids := e.flexChildrenPooled(node, sty)
	if pKids != nil {
		defer putFlexKids(pKids)
	}

	// Absolutely positioned and fixed children do not participate in flex
	// layout: they take no line space and paint above the in-flow items
	// against the flex container's padding box (CSS Flexbox §4). Defer them
	// the way the block path does instead of measuring and placing them as
	// flex items, which collapses overlays such as sheen sweeps to zero
	// height at the item's static position.
	flowKids, deferred, pFlow := e.partitionFlexOutOfFlow(kids)
	if pFlow != nil {
		defer putFlexKids(pFlow)
	}

	rowGap, colGap := e.styleGaps(sty)
	previousCB, parentCB := e.setFlowCB(sty)
	defer func() { e.flowCB = previousCB }()

	if popCB := e.pushAbsCB(sty, contentX, contentW, posY+curY); popCB != nil {
		defer popCB()
	}

	dir := sty.flex().FlexDirection
	if dir == "" {
		dir = fxRow
	}

	if isVerticalWritingMode(sty.positioning().WritingMode) && (dir == fxCol || dir == fxColRev) {
		curY = e.flowFlexVerticalColumn(boxNode, flowKids, *sty, contentW, contentX, posY, curY, rowGap)
	} else if dir == fxCol || dir == fxColRev {
		curY = e.flowFlexColumn(boxNode, flowKids, sty, contentW, contentX, posY, curY, rowGap, colGap)
	} else if isVerticalWritingMode(sty.positioning().WritingMode) {
		curY = e.flowFlexVerticalRow(boxNode, flowKids, *sty, contentW, contentX, posY, curY, colGap)
	} else {
		curY = e.flowFlexRow(boxNode, flowKids, sty, contentW, contentX, posY, curY, colGap, rowGap)
	}

	flowBottom := curY
	curY = e.resolveFlexContentHeight(sty, contentW, curY, parentCB)

	boxNode.height = curY

	if len(deferred) > 0 {
		e.flushFlexDeferredOutOfFlow(boxNode, sty, flowKids, deferred, contentX, contentW, flowBottom, posY)
	}

	e.prependChrome(contentStart, boxNode, sty, boxNode.x, posY, boxNode.w, boxNode.height)

	return boxNode
}

// partitionFlexOutOfFlow splits flex children into in-flow items and
// deferred out-of-flow nodes. Split from buildFlex so the container assembly
// stays within the length budget; the partition order is unchanged.
func (e *engine) partitionFlexOutOfFlow(kids []*html.Node) ([]*html.Node, []*html.Node, *[]*html.Node) {
	hasOutOfFlow := false

	for _, kid := range kids {
		if isOutOfFlowNode(kid, e.stylePtr(kid)) {
			hasOutOfFlow = true

			break
		}
	}

	if !hasOutOfFlow {
		return kids, nil, nil
	}

	kidPoolBuf := getFlexKids(len(kids))
	flowKids := *kidPoolBuf

	var deferred []*html.Node

	for _, kid := range kids {
		if isOutOfFlowNode(kid, e.stylePtr(kid)) {
			deferred = append(deferred, kid)
		} else {
			flowKids = append(flowKids, kid)
		}
	}

	*kidPoolBuf = flowKids

	return flowKids, deferred, kidPoolBuf
}

// resolveFlexContentHeight applies the definite-height or constraint path to
// the flex content bottom. The shared resolver owns bottom padding, bottom
// border, and the height/min-height/max-height constraints for auto-height
// boxes. Split from buildFlex so the container assembly stays within the
// length budget.
func (e *engine) resolveFlexContentHeight(sty *ResolvedStyle, contentW, curY, parentCB float64) float64 {
	// withAspectRatioHeight copies the whole style record, so only the boxes
	// that declare a ratio pay for it; the common path keeps sty in place.
	if sty.geometry().AspectRatio > 0 {
		local := withAspectRatioHeight(*sty, contentW, e)
		sty = &local
	}

	contentBottom := e.borderBoxBottom(sty, curY)

	if usedHeight, definite := resolveUsedHeight(sty, parentCB, e); definite {
		// A definite flex-container height is a used size, not a minimum. Its
		// flex items may overflow the container when shrink is disabled.
		vChrome := sty.verticalChrome(e)
		curY = usedHeight
		curY = e.clampBlockMaxHeight(sty, curY, parentCB, vChrome)
		curY = e.clampBlockMinHeight(sty, curY, parentCB, vChrome)

		return curY
	}

	return e.applyHeightConstraintsWithCB(sty, contentBottom, parentCB)
}

// flushFlexDeferredOutOfFlow lays out the deferred abspos children of a flex
// container against its padding box once the in-flow items resolve. Split
// from buildFlex so the row/column dispatch stays within the statement
// budget; the sequencing is unchanged.
func (e *engine) flushFlexDeferredOutOfFlow(
	boxNode *box, sty *ResolvedStyle, _, deferred []*html.Node,
	contentX, contentW, flowBottom, posY float64,
) {
	if len(deferred) == 0 {
		return
	}

	absTop := posY + e.scalePt(sty.PaddingTop) + e.scalePt(sty.borders().BorderTop.Width)
	absCBX, absCBW, absOriginY, icb, frame := e.flowAbsCBPtr(boxNode, sty, contentX, contentW, absTop)
	parentHeight := e.applyHeightConstraints(sty, flowBottom+e.scalePt(sty.PaddingBottom))
	cbHeight, known := e.absCBHeight(icb, frame, parentHeight-(absOriginY-posY), posY, parentHeight)

	if cbHeight < 0 {
		cbHeight = 0
	}

	e.absStaticX, e.absStaticY, e.absStaticSet = contentX, absTop, true
	e.absCBHeightUnknown = !known
	e.flushDeferredFlowChildren(boxNode, deferred, cbHeight, absCBW, absCBX, absOriginY)
	e.absStaticSet, e.absCBHeightUnknown = false, false
}

func (e *engine) flowFlexRow(
	parent *box, kids []*html.Node, style *ResolvedStyle,
	contentW, contentX, topY, curY, colGap, rowGap float64,
) float64 {
	if len(kids) == 0 {
		return curY
	}

	wrap := style.flex().FlexWrap == fxWrap || style.flex().FlexWrap == fxWrapRev
	reverse := flexRowPhysicalReverse(style)
	contentH := resolveContentHeight(style, e)

	items := e.flexRowItems(kids, contentW, contentH)
	defer putFlexMeas(items)

	var (
		singleLine [1][]flexMeas
		lines      [][]flexMeas
	)

	if !wrap {
		if reverse {
			reverseFlexMeas(items)
		}

		singleLine[0] = items
		lines = singleLine[:]
	} else {
		lines = e.flexWrapLines(items, true, reverse, style.flex().FlexWrap == fxWrapRev, colGap, contentW, style)
	}

	lineCross := -1.0
	if !wrap {
		lineCross = contentH
	}

	var stretchCross []float64
	if contentH >= 0 && len(lines) > 1 {
		stretchCross = e.alignContentStretchLineCross(
			style, lines, contentW, colGap, rowGap, contentX, topY, curY,
		)
	}

	placed := getFlexLinePlaces(len(lines))
	defer putFlexLinePlaces(placed)

	poll := newCtxPoll(e.ctx)
	for lidx, line := range lines {
		if poll.poll() {
			e.err = poll.err

			return curY
		}

		startChild := 0
		if parent != nil {
			startChild = len(parent.children)
		}

		yStart := curY
		cross := lineCross

		if stretchCross != nil {
			cross = stretchCross[lidx]
		}

		curY = e.placeFlexLineMeasured(
			parent,
			style,
			line,
			contentW,
			contentX,
			topY,
			curY,
			colGap,
			cross,
			style.flex().FlexWrap == fxWrapRev,
			reverse,
		)

		endChild := startChild
		if parent != nil {
			endChild = len(parent.children)
		}

		placed = append(placed, flexLinePlace{startChild: startChild, endChild: endChild, y0: yStart, h: curY - yStart})

		if lidx < len(lines)-1 {
			curY += rowGap
		}
	}

	curY = e.applyAlignContentRow(parent, style.flex().AlignContent, placed, rowGap, contentH, curY)
	e.emitFlexRowGapRules(parent, style, placed, rowGap, contentX, contentW)

	return curY
}

func (e *engine) flexAspectContentWidth(node *html.Node, style *ResolvedStyle, crossSize float64) float64 {
	if node != nil {
		switch node.Name {
		case cssTagImg, cssTagSVG, "video", "canvas":
			return 0
		}
	}

	width := 0.0
	if style.geometry().AspectRatio > 0 {
		height := -1.0
		if style.Height >= 0 {
			height = e.scalePt(style.Height)
		} else if style.HeightPercent >= 0 && crossSize >= 0 {
			height = crossSize * style.HeightPercent / oneHundred
		}
		if height > 0 {
			width = height * style.geometry().AspectRatio
		}
	}

	for _, child := range e.boxChildren(node) {
		if child.Type != html.ElementNode {
			continue
		}
		childStyle := e.stylePtr(child)
		if childStyle.Display == cssDisplayNone {
			continue
		}
		if childWidth := e.flexAspectContentWidth(child, childStyle, crossSize); childWidth > width {
			width = childWidth
		}
	}
	if width <= 0 {
		return 0
	}

	if style.geometry().BoxSizing != borderBox {
		width += e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
			e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width)
	}

	return width
}

// flexFlooredBaseWidth is the base size raised to the item's minimum size.
// It skips measuring content when the minimum cannot exceed the base: the
// automatic minimum is at most the specified width (CSS Flexbox §4.5).
func (e *engine) flexFlooredBaseWidth(item flexMeas, mainSize float64) float64 {
	cstate := e.stylePtr(item.n)
	if !cstate.geometry().MinWidthSet && e.flexSpecifiedMinWidth(cstate, mainSize) <= item.baseW {
		pad := e.scalePt(cstate.PaddingLeft) + e.scalePt(cstate.PaddingRight) +
			e.scalePt(cstate.borders().BorderLeft.Width) + e.scalePt(cstate.borders().BorderRight.Width)
		if spec := e.flexSpecifiedWidthSuggestion(cstate, mainSize, pad); spec >= 0 && spec <= item.baseW {
			return item.baseW
		}
	}

	return math.Max(item.baseW, e.flexMinMainSize(item, mainSize))
}

// flexHypotheticalMainSize is the size used when deciding whether an item
// belongs on the current flex line. Wrapping is based on the hypothetical
// main size, not the raw flex base size: min-width:auto contributes the
// content-based minimum before line packing (CSS Flexbox §9.2). Without this
// clamp, cards with long inline tokens incorrectly remain on a single line;
// fixture-56's D02 source cards are the concrete regression.
func (e *engine) flexHypotheticalMainSize(item flexMeas, mainSize float64) float64 {
	size := e.flexFlooredBaseWidth(item, mainSize)

	if maxSize, ok := e.flexSpecifiedMaxWidth(e.stylePtr(item.n)); ok && size > maxSize {
		size = maxSize
	}

	return size
}

// applyAlignContentRow distributes free cross space between wrapped flex
// lines when the container height is definite and wrapping produced multiple
// lines. Height:auto → pack at start (no-op).
// Single-line containers with a definite height and align-content:center/end
// are also centered/end-aligned to match the audit fixture's expectation:
// -webkit-align-content:center with height:56px and a single wrapped line
// should appear vertically centered, not pinned to the top.
func (e *engine) applyAlignContentRow(
	parent *box, alignContent string, placed []flexLinePlace,
	rowGap, contentH, curY float64,
) float64 {
	if contentH < 0 || len(placed) == 0 {
		return curY
	}

	if len(placed) == 1 && !alignContentSingleLineOK(alignContent) {
		return curY
	}

	linesH := 0.0
	for _, line := range placed {
		linesH += line.h
	}

	free := contentH - linesH - rowGap*float64(len(placed)-1)
	if free <= layoutEpsilon {
		return curY
	}

	offsets := rentFloats(len(placed))
	defer returnFloats(offsets)
	alignContentOffsetsInto(offsets, alignContent, free)

	e.shiftAlignContentLines(parent, placed, offsets)

	last := placed[len(placed)-1]

	return last.y0 + offsets[len(offsets)-1] + last.h
}

// alignContentSingleLineOK reports whether a single-line container with a
// definite height participates in align-content distribution.
func alignContentSingleLineOK(alignContent string) bool {
	switch alignContent {
	case fxCenter, fxFlexEnd, fxEnd, fxStart, flexStartKeyword:
		return true
	default:
		return false
	}
}

// shiftAlignContentLines shifts each placed line's children by its
// align-content offset.
func (e *engine) shiftAlignContentLines(parent *box, placed []flexLinePlace, offsets []float64) {
	if parent == nil {
		return
	}

	for i, line := range placed {
		deltaY := offsets[i]
		if deltaY == 0 {
			continue
		}

		e.shiftPlacedChildren(parent, line.startChild, line.endChild, deltaY)
	}
}

// alignContentStretchLineCross returns per-line cross sizes when
// align-content:stretch (the initial value) should grow wrapped lines into
// leftover definite cross space. nil means pack at start (height:auto, one
// line, or a non-stretch alignment).
func (e *engine) alignContentStretchLineCross(
	style *ResolvedStyle, lines [][]flexMeas, contentW, colGap, rowGap, contentX, topY, curY float64,
) []float64 {
	contentH := resolveContentHeight(style, e)
	if contentH < 0 || len(lines) <= 1 {
		return nil
	}

	align := style.flex().AlignContent
	if align != "" && align != fxStretch {
		return nil
	}

	heights := rentFloats(len(lines))
	defer returnFloats(heights)

	sum := 0.0

	for i, line := range lines {
		heights[i] = e.flexLineNaturalCross(style, line, contentW, colGap, contentX, topY, curY)
		sum += heights[i]
	}

	free := contentH - sum - rowGap*float64(len(lines)-1)
	if free <= layoutEpsilon {
		return nil
	}

	extra := free / float64(len(lines))
	for i := range heights {
		heights[i] += extra
	}

	return heights
}

func (e *engine) flexLineNaturalCross(
	style *ResolvedStyle, items []flexMeas, contentW, gap, contentX, topY, curY float64,
) float64 {
	widths := rentFloats(len(items))
	defer returnFloats(widths)

	frozen := getFlexBools(len(items))
	defer putFlexBools(frozen)
	e.flexLineWidthsInto(items, contentW, gap, widths, frozen)

	sumW := 0.0

	for idx, width := range widths {
		sumW += width + flexRowNormalMargins(e, items[idx])
	}

	gaps := gap * float64(len(items)-1)
	if gaps < 0 {
		gaps = 0
	}

	startX, justifyGap := justifyRowStart(
		flexMainJustify(style), contentX, contentW, sumW, gaps, gap, len(items),
	)

	return e.measureFlexCrossMax(items, widths, startX, topY, curY, justifyGap)
}

func (e *engine) shiftPlacedChildren(parent *box, startChild, endChild int, deltaY float64) {
	for ci := startChild; ci < endChild && ci < len(parent.children); ci++ {
		cb := parent.children[ci]
		e.shiftBoxOps(cb, 0, deltaY)
		cb.y += deltaY
	}
}

// alignContentOffsetsInto fills offsets with per-line cross-axis offsets.
func alignContentOffsetsInto(offsets []float64, alignContent string, free float64) {
	count := len(offsets)
	base, step := 0.0, 0.0

	switch alignContent {
	case fxFlexEnd, fxEnd:
		base = free
	case fxCenter:
		base = free / two
	case fxBetween:
		if count > 1 {
			step = free / float64(count-1)
		}
	case fxAround:
		if count > 0 {
			unit := free / float64(two*count)
			base, step = unit, two*unit
		}
	case fxEvenly:
		if count >= 0 {
			unit := free / float64(count+1)
			base, step = unit, unit
		}
	}

	for i := range offsets {
		offsets[i] = base + step*float64(i)
	}
}

// alignContentOffsets maps align-content to per-line cross-axis offsets.
func alignContentOffsets(alignContent string, free float64, count int) []float64 {
	offsets := make([]float64, count)
	alignContentOffsetsInto(offsets, alignContent, free)

	return offsets
}

// flexItemBaseWidth resolves the flex base size on the row main axis.
// mainSize is the flex container content-box width, or <0 when indefinite
// (shrink-to-fit). Percentage flex-basis against an indefinite main size is
// treated as auto (content-based) — CSS Flexbox L1 §9.2 cyclic %-sizing subset.
func (e *engine) flexItemBaseWidth(node *html.Node, style *ResolvedStyle, mainSize float64) float64 {
	pad := e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
		e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width)

	if w, ok := e.flexSpecifiedBaseWidth(style, mainSize, pad); ok {
		return w
	}

	if isInputCheckbox(node) {
		return defaultCheckboxSize(e, *style) + e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
	}

	// Row-path base-width memo. The intrinsic subtree walk below repeats for
	// every wrap trial and again on the emit pass; the base width is a pure
	// function of node, style, and containing width for the run, so it is
	// stored in the shared per-run map under the row domain.
	if !e.testCfg.flexRowMemoBypass() {
		if baseW, ok := e.flexBaseH[flexRowBaseKey(node, style, mainSize)]; ok {
			flexRowBaseHits.Add(1)

			return baseW
		}
	}

	return e.flexItemContentBaseWidth(node, style, mainSize, pad)
}

// flexRowBaseKey builds the row-path base-width memo key.
func flexRowBaseKey(node *html.Node, style *ResolvedStyle, mainSize float64) flexBaseKey {
	return flexBaseKey{
		node: node, style: style,
		widthBits: math.Float64bits(mainSize) ^ flexRowDomainXor, mainBits: flexRowBaseTag,
	}
}

// flexItemContentBaseWidth measures the content-based main size and stores it
// in the row-path memo.
func (e *engine) flexItemContentBaseWidth(
	node *html.Node, style *ResolvedStyle, mainSize, pad float64,
) float64 {
	capW := mainSize
	if capW < 0 {
		capW = indefiniteContentCap
	}

	// measureFlexItemMaxContent already returns the border-box contribution,
	// including the item's horizontal padding and borders. Adding pad here a
	// second time widens every auto-sized flex item and can force a final pill
	// onto a new row (fixture-56 d01-flow). Margins stay out for the same
	// reason: flexDistributeWidths and placement add them separately, so
	// folding them into the base shrinks every margined item's siblings.
	intr := e.measureFlexItemMaxContent(node, style)
	if intr <= 0 {
		intr = pad
	}

	// An explicit intrinsic width (max-content or min-content) sizes to
	// content and may overflow the container; only width:auto shrink-wraps
	// with the fit-content clamp against the available main size. Clamping
	// max-content here pins scrolling tracks such as a marquee to the
	// viewport lane and breaks their -50% loop point.
	if intr > capW && !isIntrinsicWidth(style.Width) {
		intr = capW
	}

	if !e.testCfg.flexRowMemoBypass() && e.err == nil {
		m := e.ensureFlexBaseH()
		m[flexRowBaseKey(node, style, mainSize)] = intr

		flexRowBaseMisses.Add(1)
	}

	return intr
}

// flexMinMainSize is the content-based minimum main size on the row axis.
// Shrink, clamp, and wrap-fit trials ask for the same floor for every item,
// and each noEmit ancestor measure re-runs the owning container, so the memo
// keeps one content measure per item per run. Entries share the per-run
// column auto-minimum map under the row domain (see flexRowDomainXor).
func (e *engine) flexFastMinMainSize(cstate *ResolvedStyle, mainSize float64) (float64, bool) {
	if cstate.geometry().MinWidthSet {
		return e.flexSpecifiedMinWidth(cstate, mainSize), true
	}

	if !flexAutoMinSizeIsZero(cstate.Overflow) {
		return 0, false
	}

	return e.flexSpecifiedMinWidth(cstate, mainSize), true
}

func (e *engine) flexMinMainSize(item flexMeas, mainSize float64) float64 {
	cstate := e.stylePtr(item.n)
	if floor, ok := e.flexFastMinMainSize(cstate, mainSize); ok {
		return floor
	}

	if e.flexMinBypass || e.testCfg.flexRowMemoBypass() {
		return e.flexMinMainSizeUncached(item, mainSize)
	}

	key := flexMinKey{
		node: item.n, style: cstate,
		baseBits: math.Float64bits(item.baseW) ^ flexRowDomainXor,
		mainBits: math.Float64bits(mainSize) ^ flexRowDomainXor,
	}
	if floor, ok := e.flexMinH[key]; ok {
		flexRowMinHits.Add(1)

		return floor
	}

	floor := e.flexMinMainSizeUncached(item, mainSize)

	if e.err == nil {
		m := e.ensureFlexMinH()
		m[key] = floor

		flexRowMinMisses.Add(1)
	}

	return floor
}

// flexMinMainSizeUncached computes the row-axis content-based minimum
// main size (Flexbox §4.5 lite / css-sizing-3): max(specified min-width,
// min(min-content suggestion, specified size suggestion when definite)).
func (e *engine) flexMinMainSizeUncached(item flexMeas, mainSize float64) float64 {
	cstate := e.stylePtr(item.n)
	floor := e.flexSpecifiedMinWidth(cstate, mainSize)
	if cstate.geometry().MinWidthSet {
		return floor
	}

	// Overflow non-visible → automatic min size is 0 (CSS Flexbox §4.5).
	if flexAutoMinSizeIsZero(cstate.Overflow) {
		return floor
	}
	// Automatic minimum (min-width:auto): min-content size suggestion. The
	// returned width already includes the item's horizontal chrome. Fixed-width
	// single-text items derive the same suggestion from the longest word, so
	// the full cell walk only runs for shapes the helper cannot prove.
	contentSug, simple := e.simpleFlexMinContentWidth(item.n, cstate)
	if !simple {
		contentSug, _ = e.measureFlexItemIntrinsic(item.n, cstate)
	}

	pad := e.scalePt(cstate.PaddingLeft) + e.scalePt(cstate.PaddingRight) +
		e.scalePt(cstate.borders().BorderLeft.Width) + e.scalePt(cstate.borders().BorderRight.Width)
	// Specified size suggestion when width/% is definite against mainSize.
	specSug := e.flexSpecifiedWidthSuggestion(cstate, mainSize, pad)

	autoMin := contentSug
	if specSug >= 0 && specSug < autoMin {
		autoMin = specSug
	}

	if autoMin > floor {
		floor = autoMin
	}

	return floor
}

func (e *engine) flexSpecifiedWidthSuggestion(style *ResolvedStyle, mainSize, pad float64) float64 {
	switch {
	case style.WidthPercent >= 0 && mainSize >= 0:
		return e.flexBoxSized(style, max(0, mainSize*style.WidthPercent/oneHundred+e.scalePt(style.geometry().WidthOffset)), pad)
	case style.Width >= 0:
		return e.flexBoxSized(style, e.scalePt(style.Width), pad)
	}

	return -1
}

// flexClampMainWidthsInto is the scratch-reusing clamp phase. frozen must
// have len(frozen) == len(items) or be nil to allocate per call; a reused
// slice is cleared on entry because regrow tracks newly frozen items.
func (e *engine) flexClampMainWidthsInto(
	items []flexMeas, widths []float64, contentW, mainSize, gap float64, frozen []bool,
) {
	var maxFrozen []bool

	var rentedFrozen []bool
	if frozen == nil {
		rentedFrozen = getFlexBools(len(items))
		maxFrozen = rentedFrozen
	} else {
		maxFrozen = frozen[:len(items)]
		clear(maxFrozen)
	}

	if rentedFrozen != nil {
		defer putFlexBools(rentedFrozen)
	}

	available := contentW - gap*float64(len(items)-1)

	for _, item := range items {
		available -= flexRowNormalMargins(e, item)
	}

	if available < 0 {
		available = 0
	}

	for idx, it := range items {
		cstate := e.stylePtr(it.n)

		floor := e.flexMinMainSize(it, mainSize)
		if widths[idx] < floor {
			widths[idx] = floor
		}

		if mx, ok := e.flexSpecifiedMaxWidth(cstate); ok && widths[idx] > mx {
			widths[idx] = mx
			maxFrozen[idx] = true
		}
	}

	sum := flexWidthSum(widths)

	e.redistributeClampedWidths(items, widths, available, mainSize, sum, maxFrozen)
}

// redistributeClampedWidths regrows or reshrinks the clamped line so
// percentage-driven floors and content mins that raised used sizes do not
// leave the line sum inconsistent when space remains. Split from
// flexClampMainWidthsInto so the clamp phase stays within the complexity
// budget; the redistribution order is unchanged.
func (e *engine) redistributeClampedWidths(
	items []flexMeas, widths []float64, available, mainSize, sum float64, maxFrozen []bool,
) {
	if sum < available-layoutEpsilon && available >= 0 && hasFrozenMax(maxFrozen) {
		e.regrowFlexWidths(items, widths, available, maxFrozen)

		return
	}

	// If mins pushed the sum over contentW, freeze at floors and re-shrink
	// remaining flexible items (css-sizing / flex redistribution lite).
	if sum <= available+layoutEpsilon || available < 0 {
		return
	}

	if flexShrinkFactorSum(items) < 1 {
		return
	}

	e.reshrinkFlexWidths(items, widths, available, mainSize, sum)
}

func flexShrinkFactorSum(items []flexMeas) float64 {
	sum := 0.0
	for _, item := range items {
		if item.shrink > 0 {
			sum += item.shrink
		}
	}

	return sum
}

func hasFrozenMax(maxFrozen []bool) bool {
	for _, frozen := range maxFrozen {
		if frozen {
			return true
		}
	}

	return false
}

func flexWidthSum(widths []float64) float64 {
	sum := 0.0
	for _, width := range widths {
		sum += width
	}

	return sum
}

// regrowFlexWidths gives the remaining positive space to items that were not
// frozen by max-width. A max clamp can turn an initial shrink pass into a
// second positive-free-space pass, as in the flex base size max-width case.
func (e *engine) regrowFlexWidths(items []flexMeas, widths []float64, contentW float64, maxFrozen []bool) {
	for range items {
		remaining := contentW - flexWidthSum(widths)
		if remaining <= layoutEpsilon {
			return
		}

		growSum := flexGrowSum(items, maxFrozen)

		if growSum <= layoutEpsilon {
			return
		}

		if !e.applyFlexRegrow(items, widths, remaining, growSum, maxFrozen) {
			return
		}
	}
}

func flexGrowSum(items []flexMeas, maxFrozen []bool) float64 {
	sum := 0.0
	for idx, item := range items {
		if maxFrozen[idx] {
			continue
		}

		if item.grow > 0 {
			sum += item.grow
		}
	}

	return sum
}

func (e *engine) applyFlexRegrow(
	items []flexMeas,
	widths []float64,
	remaining, growSum float64,
	maxFrozen []bool,
) bool {
	frozenAnother := false
	for idx, item := range items {
		if maxFrozen[idx] {
			continue
		}

		if item.grow <= 0 {
			continue
		}

		share := remaining * item.grow / growSum
		candidate := widths[idx] + share
		style := e.stylePtr(item.n)
		if maxSize, ok := e.flexSpecifiedMaxWidth(style); ok && candidate > maxSize {
			widths[idx] = maxSize
			maxFrozen[idx] = true
			frozenAnother = true

			continue
		}

		widths[idx] = candidate
	}

	return frozenAnother
}

// reshrinkFlexWidths iteratively cuts flexible items back toward contentW,
// freezing items at their min floors until the deficit is exhausted.
func (e *engine) reshrinkFlexWidths(items []flexMeas, widths []float64, contentW, mainSize, sum float64) {
	deficit := sum - contentW

	for deficit > layoutEpsilon {
		shrinkable := e.flexShrinkableRoom(items, widths, mainSize)
		if shrinkable <= layoutEpsilon {
			break
		}

		step := deficit
		if step > shrinkable {
			step = shrinkable
		}

		e.cutFlexWidths(items, widths, mainSize, step, shrinkable)

		sum = flexWidthSum(widths)

		if sum >= contentW-layoutEpsilon && sum <= contentW+layoutEpsilon {
			break
		}

		next := sum - contentW
		if next >= deficit-1e-9 {
			break
		}

		deficit = next
	}
}

func (e *engine) flexShrinkableRoom(items []flexMeas, widths []float64, mainSize float64) float64 {
	var roomSum float64

	for i, it := range items {
		floor := e.flexMinMainSize(it, mainSize)

		room := widths[i] - floor
		if room > layoutEpsilon && it.shrink > 0 {
			roomSum += room
		}
	}

	return roomSum
}

func (e *engine) cutFlexWidths(items []flexMeas, widths []float64, mainSize, step, shrinkable float64) {
	for idx, it := range items {
		floor := e.flexMinMainSize(it, mainSize)

		room := widths[idx] - floor
		if room <= layoutEpsilon || it.shrink <= 0 {
			continue
		}

		cut := step * (room / shrinkable)

		widths[idx] -= cut
		if widths[idx] < floor {
			widths[idx] = floor
		}
	}
}

func (e *engine) placeFlexLineMeasured(
	parent *box, style *ResolvedStyle, items []flexMeas,
	contentW, contentX, topY, curY, gap, lineCross float64,
	crossReverse, mainReverse bool,
) float64 {
	// Pooled line scratch: widths and clamp state rent here and return on
	// exit instead of allocating per line on the emit pass.
	widths := rentFloats(len(items))
	defer returnFloats(widths)
	frozen := getFlexBools(len(items))
	defer putFlexBools(frozen)
	e.flexLineWidthsInto(items, contentW, gap, widths, frozen)
	gaps := gap * float64(len(items)-1)
	if gaps < 0 {
		gaps = 0
	}

	sumW := 0.0
	for idx, w := range widths {
		sumW += w + flexRowNormalMargins(e, items[idx])
	}

	justify := flexMainJustify(style)
	startX, justifyGap := justifyRowStart(justify, contentX, contentW, sumW, gaps, gap, len(items))
	if mainReverse && flexStartJustify(justify) {
		startX = contentX + contentW - sumW
	}
	if flexRowAutoMarginCount(items, e) > 0 {
		startX = contentX
		justifyGap = gap
	}

	targetCross := lineCross
	if targetCross < 0 {
		if cross, ok := e.simpleFlexRowContentCross(parent, style, contentW); ok {
			targetCross = cross
		} else if e.flexRowNeedsPreMeasureCross(style, items) {
			targetCross = e.measureFlexCrossMax(items, widths, startX, topY, curY, justifyGap)
		} else {
			targetCross = 0
		}
	}

	built, rowH := e.buildRowItems(
		parent,
		style,
		items,
		widths,
		contentW,
		topY,
		curY,
		startX,
		justifyGap,
		targetCross,
	)

	alignH := rowH
	if lineCross > alignH {
		alignH = lineCross
	}

	if targetCross > alignH {
		alignH = targetCross
	}

	e.alignRowItems(style, built, topY, curY, alignH, crossReverse)
	putFlexPlacedItems(built)

	if lineCross > rowH {
		return curY + lineCross
	}

	if targetCross > rowH {
		return curY + targetCross
	}

	return curY + rowH
}

// flexRowNeedsPreMeasureCross reports whether any item on the row needs the
// line cross size known before buildRowItems (for cross-axis auto margins or
// stretch sizing). When false, buildRowItems computes rowH in a single pass.
func (e *engine) flexRowNeedsPreMeasureCross(style *ResolvedStyle, items []flexMeas) bool {
	if len(items) <= 1 {
		return false
	}

	for _, item := range items {
		cstate := e.flexMeasStyle(item)
		if cstate == nil {
			continue
		}

		if cstate.geometry().MarginTopAuto || flexItemCrossStretchNode(item.n, style, cstate) {
			return true
		}
	}

	return false
}

// flexLineWidthsInto resolves used main sizes into the caller's widths
// scratch (len(widths) == len(items)) so wrap trials do not allocate per
// item. frozen is clamp scratch (len(frozen) == len(items)) or nil to
// allocate per call.
func (e *engine) flexLineWidthsInto(items []flexMeas, contentW, gap float64, widths []float64, frozen []bool) {
	for i, it := range items {
		widths[i] = it.baseW
	}

	e.flexDistributeWidths(items, widths, contentW, gap)
	e.flexClampMainWidthsInto(items, widths, contentW, contentW, gap, frozen)
}

func (e *engine) flexDistributeWidths(items []flexMeas, widths []float64, contentW, gap float64) {
	var fixed, growSum, shrinkSum float64

	for _, it := range items {
		fixed += it.baseW + flexRowNormalMargins(e, it)
		growSum += it.grow
		shrinkSum += it.shrink * it.baseW
	}

	gaps := gap * float64(len(items)-1)
	if gaps < 0 {
		gaps = 0
	}

	free := contentW - fixed - gaps
	if free <= 0 || growSum <= 0 {
		if free < 0 && shrinkSum > 0 {
			e.flexShrinkWidths(items, widths, -free, shrinkSum, contentW)
		}

		return
	}

	distributionSum := growSum
	if distributionSum < 1 {
		distributionSum = 1
	}

	for i, it := range items {
		if it.grow > 0 {
			widths[i] += free * (it.grow / distributionSum)
		}
	}
}

func (e *engine) flexShrinkWidths(items []flexMeas, widths []float64, deficit, shrinkSum, contentW float64) {
	factorSum := 0.0
	for _, item := range items {
		if item.shrink > 0 {
			factorSum += item.shrink
		}
	}
	if factorSum < 1 {
		deficit *= factorSum
	}

	for idx, item := range items {
		if item.shrink <= 0 || item.baseW <= 0 {
			continue
		}

		share := (item.shrink * item.baseW) / shrinkSum
		widths[idx] -= deficit * share
		floor := e.flexMinMainSize(item, contentW)

		if widths[idx] < floor {
			widths[idx] = floor
		}
	}
}

// flexMainJustify picks the main-axis packing keyword for a flex container.
// Only justify-content applies here. Non-stretch justify-self on the container
// itself shrinks and aligns the flex box in layoutBlockChild (CSS Align), it
// does not remap to justify-content.
func flexMainJustify(style *ResolvedStyle) string {
	jc := style.flex().JustifyContent
	if jc == "" {
		return fxFlexStart
	}

	return jc
}

// isFlexItemNode reports a direct element child of a flex container. A flex
// item establishes an independent formatting context (CSS Flexbox L1 §4), so
// its auto height encloses floating descendants even when its own style does
// not establish a BFC.
func (e *engine) isFlexItemNode(node *html.Node) bool {
	if node == nil || node.Parent == nil || node.Type != html.ElementNode {
		return false
	}

	parentStyle := e.stylePtr(e.boxParent(node))
	if parentStyle == nil {
		return false
	}

	return parentStyle.Display == displayFlex || parentStyle.Display == displayInlineFlex
}

func flexStartJustify(justify string) bool {
	return justify == "" || justify == flexStartKeyword || justify == fxStart
}

// justifyRowStart resolves the main-axis start offset and gap for a row line
// from justify-content, returning (startX, justifyGap).
func justifyRowStart(justify string, contentX, contentW, sumW, gaps, gap float64, count int) (float64, float64) {
	switch justify {
	case fxFlexEnd, fxEnd:
		return contentX + contentW - sumW - gaps, gap
	case fxCenter:
		return contentX + (contentW-sumW-gaps)/2, gap
	case fxBetween, fxAround, fxEvenly:
		return justifyDistributed(justify, contentX, contentW, sumW, gaps, gap, count)
	}

	return contentX, gap
}

// justifyDistributed resolves the start offset and the between-item gap for
// the distributed justify-content keywords. The free space is what remains
// after the items and the fixed gaps, and the gap property stays as the
// minimum between-item spacing: the distributed space is added on top of it
// (CSS Flexbox L1 §8.2, CSS Box Alignment L3 §5.2).
func justifyDistributed(justify string, contentX, contentW, sumW, gaps, gap float64, count int) (float64, float64) {
	rem := contentW - sumW - gaps
	if rem < 0 {
		rem = 0
	}

	switch justify {
	case fxBetween:
		if count > 1 && rem > 0 {
			return contentX, gap + rem/float64(count-1)
		}

		return contentX, gap
	case fxAround:
		unit := rem / float64(two*count)

		return contentX + unit, gap + two*unit
	case fxEvenly:
		unit := rem / float64(count+1)

		return contentX + unit, gap + unit
	}

	return contentX, gap
}

// measureFlexCrossMax measures the tallest item to get the cross size for a
// line when the container cross size is indefinite (noEmit measure pass).
func (e *engine) measureFlexCrossMax(
	items []flexMeas, widths []float64, startX, topY, curY, justifyGap float64,
) float64 {
	was := e.noEmit
	e.noEmit = true
	mark := e.markStyles()
	bmark := e.markBoxes()
	maxH := 0.0
	maxX := startX

	for idx, it := range items {
		// Measure at the flexed width, as the placement pass does; the item's own
		// width would give a stale height for content that scales with width.
		itemStyle := e.flexMeasStyle(it)
		cb := e.buildFlexRowItem(it.n, itemStyle, false, 0, widths[idx], maxX, topY+curY)
		if cb != nil {
			itemH := cb.height + e.scalePt(itemStyle.MarginTop) + e.scalePt(itemStyle.MarginBottom)
			if itemH > maxH {
				maxH = itemH
			}
		}

		maxX += widths[idx]
		if idx < len(items)-1 {
			maxX += justifyGap
		}
	}

	e.resetBoxes(bmark)
	e.resetStyles(mark)
	e.noEmit = was

	return maxH
}

// forceFlexItemCrossSize derives a style override with a forced border-box
// cross size. The canonical resolved style stays immutable while build uses
// the flex-computed grow/shrink size. The override is mutated in place so a
// caller copies the item style once and applies both axes without a second
// record copy.
func (e *engine) forceFlexItemCrossSize(style *ResolvedStyle, forceH float64) {
	if e.scale <= 0 {
		return
	}

	// Flex stretch assigns a used border-box size even when the item's content
	// is taller than that size. The ordinary block resolver deliberately keeps
	// overflowing content from shrinking an explicit height, so carry the
	// flex assignment through as a matching max-height override. This keeps the
	// flex-specific constraint local and lets the content paint/overflow while
	// the item box retains its assigned cross size.
	if style.geometry().BoxSizing == borderBox {
		style.Height = forceH / e.scale
		style.editGeometry().MaxHeight = forceH / e.scale
	} else {
		inner := forceH - e.scalePt(style.PaddingTop) - e.scalePt(style.PaddingBottom) -
			e.scalePt(style.borders().BorderTop.Width) - e.scalePt(style.borders().BorderBottom.Width)
		if inner < 0 {
			inner = 0
		}

		style.Height = inner / e.scale
		style.editGeometry().MaxHeight = inner / e.scale
	}

	style.HeightPercent = -1
	style.editGeometry().MaxHeightPercent = -1
}

// forceFlexItemMainSize preserves the used row-axis size selected by flexbox
// through the child build. Without the override, a percentage-sized item is
// resolved a second time against its already-assigned flex width (46% of 46%
// in fixture-56's gauge row).
func (e *engine) forceFlexItemMainSize(style *ResolvedStyle, forceW float64) {
	e.forceFlexItemWidth(style, forceW, true)
}

// forceFlexItemCrossWidth preserves a column flex item's used cross size
// through the child build without changing its main-axis flex basis.
func (e *engine) forceFlexItemCrossWidth(style *ResolvedStyle, forceW float64) {
	e.forceFlexItemWidth(style, forceW, false)
}

func (e *engine) forceFlexItemWidth(style *ResolvedStyle, forceW float64, clearFlexBasis bool) {
	if e.scale <= 0 {
		return
	}

	if style.geometry().BoxSizing == borderBox {
		style.Width = forceW / e.scale
	} else {
		inner := forceW - e.scalePt(style.PaddingLeft) - e.scalePt(style.PaddingRight) -
			e.scalePt(style.borders().BorderLeft.Width) - e.scalePt(style.borders().BorderRight.Width)
		if inner < 0 {
			inner = 0
		}

		style.Width = inner / e.scale
	}

	clearResolvedWidthPercents(style)
	if clearFlexBasis {
		style.editFlex().FlexBasis = -1
		style.editFlex().FlexBasisPercent = -1
	}
}

func (e *engine) buildFlexRowItem(
	node *html.Node, style *ResolvedStyle, forceStretch bool,
	targetCross, availW, posX, posY float64,
) *box {
	override := e.flexRowStyleOverride(style, e.flexBaseStyleStable(node, style),
		forceStretch, targetCross, availW)

	return e.buildWithStyle(node, override, availW, posX, posY)
}

func (e *engine) buildRowItems(
	parent *box, style *ResolvedStyle, items []flexMeas, widths []float64,
	contentW, topY, curY, startX, justifyGap, targetCross float64,
) ([]flexPlacedItem, float64) {
	// Built-item scratch is rented here; ownership transfers to the caller,
	// which returns it after cross-axis alignment.
	built := getFlexPlacedItems(len(items))
	if parent != nil && parent.children == nil && len(items) > 0 {
		parent.children = e.allocChildSlice(len(items))
	}
	rowH := 0.0
	leftX := startX
	autoMainMargins := flexRowAutoMarginCount(items, e)
	autoMainUnit := 0.0
	if autoMainMargins > 0 {
		fixedMargins := 0.0
		for _, item := range items {
			fixedMargins += flexRowNormalMargins(e, item)
		}
		free := contentW - flexWidthSum(widths) - fixedMargins - justifyGap*float64(len(items)-1)
		if free > 0 {
			autoMainUnit = free / float64(autoMainMargins)
		}
	}

	poll := newCtxPoll(e.ctx)
	for idx, item := range items {
		if poll.poll() {
			e.err = poll.err
			putFlexPlacedItems(built)

			return nil, rowH
		}

		cstate := e.flexMeasStyle(item)
		if cstate.geometry().MarginLeftAuto {
			leftX += autoMainUnit
		} else {
			leftX += e.scalePt(cstate.MarginLeft)
		}

		itemY := topY + curY
		if cstate.geometry().MarginTopAuto {
			itemY += flexRowCrossAutoMarginUnit(e, cstate, targetCross)
		} else {
			itemY += e.scalePt(cstate.MarginTop)
		}

		// A stretched item's used cross size is the line's cross size and
		// becomes definite for its contents (CSS Flexbox 9.4 step 5), so a
		// nested flex container re-resolves its children's percentages against
		// it. Intrinsic containers are not exempt: the measured hypothetical
		// cross size is already the line's cross size for a single-line row.
		forceStretch := flexItemCrossStretchNode(item.n, style, cstate) && targetCross > 0
		stretchCross := targetCross
		if forceStretch {
			stretchCross -= e.scalePt(cstate.MarginTop) + e.scalePt(cstate.MarginBottom)
			if stretchCross < 0 {
				stretchCross = 0
			}
		}
		cblock := e.buildFlexRowItem(item.n, cstate, forceStretch, stretchCross, widths[idx], leftX, itemY)

		if cblock == nil {
			built = append(built, flexPlacedItem{n: item.n, style: cstate})

			leftX += widths[idx]
			if cstate.geometry().MarginRightAuto {
				leftX += autoMainUnit
			} else {
				leftX += e.scalePt(cstate.MarginRight)
			}
			if idx < len(items)-1 {
				leftX += justifyGap
			}

			continue
		}

		dx := leftX - cblock.x
		dy := itemY - cblock.y
		e.shiftBoxOps(cblock, dx, dy)
		cblock.x += dx
		cblock.y += dy

		itemH := cblock.height + e.scalePt(cstate.MarginTop) + e.scalePt(cstate.MarginBottom)
		if itemH > rowH {
			rowH = itemH
		}

		built = append(built, flexPlacedItem{box: cblock, h: cblock.height, n: item.n, style: cstate})

		if parent != nil {
			parent.children = append(parent.children, cblock)
		}

		leftX += widths[idx]
		if cstate.geometry().MarginRightAuto {
			leftX += autoMainUnit
		} else {
			leftX += e.scalePt(cstate.MarginRight)
		}
		if idx < len(items)-1 {
			leftX += justifyGap
		}
	}

	return built, rowH
}

// alignRowItems applies align-items/align-self offsets on the cross axis
// within a line (stretch sizing happened during build).
func (e *engine) alignRowItems(
	style *ResolvedStyle,
	built []flexPlacedItem,
	topY, cyOffset, alignH float64,
	crossReverse bool,
) {
	maxBaselineOffset, hasBaseline := e.rowBaselineOffset(style, built)

	for _, page := range built {
		if page.box == nil {
			continue
		}

		pageStyle := e.flexPlacedStyle(page)
		if pageStyle.geometry().MarginTopAuto || pageStyle.geometry().MarginBottomAuto {
			continue
		}

		align := style.flex().AlignItems
		if pageStyle.flex().AlignSelf != "" && pageStyle.flex().AlignSelf != fxAuto {
			align = pageStyle.flex().AlignSelf
		}

		deltaY := rowItemAlignDelta(align, crossReverse, page.box, hasBaseline,
			alignParams{topY: topY, cyOffset: cyOffset, alignH: alignH, maxBaselineOffset: maxBaselineOffset})
		if deltaY != 0 {
			e.shiftBoxOps(page.box, 0, deltaY)
			page.box.y += deltaY
		}
	}
}

// alignParams carries the line geometry one cross-axis alignment needs.
type alignParams struct {
	topY              float64
	cyOffset          float64
	alignH            float64
	maxBaselineOffset float64
}

// rowItemAlignDelta returns the cross-axis shift for one placed item under
// align, honoring cross-reverse and the line's baseline offset.
func rowItemAlignDelta(align string, crossReverse bool, pageBox *box, hasBaseline bool, params alignParams) float64 {
	bottom := params.topY + params.cyOffset + params.alignH

	switch align {
	case fxFlexEnd, fxEnd:
		if !crossReverse {
			return bottom - (pageBox.y + pageBox.height)
		}
	case fxFlexStart, fxStart:
		if crossReverse {
			return bottom - (pageBox.y + pageBox.height)
		}
	case fxCenter:
		return params.topY + params.cyOffset + (params.alignH-pageBox.height)/2 - pageBox.y
	case baselineName:
		if hasBaseline {
			return params.topY + params.cyOffset + params.maxBaselineOffset -
				baselineOffset(pageBox) - pageBox.y
		}
	default:
		if crossReverse {
			return bottom - (pageBox.y + pageBox.height)
		}
	}

	return 0
}

// baselineOffset returns the item baseline's distance from its top edge.
func baselineOffset(pageBox *box) float64 {
	if pageBox.style != nil && pageBox.style.inlineText().BaselineSource == baselineSourceLast &&
		pageBox.lastBaseline > pageBox.y {
		return pageBox.lastBaseline - pageBox.y
	}

	if pageBox.firstBaseline > pageBox.y {
		return pageBox.firstBaseline - pageBox.y
	}

	return pageBox.height
}

// rowBaselineOffset returns the deepest baseline offset on the line and
// whether any item aligns on the baseline.
func (e *engine) rowBaselineOffset(style *ResolvedStyle, built []flexPlacedItem) (float64, bool) {
	maxOffset := 0.0
	found := false

	for _, page := range built {
		if page.box == nil || !e.itemAlignsBaseline(style, page) {
			continue
		}

		found = true

		offset := baselineOffset(page.box)
		if margin := e.scalePt(e.stylePtr(page.n).MarginTop); margin+offset > maxOffset {
			maxOffset = margin + offset
		}
	}

	return maxOffset, found
}

// itemAlignsBaseline reports whether one placed item takes the baseline cross
// alignment, from the container or from its own align-self.
func (e *engine) itemAlignsBaseline(style *ResolvedStyle, page flexPlacedItem) bool {
	align := style.flex().AlignItems
	if pageStyle := e.flexPlacedStyle(page); pageStyle.flex().AlignSelf != "" && pageStyle.flex().AlignSelf != fxAuto {
		align = pageStyle.flex().AlignSelf
	}

	return align == baselineName
}

func flexRowAutoMarginCount(items []flexMeas, e *engine) int {
	count := 0
	for _, item := range items {
		style := e.flexMeasStyle(item)
		if style.geometry().MarginLeftAuto {
			count++
		}
		if style.geometry().MarginRightAuto {
			count++
		}
	}

	return count
}

func flexRowCrossAutoMarginUnit(eng *engine, style *ResolvedStyle, targetCross float64) float64 {
	if targetCross < 0 {
		return 0
	}

	count := 0
	if style.geometry().MarginTopAuto {
		count++
	}
	if style.geometry().MarginBottomAuto {
		count++
	}
	if count == 0 {
		return 0
	}

	height := targetCross
	switch {
	case style.Height >= 0:
		height = eng.scalePt(style.Height)
	case style.HeightPercent >= 0:
		height = targetCross * style.HeightPercent / oneHundred
	}

	fixed := 0.0
	if !style.geometry().MarginTopAuto {
		fixed += eng.scalePt(style.MarginTop)
	}
	if !style.geometry().MarginBottomAuto {
		fixed += eng.scalePt(style.MarginBottom)
	}
	free := targetCross - height - fixed
	if free <= 0 {
		return 0
	}

	return free / float64(count)
}

// flexItemCrossStretch reports whether a flex item should stretch on the cross
// axis (align-items/self stretch, and no definite cross size).
func flexItemCrossStretch(cstate, cstate2 *ResolvedStyle) bool {
	align := cstate.flex().AlignItems
	if align == "" {
		align = fxStretch
	}

	if cstate2.flex().AlignSelf != "" && cstate2.flex().AlignSelf != fxAuto {
		align = cstate2.flex().AlignSelf
	}

	switch align {
	case fxFlexStart, fxStart, fxFlexEnd, fxEnd, fxCenter, baselineName:
		return false
	}
	// Definite height/% means the used cross size is already specified.
	if cstate2.Height >= 0 || cstate2.HeightPercent >= 0 {
		return false
	}

	return true
}

func flexItemCrossStretchNode(node *html.Node, cstate, cstate2 *ResolvedStyle) bool {
	if node != nil {
		switch node.Name {
		case cssTagImg:
			if node.Attribute("width") == "1" && node.Attribute("height") == "1" {
				return false
			}
		case "video", "canvas":
			return false
		}
	}

	return flexItemCrossStretch(cstate, cstate2)
}

// flexBaseKey identifies one column flex base-height measurement. widthBits
// and mainBits are math.Float64bits of the containing content width and the
// container content height (-1 when indefinite); style pins the resolved
// style identity so a measurement under a style override never stands in for
// the base-cascade one.
type flexBaseKey struct {
	node      *html.Node
	style     *ResolvedStyle
	widthBits uint64
	mainBits  uint64
}

// flexItemBaseHeight resolves the flex base size on the column main axis.
// mainSize is the flex container content-box height from resolveContentHeight.
// (−1 when height is auto / indefinite). Percentage flex-basis against an
// indefinite main size is treated as auto (content-based) — CSS Flexbox L1
// §9.2 cyclic %-sizing subset; do not resolve % as 0 silently.
//
// Hypothetical measurements are memoized per node and containing size for the
// Layout run. Grow, shrink, and min/max clamping still run on the cached base
// heights, so distribution is unchanged; only the repeated subtree builds
// disappear.
func (e *engine) flexItemBaseHeight(node *html.Node, style *ResolvedStyle, contentW, mainSize float64) float64 {
	padV := e.scalePt(style.PaddingTop) + e.scalePt(style.PaddingBottom) +
		e.scalePt(style.borders().BorderTop.Width) + e.scalePt(style.borders().BorderBottom.Width)

	if h, ok := e.flexSpecifiedBaseHeight(style, mainSize, padV); ok {
		return h
	}

	key := flexBaseKey{
		node: node, style: style,
		widthBits: math.Float64bits(contentW), mainBits: math.Float64bits(mainSize),
	}
	if height, ok := e.flexBaseH[key]; ok {
		return height
	}

	// Simple invoice rows can derive their one-line height from the cell line
	// metrics, so the subtree measure below never runs for them. Any shape the
	// helper cannot prove falls through to the unchanged noEmit build.
	if height, ok := e.simpleFlexBaseHeight(key, node, style, contentW); ok {
		return height
	}

	bmark := e.markBoxes()
	smark := e.markStyles()
	was := e.noEmit
	e.noEmit = true
	measured := e.build(node, contentW, 0, 0)
	e.noEmit = was
	height := 0.0
	if measured != nil {
		height = measured.height
	}
	e.resetBoxes(bmark)
	e.resetStyles(smark)

	if height <= 0 {
		height = padV
	}

	if e.err == nil {
		m := e.ensureFlexBaseH()
		m[key] = height
	}

	return height
}

func (e *engine) flexSpecifiedBaseHeight(style *ResolvedStyle, mainSize, padV float64) (float64, bool) {
	switch {
	case style.flex().FlexBasisPercent >= 0 && mainSize >= 0:
		return e.flexBoxSized(style, mainSize*style.flex().FlexBasisPercent/oneHundred, padV), true
	case style.flex().FlexBasis >= 0:
		return e.flexBoxSized(style, e.scalePt(style.flex().FlexBasis), padV), true
	case style.HeightPercent >= 0 && mainSize >= 0:
		return e.flexBoxSized(style, mainSize*style.HeightPercent/oneHundred, padV), true
	case style.Height >= 0:
		return e.flexBoxSized(style, e.scalePt(style.Height), padV), true
	}

	return 0, false
}

// flexMinCrossMainSize is the column-axis content-based min-height floor
// (Flexbox §4.5 lite). mainSize is the definite flex container content height.
//
// The content-based floor is memoized per item and containing sizes for the
// Layout run. Shrink and clamp query the same floor for every item, and every
// noEmit ancestor measure re-runs the container that owns them, so without
// the memo a blotter-thick column (one flex item per row) re-flows each row
// subtree once per query instead of once per run.
func (e *engine) flexMinCrossMainSize(node *html.Node, baseH, mainSize float64) float64 {
	cstate := e.stylePtr(node)
	if cstate.geometry().MinHeightSet {
		if cstate.geometry().MinHeightPercent >= 0 && mainSize >= 0 {
			return mainSize * cstate.geometry().MinHeightPercent / oneHundred
		}

		return e.scalePt(cstate.geometry().MinHeight)
	}

	if e.flexMinBypass {
		return e.flexMinCrossMainSizeUncached(node, baseH, mainSize)
	}

	key := flexMinKey{
		node: node, style: cstate,
		baseBits: math.Float64bits(baseH), mainBits: math.Float64bits(mainSize),
	}
	if floor, ok := e.flexMinH[key]; ok {
		return floor
	}

	floor := e.flexMinCrossMainSizeUncached(node, baseH, mainSize)

	if e.err == nil {
		m := e.ensureFlexMinH()
		m[key] = floor
	}

	return floor
}

// flexMinKey identifies one column flex auto-minimum measurement. baseBits
// and mainBits are math.Float64bits of the item base height and the container
// content height (-1 when indefinite); style pins the resolved style identity
// so a measurement under a style override never stands in for the
// base-cascade one.
type flexMinKey struct {
	node     *html.Node
	style    *ResolvedStyle
	baseBits uint64
	mainBits uint64
}

// minIntrinsicFlexContentHeight measures a flex item's content-based
// min-height suggestion, folding any CSS Sizing 4 min-intrinsic-sizing
// compressed box (root or descendant) down to its empty-box vertical chrome.
func (e *engine) minIntrinsicFlexContentHeight(node *html.Node, style *ResolvedStyle) float64 {
	normal := e.layoutCell(node, style, indefiniteContentCap)
	if minIntrinsicZeroesHeight(style) {
		h := e.compressedMinIntrinsicHeight(style)
		if h < normal {
			return h
		}
		return normal
	}

	savings := e.minIntrinsicDescendantHeightSavings(node)
	if savings <= 0 {
		return normal
	}

	reduced := normal - savings
	padV := e.scalePt(style.PaddingTop) + e.scalePt(style.PaddingBottom) +
		e.scalePt(style.borders().BorderTop.Width) + e.scalePt(style.borders().BorderBottom.Width)
	if reduced < padV {
		reduced = padV
	}

	return reduced
}

func (e *engine) compressedMinIntrinsicHeight(style *ResolvedStyle) float64 {
	chrome := e.scalePt(style.PaddingTop) + e.scalePt(style.PaddingBottom) +
		e.scalePt(style.borders().BorderTop.Width) + e.scalePt(style.borders().BorderBottom.Width)
	h := chrome
	if style.Height >= 0 {
		h = e.flexBoxSized(style, e.scalePt(style.Height), chrome)
	}
	if style.geometry().MinHeightPercent < 0 && style.geometry().MinHeight > 0 {
		if floor := e.flexBoxSized(style, e.scalePt(style.geometry().MinHeight), chrome); h < floor {
			h = floor
		}
	}
	if style.geometry().MaxHeight >= 0 {
		if limit := e.flexBoxSized(style, e.scalePt(style.geometry().MaxHeight), chrome); h > limit {
			h = limit
		}
	}
	return h
}

func (e *engine) minIntrinsicDescendantHeightSavings(node *html.Node) float64 {
	if node == nil {
		return 0
	}

	total := 0.0
	for _, child := range e.boxChildren(node) {
		if child.Type != html.ElementNode {
			continue
		}
		cs := e.stylePtr(child)
		if cs == nil || cs.Display == cssDisplayNone {
			continue
		}
		if minIntrinsicZeroesHeight(cs) {
			norm := e.layoutCell(child, cs, indefiniteContentCap)
			chrome := e.scalePt(cs.PaddingTop) + e.scalePt(cs.PaddingBottom) +
				e.scalePt(cs.borders().BorderTop.Width) + e.scalePt(cs.borders().BorderBottom.Width)
			if cs.Height >= 0 {
				norm = e.flexBoxSized(cs, e.scalePt(cs.Height), chrome)
			}
			if cs.geometry().MaxHeight >= 0 {
				if limit := e.flexBoxSized(cs, e.scalePt(cs.geometry().MaxHeight), chrome); norm > limit {
					norm = limit
				}
			}
			comp := e.compressedMinIntrinsicHeight(cs)
			if norm > comp {
				total += norm - comp
			}
			continue
		}
		total += e.minIntrinsicDescendantHeightSavings(child)
	}

	return total
}

// flexMinCrossMainSizeUncached computes the column-axis content-based
// min-height floor (Flexbox §4.5 lite). mainSize is the definite flex
// container content height.
func (e *engine) flexMinCrossMainSizeUncached(node *html.Node, baseH, mainSize float64) float64 {
	cstate := e.stylePtr(node)
	floor := 0.0

	if cstate.geometry().MinHeightPercent >= 0 && mainSize >= 0 {
		floor = mainSize * cstate.geometry().MinHeightPercent / oneHundred
	} else if cstate.geometry().MinHeight > 0 {
		floor = e.scalePt(cstate.geometry().MinHeight)
	}

	if flexAutoMinSizeIsZero(cstate.Overflow) {
		return floor
	}

	padV := e.scalePt(cstate.PaddingTop) + e.scalePt(cstate.PaddingBottom) +
		e.scalePt(cstate.borders().BorderTop.Width) + e.scalePt(cstate.borders().BorderBottom.Width)

	specSug := e.flexSpecifiedHeightSuggestion(cstate, baseH, mainSize, padV)
	if specSug >= 0 && specSug <= floor {
		return floor
	}
	// layoutCell flows the item's children while the container height is the
	// active percentage basis. Measure without emitting, or prependChrome
	// defers the child's background/border into e.deferredChrome and the ops
	// truncation below cannot drop it: finalizeChrome splices the stale entry
	// back at its old index (case-05 painted its percentage child a second
	// time at the container origin). Same contract as measureCellHeight.
	bmark := e.markBoxes()
	smark := e.markStyles()
	was := e.noEmit
	e.noEmit = true
	start := len(e.ops)
	contentSug := e.minIntrinsicFlexContentHeight(node, cstate)
	e.ops = e.ops[:start]
	e.noEmit = was
	e.resetBoxes(bmark)
	e.resetStyles(smark)

	if contentSug < padV {
		contentSug = padV + e.scalePt(cstate.FontSize)*textLineHeightFactor
	}

	autoMin := contentSug
	if specSug >= 0 && specSug < autoMin {
		autoMin = specSug
	}

	if autoMin > floor {
		floor = autoMin
	}

	return floor
}

// flexAutoMinSizeIsZero separates flex sizing from sticky scrollport
// detection. overflow: clip clips paint but does not create a scroll
// container, so it keeps the content-based automatic minimum.
func flexAutoMinSizeIsZero(overflow string) bool {
	switch overflow {
	case overflowAuto, timelineKindScroll, overflowHidden:
		return true
	default:
		return false
	}
}

func (e *engine) flexSpecifiedHeightSuggestion(style *ResolvedStyle, baseH, mainSize, padV float64) float64 {
	switch {
	case style.HeightPercent >= 0 && mainSize >= 0:
		return e.flexBoxSized(style, mainSize*style.HeightPercent/oneHundred, padV)
	case style.Height >= 0:
		return e.flexBoxSized(style, e.scalePt(style.Height), padV)
	case baseH > 0:
		return baseH
	}

	return -1
}

func (e *engine) flowFlexColumn(
	parent *box, kids []*html.Node, style *ResolvedStyle,
	contentW, contentX, topY, curY, gap, crossGap float64,
) float64 {
	contentH := resolveFlexColumnContentHeight(style, e)
	if e.canDirectFlowFlexColumn(kids, style, contentH) {
		return e.flowFlexColumnDirect(parent, kids, style, contentW, contentX, topY, curY, gap)
	}
	items := e.flexColumnItems(kids, contentW, contentH)
	defer putFlexColMeas(items)

	if len(items) == 0 {
		return curY
	}
	if style.flex().FlexWrap == fxWrap || style.flex().FlexWrap == fxWrapRev {
		return e.flowFlexColumnWrapped(parent, style, items, contentW, contentX, topY, curY, gap, crossGap, contentH)
	}

	if style.flex().FlexDirection == fxColRev {
		slices.Reverse(items)
	}

	heights := rentFloats(len(items))
	defer returnFloats(heights)
	e.flexColumnHeightsInto(items, contentH, gap, heights)

	gaps := gap * float64(len(items)-1)
	if gaps < 0 {
		gaps = 0
	}

	sumH := 0.0
	for idx, h := range heights {
		sumH += h + flexColumnMainMargins(e, items[idx])
	}

	startY, justifyGap := justifyColumnStart(
		flexMainJustify(style), contentH, curY, sumH+gaps, sumH, gaps, gap, len(items),
	)
	if style.flex().FlexDirection == fxColRev && flexStartJustify(flexMainJustify(style)) &&
		contentH >= 0 && !flexColumnHasAutoMargins(items, e) {
		startY = curY + contentH - sumH - gaps
	}

	var endY float64
	if e.noEmit {
		endY = e.columnItemsEndY(items, heights, curY, startY, justifyGap, contentH)
	} else {
		endY = e.buildColumnItems(
			parent, style, items, heights, contentW, contentX, topY, curY, startY, justifyGap, contentH,
		)
	}

	if contentH >= 0 && endY < curY+contentH {
		return curY + contentH
	}

	return endY
}

// applyRelativeOffset shifts a position:relative box and its ops by top/left
// (right/bottom when the corresponding auto flags are set). position:sticky
// boxes are tagged by tagSticky (see sticky.go) and get their StickyID
// reapplied during chrome repaint.
func (e *engine) applyRelativeOffset(boxNode *box, cbW float64) {
	if boxNode == nil || boxNode.style.Position != "relative" {
		return
	}

	// Percentages resolve against the parent content box; a vertical one
	// needs a definite parent height and is auto otherwise.
	cbH := e.containingBlockHeight()
	sty := e.styleWithResolvedInsets(boxNode.style, cbW, cbH, cbH >= 0)
	deltaX, deltaY := 0.0, 0.0

	if !sty.positioning().LeftAuto {
		deltaX = e.scalePt(sty.positioning().Left)
	} else if !sty.positioning().RightAuto {
		deltaX = -e.scalePt(sty.positioning().Right)
	}

	if !sty.positioning().TopAuto {
		deltaY = e.scalePt(sty.positioning().Top)
	} else if !sty.positioning().BottomAuto {
		deltaY = -e.scalePt(sty.positioning().Bottom)
	}

	boxNode.relDX, boxNode.relDY = deltaX, deltaY

	if deltaX == 0 && deltaY == 0 {
		return
	}

	boxNode.x += deltaX
	boxNode.y += deltaY
	e.shiftBoxOps(boxNode, deltaX, deltaY)
}
