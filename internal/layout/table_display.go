package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// useBlockForTableDisplay reports elements that set display:table only for
// shrink-to-fit (wiki figure thumbs) rather than real tabular structure.
func (e *engine) useBlockForTableDisplay(node *html.Node) bool {
	if node == nil || node.Type != html.ElementNode {
		return false
	}

	if node.Name == displayTable {
		return false
	}
	// Real tables nest tr/tbody/thead/tfoot/colgroup; figures nest a/img/figcaption.
	for _, c := range e.boxChildren(node) {
		if c.Type != html.ElementNode {
			continue
		}

		switch c.Name {
		case "tr", htmlTbody, htmlThead, htmlTfoot, htmlColgroup, "col", htmlCaption:
			return false
		}
	}

	return !e.isCSSTable(node)
}

// isCSSTable reports whether a table host or row group built from other
// elements holds only rows of cells, by computed display. The table builder
// skips anything else, so a looser match would lose content.
func (e *engine) isCSSTable(node *html.Node) bool {
	rows := 0

	for _, child := range e.boxChildren(node) {
		if child.Type == html.TextNode && strings.TrimSpace(child.Text) != "" {
			return false
		}

		if child.Type != html.ElementNode {
			continue
		}

		switch e.stylePtr(child).Display {
		case cssDisplayNone:
			continue
		case displayTableRow:
			if !e.holdsOnlyCells(child) {
				return false
			}
		case displayRowGroup, displayHeaderGroup, displayFooterGroup:
			if !e.isCSSTable(child) {
				return false
			}
		default:
			return false
		}

		rows++
	}

	return rows > 0
}

// holdsOnlyCells reports whether a row's content is all table cells.
func (e *engine) holdsOnlyCells(row *html.Node) bool {
	for _, child := range e.boxChildren(row) {
		if child.Type == html.TextNode && strings.TrimSpace(child.Text) != "" {
			return false
		}

		if child.Type != html.ElementNode {
			continue
		}

		if display := e.stylePtr(child).Display; display != displayTableCell && display != cssDisplayNone {
			return false
		}
	}

	return true
}
