package layout

import (
	"image"
	"strings"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
	"github.com/chinmay-sawant/blinkless/internal/svg"
)

// Repeated CSS keywords and layout magnitudes (goconst/mnd).
const (
	marginTrimBlock       = "block"
	marginTrimBlockStart  = "block-start"
	marginTrimBlockEnd    = "block-end"
	marginTrimInlineStart = "inline-start"
	marginTrimInlineEnd   = "inline-end"
	listStyleCircle       = "circle"
	listStyleDecimalZero  = "decimal-leading-zero"
	listStyleLowerAlpha   = "lower-alpha"
	listStyleLowerLatin   = "lower-latin"
	listStyleUpperAlpha   = "upper-alpha"
	listStyleUpperLatin   = "upper-latin"
	listStyleLowerRoman   = "lower-roman"
	listStyleUpperRoman   = "upper-roman"
	// svgRasterMaxDim caps SVG rasterization resolution in resolveImage.
	svgRasterMaxDim = 1024
	// markerHalfWidth is the fallback list-marker width factor of font size.
	markerHalfWidth = 0.5
	// floatPackRatio is the available-width fraction required to pack a
	// float beside existing floats instead of stacking below them.
	floatPackRatio = 0.5
	// alphaBase is the radix of alphabetic list markers (a..z).
	alphaBase = 26
)

func (e *engine) contentBox(posX, boxW float64, style *ResolvedStyle) (float64, float64) {
	borderLeft := borderLayoutWidth(style, style.borders().BorderLeft)
	borderRight := borderLayoutWidth(style, style.borders().BorderRight)
	contentW := boxW - e.scalePt(style.PaddingLeft) - e.scalePt(style.PaddingRight) -
		e.scalePt(borderLeft) - e.scalePt(borderRight)

	if contentW < 0 {
		contentW = 0
	}

	return posX + e.scalePt(borderLeft) + e.scalePt(style.PaddingLeft), contentW
}

// borderLayoutWidth uses the device width for border-image boxes. Border
// image replaces the normal border paint, so its content area must use the
// same converted width as the emitted image slices.
func borderLayoutWidth(style *ResolvedStyle, side border) float64 {
	if style.borders().BorderImageSource != "" && side.PaintWidth > 0 {
		return side.PaintWidth
	}

	return side.Width
}

// imageRef is the resolved form of one <img src>: bytes + intrinsic size,
// resolved at most once per Layout run (measure and build share it).
type imageRef struct {
	src        string
	sourceData []byte
	data       []byte
	w, h       int
	isJPEG     bool
	// crisp marks an inline SVG raster drawn at one pixel per CSS pixel for
	// shape-rendering: crispEdges; the painter scales it with nearest sampling.
	crisp bool
	// crops caches encoded border-image slice PNGs keyed by source rect so one
	// element's slices are encoded once per Layout run instead of once per
	// consumer. The ref is engine-local and layout runs single-goroutine.
	crops map[image.Rectangle][]byte
}

// resolveImage fetches (once) and decodes (once) src; nil on any failure.
func (e *engine) resolveImage(src string) *imageRef {
	return e.resolveImageWith(src, "")
}

// resolveImageWith is resolveImage for an element with link-parameters. The
// list rewrites env() in SVG bytes before the raster call, and it joins the
// cache key so the same file with different parameters is kept apart.
func (e *engine) resolveImageWith(src, linkParams string) *imageRef {
	key := imageCacheKey(src, linkParams)

	if src == "" || e.checkContext() || !e.hasImageResolver() {
		return nil
	}

	if e.imgCache == nil {
		e.imgCache = map[string]*imageRef{}
	}

	if ref, ok := e.imgCache[key]; ok {
		return ref
	}

	data, err := e.resolveImageData(src)

	if e.checkContext() {
		return nil
	}

	if err != nil {
		// Cache nil-miss? Store a sentinel empty ref so we do not re-fetch.
		e.imgCache[key] = nil

		return nil
	}

	data = svg.ApplyLinkParams(data, linkParams)

	ref := e.decodeImageRef(src, data)

	e.imgCache[key] = ref

	return ref
}

// imageCacheKey keeps one file apart per link-parameters list.
func imageCacheKey(src, linkParams string) string {
	if linkParams == "" {
		return src
	}

	return src + "\x00" + linkParams
}

// decodeImageRef rasterizes SVG bytes, or reads the size of a raster image.
func (e *engine) decodeImageRef(src string, data []byte) *imageRef {
	ref := &imageRef{src: src, sourceData: data, data: data}
	if png, pw, ph, err := svg.RasterizeContext(e.rasterContext(), data, svgRasterMaxDim); err == nil {
		ref.data, ref.w, ref.h = png, pw, ph
		if w, h, sized := svg.IntrinsicSize(data); sized {
			ref.w, ref.h = w, h
		}
	} else if w, h, jpeg, ok := imageDims(data); ok {
		ref.w, ref.h, ref.isJPEG = w, h, jpeg
	}

	return ref
}

func (e *engine) hasImageResolver() bool {
	return e.opts.Images != nil || e.opts.ImagesContext != nil
}

// resolveImageData fetches one image via the configured resolver. The caller
// owns the timeout: Layout imposes no deadline on image fetches, so ctx
// should carry one when network loads must be bounded.
func (e *engine) resolveImageData(src string) ([]byte, error) {
	if e.opts.ImagesContext != nil {
		return e.opts.ImagesContext(e.ctx, src)
	}

	return e.opts.Images(src)
}

// isInlineChild reports whether n participates in an inline formatting context.
func (e *engine) isInlineChild(node *html.Node) bool {
	if node.Type == html.TextNode {
		return true
	}

	if node.Type != html.ElementNode {
		return false
	}

	if e.isFootnoteElement(node) {
		return true
	}

	cstate := e.stylePtr(node)
	if cstate.Display == cssDisplayNone || cstate.Float != cssDisplayNone ||
		cstate.Position == positionAbsolute || cstate.Position == positionFixed {
		return false
	}
	// <img> / <svg> are replaced and UA-default inline, but author CSS may set
	// display:block (wiki .mw-logo-wordmark / .mw-logo-tagline stack).
	if node.Name == cssTagImg || node.Name == cssTagSVG {
		return !blockishDisplay(cstate.Display)
	}

	return cstate.Display == cssDisplayInline || cstate.Display == cssDisplayInlineBlock ||
		cstate.Display == displayInlineFlex || cstate.Display == displayInlineGrid
}

// blockishDisplay reports display values that force a block formatting
// context for <img> and inline-level replaced elements.
func blockishDisplay(display string) bool {
	switch display {
	case displayBlock, displayFlex, displayGrid, displayTable, displayListItem, displayFlowRoot:
		return true
	default:
		return false
	}
}

// onlyCollapsibleWS reports whether every node is a text node of only
// whitespace (collapses between blocks and must not kill margin collapse).
func onlyCollapsibleWS(nodes []*html.Node) bool {
	if len(nodes) == 0 {
		return true
	}

	for _, n := range nodes {
		if n.Type != html.TextNode || strings.TrimSpace(n.Text) != "" {
			return false
		}
	}

	return true
}

// margin-trim helpers for horizontal-tb (lite print).
// block / block-start / block-end map to top/bottom; inline variants to left/right.
func marginTrimTrimsBlockStart(trim string) bool {
	return trim == marginTrimBlock || trim == marginTrimBlockStart
}
func marginTrimTrimsBlockEnd(trim string) bool {
	return trim == marginTrimBlock || trim == marginTrimBlockEnd
}
func marginTrimTrimsInlineStart(trim string) bool {
	return trim == cssDisplayInline || trim == marginTrimInlineStart
}
func marginTrimTrimsInlineEnd(trim string) bool {
	return trim == cssDisplayInline || trim == marginTrimInlineEnd
}

// flowChildren lays out children in document order: runs of inlines, then
// block boxes, alternating as they appear. Floated children are positioned
// out of flow with a lite exclusion model; clear advances past them.
// Returns the advanced content height (cy end − cy start contribution is
// encoded as the final cy relative to start; callers pass starting cy).
// Float enclosure (extentCy) is the caller's job when it owns a BFC.
func (e *engine) flowChildren(
	parent *box, children []*html.Node, sty ResolvedStyle,
	contentW, contentX, posY, curY float64,
) float64 {
	return e.flowChildrenPtr(parent, children, &sty, contentW, contentX, posY, curY)
}

