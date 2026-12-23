// Ruby in a vertical column. Each base and annotation pair is one unbreakable
// cell as long as the longer of the two, the shorter one placed along it by
// ruby-align. The annotation sits beside the base em box, on
// the right for over, and may overhang the text around it by half its em.
package layout

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// verticalRuby is the content of one ruby cell.
type verticalRuby struct {
	base, annot     []inlineItem
	baseLen, annLen float64
	baseEm, annEm   float64
	under, spaces   bool // ruby-position: under, ruby-overhang: spaces
	align           string
}

// rubyEligible reports whether ruby fits the column path, and whether it holds
// any ink. Nested ruby and rtc containers do not.
func (e *engine) rubyEligible(node *html.Node, segments []rubySegment) (bool, bool) {
	hasText := false

	for _, segment := range segments {
		nodes := slices.Clone(segment.base)
		for _, rt := range segment.annot {
			if rt.Name != rubyRTName || e.stylePtr(rt).Display == cssDisplayNone {
				return false, false
			}

			nodes = append(nodes, e.kids(rt)...)
		}

		for _, child := range nodes {
			ok, text := e.verticalNodeEligible(child)
			if !ok || child.Type == html.ElementNode && child.Name == node.Name {
				return false, false
			}

			hasText = hasText || text
		}
	}

	return true, hasText
}

// collectVerticalRuby appends one cell for each segment of a ruby element.
func (e *engine) collectVerticalRuby(
	node *html.Node, segments []rubySegment, set *verticalColumnSet, copies map[columnStyleKey]*ResolvedStyle,
) {
	cells := make([]*verticalRuby, 0, len(segments))

	for _, segment := range segments {
		ruby := &verticalRuby{}
		all := set.items

		set.items = nil
		e.collectVerticalItems(segment.base, set, copies)
		ruby.base = trimColumnItems(set.items)

		set.items = nil
		position := rubyPositionUsed(e.stylePtr(node))

		for _, rt := range segment.annot {
			style := e.stylePtr(rt)
			from := len(set.items)
			position = rubyPositionUsed(style)
			e.collectVerticalItems(e.kids(rt), set, copies)

			// Without its own font-size an rt is half its ruby's.
			if style.FontSize == e.stylePtr(node).FontSize {
				e.halveRubyItems(set.items[from:], set)
			}
		}

		ruby.annot = trimColumnItems(set.items)
		set.items = all

		ruby.under = rubyPositionIsUnder(position)
		ruby.align = rubyAlignUsed(e.stylePtr(node))
		ruby.spaces = rubyOverhangUsed(e.stylePtr(node)) == rubyOverhangSpaces
		e.measureVerticalRuby(ruby)
		cells = append(cells, ruby)
	}

	for _, ruby := range mergeRubyCells(cells, rubyMergeUsed(e.stylePtr(node))) {
		e.appendRubyCell(ruby, set)
	}
}

// mergeRubyCells joins the cells of one ruby element into one under
// ruby-merge: merge, or auto when an annotation is longer than its base.
func mergeRubyCells(cells []*verticalRuby, merge string) []*verticalRuby {
	baseWs := make([]float64, len(cells))
	annotWs := make([]float64, len(cells))

	for i, cell := range cells {
		baseWs[i], annotWs[i] = cell.baseLen, cell.annLen
	}

	if len(cells) < 2 ||
		merge != rubyMergeMerge && (merge != rubyMergeAuto || rubyAnnotationsFitBases(baseWs, annotWs)) {
		return cells
	}

	joined := *cells[0]
	for _, cell := range cells[1:] {
		joined.base = append(joined.base, cell.base...)
		joined.annot = append(joined.annot, cell.annot...)
		joined.baseLen += cell.baseLen
		joined.annLen += cell.annLen
		joined.baseEm, joined.annEm = max(joined.baseEm, cell.baseEm), max(joined.annEm, cell.annEm)
	}

	return []*verticalRuby{&joined}
}

