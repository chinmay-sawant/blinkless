package layout

import (
	"slices"
	"strconv"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// float: footnote (CSS GCPM section 2). The element leaves the flow and a
// superscript call takes its place. Its body, led by a marker, is laid out
// after the document, where an image or continuous canvas shows it; a
// paginating backend moves each body to the foot of its call's page.

const (
	footnoteCallScale = 0.65
	footnoteRuleSpace = 6.0
	footnoteRuleWidth = 0.5
	footnoteColumnGap = 8.0
)

// footnoteState is the engine's bookkeeping for the footnotes of one layout.
type footnoteState struct {
	items   []Footnote
	numbers map[*html.Node]int
	markers map[*html.Node]*html.Node
}

func (e *engine) isFootnoteElement(node *html.Node) bool {
	return e.footnotes.numbers[node] > 0
}

// numberFootnotes numbers the footnote elements in document order. Documents
// without one skip the walk.
func (e *engine) numberFootnotes(root *html.Node) {
	found := false

	for _, style := range e.styles {
		if style != nil && style.Float == footnoteFloatValue {
			found = true

			break
		}
	}

	if !found {
		return
	}

	e.footnotes = footnoteState{
		items:   CollectFootnotes(root, e.opts.Sheets...),
		numbers: map[*html.Node]int{},
		markers: map[*html.Node]*html.Node{},
	}

	for _, item := range e.footnotes.items {
		if style := e.stylePtr(item.Node); style != nil && style.Float == footnoteFloatValue {
			e.footnotes.numbers[item.Node] = item.Number
		}
	}
}

// withFootnoteMarker puts "N. " at the start of a footnote's content.
func (e *engine) withFootnoteMarker(host *html.Node, children []*html.Node) []*html.Node {
	number := e.footnotes.numbers[host]
	if number == 0 {
		return children
	}

	marker := e.footnotes.markers[host]
	if marker == nil {
		marker = &html.Node{Type: html.TextNode, Text: strconv.Itoa(number) + ". ", Parent: host}
		e.footnotes.markers[host] = marker

		style := *e.stylePtr(host)
		style.Display = cssDisplayInline
		e.setSyntheticStyle(marker, &style)
	}

	return append([]*html.Node{marker}, children...)
}

// collectFootnoteCall adds the superscript number that stands where the
// footnote element was.
func (e *engine) collectFootnoteCall(node *html.Node, out *[]inlineItem) {
	number := e.footnotes.numbers[node]
	host := e.stylePtr(node.Parent)

	if host == nil {
		host = e.stylePtr(node)
	}

	call := *host
	call.FontSize *= footnoteCallScale
	call.editInlineText().VerticalAlign = verticalAlignSuper

	item := e.textItem(strconv.Itoa(number), &call)
	item.mark().footnote = number
	*out = append(*out, item)
}

// tagFootnoteCall marks the painted call, with its height above the line top,
// so a paginating backend can find the call's line.
func (e *engine) tagFootnoteCall(item *inlineItem, opsFrom int, lineY float64) {
	if item.marks == nil || item.marks.footnote == 0 {
		return
	}

	for i := opsFrom; i < len(e.ops); i++ {
		if op := &e.ops[i]; op.Kind == OpText {
			extra := op.detachExtra()
			extra.FootnoteCall = item.marks.footnote
			extra.FootnoteRise = op.Y - lineY

			return
		}
	}
}

// FootnoteCall returns the number of the footnote this op is the call of, or
// zero, and the op's baseline height below the top of its line.
func (op Op) FootnoteCall() (int, float64) {
	if op.opExtra == nil {
		return 0, 0
	}

	return op.opExtra.FootnoteCall, op.opExtra.FootnoteRise
}

// buildFootnoteBodies lays the footnote bodies out below the document, in
// number order, as children of the root box.
func (e *engine) buildFootnoteBodies(root *box, width float64) {
	if root == nil || len(e.footnotes.numbers) == 0 {
		return
	}

	posY := root.y + root.height

	// Without pages the area is the foot of the document, under a rule. A
	// paginating backend draws its own rule on every page.
	if !e.opts.PaginatedPDF {
		e.add(Op{ //nolint:exhaustruct // separator line
			Kind: OpLine, X: root.x, Y: posY + footnoteRuleSpace/2, W: width, Width: footnoteRuleWidth,
		})
		posY += footnoteRuleSpace
	}

	// Without pages, inline and compact bodies share a line here; a paginating
	// backend arranges its own areas.
	var (
		lineY float64
		nextX = -1.0 // where the next inline body may start, or -1
	)

	for _, item := range e.footnotes.items {
		if e.footnotes.numbers[item.Node] == 0 {
			continue
		}

		style := *e.stylePtr(item.Node)
		style.Display = displayBlock
		e.setSyntheticStyle(item.Node, &style)

		bodyW := width
		if item.Display != footnoteDisplayBlock {
			bodyW = e.absoluteBuildWidth(item.Node, &style, width)
		}

		body := e.build(item.Node, bodyW, root.x, posY)
		if body == nil {
			continue
		}

		inline := item.Display != footnoteDisplayBlock && !e.opts.PaginatedPDF &&
			e.oneLine(body, &style)
		if inline && nextX >= 0 && nextX+body.w <= root.x+width {
			deltaX, deltaY := nextX-body.x, lineY-body.y
			e.shiftBoxOps(body, deltaX, deltaY)
			body.x, body.y = body.x+deltaX, lineY
		}

		root.children = append(slices.Clip(root.children), body)
		posY = max(posY, body.y+body.height)
		lineY, nextX = body.y, -1

		if inline {
			nextX = body.x + body.w + footnoteColumnGap
		}
		root.height = posY - root.y
	}
}

// oneLine reports a body short enough to share a line with another.
func (e *engine) oneLine(body *box, style *ResolvedStyle) bool {
	return body.height < 2*e.lineHeightOf(style)*e.scale
}
