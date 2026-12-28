package layout

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Generated content is a real box: ::before and ::after become element nodes
// that sit first and last in their host's child list. They are never added to
// the DOM, so selectors, counters and callers keep seeing the source tree.
// Every layout walk reads children through kids.

const (
	pseudoBoxBeforeName = "::before"
	pseudoBoxAfterName  = "::after"
	pseudoBoxChildren   = 2
)

// kids returns the children layout walks for node: the DOM children, plus the
// generated boxes of its ::before and ::after, with stray table cells inside
// their anonymous table.
func (e *engine) kids(node *html.Node) []*html.Node {
	return e.withFootnoteMarker(node, e.withPseudoBoxes(node, e.boxChildren(node)))
}

// withPseudoBoxes wraps children with the pseudo-element boxes of host.
func (e *engine) withPseudoBoxes(host *html.Node, children []*html.Node) []*html.Node {
	// A select paints its options itself, and an empty textarea flows its
	// placeholder as its text.
	if host != nil && host.Name == htmlSelect {
		return nil
	}

	if host != nil && host.Name == htmlTextarea {
		if text := e.textareaPlaceholder(host); text != nil {
			return []*html.Node{text}
		}
	}

	if !e.hasPseudoContent() || !e.canHostPseudo(host) {
		return e.tableCellRuns(host, children)
	}

	before := e.pseudoBox(host, pseudoBefore)
	after := e.pseudoBox(host, pseudoAfter)

	if before == nil && after == nil {
		return e.tableCellRuns(host, children)
	}

	out := make([]*html.Node, 0, len(children)+pseudoBoxChildren)
	if before != nil {
		out = append(out, before)
	}

	out = append(out, children...)

	if after != nil {
		out = append(out, after)
	}

	return e.tableCellRuns(host, out)
}

// canHostPseudo reports whether node can generate content. Replaced elements
// and native controls have no content box of their own, generated boxes have
// no pseudo-elements, and table internals keep their row and cell lists.
func (e *engine) canHostPseudo(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode || isPseudoBox(node) {
		return false
	}

	switch node.Name {
	case cssTagBR, cssTagImg, cssTagSVG, cssTagIframe, "input", "select", "textarea",
		"video", "canvas", "object", "embed", "meter", "progress":
		return false
	}

	switch e.stylePtr(node).Display {
	case cssDisplayNone:
		return false
	case displayTable, displayTableRow, displayRowGroup, displayHeaderGroup, displayFooterGroup:
		// A real table's rows come from its own walk; a table display on any
		// other element lays out as a block and still takes generated boxes.
		return !isTableElement(node.Name) && !e.isCSSTable(node)
	}

	return true
}

func isTableElement(name string) bool {
	switch name {
	case displayTable, htmlTbody, htmlThead, htmlTfoot, "tr", htmlColgroup, "col":
		return true
	}

	return false
}

func isPseudoBox(node *html.Node) bool {
	if node == nil {
		return false
	}

	switch node.Name {
	case pseudoBoxBeforeName, pseudoBoxAfterName, anonymousTableName, anonymousRowName, anonymousCellName:
		return true
	}

	return false
}

// pseudoBox returns the generated box of one pseudo-element of host, building
// it once per run. It is nil when the pseudo-element generates nothing.
func (e *engine) pseudoBox(host *html.Node, pseudoEl string) *html.Node {
	key := pseudoContentKey{node: host, pseudo: pseudoEl}
	if cached, ok := e.pseudoBoxes[key]; ok {
		return cached
	}

	node := e.newPseudoBox(host, pseudoEl)

	if e.pseudoBoxes == nil {
		e.pseudoBoxes = make(map[pseudoContentKey]*html.Node)
	}

	e.pseudoBoxes[key] = node

	return node
}

func (e *engine) newPseudoBox(host *html.Node, pseudoEl string) *html.Node {
	if !e.mayHavePseudoContent(host, pseudoEl) {
		return nil
	}

	best := e.cachedContentDecl(e.pseudoStyleContext(), host, pseudoEl)
	if best == nil {
		return nil
	}

	value := strings.TrimSpace(e.contentValue(host, pseudoEl, best.value))
	if value == "" || strings.EqualFold(value, displayNone) || strings.EqualFold(value, contentNormal) {
		return nil
	}

	hostStyle := e.stylePtr(host)
	style := e.pseudoStyle(host, pseudoEl, *hostStyle)

	if style.Display == cssDisplayNone {
		return nil
	}

	used := *style
	container := hostStyle
	if hostStyle.Display == displayContents {
		container = e.stylePtr(e.boxParent(host))
	}

	blockifyPseudo(&used, container)

	name := pseudoBoxBeforeName
	if pseudoEl == pseudoAfter {
		name = pseudoBoxAfterName
	}

	node := &html.Node{Type: html.ElementNode, Name: name, Parent: host}

	if child := e.pseudoBoxChild(node, host, pseudoEl, value, &used); child != nil {
		node.Children = []*html.Node{child}
	}

	// An empty inline box with no flex or grid parent paints nothing.
	if len(node.Children) == 0 && used.Display == cssDisplayInline && !outOfFlowStyle(&used) {
		return nil
	}

	// A cell outside a row has the anonymous table's margins: none.
	if used.Display == displayTableCell && container.Display != displayTableRow && !outOfFlowStyle(&used) {
		used.MarginTop, used.MarginRight, used.MarginBottom, used.MarginLeft = 0, 0, 0, 0
	}

	e.setSyntheticStyle(node, &used)

	return node
}

