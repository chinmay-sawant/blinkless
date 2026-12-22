package layout

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Vertical text columns. A vertical-rl or vertical-lr block whose content is
// rotated text is broken into lines with the horizontal line breaker, using
// the box height as the line width. Each line is then painted as one column:
// right to left for vertical-rl, left to right for vertical-lr. Floats shorten
// the columns beside them (inline_vertical_float.go). Content this path does
// not cover (text-combine-upright, ruby, RTL) keeps the one-line-per-run path.

// unboundedLineLimit is the line length when nothing limits a column.
const unboundedLineLimit = 1e12

// verticalColumn is one broken line of a vertical block.
type verticalColumn struct {
	items    []inlineItem
	width    float64 // horizontal size of the column (the line height)
	length   float64 // sum of the run advances, down the column
	baseline float64 // line baseline measured from the line top
	start    float64 // inline offset left by a start float
	off      float64 // block offset from the block-start side
}

// verticalColumnSet is a broken vertical block. origStyle maps the horizontal
// measuring copy of each style back to the vertical style it paints with, and
// langSys to the OpenType language system of its text.
type verticalColumnSet struct {
	columns   []verticalColumn
	origStyle map[*ResolvedStyle]*ResolvedStyle
	langSys   map[*ResolvedStyle]string
	items     []inlineItem
	floats    []verticalFloat
	placed    []placedFloat
	width     float64 // block extent of the columns and floats
}

// verticalFlowEligible reports whether the children of a vertical block are
// all rotated text, directly or inside inline elements, atomic boxes and floats.
func (e *engine) verticalFlowEligible(nodes []*html.Node, block *ResolvedStyle) bool {
	if block == nil || !isVerticalWritingMode(block.positioning().WritingMode) ||
		block.positioning().Direction == cssDirectionRTL ||
		inlineRunRotation(block, "") == 0 && columnMeasureMode(block) != measureColumnUpright {
		return false
	}

	hasText := false

	for _, node := range nodes {
		ok, text := e.verticalNodeEligible(node)
		if !ok {
			return false
		}

		hasText = hasText || text
	}

	return hasText
}

// columnText reports a run the column path can paint: turned, or standing
// under text-orientation: upright. text-combine-upright cells keep the one-line
// path.
func columnText(style *ResolvedStyle, text string) bool {
	return inlineRunRotation(style, text) != 0 || columnMeasureMode(style) == measureColumnUpright
}

// verticalNodeEligible reports whether node fits the column path, and whether
// it holds any ink.
func (e *engine) verticalNodeEligible(node *html.Node) (bool, bool) {
	style := e.stylePtr(node)

	switch node.Type {
	case html.TextNode:
		if !hasNonHTMLSpace(node.Text) {
			return true, false
		}

		return columnText(style, strings.TrimSpace(node.Text)) &&
			style.positioning().Direction != cssDirectionRTL, true
	case html.ElementNode:
	case html.CommentNode, html.DoctypeNode, html.NodeUnknown:
		return true, false
	}

	if style.Display == cssDisplayNone || node.Name == "br" || isVerticalFloat(node, style) {
		return true, false
	}

	if verticalAtomic(node, style) {
		return true, true
	}

	if !verticalInlineBox(node, style) {
		return false, false
	}

	hasText := false

	for _, child := range e.kids(node) {
		ok, text := e.verticalNodeEligible(child)
		if !ok {
			return false, false
		}

		hasText = hasText || text
	}

	return true, hasText
}

// isVerticalFloat reports a float the column path places.
func isVerticalFloat(node *html.Node, style *ResolvedStyle) bool {
	return isFlowFloat(node, style) && !isOutOfFlowNode(node, style)
}

// verticalInlineBox reports an inline box whose content joins the column.
func verticalInlineBox(node *html.Node, style *ResolvedStyle) bool {
	switch node.Name {
	case cssTagImg, cssTagSVG, "input", "select", "textarea", "button", "video", "canvas",
		"iframe", "object", "embed", "meter", "progress", "ruby", "rt":
		return false
	}

	// Blend groups are applied by the shared line path.
	return style.Display == cssDisplayInline && style.Float == cssDisplayNone &&
		(style.Position == positionStatic || style.Position == positionRelative) && !inlineBlendWork(style)
}