// trimColumnItems drops the outer spaces of a ruby base or annotation and any
// forced break inside it.
func trimColumnItems(items []inlineItem) []inlineItem {
	items = slices.DeleteFunc(items, func(item inlineItem) bool { return item.forceBreak || item.style == nil })
	if len(items) == 0 {
		return items
	}

	items[0].text = strings.TrimLeft(items[0].text, " ")
	items[len(items)-1].text = strings.TrimRight(items[len(items)-1].text, " ")

	return items
}

// halveRubyItems gives annotation items half-size copies of their styles.
func (e *engine) halveRubyItems(items []inlineItem, set *verticalColumnSet) {
	halved := map[*ResolvedStyle]*ResolvedStyle{}
	half := func(style *ResolvedStyle) *ResolvedStyle {
		out := *style
		out.FontSize *= rubyAnnotationScale

		if out.LineHeight > 0 {
			out.LineHeight *= rubyAnnotationScale
		}

		return &out
	}

	for i := range items {
		item := &items[i]
		if item.style == nil || item.img || item.blockBox != nil {
			continue
		}

		flat := halved[item.style]
		if flat == nil {
			flat = half(item.style)
			halved[item.style] = flat

			if style, ok := set.origStyle[item.style]; ok {
				set.origStyle[flat], set.langSys[flat] = half(style), set.langSys[item.style]
			}
		}

		item.style = flat
		item.h = e.lineHeightOf(flat) * e.scale

		if item.combine {
			item.w *= rubyAnnotationScale
		}
	}
}

// measureVerticalRuby sets the lengths and ems of ruby.
func (e *engine) measureVerticalRuby(ruby *verticalRuby) {
	measure := func(items []inlineItem) (float64, float64) {
		length, em := 0.0, 0.0

		for i := range items {
			item := &items[i]
			face := e.faceFor(item.style)
			if face == nil {
				face = e.font
			}

			if !item.combine && !item.img && item.blockBox == nil {
				item.w = e.measureTextFace(transformInlineText(item.text, item.style.inlineText().TextTransform), item.style)
			}

			length += item.w
			em = max(em, usedFontSize(item.style, face)*e.scale)
		}

		return length, em
	}

	ruby.baseLen, ruby.baseEm = measure(ruby.base)
	ruby.annLen, ruby.annEm = measure(ruby.annot)
}

// appendRubyCell appends the cell of ruby to the column items.
func (e *engine) appendRubyCell(ruby *verticalRuby, set *verticalColumnSet) {
	var style *ResolvedStyle

	var text strings.Builder

	for i := range ruby.base {
		style = ruby.base[i].style
		text.WriteString(ruby.base[i].text)
	}

	if style == nil {
		if len(ruby.annot) == 0 {
			return
		}

		style = ruby.annot[0].style
	}

	set.items = append(set.items, inlineItem{
		text: text.String(), style: style, ruby: ruby, noSplit: true,
		w: max(ruby.baseLen, ruby.annLen), h: e.lineHeightOf(style) * e.scale,
	})
}

// overhangRuby lets an annotation longer than its base overhang the plain text
// on either side by up to half its em.
func overhangRuby(items []inlineItem) {
	text := func(i int) bool {
		return i >= 0 && i < len(items) && items[i].ruby == nil && !items[i].forceBreak &&
			!items[i].img && items[i].blockBox == nil && items[i].text != ""
	}

	for i := range items {
		ruby := items[i].ruby
		if ruby == nil || ruby.spaces || ruby.annLen <= ruby.baseLen {
			continue
		}

		over := min((ruby.annLen-ruby.baseLen)/two, ruby.annEm/two)
		if text(i - 1) {
			items[i].marginL = -over
		}

		if text(i + 1) {
			items[i].marginR = -over
		}
	}
}

// emOver is the part of an upright em above the alphabetic baseline.
func (e *engine) emOver(style *ResolvedStyle) float64 {
	ascent, descent := e.inlineFontMetrics("", style)
	if ascent+descent <= 0 {
		return defaultEmOver
	}

	return ascent / (ascent + descent)
}

