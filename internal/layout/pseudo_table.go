package layout

import (
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// A table, row group or row lays out only rows and cells, so generated content
// there gets the anonymous boxes of CSS 2.1 section 17.2.1 around it: a cell
// in a row, and a row holding a cell elsewhere. A table-cell box elsewhere
// gets the shrink-to-fit width of the anonymous table around it, and shares
// that table with the table-cell boxes next to it.

const (
	anonymousTableName = "::table"
	anonymousRowName   = "::row"
	anonymousCellName  = "::cell"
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
	node := e.anonymousBox(host, name, display)
	node.Children = []*html.Node{child}
	child.Parent = node

	return node
}

func (e *engine) anonymousBox(host *html.Node, name, display string) *html.Node {
	node := &html.Node{Type: html.ElementNode, Name: name, Parent: host}

	style := *e.stylePtr(host)
	style.groups = nil // edits below must not reach the host's own groups
	applyAnonymousFlexItemStyle(&style)
	style.Display = display
	e.setSyntheticStyle(node, &style)

	return node
}

// tableCellRuns gives the table-cell boxes among a host's children their
// anonymous table. Adjacent cells, generated or not, share one; a lone
// generated cell shrinks to its content.
func (e *engine) tableCellRuns(host *html.Node, children []*html.Node) []*html.Node {
	if !slices.ContainsFunc(children, e.isCellElement) {
		return children
	}

	switch e.stylePtr(host).Display {
	case displayTableRow, displayFlex, displayInlineFlex, displayGrid, displayInlineGrid:
		return children
	}

	out := make([]*html.Node, 0, len(children))

	for start := 0; start < len(children); {
		cells, end := e.cellRun(children, start)

		switch {
		case len(cells) == 0:
			end = max(end, start+1)
			out = append(out, children[start:end]...)
		case len(cells) == 1 && isPseudoBox(cells[0]):
			e.shrinkStrayCell(cells[0], e.stylePtr(cells[0]))
			out = append(out, children[start:end]...)
		default:
			out = append(out, e.sharedCellTable(host, cells))
		}

		start = end
	}

	return out
}

func (e *engine) isCellElement(node *html.Node) bool {
	return node.Type == html.ElementNode && e.stylePtr(node).Display == displayTableCell
}

// cellRun collects the table-cell boxes from start on, past white space, and
// returns the index after the last one.
func (e *engine) cellRun(children []*html.Node, start int) ([]*html.Node, int) {
	var cells []*html.Node

	end := start

	for i := start; i < len(children); i++ {
		child := children[i]
		if child.Type != html.ElementNode {
			if child.Type == html.TextNode && !isAllWhitespace(child.Text) {
				break
			}

			continue
		}

		style := e.stylePtr(child)
		if style.Display == cssDisplayNone {
			continue
		}

		if style.Display != displayTableCell || outOfFlowStyle(style) || style.Float != cssDisplayNone {
			break
		}

		cells, end = append(cells, child), i+1
	}

	return cells, end
}

// sharedCellTable is the anonymous table and row around a run of cells, built
// once per run. The cells keep their parents, so DOM nodes are not changed.
func (e *engine) sharedCellTable(host *html.Node, cells []*html.Node) *html.Node {
	key := pseudoContentKey{node: cells[0], pseudo: anonymousTableName}
	if cached, ok := e.pseudoBoxes[key]; ok {
		return cached
	}

	row := e.anonymousBox(host, anonymousRowName, displayTableRow)
	row.Children = cells
	table := e.anonymousTableBox(host, anonymousTableName, displayTable, row)

	if e.pseudoBoxes == nil { // no pseudo-element made a box before this run
		e.pseudoBoxes = make(map[pseudoContentKey]*html.Node)
	}

	e.pseudoBoxes[key] = table

	return table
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