// verticalInlineElement reports a plain inline box: in flow, not replaced and
// without generated content.
func (e *engine) verticalInlineElement(node *html.Node, style *ResolvedStyle) bool {
	if !verticalInlineBox(node, style) || style.Position != positionStatic {
		return false
	}

	return !e.hasPseudoContent() ||
		(e.pseudoContent(node, pseudoBefore) == "" && e.pseudoContent(node, pseudoAfter) == "")
}

// columnStyleKey identifies one measuring style: text of one style and
// language system.
type columnStyleKey struct {
	style   *ResolvedStyle
	langSys string
}

// collectVerticalItems flattens nodes into word items measured along the
// column, using horizontal copies of the styles.
func (e *engine) collectVerticalItems(
	nodes []*html.Node, set *verticalColumnSet, copies map[columnStyleKey]*ResolvedStyle,
) {
	for _, node := range nodes {
		style := e.stylePtr(node)

		if node.Type == html.ElementNode {
			switch {
			case style.Display == cssDisplayNone:
			case isVerticalFloat(node, style):
				set.floats = append(set.floats, verticalFloat{node: node, style: style, at: len(set.items)})
			case node.Name == "br":
				set.items = append(set.items, inlineItem{forceBreak: true})
			case verticalAtomic(node, style):
				before := len(set.items)
				e.collectVerticalAtomic(node, style, &set.items)
				setItemHref(node, set.items[before:])
			default:
				before := len(set.items)
				e.collectVerticalItems(e.kids(node), set, copies)
				setItemHref(node, set.items[before:])
			}

			continue
		}

		if node.Type != html.TextNode {
			continue
		}

		key := columnStyleKey{style: style, langSys: verticalLangSys(node, style)}

		flat := copies[key]
		if flat == nil {
			flat = columnMeasureStyle(style)
			copies[key] = flat
			set.origStyle[flat] = style
			set.langSys[flat] = key.langSys
		}

		switch flat.WhiteSpace {
		case cssWhiteSpacePre, cssWhiteSpacePreWrap, cssWhiteSpacePreLine:
			e.collectPreservingNewlines(node, flat, &set.items)
		default:
			e.collectWrappedTextPtr(node, flat, &set.items)
		}
	}
}

// setItemHref marks the items collected under an anchor as its link.
func setItemHref(node *html.Node, items []inlineItem) {
	if node.Name != cssTagA {
		return
	}

	if href := strings.TrimSpace(node.Attribute("href")); isLinkHref(href) {
		for i := range items {
			items[i].href = href
		}
	}
}

// horizontalMeasureStyle copies style with a horizontal writing mode. The
// positioning group is replaced, never edited, so the cascade record stays
// untouched.
func horizontalMeasureStyle(style *ResolvedStyle) *ResolvedStyle {
	flat := *style
	positioning := *style.positioning()
	positioning.WritingMode = writingModeHorizontalTB
	flat.positioningGroup = &positioning

	return &flat
}

// columnMeasureStyle is the horizontal copy of a vertical style that measures
// the advances down its column.
func columnMeasureStyle(style *ResolvedStyle) *ResolvedStyle {
	flat := horizontalMeasureStyle(style)

	if mode := columnMeasureMode(style); mode != "" {
		text := *style.inlineText()
		text.TextOrientation = mode
		flat.inlineTextGroup = &text
	}

	return flat
}