// flowChildrenPtr is the pointer-based flow used by internal callers so one
// block lays out without copying its style record. The value wrapper
// above preserves the external table, multicol, and measure call sites.
//
// flowFloatsOrLocal returns the BFC float state, or a fresh local one when none
// is pushed.
func (e *engine) flowFloatsOrLocal(contentX, contentW float64) *floatState {
	if e.bfcFloats != nil {
		return e.bfcFloats
	}

	// Defensive: callers should pushBFCFloats first. Keep a local state
	// so isolated measure passes (layoutCell) still work.
	local := newFloatState(contentX, contentW)

	return &local
}

func (e *engine) flowChildrenPtr(
	parent *box, children []*html.Node, sty *ResolvedStyle,
	contentW, contentX, posY, curY float64,
) float64 {
	// Children resolve an auto inline size against this containing block's
	// writing mode: an orthogonal child shrink-wraps (CSS Writing Modes).
	previousWM := e.flowWritingMode
	e.flowWritingMode = sty.positioning().WritingMode

	// Replaced children resolve percentage widths and auto max-width clamps
	// against the immediate block containing block content width, not an outer
	// table cell, inline context, or the viewport.
	previousImgMax := e.imgMaxW
	if contentW > 0 {
		e.imgMaxW = contentW
	}

	defer func() { e.imgMaxW = previousImgMax }()

	// Gradient text paint takes its rectangle once every line of this block is
	// placed. A <br> or an inline-level break splits the block's content into
	// several inline runs, each laid out on its own, and fill-break must see all
	// of their lines as the fragments of one box.
	e.flowDepth++

	defer func(start int) {
		e.resolveTextFills(start)

		if e.flowDepth--; e.flowDepth == 0 {
			e.textFillAny = false
		}
	}(len(e.ops))

	defer func() { e.flowWritingMode = previousWM }()

	// CSS Containment: content-visibility: hidden skips descendant layout and
	// paint entirely. The box keeps its own chrome and uses the
	// contain-intrinsic height (0 when unset) as its content size.
	if sty.containment().ContentVisibility == contentVisibilityHidden {
		return curY + e.containmentHiddenHeight(sty)
	}

	// css-regions-1 lite (named_flow.go): a source withholds its children, a
	// region swaps in the named flow's content, and the frame carries the
	// region cut to the post-hook below.
	namedFlowFrame := e.namedFlowBegin(parent, &children, sty, contentX, posY, curY)

	if popCB := e.pushAbsCB(sty, contentX, contentW, posY+curY); popCB != nil {
		defer popCB()
	}

	// contain: paint clips descendant paint to the padding box. Stamp the box
	// so the existing overflow:clip pass (overflow_clip.go) applies it.
	e.stampContainmentClip(parent, sty)

	sizeContained := containsSize(sty)

	var prevBottom marginStrut

	floats := e.flowFloatsOrLocal(contentX, contentW)

	var deferred []*html.Node
	// Absolute/fixed containing-block origin is the content edge at entry.
	// Do not use the post-flow cy or deferred boxes sit below in-flow siblings.
	absTop := posY + curY

	// margin-trim lite: find first/last in-flow block child for trimming.
	parentTrim := sty.geometry().MarginTrim
	firstBlockIdx, lastBlockIdx := e.flowTrimBounds(children, parentTrim)

	if parent != nil && parent.children == nil && len(children) > 0 {
		elemCount := 0
		for _, child := range children {
			if child.Type == html.ElementNode {
				elemCount++
			}
		}

		if elemCount > 0 {
			parent.children = e.allocChildSlice(elemCount)
		}
	}

	flowOpsStart := len(e.ops)
	idx := 0

	// A vertical block of text takes all its children at once, so a br starts
	// a new column instead of a new inline run.
	if h, ok := e.layoutVerticalColumns(parent, children, contentW, contentX, posY+curY, floats); ok {
		curY, idx = curY+h, len(children)
	}

	for idx < len(children) {
		if e.checkContext() {
			return curY
		}

		curY, prevBottom, idx, deferred = e.flowOneChild(parent, children, idx, sty,
			contentW, contentX, posY, curY, prevBottom, floats, deferred, parentTrim, firstBlockIdx, lastBlockIdx)
	}

	if !e.noEmit && flowOpsStart < len(e.ops) {
		applyBlockTextGroupAlign(e.ops[flowOpsStart:], sty, contentX, contentW)
	}

	if sizeContained {
		curY = e.sizeContainedHeight(sty)
	}

	if len(deferred) > 0 {
		e.finishDeferredFlowChildren(parent, sty, children, deferred, contentX, contentW, absTop, posY, curY)
	}

	// A final child margin is inside a parent with a bottom edge or its own
	// formatting context. Otherwise it passes through to the next sibling.
	// A size-contained box is sized as empty, so it gets neither.
	switch {
	case flowKeepsTrailingMargin(sty, sizeContained):
		curY += prevBottom.sum()
	case sizeContained || parent == nil:
	case e.keepsChildMargins(parent.node, sty):
		curY += prevBottom.sum()
	default:
		parent.escapeBottom = prevBottom
	}

	if namedFlowFrame != nil {
		curY = e.namedFlowFinish(namedFlowFrame, parent, posY, curY)
	}

	return curY
}

// containmentHiddenHeight is the block-axis content height of a
// content-visibility:hidden box: its contain-intrinsic height, or zero.
func (e *engine) containmentHiddenHeight(sty *ResolvedStyle) float64 {
	intrinsicH := containmentIntrinsicHeight(sty)
	if intrinsicH < 0 {
		intrinsicH = 0
	}

	return e.scalePt(intrinsicH)
}

// sizeContainedHeight applies size containment: the block-axis size is the
// as-if-empty intrinsic size, not the measured children. Children still paint
// and may overflow the box.
func (e *engine) sizeContainedHeight(sty *ResolvedStyle) float64 {
	intrinsicH := containmentIntrinsicHeight(sty)
	if intrinsicH < 0 {
		intrinsicH = 0
	}

	// Drop this box's own float extents so the caller's BFC enclosure
	// (buildBlock extentCy) cannot expand an as-if-empty height. Only a fresh
	// state installed by pushBFCFloats is cleared: those are the styles for
	// which pushBFCFloats opened a new formatting context.
	if (establishesBFC(sty) || containsLayout(sty)) && e.bfcFloats != nil {
		*e.bfcFloats = newFloatState(e.bfcFloats.contentX, e.bfcFloats.contentW)
	}

	return e.scalePt(sty.PaddingTop) + e.scalePt(borderLayoutWidth(sty, sty.borders().BorderTop)) +
		e.scalePt(intrinsicH)
}

// finishDeferredFlowChildren resolves the containing block of the deferred
// out-of-flow children and lays them out.
func (e *engine) finishDeferredFlowChildren(
	parent *box, sty *ResolvedStyle, _, deferred []*html.Node,
	contentX, contentW, absTop, posY, curY float64,
) {
	absCBX, absCBW, absOriginY, icb, frame := e.flowAbsCBPtr(parent, sty, contentX, contentW, absTop)

	parentHeight := e.applyHeightConstraints(sty, curY+e.scalePt(sty.PaddingBottom))
	// The initial containing block's height is the viewport height.
	cbHeight, known := e.absCBHeight(icb, frame, parentHeight-(absOriginY-posY), posY, parentHeight)

	if cbHeight < 0 {
		cbHeight = 0
	}

	e.absStaticX, e.absStaticY, e.absStaticSet = contentX, absTop, true
	e.absCBHeightUnknown = !known
	e.flushDeferredFlowChildren(parent, deferred, cbHeight, absCBW, absCBX, absOriginY)
	e.absStaticSet, e.absCBHeightUnknown = false, false
}

// flowKeepsTrailingMargin reports whether the final child margin stays inside
// the parent: a bottom padding or border, or a BFC. A size-contained box is
// sized as empty, so the margin never applies.
func flowKeepsTrailingMargin(sty *ResolvedStyle, sizeContained bool) bool {
	if sizeContained {
		return false
	}

	return sty.PaddingBottom > 0 || sty.borders().BorderBottom.Width > 0 || establishesBFC(sty)
}