// blockifyPseudo applies the used-display rules of CSS 2.1 section 9.7 and of
// flex and grid items: floated and item boxes are never inline.
func blockifyPseudo(style, host *ResolvedStyle) {
	item := false

	switch host.Display {
	case displayFlex, displayInlineFlex, displayGrid, displayInlineGrid:
		item = true
	}

	// An out-of-flow box keeps its display: it decides whether the static
	// position is in the line or below it.
	if outOfFlowStyle(style) {
		style.Float = cssDisplayNone

		return
	}

	if item || style.Float != cssDisplayNone {
		style.Display = blockifyDisplayForFloat(style.Display)
	}
}

func outOfFlowStyle(style *ResolvedStyle) bool {
	return style.Position == positionAbsolute || style.Position == positionFixed
}

// pseudoBoxChild builds what the box holds: an image for url() content, else
// a text node. Images go through the same resolver as <img>.
func (e *engine) pseudoBoxChild(
	box, host *html.Node, pseudoEl, value string, style *ResolvedStyle,
) *html.Node {
	if src, ok := firstCSSUrl(value); ok {
		if ref := e.resolveImage(src); ref == nil || ref.data == nil {
			return nil
		}

		img := &html.Node{
			Type: html.ElementNode, Name: cssTagImg, Parent: box,
			Attrs:    map[string]string{"src": src},
			AttrList: []html.Attr{{Name: "src", Value: src}},
		}
		e.setSyntheticStyle(img, pseudoImageStyle(style))

		return img
	}

	text := e.pseudoContent(host, pseudoEl)
	if text == "" {
		return nil
	}

	child := &html.Node{Type: html.TextNode, Text: text, Parent: box}
	e.setSyntheticStyle(child, style)

	return child
}

// pseudoImageStyle is the style of the replaced content inside a box: it
// inherits text properties and takes none of the box's own.
func pseudoImageStyle(box *ResolvedStyle) *ResolvedStyle {
	style := *box
	style.groups = nil // edits below must not reach the box's own groups
	applyAnonymousFlexItemStyle(&style)
	style.Display = cssDisplayInline

	return &style
}

// pseudoInk reports generated text or images anywhere under node, so a cell
// that holds only generated content is not treated as a spacer.
func (e *engine) pseudoInk(node *html.Node) bool {
	if !e.hasPseudoContent() {
		return false
	}

	for _, child := range e.kids(node) {
		if (child.Name == pseudoBoxBeforeName || child.Name == pseudoBoxAfterName) && len(child.Children) > 0 {
			return true
		}

		// An anonymous table is looked into; its cells hold the boxes.
		if child.Name == anonymousTableName && slices.ContainsFunc(child.Children[0].Children, e.cellPseudoInk) {
			return true
		}

		if child.Type == html.ElementNode && e.pseudoInk(child) {
			return true
		}
	}

	return false
}

// cellPseudoInk is pseudoInk for one cell of an anonymous table.
func (e *engine) cellPseudoInk(cell *html.Node) bool {
	if cell.Name == pseudoBoxBeforeName || cell.Name == pseudoBoxAfterName {
		return len(cell.Children) > 0
	}

	return e.pseudoInk(cell)
}

// setSyntheticStyle records the used style of an engine-generated anonymous
// node (flex/multicol item wrappers). Synthetic styles live beside the
// immutable cascade map so every reader observes them through stylePtr.
func (e *engine) setSyntheticStyle(node *html.Node, style *ResolvedStyle) {
	if e.syntheticStyles == nil {
		e.syntheticStyles = make(map[*html.Node]*ResolvedStyle)
	}

	e.syntheticStyles[node] = style
	for i := range e.styleCache {
		if e.styleCache[i].node == node {
			e.styleCache[i].style = style
		}
	}
}