// breakVerticalColumns breaks the text under nodes into columns of at most
// limit, around the floats. avail is the width a float may take. Call
// verticalFlowEligible first.
func (e *engine) breakVerticalColumns(
	nodes []*html.Node, block *ResolvedStyle, limit, avail float64,
) verticalColumnSet {
	set := verticalColumnSet{origStyle: map[*ResolvedStyle]*ResolvedStyle{}, langSys: map[*ResolvedStyle]string{}}
	e.collectVerticalItems(nodes, &set, map[columnStyleKey]*ResolvedStyle{})

	items := squeezeVerticalItems(set.items, set.floats)
	for _, float := range set.floats {
		set.placed = append(set.placed, e.buildVerticalFloat(float, avail))
	}

	if len(set.placed) > 0 && block.Height < 0 && block.HeightPercent < 0 && e.flowCB.verticalLimit <= 0 {
		limit = min(limit, verticalMaxContent(items, set.placed))
	}

	strut := horizontalMeasureStyle(block)
	stream := newInlineStream(items)
	floats := newFloatState(0, limit)
	// A shape-outside contour is sampled across the whole column.
	floats.band = e.lineHeightOf(block) * e.scale
	mode := block.positioning().WritingMode
	placed, off := 0, 0.0

	for stream.more() {
		start, room := floats.exclusion(0, limit, 0, off)
		saved := stream.snapshot()
		line, _, _, _ := e.packInlineLineStream(
			&stream, nil, false, 0, room, 0, 0, room, nil, nil, true, false,
		)

		broke := stream.more() && stream.peek().forceBreak
		if broke {
			stream.pop()
		}

		// A float met on this column starts here when it fits after the text
		// before it; the column is then packed again beside it.
		if placed < len(set.placed) && stream.srcIdx >= set.floats[placed].at &&
			(stream.srcIdx > set.floats[placed].at || len(stream.pending) == 0) {
			ahead := len(line) - (stream.srcIdx - set.floats[placed].at)
			if broke {
				ahead++
			}

			used := 0.0
			for i := range max(min(ahead, len(line)), 0) {
				used += line[i].marginL + line[i].w + line[i].marginR
			}

			if used == 0 || used+set.placed[placed].length <= room+floatEdgeEpsilon {
				e.placeVerticalFloat(&floats, &set.placed[placed], mode, off, limit)
				placed++
				stream = saved

				continue
			}
		}

		if room < limit && !broke && (len(line) == 0 || len(line) == 1 && line[0].w-e.hangingSpaceWidth(&line[0]) > room+floatEdgeEpsilon) {
			// No room beside the floats for the next word: move past them.
			next := nextFloatEnd(&floats, off)
			// A contour may leave room a column further on.
			if (floats.leftShape != nil || floats.rightShape != nil) && floats.band > 0 {
				next = min(next, off+floats.band)
			}

			stream, off = saved, next

			continue
		}

		if len(line) == 0 && !broke && stream.more() {
			// One unbreakable run longer than the column: still paint it.
			line = append(line, stream.pop())
		}

		col := e.measureVerticalColumn(line, strut, len(set.columns) == 0)
		col.start, col.off = start, off
		off += col.width
		set.columns = append(set.columns, col)
		set.width = max(set.width, off)
	}

	for ; placed < len(set.placed); placed++ {
		e.placeVerticalFloat(&floats, &set.placed[placed], mode, off, limit)
	}

	for i := range set.placed {
		set.width = max(set.width, set.placed[i].off+set.placed[i].size)
	}

	return set
}

func (e *engine) measureVerticalColumn(line []inlineItem, strut *ResolvedStyle, first bool) verticalColumn {
	if len(line) > 0 {
		e.trimTrailingSpace(line)

		if !first {
			e.trimLeadingSpace(line)
		}

		line = e.coalesceTextItems(line)
	}

	width, baseline := e.verticalLineMetrics(line, strut)
	col := verticalColumn{items: line, width: width, baseline: baseline}

	for i := range line {
		col.length += line[i].w
		if line[i].img || line[i].blockBox != nil {
			col.length += line[i].marginL + line[i].marginR
		}
	}

	return col
}

// verticalLineLimit is the longest column a vertical block may have: its own
// definite height, else the height inherited from a vertical ancestor, else
// the page content height. max-height caps all but the inherited one.
func (e *engine) verticalLineLimit(style *ResolvedStyle) float64 {
	borderChrome := 0.0
	if style.geometry().BoxSizing == borderBox {
		borderChrome = style.verticalChrome(e)
	}

	limit := e.opts.Height
	if limit <= 0 {
		limit = unboundedLineLimit
	}

	switch {
	case style.Height >= 0:
		limit = max(e.scalePt(style.Height)-borderChrome, 0)
	case e.flowCB.verticalLimit > 0:
		return e.flowCB.verticalLimit
	case style.HeightPercent >= 0 && e.flowCB.set:
		limit = e.flowCB.height * style.HeightPercent / oneHundred
	}

	if maxH := style.geometry().MaxHeight; maxH >= 0 {
		limit = min(limit, max(e.scalePt(maxH)-borderChrome, 0))
	}

	return limit
}