// flowAbsCBPtr resolves the containing block for absolute/fixed descendants:
// the padding box for positioned/transformed/contained containers, the
// nearest positioned ancestor frame, the initial containing block when the
// root body has no containing-block ancestor, else the content box.
// absOriginY is the content edge at flow entry; this helper shifts it for
// the padding-box case. icb reports an initial-containing-block origin so
// the caller can use the viewport height.
func (e *engine) flowAbsCBPtr(
	parent *box, sty *ResolvedStyle,
	contentX, contentW, absOriginY float64,
) (float64, float64, float64, bool, *absCBFrame) {
	absCBX, absCBW := contentX, contentW

	// CSS 2.1 10.1: any positioned, transformed or contained box is the
	// containing block for absolute descendants, measured at its padding box.
	paddingBoxCB := establishesAbsCBPtr(sty)

	if paddingBoxCB {
		// A positioned or transformed element uses its padding box as the
		// containing block for absolute descendants.
		absCBX = contentX - e.scalePt(sty.PaddingLeft)
		absOriginY -= e.scalePt(sty.PaddingTop)
		absCBW = contentW + e.scalePt(sty.PaddingLeft) + e.scalePt(sty.PaddingRight)

		return absCBX, absCBW, absOriginY, false, nil
	}

	// A static wrapper between the positioned ancestor and the child: the
	// containing block is the nearest positioned ancestor's padding box.
	if frame := e.nearestAbsCB(); frame != nil {
		return frame.x, frame.w, frame.originY, false, frame
	}

	// CSS 2.1 §10.1: with no positioned ancestor, absolute descendants anchor
	// to the initial containing block, not the parent's content box.
	if e.absAnchorsToICB(parent) {
		width := e.opts.Width
		if width <= 0 {
			width = contentW
		}

		return 0, width, 0, true, nil
	}

	return absCBX, absCBW, absOriginY, false, nil
}

// absAnchorsToICB reports whether parent's absolute descendants have no
// containing-block ancestor, so they anchor to the initial containing block:
// the parent is the root body and neither it nor any ancestor is positioned,
// transformed, or a containment box.
func (e *engine) absAnchorsToICB(parent *box) bool {
	if parent == nil || parent.node == nil {
		return false
	}

	for node := parent.node; node != nil; node = node.Parent {
		if node.Type == html.ElementNode && establishesAbsCBPtr(e.stylePtr(node)) {
			return false
		}
	}

	return true
}

// establishesAbsCBPtr reports whether a box's style makes it a containing block
// for absolute descendants without copying ResolvedStyle.
func establishesAbsCBPtr(style *ResolvedStyle) bool {
	if style.Position == positionRelative || style.Position == positionAbsolute ||
		style.Position == positionFixed || style.Position == positionSticky {
		return true
	}

	return style.effects().HasTransform || containsLayout(style) || containsPaint(style)
}

// flowTrimBounds finds the first/last in-flow block child indexes for
// margin-trim lite. -1 means no trimmable block child.
func (e *engine) flowTrimBounds(children []*html.Node, parentTrim string) (int, int) {
	firstBlockIdx, lastBlockIdx := -1, -1

	if parentTrim == "" || parentTrim == cssDisplayNone {
		return firstBlockIdx, lastBlockIdx
	}

	for pos, child := range children {
		if e.isTrimmableBlock(child) {
			if firstBlockIdx == -1 {
				firstBlockIdx = pos
			}

			lastBlockIdx = pos
		}
	}

	return firstBlockIdx, lastBlockIdx
}

// isTrimmableBlock reports in-flow block children eligible for margin-trim.
func (e *engine) isTrimmableBlock(child *html.Node) bool {
	cs := e.stylePtr(child)

	if isSkippableFlowNode(child, cs) || isOutOfFlowNode(child, cs) || isFlowFloat(child, cs) {
		return false
	}

	if e.isInlineChild(child) || child.Type != html.ElementNode {
		return false
	}

	return true
}

// flushDeferredFlowChildren builds deferred out-of-flow children against the
// resolved containing block and attaches them to the parent. The heights are
// batched into absCBHeights up front so the per-child map nil-check and the
// parent slice growth happen once, and an empty list returns without touching
// the map at all (the common block without absolute descendants).
func (e *engine) flushDeferredFlowChildren(
	parent *box, deferred []*html.Node, cbHeight, absCBW, absCBX, absOriginY float64,
) {
	if len(deferred) == 0 {
		return
	}

	if e.absCBHeights == nil {
		e.absCBHeights = make(map[*html.Node]float64, len(deferred))
	}

	staticSet := e.absStaticSet
	sx, sy := e.absStaticX, e.absStaticY

	for _, target := range deferred {
		e.absCBHeights[target] = cbHeight
	}

	if parent != nil && cap(parent.children) < len(parent.children)+len(deferred) {
		grown := make([]*box, len(parent.children), len(parent.children)+len(deferred))
		copy(grown, parent.children)
		parent.children = grown
	}

	var (
		flow []*box
		late []lateSeq
	)

	if parent != nil {
		flow = parent.children
	}

	for _, target := range deferred {
		e.absStaticX, e.absStaticY, e.absStaticSet = sx, sy, staticSet
		if staticY, ok := e.absStaticYs[target]; ok && staticSet {
			e.absStaticY = staticY
			delete(e.absStaticYs, target)
		}

		if staticX, ok := e.absStaticXs[target]; ok && staticSet {
			e.absStaticX = staticX
			delete(e.absStaticXs, target)
		}

		first := e.seqRank(e.posSeqNext)
		ab := e.buildAbsChild(target, absCBW, absCBX, absOriginY)
		e.absStaticSet = false

		if end := e.seqRank(e.posSeqNext); end > first && len(flow) > 0 {
			late = append(late, lateSeq{node: target, first: first, end: end})
		}

		if ab != nil && parent != nil {
			parent.children = append(parent.children, ab)
		}
	}

	e.orderLateSeqs(parent, flow, late)

	for _, target := range deferred {
		delete(e.absCBHeights, target)
	}
}

// flowOneChild advances one flow child (inline run, block, float or
// out-of-flow deferral), returning the updated cy, prevBottom, loop index and
// deferred list (extracted from flowChildren to keep each piece focused).
func (e *engine) flowOneChild(
	parent *box, children []*html.Node, idx int, sty *ResolvedStyle,
	contentW, contentX, posY, curY float64, prevBottom marginStrut, floats *floatState, deferred []*html.Node,
	parentTrim string, firstBlockIdx, lastBlockIdx int,
) (float64, marginStrut, int, []*html.Node) {
	node := children[idx]
	// Fetch the child's resolved style once; all flow-child predicates and
	// the float branch reuse it (was four e.styles map lookups per child).
	cst := e.stylePtr(node)

	switch {
	case isSkippableFlowNode(node, cst):
		idx++
	case isOutOfFlowNode(node, cst), e.isFootnoteElement(node), !isFlowFloat(node, cst) && e.isInlineChild(node):
		// Out-of-flow boxes join the inline run so they do not split its
		// line. They are deferred so they paint above in-flow content.
		run, next := collectInlineRun(children, idx, e)
		run, next = e.hoistRunFloats(parent, children, run, next, sty, floats,
			contentW, contentX, posY, curY+prevBottom.sum())
		idx = next

		var found []*html.Node

		curY, prevBottom, found = e.layoutInlineRun(parent, sty, run, contentW, contentX, posY, curY, floats, prevBottom)
		deferred = append(deferred, found...)
	case isFlowFloat(node, cst):
		// A float starts below the preceding margin, which still collapses
		// with whatever follows it. Clearance moves the float alone.
		floatY := floats.clearForFloat(cst.positioning().Clear, posY, curY+prevBottom.sum())
		attachFlowBox(parent, e.placeFloat(node, cst, floats, contentW, contentX, posY, floatY), e)

		idx++
	case node.Type == html.ElementNode:
		var cblock *box

		isFirst := idx == firstBlockIdx && firstBlockIdx != -1
		isLast := idx == lastBlockIdx && lastBlockIdx != -1

		curY, prevBottom, cblock = e.layoutBlockChild(
			node, cst, floats, contentW, contentX, posY, curY, prevBottom,
			parentTrim, isFirst, isLast,
		)
		attachFlowBox(parent, cblock, e)

		idx++
	default:
		idx++
	}

	return curY, prevBottom, idx, deferred
}