// rubyRoom is how far the annotations of line reach from its baseline on the
// over and under sides.
func (e *engine) rubyRoom(line []inlineItem) (float64, float64) {
	over, under := 0.0, 0.0

	for i := range line {
		ruby := line[i].ruby
		if ruby == nil || len(ruby.annot) == 0 {
			continue
		}

		part := e.emOver(line[i].style)
		if ruby.under {
			under = max(under, ruby.baseEm*(1-part)+ruby.annEm)
		} else {
			over = max(over, ruby.baseEm*part+ruby.annEm)
		}
	}

	return over, under
}

// spreadItems cuts items into the pieces ruby-align space-around spaces out:
// each CJK rune, and every other item as it stands.
func (e *engine) spreadItems(items []inlineItem) []inlineItem {
	out := make([]inlineItem, 0, len(items))

	for _, item := range items {
		if item.combine || !hasCJKBreakRune(item.text) {
			out = append(out, item)

			continue
		}

		for at := 0; at < len(item.text); {
			_, size := utf8.DecodeRuneInString(item.text[at:])
			part := item
			part.text = item.text[at : at+size]
			part.w = e.measureTextFace(transformInlineText(part.text, part.style.inlineText().TextTransform), part.style)
			out = append(out, part)
			at += size
		}
	}

	return out
}

// emitVerticalRuby paints the cell that starts start down the column.
func (e *engine) emitVerticalRuby(column *columnPainter, item *inlineItem, baseX, start float64) {
	ruby := item.ruby
	part := e.emOver(item.style)

	// towardsOver is the x direction of the glyph tops.
	towardsOver := 1.0
	if column.box.style.positioning().WritingMode == writingModeSidewaysLR {
		towardsOver = -1
	}

	annotX := baseX + towardsOver*(ruby.baseEm*part+ruby.annEm*(1-part))
	if ruby.under {
		annotX = baseX - towardsOver*(ruby.baseEm*(1-part)+ruby.annEm*part)
	}

	spread := func(items []inlineItem, length, posX float64) {
		posY := start
		gap := 0.0

		if free := item.w - length; free > floatEdgeEpsilon && ruby.align != rubyAlignStart {
			if ruby.align != rubyAlignCenter {
				items = e.spreadItems(items)
			}

			switch {
			case ruby.align == rubyAlignCenter, ruby.align == rubyAlignSpaceBetween && len(items) < 2:
				posY += free / two
			case ruby.align == rubyAlignSpaceBetween:
				gap = free / float64(len(items)-1)
			default:
				gap = free / float64(max(len(items), 1))
				posY += gap / two
			}
		}

		for i := range items {
			sub := items[i]
			sub.href = item.href
			posY = e.emitColumnText(column, sub, posX, posY) + gap
		}
	}

	spread(ruby.base, ruby.baseLen, baseX)
	spread(ruby.annot, ruby.annLen, annotX)
}

// fitRubyColumn widens col to hold its annotations. In vertical-rl the over
// side may use the space the column before leaves free.
func (e *engine) fitRubyColumn(col, previous *verticalColumn, block *ResolvedStyle) {
	over, under := e.rubyRoom(col.items)
	if over == 0 && under == 0 {
		return
	}

	if previous != nil && over > 0 && block.positioning().WritingMode == writingModeVerticalRL {
		strut := horizontalMeasureStyle(block)
		part, face := e.emOver(strut), e.faceFor(strut)
		if face == nil {
			face = e.font
		}

		_, used := e.rubyRoom(previous.items)
		used = max(used, usedFontSize(strut, face)*e.scale*(1-part))
		over -= max(previous.width-previous.baseline-used, 0)
	}

	if grow := over - col.baseline; grow > 0 {
		col.width, col.baseline = col.width+grow, col.baseline+grow
	}

	col.width = max(col.width, col.baseline+under)
}
