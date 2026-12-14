package layout

import (
	"strings"
	"sync"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

const (
	cssTagA                      = "a"
	cssTagBR                     = "br"
	cssTagImg                    = "img"
	cssDisplayInline             = "inline"
	cssDisplayInlineBlock        = "inline-block"
	cssDisplayNone               = "none"
	cssWhiteSpaceNowrap          = "nowrap"
	cssWhiteSpacePre             = "pre"
	cssWhiteSpacePreWrap         = "pre-wrap"
	cssWhiteSpacePreLine         = "pre-line"
	textJustifyNone              = "none"
	textJustifyInterCharacter    = "inter-character"
	writingModeHorizontalTB      = "horizontal-tb"
	cssTextAlignJustify          = "justify"
	cssVerticalAlignBottom       = "bottom"
	cssVerticalAlignMiddle       = "middle"
	cssVerticalAlignTop          = "top"
	cssTextDecorationLineThrough = "line-through"
	cssTextDecorationUnderline   = "underline"
	cssTextDecorationOverline    = "overline"
	writingModeVerticalRL        = "vertical-rl"
	writingModeVerticalLR        = "vertical-lr"
	nonASCIIStart                = 0x80

	minInlinePairLen    = 2
	glueBaseEmFactor    = 2.5
	glueNowrapEmFactor  = 8
	inlineFitEpsilon    = 0.01
	floatClearEpsilon   = 0.5
	tailGapBaseFactor   = 2.5
	tailGapNarrowFactor = 3.5
	inlineHalfDivisor   = 2
)

// inlineItem is one atomic piece of inline content.
type inlineItem struct {
	text    string
	style   *ResolvedStyle
	w, h    float64 // text: run width + line height; image: placed size
	marginL float64 // leading horizontal margin (e.g. span margin-left)
	marginR float64 // trailing horizontal margin
	marginT float64 // leading vertical margin (atomic margin box)
	marginB float64 // trailing vertical margin (atomic margin box)
	// marginBaseline marks an atomic whose baseline is its bottom margin edge
	// (replaced elements and empty or overflow-clipping inline-blocks): the
	// margin box then sits entirely above the baseline. When false the
	// baseline is approximated by the bottom border edge, so the bottom
	// margin hangs below it (CSS 2.1 §10.8.1). sourceBaselineSet replaces
	// that border edge with a text baseline inside the border box.
	marginBaseline bool
	// sourceBaseline is the distance from the border-box top to the
	// baseline-source alignment point. It is used only when sourceBaselineSet
	// is true; the zero value keeps the border or margin edge above.
	sourceBaseline    float64
	sourceBaselineSet bool
	img               bool
	thumbImg          bool // img inside a collapsed wiki figure; outer frame owns L/R/T
	chrome            bool // text belongs to an inline element with its own decoration
	decorID           int  // owning inline element for box-decoration-break; 0 paints alone
	// Slice chrome (inline_slice_chrome.go): cutStart and cutEnd mark an item
	// that is not its element's first or last, noLeft and noRight are those
	// cuts as physical edges, and edgesCut records that the width was reduced.
	sliceChrome, cutStart, cutEnd bool
	noLeft, noRight, edgesCut     bool
	noSplit                       bool // vertical writing-mode run must remain one rotated line
	// Wrap-break flags (css-text-4 lite, wrap_break.go): the first/last item
	// of an element with wrap-before/after: avoid carry the boundary flags,
	// and every item of a wrap-inside: avoid group that fits one line carries
	// avoidInside so the packer keeps the group together.
	avoidBefore bool
	avoidAfter  bool
	avoidInside bool
	// bidiScoped marks an item owned by a unicode-bidi scope (embed, isolate,
	// override, plaintext). The run-order heuristic and reverseInlineRange
	// leave scoped runs alone; the scope owner already ordered them.
	bidiScoped bool
	imgRef     *imageRef
	// svgBox is the retained box of an inline-level <svg>. The line that
	// paints the item attributes its raster op to this box, so boxForID finds
	// the element and RestyleSVGPaint can replace the payload.
	svgBox     *box
	alt        string
	href       string
	forceBreak bool
	// block-in-inline: a laid-out block box whose ops live in
	// e.ops[opStart:opEnd] and need relocating when placed on a line.
	blockBox *box
	opStart  int
	opEnd    int
	// rubyAnnot marks a ruby annotation run stacked above (rubyUnder false)
	// or below (rubyUnder true) its base at half size. The run paints on a
	// stacked baseline (see rubyAnnotBaseline) and reserves its height in
	// lineMetrics instead of joining the baseline row.
	rubyAnnot bool
	rubyUnder bool
	// lineTop and lineBoxH are this item's line box in paint coordinates.
	// emitLineItems sets them so inline-sizing:stretch can grow the span
	// fill to that box after the glyphs are placed.
	lineTop  float64
	lineBoxH float64
}

func (e *engine) collectAndPrepareInlineItems(
	nodes []*html.Node, contentW float64, blockStyle *ResolvedStyle,
) []inlineItem {
	items := e.acquireInlineItems()

	oldMax := e.imgMaxW
	oldCB := e.inlineCBW

	if contentW > 0 {
		e.imgMaxW = contentW
		e.inlineCBW = contentW
	}

	e.collectInline(nodes, &items, blockStyle)
	e.imgMaxW = oldMax
	e.inlineCBW = oldCB

	if len(items) >= minInlinePairLen {
		items = squeezeInlineSpaces(items)
	}

	items = e.applyWhiteSpaceTrim(items, blockStyle)
	markSliceChrome(items)

	return items
}

// applyWhiteSpaceTrim discards block-edge whitespace for white-space-trim.
// discard-before trims the start, discard-after trims the end, discard-inner
// trims both (block-container subset). Leading and trailing force breaks
// (blank lines in pre) and whitespace-only runs are dropped; a surviving
// edge run keeps its ink but loses its leading or trailing spaces and tabs,
// with its measured width refreshed. Defaults ("", "none") return items
// untouched so existing fixtures do not move.
func (e *engine) applyWhiteSpaceTrim(items []inlineItem, blockStyle *ResolvedStyle) []inlineItem {
	if len(items) == 0 || blockStyle == nil {
		return items
	}

	trim := blockStyle.inlineText().WhiteSpaceTrim
	if trim == "" {
		return items
	}

	wantBefore := whiteSpaceTrimHas(trim, "discard-before") || whiteSpaceTrimHas(trim, "discard-inner")
	wantAfter := whiteSpaceTrimHas(trim, "discard-after") || whiteSpaceTrimHas(trim, "discard-inner")

	if !wantBefore && !wantAfter {
		return items
	}

	if wantBefore {
		items = trimInlineLeading(items, e)
	}

	if wantAfter {
		items = trimInlineTrailing(items, e)
	}

	return items
}

// trimInlineLeading drops leading blank breaks and whitespace-only runs, then
// strips leading spaces and tabs from the first ink run.
func trimInlineLeading(items []inlineItem, eng *engine) []inlineItem {
	for len(items) > 0 {
		first := &items[0]
		if first.forceBreak {
			items = items[1:]

			continue
		}

		if first.img || first.blockBox != nil || first.style == nil {
			return items
		}

		if strings.TrimSpace(first.text) == "" {
			items = items[1:]

			continue
		}

		trimmed := strings.TrimLeft(first.text, " \t")
		if trimmed != first.text {
			first.text = trimmed
			first.w = eng.inlineTextWidth(trimmed, first.style, first.chrome)
		}

		return items
	}

	return items
}

// trimInlineTrailing drops trailing blank breaks and whitespace-only runs,
// then strips trailing spaces and tabs from the last ink run.
func trimInlineTrailing(items []inlineItem, eng *engine) []inlineItem {
	for len(items) > 0 {
		last := &items[len(items)-1]
		if last.forceBreak {
			items = items[:len(items)-1]

			continue
		}

		if last.img || last.blockBox != nil || last.style == nil {
			return items
		}

		if strings.TrimSpace(last.text) == "" {
			items = items[:len(items)-1]

			continue
		}

		trimmed := strings.TrimRight(last.text, " \t")
		if trimmed != last.text {
			last.text = trimmed
			last.w = eng.inlineTextWidth(trimmed, last.style, last.chrome)
		}

		return items
	}

	return items
}

func (e *engine) injectBlockPseudos(boxNode *box, items []inlineItem) []inlineItem {
	if boxNode == nil || boxNode.node == nil || boxNode.style == nil || boxNode.kind != boxKindBlock {
		return items
	}

	// No content rule anywhere means neither probe can produce an item.
	if !e.hasPseudoContent() {
		return items
	}

	if item, ok := e.makeInflowPseudoItem(boxNode.node, pseudoBefore, *boxNode.style); ok {
		items = append([]inlineItem{item}, items...)
	}

	if item, ok := e.makeInflowPseudoItem(boxNode.node, pseudoAfter, *boxNode.style); ok {
		items = append(items, item)
	}

	return items
}

func (e *engine) makeInflowPseudoItem(
	node *html.Node, pseudoEl string, host ResolvedStyle,
) (inlineItem, bool) {
	if src := e.pseudoContentURL(node, pseudoEl); src != "" {
		if ref := e.resolveImage(src); ref != nil && ref.data != nil {
			return e.inflowPseudoImage(node, pseudoEl, host, ref)
		}
	}

	txt := e.pseudoContent(node, pseudoEl)

	if txt == "" {
		return inlineItem{}, false
	}

	pstyle := e.pseudoStyle(node, pseudoEl, host)
	if pstyle.Position == positionAbsolute || pstyle.Position == positionFixed {
		return inlineItem{}, false
	}

	item := e.textItem(txt, pstyle)
	e.enableInlineChrome(&item)

	return item, true
}

func (e *engine) inflowPseudoImage(
	node *html.Node, pseudoEl string, host ResolvedStyle, ref *imageRef,
) (inlineItem, bool) {
	pstyle := e.pseudoStyle(node, pseudoEl, host)
	if pstyle.Position == positionAbsolute || pstyle.Position == positionFixed {
		return inlineItem{}, false
	}

	imgW := e.scalePt(pxToPt(float64(ref.w)))
	imgH := e.scalePt(pxToPt(float64(ref.h)))

	if imgW <= 0 {
		imgW = e.scalePt(pstyle.FontSize)
	}

	if imgH <= 0 {
		imgH = e.scalePt(pstyle.FontSize)
	}

	return inlineItem{img: true, imgRef: ref, w: imgW, h: imgH, style: pstyle}, true
}

// layoutInlineFloats lays out inline content into line boxes and emits
// text/image ops. It returns the consumed height and records the first line's
// baseline on the box. When floats is non-nil, each line re-queries exclusion
// at its canvas Y so text widens again after a float ends mid-paragraph.
//
// The single-text-run fast path handles the common report cell (one text item
// that fits on one line) without the generic collector; every uncertain case
// falls back to layoutInlineFloatsGeneric.
func (e *engine) layoutInlineFloats(
	boxNode *box, nodes []*html.Node, contentW, contentX, lineY float64,
	floats *floatState,
) float64 {
	e.pushInlineDecorationBreak()
	defer e.popInlineDecorationBreak()

	if restore := e.applyTextFit(boxNode, nodes, contentW); restore != nil {
		defer restore()
	}

	if h, ok := e.layoutSingleTextRun(boxNode, nodes, contentW, contentX, lineY, floats); ok {
		return h
	}

	return e.layoutInlineFloatsGeneric(boxNode, nodes, contentW, contentX, lineY, floats)
}

// layoutInlineFloatsGeneric is the general inline collector and packer. The
// fast path calls it whenever any guard in layoutSingleTextRun is uncertain.
func (e *engine) layoutInlineFloatsGeneric(
	boxNode *box, nodes []*html.Node, contentW, contentX, lineY float64,
	floats *floatState,
) float64 {
	var blockStyle *ResolvedStyle
	if boxNode != nil {
		blockStyle = boxNode.style
	}

	// Sample a shape-outside contour across the line height, not just at the
	// line top (float.go band).
	if floats != nil && blockStyle != nil && (floats.leftShape != nil || floats.rightShape != nil) {
		prevBand := floats.band
		floats.band = e.lineHeightOf(blockStyle) * e.scale

		defer func() { floats.band = prevBand }()
	}

	items := e.collectAndPrepareInlineItems(nodes, contentW, blockStyle)
	defer e.releaseInlineItems(items)

	items = e.injectBlockPseudos(boxNode, items)

	if len(items) == 0 {
		return 0
	}

	leftY := lineY
	lineCount := 0
	clampLimit := 0

	if boxNode != nil && boxNode.style != nil {
		if boxNode.style.inlineText().LineClamp > 0 {
			clampLimit = boxNode.style.inlineText().LineClamp
		} else if boxNode.style.inlineText().MaxLines > 0 {
			clampLimit = boxNode.style.inlineText().MaxLines
		}
	}

	// continue: collapse and discard stop the line loop at the last line
	// that fits the height. They hide the rest, so no ellipsis is added.
	explicitClamp := clampLimit

	if limit := e.continueLineLimit(boxNode); limit > 0 && (clampLimit == 0 || limit < clampLimit) {
		clampLimit = limit
	}

	// Drop-cap: size leading initial-letter run, paint it, exclude beside it.
	var localFloats floatState
	if letter, rest, hasIL := e.prepareInitialLetter(items, blockStyle); hasIL {
		parentLH := e.surroundingLineHeight(blockStyle, letter[0].style) * e.scale
		if floats == nil {
			localFloats = newFloatState(contentX, contentW)
			localFloats.band = parentLH
			floats = &localFloats
		} else if floats.band <= 0 {
			floats.band = parentLH
		}

		e.placeInitialLetter(boxNode, blockStyle, letter, rest, contentX, leftY, parentLH, floats)
		items = rest
		if len(items) == 0 {
			sink := initialLetterSinkLines(letter[0].style)
			if sink < 1 {
				sink = 1
			}

			return parentLH * float64(sink)
		}
	}

	// text-wrap-style: balance narrows the break width per forced-break
	// segment (Blink ParagraphLineBreaker bisection), computed lazily when a
	// segment starts. text-wrap-style: pretty narrows the break width per
	// segment to avoid a short last line, using prettyLineWidth.
	balanceEligible := balanceCanApply(floats, clampLimit, blockStyle)
	prettyEligible := prettyCanApply(floats, clampLimit, blockStyle)
	avoidEligible := avoidShortCanApply(floats, clampLimit, blockStyle)
	balanceW := 0.0
	prettyW := 0.0
	avoidW := 0.0
	avoidSplitCount := -1

	var avoidSegPrefix []inlineItem

	// negBound is how far negative margins could pull a tail sum down. It lets
	// tailFits stop at the first line's worth of items instead of summing the
	// rest of the paragraph for every line. A mid-token split keeps margins only
	// at the outer edges, so a splice never raises it.
	negBound := negativeAdvanceBound(items)

	// shape-inside lite: the element's own content narrows to the inside
	// contour at each line Y before float exclusion runs (shape_inside.go).
	// nil when the element declared no usable shape: auto, a rejected token,
	// or a box without a definite content height.
	var inside *shapeExclusion

	if blockStyle != nil {
		inside = e.buildShapeInside(*blockStyle, boxNode, contentX, contentW)
	}

	stream := newInlineStream(items)
	var lineBuf [16]inlineItem
	line := lineBuf[:0]
	isFirstItem := true
	afterForceBreak := false
	prevAvoidInside := false
	consecHyphenLines := 0

	for stream.more() {
		lineX, lineW := e.lineBounds(floats, inside, contentX, contentW, leftY)

		if isFirstItem && boxNode != nil && boxNode.style != nil {
			indent := e.insideMarkerIndent(boxNode)
			if boxNode.style.inlineText().TextIndent != 0 && !boxNode.indentSpent {
				indent += e.scalePt(boxNode.style.inlineText().TextIndent)
			}

			if indent != 0 {
				lineX += indent
				lineW -= indent

				if lineW < 0 {
					lineW = 0
				}
			}
		}

		lineX, lineW = e.linePaddingInset(boxNode, lineX, lineW)

		// Short remaining tail beside a float: if it fits as one full-width
		// line under the float, drop there instead of leaving an orphan in
		// the narrow column (e.g. wiki "big time."[71] left of a thumb).
		leftY, lineX, lineW = e.preferClearForTailStream(
			&stream, isFirstItem, lineX, lineW, contentX, contentW, leftY, floats, inside, negBound,
		)

		atSegStart := isFirstItem || afterForceBreak
		if balanceEligible && atSegStart {
			seg := stream.segmentFrom(nil)
			balanceW = e.balanceSegmentWidth(seg, 0, contentW)
		}

		if prettyEligible && atSegStart {
			seg := stream.segmentFrom(nil)
			prettyW = prettyLineWidth(seg, contentW, pxToPt(1)*e.scale)
		}

		// Pack width: a balanced or pretty segment re-breaks at the narrowed
		// width, while alignment keeps the full line width (Chrome overrides
		// only the line breaker's available width).
		breakW := lineW
		if balanceW > 0 && breakW > balanceW {
			breakW = balanceW
		}

		if prettyW > 0 && breakW > prettyW {
			breakW = prettyW
		}

		// text-wrap-style: avoid-short-last-line narrows the break width per
		// segment to pull a word down from a short orphan tail, using
		// avoidShortLineWidth. Kept separate from the balance/pretty branches
		// above so those widths stay untouched.
		if atSegStart {
			avoidSegPrefix = avoidSegPrefix[:0]
			avoidSplitCount = -1
		}

		if avoidEligible {
			// The result is the same for every line of a segment, so pack it
			// once. A split that changes the item count recomputes it.
			if avoidSplitCount != stream.splits {
				avoidSplitCount = stream.splits
				avoidW = avoidShortLineWidth(
					stream.segmentFrom(avoidSegPrefix), contentW, pxToPt(1)*e.scale,
				)
			}

			if avoidW > 0 && breakW > avoidW {
				breakW = avoidW
			}
		}

		// Pack one line under current exclusion width.
		lastLikely := stream.tailFits(breakW+1e-6, negBound)

		blockHyphen := true
		limitLast := false

		if blockStyle != nil {
			if hyphenateLimitLastBlocks(blockStyle, lastLikely) {
				blockHyphen = false
			}

			if hyphenateLimitLastBlocks(blockStyle, true) {
				limitLast = true
			}

			if blockStyle.inlineText().HyphenateLimitLines >= 0 &&
				consecHyphenLines >= blockStyle.inlineText().HyphenateLimitLines {
				blockHyphen = false
			}
		}

		line = line[:0]
		packedLine, packedX, packedW, packedY := e.packInlineLineStream(
			&stream, line, prevAvoidInside, lineX, breakW, leftY, contentX, contentW, floats, inside, blockHyphen, limitLast,
		)
		line = packedLine
		leftY = packedY

		// A balanced or pretty segment keeps the full line width for
		// alignment; the packer can only narrow lineW for active floats,
		// which both modes already opted out of.
		if balanceW == 0 && prettyW == 0 {
			lineX, lineW = packedX, packedW
		}

		afterForceBreak = false

		if stream.more() && stream.peek().forceBreak {
			prevAvoidInside = stream.pop().avoidInside // consume br
			afterForceBreak = true
		}

		if len(line) == 0 {
			// Single unbreakable item wider than line: still emit it.
			if !afterForceBreak && stream.more() && !stream.peek().forceBreak {
				line = append(line, stream.pop())
			} else {
				isFirstItem = false

				continue
			}
		}

		isFirstItem = false
		if !afterForceBreak && len(line) > 0 {
			prevAvoidInside = line[len(line)-1].avoidInside
		}

		if avoidEligible {
			avoidSegPrefix = append(avoidSegPrefix, line...)
		}

		lineCount++
		lastLine := !stream.more() || (clampLimit > 0 && lineCount >= clampLimit)
		firstLine := lineCount == 1

		if clampLimit > 0 && clampLimit == explicitClamp && lineCount >= clampLimit && stream.more() {
			if marker := blockEllipsisMarker(boxNode.style); len(line) > 0 && line[len(line)-1].text != "" && marker != "" {
				// A space left by wrapping would sit between the last word and the marker.
				line[len(line)-1].text = strings.TrimRight(line[len(line)-1].text, " ") + marker
			}
		}

		if lineEndsWithHyphen(line) {
			consecHyphenLines++
		} else {
			consecHyphenLines = 0
		}

		leftY += e.emitLine(boxNode, line, 0, len(line), lineW, lineX, leftY, lastLine, firstLine)

		if boxNode != nil {
			boxNode.indentSpent = true
		}

		if clampLimit > 0 && lineCount >= clampLimit {
			break
		}
	}

	return leftY - lineY
}

const maxPooledInlineItems = 256

// acquireInlineItems returns a reusable temporary item slice for one inline
// formatting context. Nested contexts consume separate entries from the same
// engine-local stack.
const initialInlineItemCapacity = 32

var (
	inlineItemGlobalPool = sync.Pool{}
	inlineItemHdrPool    = sync.Pool{}
)

func getGlobalInlineItems() []inlineItem {
	if hdr, ok := inlineItemGlobalPool.Get().(*[]inlineItem); ok {
		s := *hdr
		*hdr = nil
		inlineItemHdrPool.Put(hdr)

		return s[:0]
	}

	return make([]inlineItem, 0, initialInlineItemCapacity)
}

func putGlobalInlineItems(items []inlineItem) {
	if cap(items) == 0 || cap(items) > maxPooledInlineItems {
		return
	}

	hdr, ok := inlineItemHdrPool.Get().(*[]inlineItem)
	if !ok {
		hdr = new([]inlineItem)
	}

	*hdr = items[:0]
	inlineItemGlobalPool.Put(hdr)
}

func (e *engine) acquireInlineItems() []inlineItem {
	if n := len(e.inlineItemPool); n > 0 {
		items := e.inlineItemPool[n-1]
		e.inlineItemPool = e.inlineItemPool[:n-1]

		return items[:0]
	}

	return getGlobalInlineItems()
}

// releaseInlineItems returns a temporary item slice to the engine-local pool.
// Very large contexts are left for GC so one pathological line cannot pin a
// large backing array for the rest of the document.
func (e *engine) releaseInlineItems(items []inlineItem) {
	if cap(items) == 0 || cap(items) > maxPooledInlineItems {
		return
	}

	clear(items)
	e.inlineItemPool = append(e.inlineItemPool, items[:0])
}

// lineBounds returns the line origin and width under the inside contour and
// float exclusion at y. The element's own shape-inside interval (inside,
// shape_inside.go) narrows the line first; active floats then narrow it
// further, and a float with a shape-outside contour uses that contour's
// per-line interval instead of the rectangular margin box.
//
// floatState.exclusion reports the untouched content box when no float
// intrudes at y, so the intersection runs only when a float actually narrows
// the line. That keeps an inside span free to reach into its
// padding/border/margin reference box on float-free lines and keeps this
// path mathematically identical to plain float exclusion when inside is nil.
func (e *engine) lineBounds(
	floats *floatState, inside *shapeExclusion, contentX, contentW, lineY float64,
) (float64, float64) {
	if floats == nil && inside == nil {
		return contentX, contentW
	}

	lineX, lineW := insideSpanAt(inside, contentX, contentW, lineY)

	if floats != nil {
		exX, exW := floats.exclusion(contentX, contentW, 0, lineY)
		if exX != contentX || exW != contentW {
			lineX, lineW = intersectSpans(lineX, lineW, exX, exW)
		}
	}

	if lineW < 0 {
		lineW = 0
	}

	return lineX, lineW
}

// maybeSplitOverflow splits an unbreakable text item that would overflow the
// current line; returns the replacement items, or nil when no split applies.
func (e *engine) maybeSplitOverflow(item inlineItem, lineW, lineAdv, contentW float64) []inlineItem {
	if item.img || item.blockBox != nil || item.text == "" {
		return nil
	}

	if item.noSplit {
		return nil
	}

	room := lineW - lineAdv
	if room < 0 {
		room = 0
	}

	restW := contentW
	if restW < lineW {
		restW = lineW
	}

	return e.breakOverflowItem(item, room, lineW, restW, lineAdv == 0)
}

// glueLimit returns the max advance that may stick to the current line for
// the item pair: nowrap clusters (multi-cite / IPA fragments) may glue more.
func glueLimit(prev, cur inlineItem, emSize float64) float64 {
	limit := emSize * glueBaseEmFactor

	if isNowrapCluster(prev, cur) {
		limit = emSize * glueNowrapEmFactor // multi-cite / IPA fragments
	}

	return limit
}

// isNowrapCluster reports that both items are white-space:nowrap runs that
// must stay together on one line.
func isNowrapCluster(a, b inlineItem) bool {
	return a.style.WhiteSpace == cssWhiteSpaceNowrap && b.style.WhiteSpace == cssWhiteSpaceNowrap
}

// clearFloatBelow drops the current (empty) line below active floats when it
// is too narrow for the next item; returns (lineY, lineX, lineW, retry) to
// match the call site assignment order.
func (e *engine) clearFloatBelow(
	lineX, lineW, lineY, adv, contentX, contentW float64,
	floats *floatState, inside *shapeExclusion,
) (float64, float64, float64, bool) {
	if floats == nil || adv <= lineW || lineW >= contentW-0.5 {
		return lineY, lineX, lineW, false
	}

	next := floats.clearY(lineY)
	if next <= lineY+0.5 {
		return lineY, lineX, lineW, false
	}

	nextX, nextW := e.lineBounds(floats, inside, contentX, contentW, next)
	// Retry this item at the new Y (do not advance i).
	if nextW >= contentW-0.5 || adv <= nextW {
		return next, nextX, nextW, true
	}

	// Still too narrow (e.g. both sides floated) — emit anyway.
	return next, nextX, nextW, false
}

// breakOverflowItem splits a text item that cannot fit in remainW on the
// current line (or in fullLineW alone). Returns nil when no split is needed
// or allowed; otherwise a sequence of items that replace the original.
// restLineW is the width used for chunks after the first (typically the BFC
// content width so fragments reflow full-width after a float ends).
//
// Policy (generic, not site-specific):
//   - word-break:break-all / overflow-wrap:anywhere → fill remainW, any grapheme
//   - overflow-wrap:break-word → soft then grapheme, but only when the token is
//     wider than a full line (CSS: do not mid-break a word that fits the next line)
//   - white-space:nowrap → never split
//   - otherwise emergency-split when the token alone exceeds fullLineW so
//     paint cannot run past the content box (print engines commonly do this)
func (e *engine) breakOverflowItem(
	item inlineItem, remainW, fullLineW, restLineW float64,
	aloneOnLine bool,
) []inlineItem {
	if item.img || item.blockBox != nil || item.forceBreak || item.text == "" {
		return nil
	}

	pol := wordBreakOf(item.style)
	if pol == breakNever {
		return nil
	}

	adv := item.marginL + item.w + item.marginR
	// Nothing to do when the whole item fits on this line.
	if adv <= remainW+inlineFitEpsilon {
		return nil
	}

	if !allowMidTokenBreak(pol, adv, fullLineW+inlineFitEpsilon, aloneOnLine) {
		return nil
	}

	// overflow-wrap:normal never breaks inside a word. A token with URL-style
	// punctuation still splits at those points, which are real break
	// opportunities (after "/", "?", "&" and the like).
	if pol == breakNormal && !hasURLSoftBreak(item.text) && !hasCJKBreakRune(item.text) {
		return nil
	}

	firstRoom, restRoom, ok := breakRooms(remainW, fullLineW, restLineW, item.marginL, item.marginR, aloneOnLine)
	if !ok {
		return nil
	}

	chunks := e.breakToken(item.text, item.style, firstRoom, restRoom)
	if len(chunks) <= 1 {
		return nil
	}

	return e.chunkParts(item, chunks)
}

// allowMidTokenBreak applies the CSS wrapping policy to decide whether the
// token may be split mid-word on the current line instead of wrapping whole.
func allowMidTokenBreak(pol wordBreakPolicy, adv, fullLineW float64, aloneOnLine bool) bool {
	if pol == breakKeepAll {
		return false
	}

	tokenExceedsLine := adv > fullLineW
	// Mid-line: a normal / break-word token that fits a full next line must
	// wrap whole — not mid-break into a tight remainW (captions: "International").
	if pol != breakAll && !tokenExceedsLine {
		return false
	}
	// Emergency path (overflow-wrap:normal): only when alone on the line and
	// the token is wider than that line.
	if pol == breakNormal {
		return aloneOnLine && tokenExceedsLine
	}

	return true
}

// breakRooms computes the usable widths for the first and subsequent chunks
// of a split token, or reports that splitting is not viable.
func breakRooms(
	remainW, fullLineW, restLineW, marginL, marginR float64,
	aloneOnLine bool,
) (float64, float64, bool) {
	// Width available for the first chunk of text (exclude leading margin once).
	firstRoom := remainW - marginL
	if firstRoom < 1 {
		// No room on this line — let the outer packer wrap to the next line
		// unless we are already alone (then force a progressive split).
		if !aloneOnLine {
			return 0, 0, false
		}

		firstRoom = fullLineW - marginL - marginR
	}

	if firstRoom < 1 {
		firstRoom = fullLineW
	}

	if firstRoom < 1 {
		return 0, 0, false
	}

	if restLineW < fullLineW {
		restLineW = fullLineW
	}

	restRoom := restLineW - marginL - marginR
	if restRoom < 1 {
		restRoom = restLineW
	}

	if restRoom < 1 {
		return 0, 0, false
	}

	return firstRoom, restRoom, true
}

// chunkParts builds the replacement items for a split token, zeroing the
// margins on fragments that are not at the token's outer edge.
func (e *engine) chunkParts(item inlineItem, chunks []string) []inlineItem {
	out := make([]inlineItem, 0, len(chunks))

	for idx, chunk := range chunks {
		part := item
		part.text = chunk
		part.w = e.inlineTextWidth(chunk, item.style, item.chrome)

		if idx > 0 {
			part.marginL = 0
		}

		if idx < len(chunks)-1 {
			part.marginR = 0
		}

		out = append(out, part)
	}

	markSplitEdges(out)

	return out
}

// breakToken splits s into chunks that each fit firstMax (first piece) then
// restMax under wordBreakOf(st). Shared by inline overflow packing; soft-mode
// selection lives only here (and softModeOf) so measure and pack cannot drift.
func (e *engine) breakToken(cssSheet string, sty *ResolvedStyle, firstMax, restMax float64) []string {
	if cssSheet == "" || sty == nil {
		return nil
	}

	pol := wordBreakOf(sty)
	if pol == breakNever {
		return []string{cssSheet}
	}

	return e.splitTextToWidth(cssSheet, sty, firstMax, restMax, softModeOf(pol))
}

// softBreakMode selects where splitTextToWidth may insert breaks inside a token.
//
// Intent: softBreakNone is intentionally the zero value. It is the narrowest
// mode (grapheme-only splits), so an uninitialized mode never introduces
// emergency URL/hyphen breaks a caller did not ask for; the only producer
// (softModeOf) returns an explicit member.
type softBreakMode int

const (
	softBreakNone softBreakMode = iota // grapheme only (word-break:break-all)
	softBreakURL                       // emergency: / ? & = # % : etc. (not hyphen)
	softBreakWord                      // overflow-wrap:break-word: URL + hyphen + underscore
)

// splitTextToWidth breaks s into substrings that each fit max widths.
// firstMax is for the first chunk (remaining space on the current line);
// restMax is for subsequent chunks (full line content width).
func (e *engine) splitTextToWidth(
	text string, style *ResolvedStyle, firstMax, restMax float64, mode softBreakMode,
) []string {
	if text == "" || style == nil {
		return nil
	}

	if isASCIIText(text) {
		return e.splitTextToWidthASCII(text, style, firstMax, restMax, mode)
	}

	runes := []rune(text)

	var chunks []string

	for len(runes) > 0 {
		limit := restMax
		if len(chunks) == 0 && firstMax > 0 {
			limit = firstMax
		}

		if limit < 1 {
			limit = restMax
		}
		// Find the longest prefix that fits limit.
		node := e.fittingPrefix(runes, limit, style)
		// Prefer a soft wrap opportunity near the end of the fitting prefix
		// so URLs break after "/" etc. rather than mid-token when possible.
		if mode != softBreakNone && node < len(runes) && node > 1 {
			if soft := lastSoftBreak(runes[:node], mode); soft > 0 {
				node = soft
			}

			// line-break strict/loose/normal/auto (text_lines_tail.go):
			// keep the chunk end off a forbidden break. The grapheme path
			// (softBreakNone) is break-all/anywhere and stays unconditional.
			node = lineBreakAdjustChunk(style, runes, node)
		}

		chunks = append(chunks, string(runes[:node]))
		runes = runes[node:]
	}

	return chunks
}

// fittingPrefix returns the rune count of the longest prefix of runes that
// fits within limit using the style's font-size. Takes at least 1 rune so
// we always make progress.
func (e *engine) fittingPrefix(runes []rune, limit float64, style *ResolvedStyle) int {
	if style == nil {
		return 1
	}

	node := 0
	width := 0.0

	for node < len(runes) {
		// measureRuneFace avoids per-rune string(r) allocations.
		rowW := e.measureRuneFace(runes[node], style)
		if node > 0 && width+rowW > limit+0.01 {
			break
		}
		// Always take at least one rune so we make progress.
		if node == 0 && rowW > limit+0.01 {
			return 1
		}

		width += rowW
		node++
	}

	if node <= 0 {
		return 1
	}

	return node
}

// lastSoftBreak returns a split index after a soft-wrap character near the
// end of runes, or 0 if none is suitable (keep at least 1 rune on each side).
func lastSoftBreak(runes []rune, mode softBreakMode) int {
	for i := len(runes) - 1; i >= 1; i-- {
		if isSoftWrapRune(runes[i-1], mode) {
			return i
		}
	}

	return 0
}

// hasURLSoftBreak reports whether s holds a rune that is a break opportunity
// in the emergency URL mode.
// hasCJKBreakRune reports ideographs, kana or Hangul, which have a break
// opportunity between each character even under word-break:normal.
func hasCJKBreakRune(s string) bool {
	for _, r := range s {
		if r >= 0x3040 && r <= 0x9fff || r >= 0xac00 && r <= 0xd7a3 || r >= 0xff00 && r <= 0xffef {
			return true
		}
	}

	return false
}

func hasURLSoftBreak(s string) bool {
	for _, r := range s {
		if isSoftWrapRune(r, softBreakURL) {
			return true
		}
	}

	return false
}

func isSoftWrapRune(r rune, mode softBreakMode) bool {
	switch r {
	case '/', '\\', '?', '&', '=', '%', '#', ':', ';', ',', '+', '~', '@',
		'!', '*', '(', ')', '[', ']', '{', '}':
		return true
	case '-', '_', '.':
		// Hyphen/underscore/dot: only for overflow-wrap soft breaks, not pure
		// emergency (keeps "inner-a" / file names intact when slightly tight).
		return mode == softBreakWord
	}

	return false
}

func hidesPaint(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	switch style.Visibility {
	case overflowHidden, borderCollapseValue:
		return true
	default:
		return false
	}
}

// emitLine renders items[start:end) as one line and returns its height.
// lastLine is true for the final line of the inline formatting context (used
// so text-align:justify leaves the last line start-aligned). firstLine gates
// text-box-trim on the block's first line box.
func (e *engine) emitLine(
	boxNode *box, items []inlineItem, start, end int,
	availW, startX, lineY float64, lastLine, firstLine bool,
) float64 {
	line := items[start:end]
	if len(line) == 0 {
		return 0
	}

	// trim trailing whitespace of the last run
	e.trimTrailingSpace(line)

	if !firstLine {
		e.trimLeadingSpace(line)
	}

	var blockStyle *ResolvedStyle
	if boxNode != nil {
		blockStyle = boxNode.style
	}

	textAlign := floatLeft

	if blockStyle != nil {
		if blockStyle.positioning().Direction == cssDirectionRTL {
			textAlign = "right"
		}

		if blockStyle.TextAlign != "" {
			textAlign = blockStyle.TextAlign
		}
	}

	if lastLine && blockStyle != nil &&
		blockStyle.inlineText().TextAlignLast != "" && blockStyle.inlineText().TextAlignLast != "auto" {
		textAlign = blockStyle.inlineText().TextAlignLast
	}

	// text-justify:none disables justification even when text-align asks for
	// it (Chrome 143 justifies nothing and start-aligns the line).
	if textAlign == cssTextAlignJustify && textJustifyMode(blockStyle) == textJustifyNone {
		if blockStyle != nil && blockStyle.positioning().Direction == cssDirectionRTL {
			textAlign = floatRight
		} else {
			textAlign = floatLeft
		}
	}

	// A vertical-rl block advances columns right-to-left, so a single column
	// anchors at the content box's right edge. text-align along the vertical
	// axis is not implemented; justify keeps the shared path.
	if blockStyle != nil &&
		blockStyle.positioning().WritingMode == writingModeVerticalRL && textAlign != cssTextAlignJustify {
		textAlign = floatRight
	}

	e.cutSliceEdges(line)

	// Coalesce adjacent same-style text runs into one op so text and image
	// paint advances match layout (avoids word-by-word gaps). Skip when
	// justifying — gaps are distributed between word items. Legacy
	// -webkit-box keeps items separate so pack backgrounds stay distinct.
	if textAlign != cssTextAlignJustify && (blockStyle == nil || !blockStyle.flex().IsWebkitBox) {
		line = e.coalesceTextItems(line)
	}

	trimStart, trimEnd := textBoxTrimFlags(blockStyle, firstLine, lastLine)
	lineH, baseline := e.lineMetrics(line, lineY, blockStyle, trimStart, trimEnd)

	totalW := 0.0
	for i := range line {
		totalW += line[i].marginL + line[i].w + line[i].marginR
	}

	// text-justify:inter-character distributes the slack between every
	// character as extra letter spacing (Chrome 143 fills the line even
	// without word separators). The expansion updates the cloned item
	// styles and widths in place; the later word-gap path then sees no
	// remaining slack for this mode.
	if textAlign == cssTextAlignJustify && textJustifyMode(blockStyle) == textJustifyInterCharacter {
		totalW = e.applyInterCharJustify(line, availW, totalW, lastLine, blockStyle)
	}

	hang := 0.0
	trimLead := 0.0

	if len(line) > 0 && line[0].style != nil && line[0].text != "" {
		hang = e.hangingPunctuationFirstWidth(line[0].style, line[0].text)
		trimLead = e.textSpacingTrimLeading(line[0].style, line[0].text)
	}

	hangTrail := 0.0
	trimTrail := 0.0

	if len(line) > 0 {
		last := &line[len(line)-1]
		if last.style != nil && last.text != "" && !last.img && last.blockBox == nil {
			hangTrail = e.hangingPunctuationTrailingWidth(last.style, last.text, lastLine)
			trimTrail = e.textSpacingTrimTrailing(last.style, last.text)
		}
	}

	alignW := totalW - hang - trimLead - hangTrail - trimTrail
	if alignW < 0 {
		alignW = 0
	}

	leftX, justifyGap := e.lineOriginAndGap(textAlign, startX, availW, alignW, line, lastLine, blockStyle)
	leftX -= hang + trimLead

	e.emitLineItems(boxNode, line, leftX, baseline, lineH, lineY, justifyGap)

	if boxNode != nil && boxNode.firstBaseline == 0 {
		boxNode.firstBaseline = baseline
	}

	if boxNode != nil {
		boxNode.lastBaseline = baseline
	}

	return lineH
}

// emitLineItems paints each item of a line at the given baseline, flushing
// the accumulated underline run when the styling changes.
func (e *engine) emitLineItems(boxNode *box, line []inlineItem, leftX, baseline, lineH, lineY, justifyGap float64) {
	var und undRun

	for idx := range line {
		item := &line[idx]
		item.lineTop, item.lineBoxH = lineY, lineH

		if item.forceBreak || item.style == nil {
			continue
		}

		leftX += item.marginL

		if hidesPaint(item.style) {
			leftX = e.emitHiddenInlineItem(
				boxNode, item, leftX, lineY, lineH, baseline, justifyGap,
				idx < len(line)-1 && isJustifyGapAfter(*item), &und,
			)

			continue
		}

		itemX := leftX
		blendScope := inlineBlendScope{prevBlend: "", prevGroup: nil, prevOwner: nil, markStart: -1, endMark: -1}
		pushedBlend := inlineBlendWork(item.style)
		if pushedBlend {
			blendScope = e.pushInlineBlend(item.style)
		}

		opsBefore := len(e.ops)

		switch {
		case item.blockBox != nil:
			leftX = e.emitInlineBlock(
				boxNode, item, leftX, lineY, lineH, baseline, justifyGap, idx < len(line)-1, &und,
			)
		case item.img:
			leftX = e.emitInlineImage(
				boxNode, item, leftX, lineY, lineH, baseline, justifyGap, idx < len(line)-1, &und,
			)
		default:
			// Ruby annotations paint on their stacked baseline (top of the
			// line box when over, bottom when under) instead of the base
			// baseline. Horizontal overlay already rode in on the collector
			// margins, so only the baseline changes here.
			paintBaseline := baseline
			if item.rubyAnnot {
				paintBaseline = e.rubyAnnotBaseline(item, lineY, lineH)
			}

			leftX = e.emitInlineText(boxNode, item, leftX, paintBaseline, justifyGap, idx < len(line)-1, &und)
		}

		if item.blockBox == nil {
			e.shiftInlineRelative(item.style, opsBefore, item.img)
		}

		if pushedBlend {
			e.popInlineBlend(&blendScope)
		}

		if blendScope.markStart >= 0 {
			e.patchGroupMark(blendScope.markStart, itemX, lineY, item.w, lineH)
			e.patchGroupMark(blendScope.endMark, itemX, lineY, item.w, lineH)
		}
	}

	und.flush(e)
}

// emitHiddenInlineItem keeps a hidden atomic inline's box in the tree while
// skipping its paint, then advances leftX past its margins. Dropping the box
// would make a visibility toggle add or remove boxes without moving anything,
// so the subtree splice sees a shape change at identical geometry (block
// children already attach unconditionally). It returns the advanced leftX.
func (e *engine) emitHiddenInlineItem(
	boxNode *box, item *inlineItem, leftX, lineY, lineH, baseline, justifyGap float64,
	justifyNext bool, und *undRun,
) float64 {
	und.flush(e)

	if item.blockBox != nil {
		e.placeInlineBlock(boxNode, item, leftX, lineY, lineH, baseline)
	}

	leftX += item.w + item.marginR

	if justifyNext {
		leftX += justifyGap
	}

	return leftX
}

// inlineBlendScope captures one inline item's enclosing compositing state.
type inlineBlendScope struct {
	prevBlend string
	prevGroup *BlendGroup
	prevOwner *ResolvedStyle
	markStart int
	endMark   int
}

// pushInlineBlend enters the compositing scope of one inline item. Inline
// items do not get their own box-layout pushZ call, so masks, isolation, and
// mix-blend-mode must be scoped while their text and decorations are emitted.
// popInlineBlend restores the previous blend mode, group, and owner.
func (e *engine) pushInlineBlend(style *ResolvedStyle) inlineBlendScope {
	// Fast path: an item with no inline compositing field cannot open a group,
	// and with no enclosing group there is no state to restore. Return before
	// the scope setup and the style-record copy in maskGroupRequested.
	if !e.inlineBlendScopeActive(style) {
		return inlineBlendScope{prevBlend: "", prevGroup: nil, prevOwner: nil, markStart: -1, endMark: -1}
	}

	scope := inlineBlendScope{
		prevBlend: e.blendMode,
		prevGroup: e.blendGroup,
		prevOwner: e.blendGroupOwner,
		markStart: -1,
		endMark:   -1,
	}
	// The block's own group already owns its inherited inline runs; opening a
	// second group for the same element would emit a duplicate nested form.
	if !e.inlineBlendOpensGroup(style) {
		return scope
	}

	mode := nonNormalBlendMode(style.effects().MixBlendMode)

	hasMask := maskGroupRequested(style)

	e.nextGroupID++

	e.blendGroup = &BlendGroup{
		ID:             e.nextGroupID,
		Mode:           mode,
		BackdropFilter: style.effects().BackdropFilter,
		Filter:         style.effects().Filter,
		Isolate:        true,
		Parent:         e.blendGroup,
		Mask:           nil,
	}
	if hasMask {
		e.attachMaskDescriptors(e.blendGroup, style)
	}

	e.blendGroupOwner = style

	e.applyBlendMode(style, mode)

	scope.markStart = e.addGroupMark(e.blendGroup, groupMarkBegin)

	return scope
}

// inlineBlendScopeActive reports whether an item or an enclosing group needs
// the compositing state captured before the item paints.
func (e *engine) inlineBlendScopeActive(style *ResolvedStyle) bool {
	return inlineBlendWork(style) || e.blendGroup != nil ||
		e.blendGroupOwner != nil || e.blendMode != ""
}

// inlineBlendOpensGroup reports whether style opens a compositing group under
// the current engine state. A nil style never does, and the block's own group
// already owns the style's inherited inline runs.
func (e *engine) inlineBlendOpensGroup(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	if e.blendGroup != nil && e.blendGroupOwner == style {
		return false
	}

	if nonNormalBlendMode(style.effects().MixBlendMode) != "" {
		return true
	}

	return style.effects().Isolation == unicodeBidiIsolate ||
		maskGroupRequested(style) || hasBackdropFilter(style.effects().BackdropFilter) ||
		hasFilter(style.effects().Filter)
}

// inlineBlendWork reports whether an item's style can request an inline
// compositing group. It is the cheap gate for pushInlineBlend: a false result
// proves the function would return its scope without touching engine state.
// A mask value of "none" reports true here and is rejected by the precise
// check after the scope is set up; this gate only needs to be conservative.
func inlineBlendWork(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	if style.effects().MixBlendMode != "" && style.effects().MixBlendMode != blendNormal {
		return true
	}

	if style.effects().Isolation == unicodeBidiIsolate ||
		maskImageEnabled(style.effects().MaskImage) || maskBorderEnabled(style.effects().MaskBorderSource) {
		return true
	}

	return hasBackdropFilter(style.effects().BackdropFilter) || hasFilter(style.effects().Filter)
}

func nonNormalBlendMode(mode string) string {
	if mode == blendNormal {
		return ""
	}

	return mode
}

func (e *engine) applyBlendMode(style *ResolvedStyle, mode string) {
	if style.effects().Isolation == unicodeBidiIsolate {
		e.blendMode = ""
	}

	if mode != "" {
		e.blendMode = mode
	}
}

// popInlineBlend closes the inline item's group (balanced markers) and
// restores the enclosing scope.
func (e *engine) popInlineBlend(scope *inlineBlendScope) {
	if scope.markStart >= 0 {
		scope.endMark = e.addGroupMark(e.blendGroup, groupMarkEnd)
	}

	e.blendMode = scope.prevBlend
	e.blendGroup = scope.prevGroup
	e.blendGroupOwner = scope.prevOwner
}

// trimTrailingSpace drops trailing whitespace from the last run of a line.
// Only ASCII spaces are trimmed; each one contributes exactly its per-rune
// measured width (advance + letter-spacing), so the width is adjusted by
// subtraction instead of re-measuring the whole run.
func (e *engine) trimTrailingSpace(line []inlineItem) {
	if len(line) == 0 || line[len(line)-1].img {
		return
	}

	last := &line[len(line)-1]
	trimmed := strings.TrimRight(last.text, " ")

	if trimmed != last.text {
		spaceCount := len(last.text) - len(trimmed)
		last.text = trimmed
		last.w -= float64(spaceCount) * e.measureRuneFace(' ', last.style)
	}
}

// trimLeadingSpace drops collapsible spaces a wrap left at the start of a
// continuation line, e.g. the space between an inline <code> and the text
// after it when the break falls right behind the <code>. Preserved
// whitespace (pre, pre-wrap) keeps them.
func (e *engine) trimLeadingSpace(line []inlineItem) {
	if len(line) == 0 || line[0].img {
		return
	}

	first := &line[0]
	if first.style == nil || first.style.WhiteSpace == cssWhiteSpacePre || first.style.WhiteSpace == cssWhiteSpacePreWrap {
		return
	}

	trimmed := strings.TrimLeft(first.text, " ")
	if trimmed != first.text {
		spaceCount := len(first.text) - len(trimmed)
		first.text = trimmed
		first.w -= float64(spaceCount) * e.measureRuneFace(' ', first.style)
	}
}

// lineMetrics returns the height of a line and the Y of its baseline.
// block + trimStart/trimEnd apply CSS text-box-trim / text-box-edge on the
// first and last line of a block container.
func (e *engine) lineMetrics(
	line []inlineItem, lineY float64, block *ResolvedStyle, trimStart, trimEnd bool,
) (float64, float64) {
	maxAscent, maxDescent := 0.0, 0.0
	rubyOverH, rubyUnderH := 0.0, 0.0
	edgeStyle := block

	// Every line box carries the block's strut: a zero-width inline box with
	// the block's font and line-height (CSS 2.1 §10.8.1). It is what keeps an
	// empty inline-block on the baseline and what gives an atomic-only line
	// its descent below the atomic margin box.
	if block != nil {
		maxAscent, maxDescent = e.strutMetrics(block, trimStart, trimEnd)
	}

	for i := range line {
		item := &line[i]
		if item.forceBreak || item.style == nil {
			continue
		}

		if item.img || item.blockBox != nil {
			ascent, descent := e.atomicInlineAlign(item)
			if ascent > maxAscent {
				maxAscent = ascent
			}

			if descent > maxDescent {
				maxDescent = descent
			}

			continue
		}

		// Ruby annotations stack outside the base row: reserve their height
		// above or below instead of joining the baseline max. Inter-character
		// runs never carry the flag and keep the normal path.
		if rubyStackReserve(item, &rubyOverH, &rubyUnderH) {
			continue
		}

		ascent, descent := e.inlineFontMetrics(item.text, item.style)
		lh := e.lineHeightOf(item.style) * e.scale

		// Negative half-leading is legal: an explicit line-height smaller
		// than the glyphs shrinks the line box and lets them overflow
		// (Chrome 143 on case-30's line-height:1 items).
		extra := (lh - ascent - descent) / inlineHalfDivisor

		face := e.faceFor(item.style)
		metricStyle := item.style

		if edgeStyle != nil && metricStyle.inlineText().TextBoxEdgeOver == "auto" &&
			metricStyle.inlineText().TextBoxEdgeUnder == "auto" {
			// Inherit edge from the block when the inline kept initials.
			metricStyle = edgeStyle
		}

		itemAscent, itemDescent := e.adjustTextBoxMetrics(
			metricStyle, face, item.style.FontSize*e.scale,
			ascent, descent, extra, trimStart, trimEnd,
		)
		itemAscent, itemDescent = e.lineFitEdgeContribution(item, itemAscent, itemDescent)

		if itemAscent > maxAscent {
			maxAscent = itemAscent
		}

		if itemDescent > maxDescent {
			maxDescent = itemDescent
		}
	}

	lineH := maxAscent + maxDescent + rubyOverH + rubyUnderH
	if lineH <= 0 {
		lineH = 1
	}

	return lineH, lineY + maxAscent + rubyOverH
}

// rubyStackReserve accumulates a stacked ruby annotation item's height above
// or below the base row. It reports whether the item was a stacked
// annotation; normal items (including inter-character runs, which never carry
// the flag) return false so the caller joins the baseline max.
func rubyStackReserve(item *inlineItem, overH, underH *float64) bool {
	if !item.rubyAnnot {
		return false
	}

	if item.rubyUnder {
		if item.h > *underH {
			*underH = item.h
		}
	} else if item.h > *overH {
		*overH = item.h
	}

	return true
}

// strutMetrics is the block's line strut (ascent, descent): a zero-width
// inline box with the block's own font and line-height that participates in
// every line box (CSS 2.1 §10.8.1). text-box-trim applies to it like any
// inline box, and negative half-leading is legal for an explicit line-height
// smaller than the glyphs.
func (e *engine) strutMetrics(block *ResolvedStyle, trimStart, trimEnd bool) (float64, float64) {
	ascent, descent := e.inlineFontMetrics("", block)
	lh := e.lineHeightOf(block) * e.scale
	extra := (lh - ascent - descent) / inlineHalfDivisor

	return e.adjustTextBoxMetrics(block, e.faceFor(block), block.FontSize*e.scale,
		ascent, descent, extra, trimStart, trimEnd)
}

// atomicInlineAlign is the ascent/descent a replaced or inline-block item
// contributes to the line. The item's margin box is what sits on the line
// (CSS 2.1 §10.8.1). A bottom-margin-edge baseline (replaced elements and
// empty or overflow-clipping inline-blocks) puts the whole margin box above
// the baseline; otherwise the baseline is approximated by the bottom border
// edge and the bottom margin hangs below. A length vertical-align raises
// (positive) or lowers (negative) the box relative to the baseline.
func (e *engine) atomicInlineAlign(item *inlineItem) (float64, float64) {
	if item.style != nil {
		switch item.style.inlineText().VerticalAlign {
		case cssVerticalAlignTop, cssVerticalAlignBottom:
			return item.marginT + item.h + item.marginB, 0
		case cssVerticalAlignMiddle:
			marginBoxH := item.marginT + item.h + item.marginB
			halfX := e.scalePt(item.style.FontSize) * 0.25
			ascent := marginBoxH/2 + halfX
			descent := marginBoxH/2 - halfX
			if descent < 0 {
				descent = 0
			}
			return ascent, descent
		}
	}

	ascent := item.marginT + item.h
	descent := item.marginB

	if item.marginBaseline {
		ascent += item.marginB
		descent = 0
	}

	ascent, descent = applyBaselineSourceEdges(item, ascent, descent)

	shift := 0.0
	if item.style != nil {
		shift = e.scalePt(item.style.inlineText().VerticalAlignShift)
	}

	ascent += shift
	descent -= shift

	if ascent < 0 {
		descent -= ascent
		ascent = 0
	}

	if descent < 0 {
		ascent -= descent
		descent = 0
	}

	return ascent, descent
}

// lineOriginAndGap returns the x where the line content starts and the extra
// inter-word space added by text-align:justify (0 unless justifying).
func (e *engine) lineOriginAndGap(
	textAlign string, originX, availW, totalW float64,
	line []inlineItem, lastLine bool, blockStyle *ResolvedStyle,
) (float64, float64) {
	switch textAlign {
	case floatRight:
		return originX + availW - totalW, 0
	case fxCenter:
		return originX + (availW-totalW)/2, 0
	case cssTextAlignJustify:
		return originX, e.justifyGapOf(line, availW, totalW, lastLine, blockStyle)
	default:
		return originX, 0
	}
}

// justifyGapOf computes the extra space added after each inter-word gap when
// text-align:justify stretches a non-last line.
// CSS justify expands inter-word spaces only — not every inline box
// boundary. Expanding after every item put rivers before commas, cites
// ("word [1]"), and apostrophes ("Roth 's") on wiki print pages.
// text-justify:none disables the expansion and text-justify:inter-character
// expands inside the runs instead, so both return no word gap here.
func (e *engine) justifyGapOf(
	line []inlineItem, availW, totalW float64, lastLine bool, blockStyle *ResolvedStyle,
) float64 {
	mode := textJustifyMode(blockStyle)
	if mode == textJustifyNone || mode == textJustifyInterCharacter {
		return 0
	}

	allowLastLine := lastLine && len(line) > 0 &&
		line[0].style != nil && line[0].style.inlineText().TextAlignLast == cssTextAlignJustify

	if (lastLine && !allowLastLine) || availW <= totalW || len(line) <= 1 {
		return 0
	}

	gaps := 0

	for i := range len(line) - 1 {
		if isJustifyGapAfter(line[i]) {
			gaps++
		}
	}

	if gaps == 0 {
		return 0
	}

	raw := (availW - totalW) / float64(gaps)

	maxGap := e.justifyMaxGap(line)

	if raw > maxGap*2 {
		return 0
	}

	if raw > maxGap {
		return maxGap // soft-cap rivers without abandoning justify
	}

	return raw
}

// justifyMaxGap returns the largest inter-word gap allowed for the line,
// up to 1em of the largest font size present.
func (e *engine) justifyMaxGap(line []inlineItem) float64 {
	maxGap := 6.0 // pt

	for i := range line {
		if line[i].style == nil {
			continue
		}

		if fs := line[i].style.FontSize * e.scale; fs > maxGap {
			maxGap = fs // up to 1em extra between words
		}
	}

	return maxGap
}

// applyInterCharJustify spreads the justification slack between every
// character of a justified line as extra letter spacing and returns the
// updated line width. The extra spacing rides on cloned item styles so the
// emitted OpText ops carry wider advances; the word-gap path stays at zero
// for this mode. Lines that must not justify (last line without
// text-align-last:justify, already-full lines) and overfull expansions are
// left untouched.
func (e *engine) applyInterCharJustify(
	line []inlineItem, availW, totalW float64, lastLine bool, blockStyle *ResolvedStyle,
) float64 {
	if !justifyLineEligible(lastLine, line, blockStyle) || availW <= totalW || len(line) == 0 {
		return totalW
	}

	counts, totalRunes := countLineSpacingRunes(line)

	if totalRunes == 0 {
		return totalW
	}

	perChar, ok := capInterCharGap(availW-totalW, totalRunes, e.justifyMaxGap(line))
	if !ok {
		return totalW
	}

	delta := perChar
	if e.scale > 0 {
		delta = perChar / e.scale
	}

	spreadInterCharSpacing(line, counts, perChar, delta)

	return totalW + perChar*float64(totalRunes)
}

// justifyLineEligible reports whether a line may justify: non-last lines
// always, last lines only with text-align-last:justify.
func justifyLineEligible(lastLine bool, line []inlineItem, blockStyle *ResolvedStyle) bool {
	allowLastLine := lastLine && len(line) > 0 &&
		line[0].style != nil && line[0].style.inlineText().TextAlignLast == cssTextAlignJustify
	if blockStyle != nil && blockStyle.inlineText().TextAlignLast == cssTextAlignJustify {
		allowLastLine = allowLastLine || lastLine
	}

	return !lastLine || allowLastLine
}

// capInterCharGap caps per-char slack at the soft gap limit and reports
// whether justification should proceed.
func capInterCharGap(slack float64, totalRunes int, maxGap float64) (float64, bool) {
	perChar := slack / float64(totalRunes)

	if perChar > maxGap*2 || perChar <= 0 {
		return 0, false
	}

	if perChar > maxGap {
		perChar = maxGap
	}

	return perChar, true
}

// countLineSpacingRunes counts the spacing runes per line item and their
// total, skipping breaks, images, boxes, and empty text.
func countLineSpacingRunes(line []inlineItem) ([]int, int) {
	counts := make([]int, len(line))
	totalRunes := 0

	for idx := range line {
		item := &line[idx]
		if item.forceBreak || item.img || item.blockBox != nil || item.style == nil || item.text == "" {
			continue
		}

		n := countSpacingRunes(item.text)
		counts[idx] = n
		totalRunes += n
	}

	return counts, totalRunes
}

// spreadInterCharSpacing adds perChar letter spacing to every counted item.
func spreadInterCharSpacing(line []inlineItem, counts []int, perChar, delta float64) {
	for idx := range line {
		if counts[idx] == 0 {
			continue
		}

		cloned := *line[idx].style
		cloned.editInlineText().LetterSpacing += delta
		line[idx].style = &cloned
		line[idx].w += perChar * float64(counts[idx])
	}
}

// countSpacingRunes counts the runes that carry letter spacing: every rune
// except soft hyphens and variation selectors, matching measureTextFace.
func countSpacingRunes(text string) int {
	count := 0

	for _, r := range text {
		if r == softHyphenRune || isVariationSelector(r) {
			continue
		}

		count++
	}

	return count
}