// layoutInlineRun lays out one maximal inline run, returning the advanced cy
// and the margin accumulator.
func (e *engine) layoutInlineRun(
	parent *box, _ *ResolvedStyle, run []*html.Node, contentW, contentX, posY, curY float64,
	floats *floatState, prevBottom marginStrut,
) (float64, marginStrut, []*html.Node) {
	if e.makesNoLine(run) {
		return curY, prevBottom, nil
	}

	// A run with nothing in flow makes no line box.
	if found := e.loneOutOfFlow(run); found != nil {
		for _, node := range found {
			e.recordAbsStaticY(node, posY+curY)
		}

		return curY, prevBottom, found
	}

	var found []*html.Node

	if len(run) > 0 {
		// Pass the real parent only. Synthetic measure-only boxes used to
		// allocate a full ResolvedStyle per inline run (hot on table cells);
		// emitLine tolerates a nil box (skips firstBaseline / text-align).
		// The lines start below the preceding block's bottom margin. A run
		// with no line box leaves that margin to collapse onward.
		lineY := posY + curY + prevBottom.sum()
		mark := len(e.inlineAbs.found)
		e.inlineAbs.depth++
		outer := e.inlineAbs.edges
		e.inlineAbs.edges = e.inlineRunEdges(parent, run)
		h := e.layoutInlineFloats(parent, run, contentW, contentX, lineY, floats)
		e.inlineAbs.edges = outer
		e.inlineAbs.depth--

		runY := posY + curY
		if h > 0 {
			curY += prevBottom.sum() + h
			prevBottom = marginStrut{}
		}

		found = e.placeInlineAbs(mark, contentX, runY)
	}

	return curY, prevBottom, found
}

// isSkippableFlowNode reports nodes that are dropped from flow: display:none
// elements and pure-whitespace text (so margin collapse between block
// siblings is not interrupted — fixture-19 margin-bottom between divs).
// st is the node's resolved style (nil when the element has none).
func isSkippableFlowNode(node *html.Node, st *ResolvedStyle) bool {
	if node.Type == html.ElementNode {
		if st != nil && st.Display == cssDisplayNone {
			return true
		}
	}

	return node.Type == html.TextNode && strings.TrimSpace(node.Text) == ""
}

// isOutOfFlowNode reports absolute/fixed children (deferred to paint above
// the in-flow content of the current box).
func isOutOfFlowNode(node *html.Node, stylePtr *ResolvedStyle) bool {
	if node.Type != html.ElementNode {
		return false
	}

	if stylePtr == nil {
		return false
	}

	return stylePtr.Position == positionAbsolute || stylePtr.Position == positionFixed
}

// isFlowFloat reports floated element children.
func isFlowFloat(node *html.Node, st *ResolvedStyle) bool {
	if node.Type != html.ElementNode {
		return false
	}

	return st != nil && st.Float != cssDisplayNone && st.Float != footnoteFloatValue
}

// collectInlineRun gathers a maximal run of inline children starting at idx,
// skipping display:none elements and keeping interior whitespace.
func collectInlineRun(children []*html.Node, idx int, engine *engine) ([]*html.Node, int) {
	start := idx
	hasDisplayNone := false

	for idx < len(children) {
		child := children[idx]
		if child.Type == html.ElementNode && engine.stylePtr(child).Display == cssDisplayNone {
			hasDisplayNone = true
			idx++

			continue
		}

		if isOutOfFlowNode(child, engine.stylePtr(child)) {
			idx++

			continue
		}

		// A footnote element leaves only its call in the line.
		if engine.isFootnoteElement(child) {
			idx++

			continue
		}

		if child.Type == html.ElementNode && engine.stylePtr(child).Float != cssDisplayNone {
			break
		}

		if child.Type == html.TextNode && isAllWhitespace(child.Text) {
			// keep interior whitespace inside an inline run, but a run that
			// is only WS is dropped below.
			idx++

			continue
		}

		if !engine.isInlineChild(child) {
			break
		}

		idx++
	}

	if !hasDisplayNone {
		return children[start:idx], idx
	}

	run := make([]*html.Node, 0, idx-start)

	for _, child := range children[start:idx] {
		if child.Type == html.ElementNode && engine.stylePtr(child).Display == cssDisplayNone {
			continue
		}

		run = append(run, child)
	}

	return run, idx
}

// attachFlowBox appends a built child to its parent and draws the debug
// outline when DebugBoxes is on.
func attachFlowBox(parent *box, child *box, engine *engine) {
	if child == nil || parent == nil {
		return
	}

	// contain: paint on a flow child (including a floated flex/grid container
	// that skipped the flowChildren stamp) clips its descendants through the
	// overflow:clip pass.
	if engine != nil && child.style != nil {
		engine.stampContainmentClip(child, child.style)
	}

	parent.children = append(parent.children, child)

	if engine.opts.DebugBoxes {
		engine.add(Op{
			Kind: OpStrokeRect, X: child.x, Y: child.y, W: child.w, H: child.height, R: 1, G: 0, B: 0,
		})
	}
}

// stampContainmentClip implements contain: paint by reusing the overflow:clip
// path: the clip pass (overflow_clip.go) reads box style after chrome merge,
// so a per-box copy with Overflow=clip reaches it without mutating the shared
// cascade style. No-ops when the box already clips or st does not apply paint
// containment.
func (e *engine) stampContainmentClip(boxNode *box, sty *ResolvedStyle) {
	if boxNode == nil || boxNode.style == nil || sty == nil || !containsPaint(sty) {
		return
	}

	if overflowClipsPaint(boxNode.style.Overflow) ||
		overflowClipsPaint(boxNode.style.geometry().OverflowX) ||
		overflowClipsPaint(boxNode.style.geometry().OverflowY) {
		return
	}

	clipped := *boxNode.style
	clipped.Overflow = overflowClip
	boxNode.style = &clipped
}

// insetImageMargins shrinks the img build slot by its horizontal margins so
// replaced elements clear preceding floats with their margin box. Split from
// layoutBlockChild so the child assembly stays within the complexity budget.
func (e *engine) insetImageMargins(
	node *html.Node, cstate *ResolvedStyle, boxX, boxW float64,
) (float64, float64) {
	if node.Name != cssTagImg {
		return boxX, boxW
	}

	marginL := e.scalePt(cstate.MarginLeft)
	marginR := e.scalePt(cstate.MarginRight)
	boxX += marginL
	boxW -= marginL + marginR

	if boxW < 0 {
		boxW = 0
	}

	return boxX, boxW
}