// verticalColumnsWidth is the content width a vertical block needs to hold
// all its columns, and false when the column path does not cover it.
func (e *engine) verticalColumnsWidth(node *html.Node, style *ResolvedStyle) (float64, bool) {
	nodes := e.kids(node)
	if style.Display == cssDisplayInline || !e.verticalFlowEligible(nodes, style) {
		return 0, false
	}

	// Breaking builds the atomic boxes; measure them without keeping anything.
	boxes, styles, was, start := e.markBoxes(), e.markStyles(), e.noEmit, len(e.ops)
	e.noEmit = true
	// Nested boxes wrap at this block's height, as they do when laid out.
	previous := e.setCellVerticalLimit(style)
	avail := e.opts.Width
	if avail <= 0 {
		avail = unboundedLineLimit
	}
	set := e.breakVerticalColumns(nodes, style, e.verticalLineLimit(style), avail)
	e.ops, e.noEmit, e.flowCB = e.ops[:start], was, previous
	e.resetBoxes(boxes)
	e.resetStyles(styles)

	return set.width, true
}

// layoutVerticalColumns paints a vertical block's text as columns and returns
// the height of the longest one. It reports false when the content needs the
// shared inline path.
func (e *engine) layoutVerticalColumns(
	boxNode *box, nodes []*html.Node, contentW, contentX, lineY float64, floats *floatState,
) (float64, bool) {
	if boxNode == nil || boxNode.node == nil || boxNode.style == nil ||
		!e.verticalFlowEligible(nodes, boxNode.style) {
		return 0, false
	}

	// Floats outside the block narrow the room its columns have.
	contentX, contentW = e.lineBounds(floats, nil, contentX, contentW, lineY)

	block := boxNode.style
	set := e.breakVerticalColumns(nodes, block, e.verticalLineLimit(block), contentW)
	if len(set.columns) == 0 {
		return 0, true
	}

	rightToLeft := isBlockRightToLeft(block.positioning().WritingMode)
	colX := contentX

	switch {
	case rightToLeft:
		colX += contentW
	case block.TextAlign == fxCenter:
		colX += (contentW - set.width) / two
	case block.TextAlign == floatRight:
		colX += contentW - set.width
	}

	// A block is at least one line height tall, as the one-line path was. An
	// inline-block is as tall as its text.
	height := set.columns[0].width
	if block.Display == cssDisplayInlineBlock {
		height = 0
	}
	for i := range set.columns {
		height = max(height, set.columns[i].start+set.columns[i].length)
	}

	for i := range set.placed {
		height = max(height, set.placed[i].pos+set.placed[i].length)
	}

	// sideways-lr columns start at the foot of the box.
	foot := lineY + height
	// An inline-block with no height is as tall as its text.
	if block.Height >= 0 || block.HeightPercent >= 0 && e.flowCB.set ||
		e.flowCB.verticalLimit > 0 && block.Display != cssDisplayInlineBlock {
		foot = lineY + e.verticalLineLimit(block)
	}

	// across is the left edge of a box off from the block-start side.
	across := func(off, width float64) float64 {
		if rightToLeft {
			return colX - off - width
		}

		return colX + off
	}

	for i := range set.placed {
		float := &set.placed[i]

		posY := lineY + float.pos
		if block.positioning().WritingMode == writingModeSidewaysLR {
			posY = foot - float.pos - float.length
		}

		e.moveVerticalFloat(boxNode, float, across(float.off, float.size), posY)
	}

	for i := range set.columns {
		col := &set.columns[i]
		e.emitVerticalColumn(boxNode, col, &set, across(col.off, col.width), lineY, foot)
	}

	return height, true
}

