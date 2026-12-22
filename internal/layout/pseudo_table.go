package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// A table, row group or row lays out only rows and cells, so generated content
// there gets the anonymous boxes of CSS 2.1 section 17.2.1 around it: a cell
// in a row, and a row holding a cell elsewhere. A table-cell box elsewhere
// gets the shrink-to-fit width of the anonymous table around it.

const (
	anonymousRowName  = "::row"
	anonymousCellName = "::cell"
)

// tableKids returns the children the table walk reads for node: its DOM
// children plus the anonymous rows or cells of its pseudo-elements.
func (e *engine) tableKids(node *html.Node) []*html.Node {
	if !e.hasPseudoContent() || node == nil || node.Type != html.ElementNode || isPseudoBox(node) {
		return node.Children
	}

	row := e.stylePtr(node).Display == displayTableRow
	before := e.tablePseudo(node, pseudoBefore, row)
	after := e.tablePseudo(node, pseudoAfter, row)

	if before == nil && after == nil {
		return node.Children
	}

	out := make([]*html.Node, 0, len(node.Children)+pseudoBoxChildren)
	if before != nil {
		out = append(out, before)
	}

	out = append(out, node.Children...)

	if after != nil {
		out = append(out, after)
	}

	return out
}

// tablePseudo is the row, or for a row host the cell, that carries one
// pseudo-element. An out-of-flow box needs no table structure and has no
// place in it, so it is left out.
func (e *engine) tablePseudo(host *html.Node, pseudoEl string, inRow bool) *html.Node {
	key := pseudoContentKey{node: host, pseudo: pseudoEl}
	if cached, ok := e.pseudoBoxes[key]; ok {
		return cached
	}

	inner := e.pseudoBox(host, pseudoEl)
	if inner == nil || outOfFlowStyle(e.stylePtr(inner)) {
		return nil
	}

	node := inner
	if !inRow || e.stylePtr(inner).Display != displayTableCell {
		node = e.anonymousTableBox(host, anonymousCellName, displayTableCell, inner)
	}

	if !inRow {
		node = e.anonymousTableBox(host, anonymousRowName, displayTableRow, node)
	}

	e.pseudoBoxes[key] = node

	return node
}

func (e *engine) anonymousTableBox(host *html.Node, name, display string, child *html.Node) *html.Node {
	node := &html.Node{Type: html.ElementNode, Name: name, Parent: host, Children: []*html.Node{child}}
	child.Parent = node

	style := *e.stylePtr(host)
	style.groups = nil // edits below must not reach the host's own groups
	applyAnonymousFlexItemStyle(&style)
	style.Display = display
	e.setSyntheticStyle(node, &style)

	return node
}

// shrinkStrayCell sizes a table-cell box outside a row as the anonymous table
// around it would: to its content, with no margins.
func (e *engine) shrinkStrayCell(node *html.Node, style *ResolvedStyle) {
	style.MarginTop, style.MarginRight, style.MarginBottom, style.MarginLeft = 0, 0, 0, 0

	if style.Width >= 0 || style.WidthPercent >= 0 || e.scale <= 0 {
		return
	}

	_, maxW := e.measureCellMinMax(node, style)

	if style.geometry().BoxSizing != borderBox {
		maxW -= style.horizontalChrome(e)
	}

	style.Width = max(maxW, 0) / e.scale
	style.editGeometry().MaxWidthPercent = percentDivisor
}