// layoutBlockChild builds one block-level child: it clears floats, collapses
// margins with the previous sibling, applies the BFC float exclusion, and
// returns the advanced cy, the next margin accumulator, and the built box.
// A wrap-flow exclusion box is laid out, contributed to the wrapping context,
// and removed from flow (its Y is not consumed). parentTrim/isFirst/isLast
// implement margin-trim lite for horizontal-tb:
// block-start => top of first, block-end => bottom of last,
// inline-start => left of first, inline-end => right of last.
func (e *engine) layoutBlockChild(
	node *html.Node, hint *ResolvedStyle, floats *floatState, contentW, contentX, posY, curY float64,
	prevBottom marginStrut, parentTrim string, isFirst, isLast bool,
) (float64, marginStrut, *box) {
	entryCurY := curY

	// margin-trim lite: override child margins at container edges. The hint
	// is the style flowOneChild already fetched; reuse it when no override
	// is pushed so each block child costs one style lookup instead of two.
	trim := e.marginTrimForChild(node, parentTrim, isFirst, isLast)
	if trim != nil {
		e.styleOverrides = append(e.styleOverrides, styleOverride{node: node, style: trim})
		defer e.popStyleOverride()
	}

	var cstate *ResolvedStyle

	switch {
	case trim != nil:
		cstate = e.stylePtr(node)
	case hint != nil:
		cstate = hint
	default:
		cstate = e.stylePtr(node)
	}
	// In-flow tables always clear below preceding floats (deterministic
	// report policy). Shrink-to-fit / squeeze-beside is unsupported.
	clearVal := cstate.positioning().Clear
	if cstate.Display == displayTable {
		clearVal = clearBoth
	}

	marginTop, marginOverrides := e.absorbChildTopMargin(node, cstate, floats)
	beforeMargin := curY
	adjoining := prevBottom.join(marginTop)
	curY += adjoining.sum()
	// Clearance replaces the margin when the float reaches further down.
	cleared := floats.clearFloats(clearVal, posY, beforeMargin)
	clearance := cleared > beforeMargin &&
		(cleared > curY || cstate.positioning().Clear != "" && e.floatAdjoins(node))
	if clearance {
		curY = cleared
	}

	// CSS2.1 §9.5: line boxes next to floats are shortened, not the
	// block box — so normal paragraphs get full content width and
	// re-query exclusion per line (wiki "Leading roles" reclaim).
	// §9.5 / BFC: flow-root, overflow≠visible, flex, etc. must not
	// overlap float margin boxes — otherwise heading border-bottom
	// paints through the infobox (wiki .mw-heading{display:flow-root}).
	// Layout containment makes the box an independent formatting context,
	// so it avoids active floats the same way.
	boxX, boxW := contentX, contentW
	if establishesBFC(cstate) || containsLayout(cstate) {
		boxX, boxW = floats.exclusion(contentX, contentW, posY, curY)
	}

	slotW := boxW
	boxX, boxW = e.insetImageMargins(node, cstate, boxX, boxW)

	// CSS Align: non-stretch justify-self on a width:auto block treats the
	// size as fit-content and aligns that margin box in the containing block
	// (Chrome 130+; fixture-61 #102 justify-self:center in a table cell).
	boxX, boxW = e.applyJustifySelfFitContent(node, cstate, boxX, boxW)

	// Opt-in viewport culling: skip definite-height in-flow containers whose
	// border box falls completely outside [CullTopPt, CullBottomPt], while
	// advancing curY and bottom margin identically so canvas height and visible
	// element coordinates stay exact.
	if e.opts.ViewportCull && e.savedBFCFloats == nil {
		if culledH, ok := e.cullOffscreenBlock(cstate, posY+curY); ok {
			e.popStyleOverrides(marginOverrides)

			return curY + culledH, strutOf(e.scalePt(cstate.MarginBottom)), nil
		}
	}

	// wrap-through: none (css-exclusions-1 lite) builds the child against a
	// scratch floatState so outside exclusions do not shorten its lines.
	bypass := e.beginWrapThroughBypass(floats, cstate)
	cblock := e.build(node, boxW, boxX, posY+curY)
	e.popStyleOverrides(marginOverrides)

	endWrapThroughBypass(floats, bypass)

	if cblock == nil {
		return curY, marginStrut{}, nil
	}

	e.placeReplacedBlock(node, cstate, cblock, slotW)

	if !clearance && !exclusionApplies(cstate) && cblock.height <= marginEpsilon && e.isSelfCollapsing(node, cstate) {
		return beforeMargin, e.selfCollapsedMargin(cblock, cstate, adjoining), cblock
	}

	return e.finishBlockChild(cblock, cstate, floats, entryCurY, prevBottom, curY, contentX, contentW, node, posY)
}

// finishBlockChild returns the flow position after a built block child. A
// wrap-flow box becomes an exclusion and leaves the flow: later content keeps
// the same Y and wraps around it (exclusion.go). Split from layoutBlockChild
// so the child assembly stays within the complexity budget.
func (e *engine) finishBlockChild(
	cblock *box, cstate *ResolvedStyle, floats *floatState,
	entryCurY float64, prevBottom marginStrut, curY, contentX, contentW float64,
	node *html.Node, posY float64,
) (float64, marginStrut, *box) {
	if exclusionApplies(cstate) && floats != nil {
		floats.placeExclusion(
			cblock, cstate.positioning().WrapFlow, contentX, contentW,
			e.scalePt(cstate.MarginLeft), e.scalePt(cstate.MarginRight), e.scalePt(cstate.MarginBottom),
		)

		return entryCurY, prevBottom, cblock
	}

	stepAdvance := e.applyBlockStep(cblock, cstate)

	// box-snap (box_snap_apply.go): shift the whole box so its
	// snapped anchor lands on the direct parent grid. Zero when
	// box-snap is unset or none, so flow is untouched then.
	if shift := e.boxSnapShift(node, cstate, cblock, posY); shift > 0 {
		cblock.y += shift
		e.shiftBoxOps(cblock, 0, shift)

		if cblock.firstBaseline > 0 {
			cblock.firstBaseline += shift
		}

		stepAdvance += shift
	}

	below := strutOf(e.scalePt(cstate.MarginBottom)).join(cblock.escapeBottom)

	return curY + cblock.height + stepAdvance, below, cblock
}

// cullOffscreenBlock reports whether a block child can be skipped under opt-in
// viewport culling and returns its exact border-box height in points.
func (e *engine) cullOffscreenBlock(cstate *ResolvedStyle, boxY float64) (float64, bool) {
	if cstate == nil || e.opts.CullBottomPt <= e.opts.CullTopPt {
		return 0, false
	}

	if cstate.Position != "" && cstate.Position != positionStatic {
		return 0, false
	}

	if (cstate.Float != "" && cstate.Float != cssDisplayNone) || exclusionApplies(cstate) {
		return 0, false
	}

	if cstate.effects().HasTransform || cstate.effects().HasTransform3D {
		return 0, false
	}

	switch cstate.Display {
	case displayBlock, displayFlex, displayFlowRoot, displayGrid:
	default:
		return 0, false
	}

	geom := cstate.geometry()
	if cstate.Height <= 0 || geom.MinHeightSet || geom.MaxHeight > 0 {
		return 0, false
	}

	heightPt := e.scalePt(cstate.Height)
	if geom.BoxSizing != borderBox {
		heightPt += cstate.verticalChrome(e)
	}

	if boxY+heightPt < e.opts.CullTopPt || boxY > e.opts.CullBottomPt {
		return heightPt, true
	}

	return 0, false
}

// applyJustifySelfFitContent shrinks and offsets an auto-width in-flow box
// when justify-self is start/end/center (not auto/stretch). Returns the
// containing-block slot (x, w) to pass into build.
func (e *engine) applyJustifySelfFitContent(
	node *html.Node, style *ResolvedStyle, boxX, boxW float64,
) (float64, float64) {
	if !justifySelfUsesFitContentPtr(style) || boxW <= 0 {
		return boxX, boxW
	}

	fit := e.blockFitContentMarginBox(node, *style)
	if fit <= 0 || fit >= boxW {
		return boxX, boxW
	}

	return boxX + gridAlignOffset(style.flex().JustifySelf, boxW, fit), fit
}

// justifySelfUsesFitContentPtr is the pointer-based fit-content test used by
// flow so justification checks pay no copy.
func justifySelfUsesFitContentPtr(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	if isIntrinsicWidth(style.Width) || style.Width >= 0 || style.WidthPercent >= 0 {
		return false
	}

	return isPlaceAlignmentKeyword(style.flex().JustifySelf)
}

// blockFitContentMarginBox is the shrink-to-fit margin-box width used when
// justify-self opts out of stretch. Flex containers use the flex-aware
// intrinsic measure so row gaps are included. Size containment (and
// content-visibility: hidden) replaces the descendant-derived width with the
// contain-intrinsic inline size, else 0.
func (e *engine) blockFitContentMarginBox(node *html.Node, style ResolvedStyle) float64 {
	return e.blockFitContentMarginBoxPtr(node, &style)
}

// blockFitContentMarginBoxPtr is the pointer-based shrink-to-fit measure used
// by internal callers; the value wrapper above preserves the external
// grid and width call sites.
func (e *engine) blockFitContentMarginBoxPtr(node *html.Node, style *ResolvedStyle) float64 {
	if containsSize(style) || style.containment().ContentVisibility == contentVisibilityHidden {
		intrinsicW := containmentIntrinsicWidth(style)
		if intrinsicW < 0 {
			intrinsicW = 0
		}

		return e.scalePt(intrinsicW) + e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
	}

	var borderBox float64

	switch style.Display {
	case displayFlex, displayInlineFlex:
		borderBox = e.measureFlexItemMaxContent(node, style)
	default:
		_, maxW := e.measureCellMinMax(node, style)
		borderBox = maxW
	}

	return borderBox + e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
}

// pushBFCFloats installs a floatState for the current box. When the box
// establishes a BFC (or is the root), or applies layout containment (CSS
// Containment makes it an independent formatting context), a fresh state is
// used and enclose is true so the caller should extend height with extentCy.
// Otherwise the parent BFC's state is reused and floats may protrude.
//
// Pair every push with popBFCFloats(enclose). No per-call closure is allocated.
func (e *engine) pushBFCFloats(style ResolvedStyle, contentX, contentW float64) bool {
	return e.pushBFCFloatsForce(style, contentX, contentW, false)
}