// emitVerticalColumn paints one column's runs along the inline axis: from top
// down to foot, or from foot up for sideways-lr. The runs share the column's
// baseline.
func (e *engine) emitVerticalColumn(
	boxNode *box, col *verticalColumn, set *verticalColumnSet, colX, top, foot float64,
) {
	upward := boxNode.style.positioning().WritingMode == writingModeSidewaysLR
	posY := top + col.start
	baseX := rotatedBaselineX(boxNode.style, colX, col.width, col.baseline)

	for i := range col.items {
		item := col.items[i]
		if item.style == nil {
			continue
		}

		if item.img || item.blockBox != nil {
			// posY counts from the inline start; mirror it for sideways-lr.
			spanTop := posY
			if upward {
				spanTop = foot - (posY - top) - atomicSpan(&item)
			}

			e.emitVerticalAtomic(boxNode, item, baseX, spanTop)

			posY += atomicSpan(&item)

			continue
		}

		flat := item.style
		if style, ok := set.origStyle[item.style]; ok {
			item.style = style
		}

		item.lineTop, item.lineBoxH = top, col.width

		primary := e.faceFor(item.style)
		if primary == nil {
			primary = e.font
		}

		size := usedFontSize(item.style, primary) * e.scale
		ascent, descent, _ := e.inlineFontMetricsWithPrimary(item.text, item.style, primary)

		if i == 0 {
			if boxNode.firstBaseline == 0 {
				boxNode.firstBaseline = top + col.baseline
			}

			boxNode.lastBaseline = top + col.baseline
		}

		runs := e.splitTextByFace(item.text, item.style)
		if run, ok := e.primaryFaceRun(item.text, item.style); ok {
			runs = []faceRun{run}
		}

		for _, run := range e.orientColumnRuns(flat, slices.Clone(runs)) {
			if !hidesPaint(item.style) {
				// posY counts from the inline start; mirror it for sideways-lr.
				runTop := posY
				if upward {
					runTop = foot - (posY - top) - run.w
				}

				start := len(e.ops)
				e.emitVerticalRun(&item, run, set.langSys[flat], baseX, runTop, size, ascent, descent)
				e.shiftInlineRelative(item.style, start, false)
			}

			posY += run.w
		}
	}
}

// emitVerticalRun paints one rotated run at the top of its span, with its
// link rectangle and decoration lines turned to run along the column. baseX is
// the run's baseline.
func (e *engine) emitVerticalRun(
	item *inlineItem, run columnRun, langSys string, baseX, posY, size, ascent, descent float64,
) {
	style := item.style
	// glyphTops is the x direction of the glyph tops.
	glyphTops, stripX := 1.0, baseX-descent
	if style.positioning().WritingMode == writingModeSidewaysLR {
		glyphTops, stripX = -1, baseX-ascent
	}

	e.emitVerticalBackground(style, stripX, posY, ascent+descent, run.w)
	item.standing = run.upright
	start := len(e.ops)
	e.emitInlineTextRun(item, run.faceRun, baseX, posY, size, ascent, descent)

	if run.upright {
		markUprightRuns(e.ops[start:], run.w, style, langSys)
	}

	color, restore := e.decorationPaint(style, style.Color)
	defer restore()

	// Offsets from the baseline towards the glyph tops.
	var offsets []float64

	if hasUnderline(style) {
		offsets = append(offsets, -descent)
	}

	if hasLineThrough(style) {
		offsets = append(offsets, (ascent-descent)/two)
	}

	if hasOverline(style) {
		offsets = append(offsets, ascent)
	}

	for _, offset := range offsets {
		e.add(Op{
			Kind: OpLine, X: baseX + glyphTops*offset, Y: posY, W: 0, H: run.w,
			Width: underlineStrokeWidth(size), R: color[0], G: color[1], B: color[2],
		})
	}
}

// emitVerticalBackground fills the strip behind one run of an inline element.
// Only the color is painted: vertical columns carry no inline padding, border
// or background image.
func (e *engine) emitVerticalBackground(style *ResolvedStyle, posX, posY, width, height float64) {
	if style.Display != cssDisplayInline || style.BGColor[3] <= 0 || !e.backgroundPaintEnabled(style) {
		return
	}

	e.add(Op{
		Kind: OpFillRect, X: posX, Y: posY, W: width, H: height,
		R: style.BGColor[0], G: style.BGColor[1], B: style.BGColor[2], Alpha: style.BGColor[3],
	})
}

// measureVerticalBlock adds a nested vertical block's column width as a line
// of its own.
func (m *cellMeasure) measureVerticalBlock(node *html.Node, style *ResolvedStyle) bool {
	if style.Width >= 0 || style.WidthPercent >= 0 || !blockishDisplay(style.Display) {
		return false
	}

	columns, ok := m.engine.verticalColumnsWidth(node, style)
	if !ok {
		return false
	}

	eng := m.engine
	width := columns + style.horizontalChrome(eng) +
		eng.scalePt(style.MarginLeft) + eng.scalePt(style.MarginRight)

	m.flushLine()
	m.lineW = width
	m.noteWord(width)
	m.flushLine()

	return true
}
