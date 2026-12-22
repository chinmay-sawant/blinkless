package layout

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Vertical text columns. A vertical-rl or vertical-lr block whose content is
// rotated text is broken into lines with the horizontal line breaker, using
// the box height as the line width. Each line is then painted as one column:
// right to left for vertical-rl, left to right for vertical-lr. Content this
// path does not cover (form controls, floats, upright glyphs, RTL) keeps the
// one-line-per-run path.

// unboundedLineLimit is the line length when nothing limits a column.
const unboundedLineLimit = 1e12

// verticalColumn is one broken line of a vertical block.
type verticalColumn struct {
	items    []inlineItem
	width    float64 // horizontal size of the column (the line height)
	length   float64 // sum of the run advances, down the column
	baseline float64 // line baseline measured from the line top
}

// verticalColumnSet is a broken vertical block. origStyle maps the horizontal
// measuring copy of each style back to the vertical style it paints with.
type verticalColumnSet struct {
	columns   []verticalColumn
	origStyle map[*ResolvedStyle]*ResolvedStyle
	items     []inlineItem
}

// verticalFlowEligible reports whether the children of a vertical block are
// all rotated text, directly or inside inline elements, and atomic boxes.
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

// columnText reports a run the column path can paint: turned, or CJK standing
// under text-orientation: upright. text-combine-upright cells and upright text
// with no CJK keep the one-line path.
func columnText(style *ResolvedStyle, text string) bool {
	return inlineRunRotation(style, text) != 0 ||
		columnMeasureMode(style) == measureColumnUpright && hasCJKBreakRune(text)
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

	if style.Display == cssDisplayNone || node.Name == "br" {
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

// collectVerticalItems flattens nodes into word items measured along the
// column, using horizontal copies of the styles.
func (e *engine) collectVerticalItems(
	nodes []*html.Node, set *verticalColumnSet, copies map[*ResolvedStyle]*ResolvedStyle,
) {
	for _, node := range nodes {
		style := e.stylePtr(node)

		if node.Type == html.ElementNode {
			switch {
			case style.Display == cssDisplayNone:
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

		flat := copies[style]
		if flat == nil {
			flat = columnMeasureStyle(style)
			copies[style] = flat
			set.origStyle[flat] = style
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
// limit. Call verticalFlowEligible first.
func (e *engine) breakVerticalColumns(nodes []*html.Node, block *ResolvedStyle, limit float64) verticalColumnSet {
	set := verticalColumnSet{origStyle: map[*ResolvedStyle]*ResolvedStyle{}}
	e.collectVerticalItems(nodes, &set, map[*ResolvedStyle]*ResolvedStyle{})

	items := squeezeInlineSpaces(set.items)
	strut := horizontalMeasureStyle(block)
	stream := newInlineStream(items)

	for stream.more() {
		line, _, _, _ := e.packInlineLineStream(
			&stream, nil, false, 0, limit, 0, 0, limit, nil, nil, true, false,
		)

		broke := stream.more() && stream.peek().forceBreak
		if broke {
			stream.pop()
		}

		if len(line) == 0 && !broke && stream.more() {
			// One unbreakable run longer than the column: still paint it.
			line = append(line, stream.pop())
		}

		set.columns = append(set.columns, e.measureVerticalColumn(line, strut, len(set.columns) == 0))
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

func (set *verticalColumnSet) totalWidth() float64 {
	total := 0.0
	for i := range set.columns {
		total += set.columns[i].width
	}

	return total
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
	set := e.breakVerticalColumns(nodes, style, e.verticalLineLimit(style))
	e.ops, e.noEmit, e.flowCB = e.ops[:start], was, previous
	e.resetBoxes(boxes)
	e.resetStyles(styles)

	return set.totalWidth(), true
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

	if x, w := e.lineBounds(floats, nil, contentX, contentW, lineY); x != contentX || w != contentW {
		return 0, false
	}

	block := boxNode.style
	set := e.breakVerticalColumns(nodes, block, e.verticalLineLimit(block))
	if len(set.columns) == 0 {
		return 0, true
	}

	rightToLeft := isBlockRightToLeft(block.positioning().WritingMode)
	colX := contentX

	switch {
	case rightToLeft:
		colX += contentW
	case block.TextAlign == fxCenter:
		colX += (contentW - set.totalWidth()) / two
	case block.TextAlign == floatRight:
		colX += contentW - set.totalWidth()
	}

	// A block is at least one line height tall, as the one-line path was. An
	// inline-block is as tall as its text.
	height := set.columns[0].width
	if block.Display == cssDisplayInlineBlock {
		height = 0
	}
	for i := range set.columns {
		height = max(height, set.columns[i].length)
	}

	// sideways-lr columns start at the foot of the box.
	foot := lineY + height
	// An inline-block with no height is as tall as its text.
	if block.Height >= 0 || block.HeightPercent >= 0 && e.flowCB.set ||
		e.flowCB.verticalLimit > 0 && block.Display != cssDisplayInlineBlock {
		foot = lineY + e.verticalLineLimit(block)
	}

	for i := range set.columns {
		col := &set.columns[i]

		if rightToLeft {
			colX -= col.width
		}

		e.emitVerticalColumn(boxNode, col, set.origStyle, colX, lineY, foot)

		if !rightToLeft {
			colX += col.width
		}
	}

	return height, true
}

// emitVerticalColumn paints one column's runs along the inline axis: from top
// down to foot, or from foot up for sideways-lr. The runs share the column's
// baseline.
func (e *engine) emitVerticalColumn(
	boxNode *box, col *verticalColumn, origStyle map[*ResolvedStyle]*ResolvedStyle, colX, top, foot float64,
) {
	upward := boxNode.style.positioning().WritingMode == writingModeSidewaysLR
	posY := top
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
		if style, ok := origStyle[item.style]; ok {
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
				e.emitVerticalRun(&item, run, baseX, runTop, size, ascent, descent)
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
	item *inlineItem, run columnRun, baseX, posY, size, ascent, descent float64,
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
		markUprightRuns(e.ops[start:], run.w)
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