// pushBFCFloatsForce is pushBFCFloats with an explicit BFC override. force is
// set for boxes that establish a formatting context by their position rather
// than their own style, such as flex items (CSS Flexbox L1 §4).
func (e *engine) pushBFCFloatsForce(style ResolvedStyle, contentX, contentW float64, force bool) bool {
	return e.pushBFCFloatsForcePtr(&style, contentX, contentW, force)
}

// pushBFCFloatsForcePtr is the pointer-based BFC installer used by internal
// flow so block layout pays no copy to test for a new formatting context.
func (e *engine) pushBFCFloatsForcePtr(style *ResolvedStyle, contentX, contentW float64, force bool) bool {
	if e.bfcFloats != nil && !force && !establishesBFC(style) && !containsLayout(style) {
		return false
	}

	e.bfcStack = append(e.bfcStack, e.bfcFloats)

	var state *floatState
	if n := len(e.bfcPool); n > 0 {
		state = e.bfcPool[n-1]
		e.bfcPool = e.bfcPool[:n-1]
	} else {
		state = new(floatState)
	}

	*state = newFloatState(contentX, contentW)
	e.bfcFloats = state

	return true
}

// popBFCFloats restores the BFC float state installed by a matching
// pushBFCFloats that returned enclose=true.
func (e *engine) popBFCFloats(enclose bool) {
	if !enclose {
		return
	}

	if cur := e.bfcFloats; cur != nil {
		*cur = floatState{}
		e.bfcPool = append(e.bfcPool, cur)
	}

	stackLen := len(e.bfcStack)
	if stackLen == 0 {
		e.bfcFloats = nil

		return
	}

	e.bfcFloats = e.bfcStack[stackLen-1]
	e.bfcStack = e.bfcStack[:stackLen-1]
}

// beginMeasureFloats redirects float registration during a noEmit measure
// build into a scratch copy of the live BFC state. Without this, a measured
// float stays registered in the live BFC and the later real build packs a new
// float beside it, at the wrong side of the content box (case 29: float:left
// inside a column flex item rendered flush right).
//
// Nested measure scopes share the outermost scratch so floats registered
// during a measurement remain visible to the rest of that measurement.
func (e *engine) beginMeasureFloats() {
	if !e.noEmit {
		return
	}

	e.measureFloatDepth++

	if e.measureFloatDepth > 1 || e.bfcFloats == nil {
		return
	}

	e.savedBFCFloats = e.bfcFloats
	e.measureFloats = *e.bfcFloats
	e.bfcFloats = &e.measureFloats
}

// endMeasureFloats restores the live BFC float state when the outermost
// measure scope finishes, discarding the scratch registrations.
func (e *engine) endMeasureFloats() {
	if e.measureFloatDepth == 0 {
		return
	}

	e.measureFloatDepth--

	if e.measureFloatDepth > 0 {
		return
	}

	e.bfcFloats = e.savedBFCFloats
	e.savedBFCFloats = nil
}

// emitListMarker paints the list marker for an <li> or display:list-item.
// list-style-image, when it resolves, replaces the type glyph. Missing images
// fall back to list-style-type. list-style-position:inside places the marker
// at the inline-start edge; outside hangs in the gutter on the marker-side
// edge (left for LTR, right for RTL; match-parent uses the parent's direction).
func (e *engine) emitListMarker(node *html.Node, style *ResolvedStyle, boxNode *box, contentX float64) {
	baseline := boxNode.firstBaseline
	_, contentW := e.contentBox(boxNode.x, boxNode.w, style)
	rtl := e.listMarkerRTL(node, style)

	size := e.scalePt(style.FontSize)
	if e.emitListStyleImageMarker(style, contentX, contentW, baseline, size, rtl) {
		return
	}

	typ := style.content().ListStyleType
	if typ == "" {
		typ = listStyleDisc
	}

	if typ == cssDisplayNone {
		return
	}

	face := e.faceFor(style)

	text := e.markerText(node, typ)
	if style.positioning().Direction == cssDirectionRTL {
		text = rtlMarkerText(text)
	}

	minW := e.listMarkerTextWidth(face, text, size)

	posX := listMarkerX(style.content().ListStylePosition, contentX, contentW, size, minW, rtl)

	marker := Op{
		Kind: OpBullet, X: posX, Y: baseline, Text: text, Font: face, Size: size,
		InkDescent: e.fontDescentFace(face, size),
		R:          style.Color[0], G: style.Color[1], B: style.Color[2],
	}

	if isSymbolMarker(typ) {
		symbol := e.symbolMarkerFor(style)
		marker.X = symbol.x(style.content().ListStylePosition, contentX, contentW, rtl)
		marker.W, marker.H, marker.Width = symbol.size, symbol.top, symbol.px
	}

	e.add(marker.withColorAlpha(style))
}

// listMarkerRTL reports whether a list item's marker sits on the right side
// (RTL inline-start). Per CSS Lists 3, marker-side: match-parent follows the
// parent element's direction; match-self (initial) follows the list item's own
// direction.
func (e *engine) listMarkerRTL(node *html.Node, style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	if style.declared().MarkerSide == "match-parent" && node != nil && node.Parent != nil {
		if parentStyle := e.styles[node.Parent]; parentStyle != nil {
			return parentStyle.positioning().Direction == cssDirectionRTL
		}
	}

	return style.positioning().Direction == cssDirectionRTL
}

// listMarkerTextWidth is the advance of a type marker's text in points.
func (e *engine) listMarkerTextWidth(face *pdf.Font, text string, size float64) float64 {
	width := 0.0

	if face != nil {
		for _, r := range text {
			width += face.AdvanceInPoints(r, size)
		}
	}

	if width <= 0 {
		width = size * float64(len([]rune(text))) * markerHalfWidth
	}

	return width
}

// insideMarkerIndent is how far the first line of a list item moves right so
// its text starts after a list-style-position:inside marker: the marker
// width plus the same gap an outside marker keeps from the text. It is zero
// for outside markers, for no marker, and for anything but an <li>.
func (e *engine) insideMarkerIndent(boxNode *box) float64 {
	// firstBaseline is set once the first line is emitted, so a later segment
	// of the same item (after a <br>) is not indented again.
	if boxNode == nil || boxNode.node == nil || boxNode.node.Name != "li" || boxNode.style == nil ||
		boxNode.style.Display != displayListItem || boxNode.firstBaseline > 0 {
		return 0
	}

	style := boxNode.style
	if style.content().ListStylePosition != listPosInside {
		return 0
	}

	size := e.scalePt(style.FontSize)

	width := 0.0

	if raw := strings.TrimSpace(style.content().ListStyleImage); isGradientFunc(raw) {
		width = size * listGradientMarkerEm
	} else if style.content().ListStyleImage != "" {
		if src := listStyleImageSrc(style.content().ListStyleImage); src != "" {
			if ref := e.resolveImage(src); ref != nil && ref.data != nil {
				width = e.scalePt(pxToPt(float64(ref.w)))
				if width <= 0 {
					width = size
				}
			}
		}
	}

	if width == 0 {
		typ := style.content().ListStyleType
		if typ == "" {
			typ = listStyleDisc
		}

		if typ == cssDisplayNone {
			return 0
		}

		if isSymbolMarker(typ) {
			return e.symbolMarkerFor(style).indent
		}

		width = e.listMarkerTextWidth(e.faceFor(style), e.markerText(boxNode.node, typ), size)
	}

	return width + size*markerGapEm
}

// listGradientMarkerEm is the edge of a gradient list marker, in ems: a little
// under the cap height.
const listGradientMarkerEm = 0.7

// markerGapEm is the gap between a list marker and its text, in ems.
const markerGapEm = 0.35

// emitListStyleImageMarker paints a list-style-image via resolveImage. false
// means the type marker should be used instead (no image, or fetch failed).
func (e *engine) emitListStyleImageMarker(
	style *ResolvedStyle, contentX, contentW, baseline, size float64, rtl bool,
) bool {
	if style.content().ListStyleImage == "" {
		return false
	}

	if raw := strings.TrimSpace(style.content().ListStyleImage); isGradientFunc(raw) {
		return e.emitListStyleGradientMarker(style, raw, contentX, contentW, baseline, size, rtl)
	}

	src := listStyleImageSrc(style.content().ListStyleImage)
	if src == "" {
		return false
	}

	ref := e.resolveImage(src)
	if ref == nil || ref.data == nil {
		return false
	}

	imgW := e.scalePt(pxToPt(float64(ref.w)))
	imgH := e.scalePt(pxToPt(float64(ref.h)))

	if imgW <= 0 {
		imgW = size
	}

	if imgH <= 0 {
		imgH = size
	}

	posX := listMarkerX(style.content().ListStylePosition, contentX, contentW, size, imgW, rtl)

	e.add((Op{
		Kind:   OpImage,
		X:      posX,
		Y:      baseline - imgH,
		W:      imgW,
		H:      imgH,
		IsJPEG: ref.isJPEG,
	}).withImage(ref.data, ref.w, ref.h, ""))

	return true
}

// emitListStyleGradientMarker paints a gradient list-style-image as a square
// marker one em wide, the size a gradient has no intrinsic dimensions to give.
func (e *engine) emitListStyleGradientMarker(
	style *ResolvedStyle, raw string, contentX, contentW, baseline, size float64, rtl bool,
) bool {
	edge := size * listGradientMarkerEm
	pxEdge := edge / pxToPt(1)

	data, imgW, imgH, ok := renderGradientPNG(raw, pxEdge, pxEdge, style.Color)
	if !ok || data == nil {
		return false
	}

	posX := listMarkerX(style.content().ListStylePosition, contentX, contentW, size, edge, rtl)

	e.add((Op{
		Kind: OpImage,
		X:    posX,
		Y:    baseline - edge,
		W:    edge,
		H:    edge,
	}).withImage(data, imgW, imgH, ""))

	return true
}

// listMarkerX is the left edge of a list marker of width markerW.
// For LTR (rtl == false), inside sits at contentX and outside hangs in the
// left gutter, clamped at 0. For RTL (rtl == true), inside sits at the right
// content edge and outside hangs in the right gutter.
func listMarkerX(position string, contentX, contentW, emSize, markerW float64, rtl bool) float64 {
	if rtl {
		if position == listPosInside {
			return contentX + contentW - markerW
		}

		return contentX + contentW + emSize*markerGapEm
	}

	if position == listPosInside {
		return contentX
	}

	// A wide marker hangs into the page margin, as in Chrome.
	return contentX - emSize*markerGapEm - markerW
}

// markerText returns the glyph/string for a list-style-type keyword.
func (e *engine) markerText(node *html.Node, typ string) string {
	switch typ {
	case listStyleDisc, listStyleCircle, listStyleSquare:
		return formatCounter(0, typ)
	case listStyleDecimal, listStyleDecimalZero,
		listStyleLowerAlpha, listStyleLowerLatin, listStyleUpperAlpha, listStyleUpperLatin,
		listStyleLowerRoman, listStyleUpperRoman:
		return formatCounter(e.listItemIndex(node), typ) + "."
	default:
		return bulletDisc
	}
}

// rtlMarkerText is a counter marker ("1.", "-2.", "iv.") in visual order for a
// right-to-left list item: the digits or letters keep their order, and the
// suffix and minus sign swap sides (".1"). A bullet glyph has neither.
func rtlMarkerText(text string) string {
	body, suffixed := strings.CutSuffix(text, ".")
	if !suffixed {
		return text
	}

	if digits, negative := strings.CutPrefix(body, "-"); negative {
		body = digits + "-"
	}

	return "." + body
}

// placeFloat lays out n as a float:left|right box and records it in floats.
// Consecutive same-side floats pack horizontally when width remains;
// otherwise they stack below the previous float bottom.
func (e *engine) placeFloat(
	node *html.Node, cstate *ResolvedStyle, floats *floatState, contentW, contentX, posY, curY float64,
) *box {
	flowY := posY + curY
	refX, refW, refY := e.floatReferenceBox(node, *cstate, contentX, contentW, flowY)
	pinRef := pinFloatToReference(*cstate, refX, refW, contentX, contentW)

	avail := refW
	if cstate.Width < 0 && cstate.WidthPercent < 0 {
		avail = e.floatIntrinsicAvail(node, cstate, avail)
	}

	fixX, fromY := refX, refY

	if !pinRef {
		switch cstate.Float {
		case floatLeft, floatRight:
			fixX, fromY, avail = packFloatPosition(
				floats, contentX, contentW, flowY, avail, cstate.Float == floatLeft,
			)
		}
	}

	oldMax := e.imgMaxW
	e.setFloatImgMaxW(cstate, refW, avail)

	// The margin box starts at fromY; the border box sits a top margin lower.
	margins := floatMargins{
		top: e.scalePt(cstate.MarginTop), right: e.scalePt(cstate.MarginRight),
		bottom: e.scalePt(cstate.MarginBottom), left: e.scalePt(cstate.MarginLeft),
	}

	fbox := e.build(node, avail, fixX, fromY+margins.top)
	e.imgMaxW = oldMax

	if fbox == nil {
		return nil
	}

	packX, packW := contentX, contentW
	if pinRef {
		packX, packW = refX, refW
	}

	if !pinRef && cstate.Float == floatLeft && floats.hasLeft && fbox.x+fbox.w > contentX+contentW {
		// Overflowed the pack attempt — stack below.
		fromY = maxY(floats.leftBottom, flowY) + margins.top
		dx, dy := contentX-fbox.x, fromY-fbox.y
		fbox.x, fbox.y = contentX, fromY
		e.shiftBoxOps(fbox, dx, dy)
	}

	if pinRef && cstate.Float == floatLeft && fbox.x != packX {
		dx := packX - fbox.x
		fbox.x = packX
		e.shiftBoxOps(fbox, dx, 0)
	}

	if cstate.Float == floatRight {
		wantX := packX + packW - fbox.w - margins.right
		dx := wantX - fbox.x
		fbox.x = wantX
		e.shiftBoxOps(fbox, dx, 0)
	}

	// float-offset lite: block-axis nudge before recording exclusion.
	nudgeFloatOffset(e, fbox, *cstate)

	shape := e.buildShapeOutside(*cstate, fbox, margins.left, margins.right)
	floats.place(cstate.Float, fbox, margins, shape)

	return fbox
}

// setFloatImgMaxW clamps replaced images inside the float to its used width
// (extracted from placeFloat for clarity).
func (e *engine) setFloatImgMaxW(cs *ResolvedStyle, contentW, avail float64) {
	switch {
	case cs.Width >= 0:
		e.imgMaxW = e.scalePt(cs.Width)
	case cs.WidthPercent >= 0 && contentW > 0:
		e.imgMaxW = contentW * cs.WidthPercent / oneHundred
	case avail > 0 && avail < contentW:
		e.imgMaxW = avail
	}
}

// packFloatPosition resolves where a new float starts: beside the existing
// same-side floats when there is room, otherwise below their bottom edge.
func packFloatPosition(
	floats *floatState, contentX, contentW, flowY, avail float64, isLeft bool,
) (float64, float64, float64) {
	fixX := contentX
	fromY := flowY
	packedAvail := avail

	if isLeft {
		if !floats.hasLeft {
			return fixX, fromY, packedAvail
		}

		room := floatsPackRoom(floats, contentX, contentW, true)
		if room >= avail*floatPackRatio { // enough room to attempt side-by-side
			fixX = floats.leftEdge
			fromY = maxY(floats.leftTop, flowY)
			packedAvail = minY(avail, room)

			return fixX, fromY, packedAvail
		}

		fromY = maxY(floats.leftBottom, flowY)

		return fixX, fromY, packedAvail
	}

	if !floats.hasRight {
		return fixX, fromY, packedAvail
	}

	room := floatsPackRoom(floats, contentX, contentW, false)
	if room >= avail*floatPackRatio {
		fromY = maxY(floats.rightTop, flowY)
		packedAvail = minY(avail, room)

		return fixX, fromY, packedAvail
	}

	fromY = maxY(floats.rightBottom, flowY)

	return fixX, fromY, packedAvail
}

// floatIntrinsicAvail measures the shrink-to-fit width of a float without a
// definite width: size containment, the widest descendant image, or the
// cell content max-content (plus chrome and margins).
func (e *engine) floatIntrinsicAvail(node *html.Node, style *ResolvedStyle, avail float64) float64 {
	var intr float64

	if isSizeContainer(style) || containsSize(style) {
		// Size containment: intrinsic inline size as-if-empty plus any
		// contain-intrinsic inline size, so the float width does not depend
		// on descendants.
		intrinsicW := containmentIntrinsicWidth(style)
		if intrinsicW < 0 {
			intrinsicW = 0
		}

		intr = e.scalePt(intrinsicW) +
			e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
			e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width) +
			e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
	} else if style.Display == displayFlex || style.Display == displayInlineFlex {
		// The items of a row are side by side, so their widths add up.
		intr = e.flexIntrinsicWidth(node, style, false) +
			e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
	} else if imgW := e.captionedImageWidth(node); imgW > 0 {
		// Wiki thumbs: size the float to the image, not the unwrapped
		// figcaption max-content (which letterboxed images in a wide frame).
		intr = imgW +
			e.scalePt(style.PaddingLeft) + e.scalePt(style.PaddingRight) +
			e.scalePt(style.borders().BorderLeft.Width) + e.scalePt(style.borders().BorderRight.Width) +
			e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
	} else {
		// measureCellContent is already the border-box max-content (content +
		// padding + border). Only add outer margins.
		intr = e.measureCellContent(node, style) +
			e.scalePt(style.MarginLeft) + e.scalePt(style.MarginRight)
	}

	if intr < avail && (intr > 0 || e.onlyOutOfFlow(node)) {
		return intr
	}

	return avail
}

// onlyOutOfFlow reports an element whose content, and there is some, takes no
// room in it.
func (e *engine) onlyOutOfFlow(node *html.Node) bool {
	found := false

	for _, child := range e.kids(node) {
		style := e.stylePtr(child)

		switch {
		case isOutOfFlowNode(child, style):
			found = true
		case !isSkippableFlowNode(child, style):
			return false
		}
	}

	return found
}

// floatsPackRoom is the horizontal room left beside existing floats for a
// new float on side isLeft.
func floatsPackRoom(floats *floatState, contentX, contentW float64, isLeft bool) float64 {
	room := contentX + contentW - floats.leftEdge
	if !isLeft {
		room = floats.rightEdge - contentX
	}

	if other := floats.rightEdge - floats.leftEdge; other < room {
		room = other
	}

	return room
}

func maxY(a, b float64) float64 {
	return max(a, b)
}

func minY(a, b float64) float64 {
	return min(a, b)
}

// shiftBoxOps translates every op in b's op range by (dx, dy).
// Deferred chrome owned by b's subtree is shifted too so finalizeChrome
// places backgrounds/borders at the post-move geometry. Grid-run ops shift
// their segments with the bounding box (shiftOpX/shiftOpY), so collapsed
// table borders move with a floated table instead of staying at the
// build-time position.
func (e *engine) shiftBoxOps(boxNode *box, deltaX, deltaY float64) {
	if deltaX == 0 && deltaY == 0 || boxNode == nil {
		return
	}

	if boxNode.opEnd >= boxNode.opStart {
		for k := boxNode.opStart; k <= boxNode.opEnd && k < len(e.ops); k++ {
			shiftOpX(&e.ops[k], deltaX)
			shiftOpY(&e.ops[k], deltaY)
		}
	}

	shiftBoxDeferredChrome(boxNode, deltaX, deltaY)
	// Callers move boxNode itself. Descendants keep absolute canvas coordinates,
	// so a flex centering move has to carry them or hit testing stays behind the paint.
	for _, child := range boxNode.children {
		shiftBoxGeometry(child, deltaX, deltaY)
	}
}

// shiftBoxDeferredChrome translates deferred chrome ops owned by boxNode's
// subtree directly in O(subtree) time without scanning the global deferred list.
func shiftBoxDeferredChrome(boxNode *box, deltaX, deltaY float64) {
	if boxNode == nil {
		return
	}

	for j := range boxNode.deferredChrome {
		boxNode.deferredChrome[j].X += deltaX
		boxNode.deferredChrome[j].Y += deltaY
	}

	for _, extra := range boxNode.extraDeferredChrome {
		for j := range extra {
			extra[j].X += deltaX
			extra[j].Y += deltaY
		}
	}

	for _, child := range boxNode.children {
		shiftBoxDeferredChrome(child, deltaX, deltaY)
	}
}

// shiftBoxGeometry moves a box and every descendant by the same canvas delta.
func shiftBoxGeometry(boxNode *box, deltaX, deltaY float64) {
	if boxNode == nil {
		return
	}

	boxNode.x += deltaX
	boxNode.y += deltaY

	for _, child := range boxNode.children {
		shiftBoxGeometry(child, deltaX, deltaY)
	}
}

// shiftOutOfFlowBox translates a freshly built absolute/fixed subtree by
// (dx, dy). Only deferred chrome appended while building this subtree (at
// indexes >= chromeFrom) can belong to it, so the global deferred list scan
// and the subtree membership map in shiftDeferredChrome are skipped: with N
// overlay layers that scan is O(N^2). Earlier entries keep their coordinates
// even when an immediate splice inside this build moved their `at` indices.
func (e *engine) shiftOutOfFlowBox(boxNode *box, deltaX, deltaY float64, chromeFrom int) {
	if deltaX == 0 && deltaY == 0 || boxNode == nil {
		return
	}

	if boxNode.opEnd >= boxNode.opStart {
		for k := boxNode.opStart; k <= boxNode.opEnd && k < len(e.ops); k++ {
			shiftOpX(&e.ops[k], deltaX)
			shiftOpY(&e.ops[k], deltaY)
		}
	}

	if chromeFrom < len(e.deferredChrome) {
		shiftDeferredChromeFrom(e.deferredChrome[chromeFrom:], deltaX, deltaY)
	}

	// Callers move boxNode itself. Descendants keep absolute canvas
	// coordinates, so they move with the parent.
	for _, child := range boxNode.children {
		shiftBoxGeometry(child, deltaX, deltaY)
	}
}

// shiftDeferredChromeFrom translates deferred chrome appended at or after
// chromeFrom by the out-of-flow delta. Split from shiftOutOfFlowBox so the
// subtree shift stays within the complexity budget.
func shiftDeferredChromeFrom(entries []chromeEntry, deltaX, deltaY float64) {
	for idx := range entries {
		for j := range entries[idx].ops {
			entries[idx].ops[j].X += deltaX
			entries[idx].ops[j].Y += deltaY
		}
	}
}

// markBoxSubtree returns the set of boxes in b's subtree (b included).
func markBoxSubtree(boxNode *box) map[*box]struct{} {
	inSubtree := make(map[*box]struct{}, countSubtreeBoxes(boxNode))

	var mark func(*box)
	mark = func(posX *box) {
		if posX == nil {
			return
		}

		inSubtree[posX] = struct{}{}

		for _, c := range posX.children {
			mark(c)
		}
	}
	mark(boxNode)

	return inSubtree
}

// countSubtreeBoxes counts the boxes in b's subtree (b included) without
// allocating, so markBoxSubtree can size its set exactly.
func countSubtreeBoxes(boxNode *box) int {
	if boxNode == nil {
		return 0
	}

	n := 1
	for _, c := range boxNode.children {
		n += countSubtreeBoxes(c)
	}

	return n
}

// recordAbsStaticY remembers where an out-of-flow child would have sat in
// flow (the running block offset when it was met), so an auto top/bottom keeps
// that static position once the containing block moves to the padding box.
func (e *engine) recordAbsStaticY(node *html.Node, curY float64) {
	if e.absStaticYs == nil {
		e.absStaticYs = make(map[*html.Node]float64)
	}

	e.absStaticYs[node] = curY
}

// recordAbsStatic is recordAbsStaticY for a box met inside a line, which also
// has its own static x.
func (e *engine) recordAbsStatic(node *html.Node, posX, posY float64) {
	if e.absStaticXs == nil {
		e.absStaticXs = make(map[*html.Node]float64)
	}

	e.absStaticXs[node] = posX
	e.recordAbsStaticY(node, posY)
}

// listStyleImageSrc returns the image target of a stored list-style-image. The
// cascade keeps the bare url() target, so a data: URI still holds its comma
// and must not go through the comma-splitting layer parser.
func listStyleImageSrc(stored string) string {
	trimmed := strings.TrimSpace(stored)
	if trimmed == "" || strings.Contains(strings.ToLower(trimmed), backgroundURLPrefix) {
		return backgroundImageSrc(stored)
	}

	if strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		return trimmed
	}

	return backgroundImageSrc(stored)
}
