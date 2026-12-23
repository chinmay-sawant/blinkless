package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// PrintBox is one element box's print-pagination metadata in document preorder.
// Coordinates are in canvas points (y down), matching Op coordinates.
type PrintBox struct {
	ParentIndex      int
	OpStart          int
	OpEnd            int
	X, Y, W, H       float64
	Tag              string
	ID               string
	WKTarget         string // data-wk-target, the TOC entry anchor
	Display          string
	FlexWrap         string
	Position         string
	Float            string
	PageName         string
	BreakBefore      string
	BreakAfter       string
	BreakInside      string
	MarginBreak      string
	MarginTop        float64
	PaddingBottom    float64
	StyleHeight      float64
	StyleHeightPct   float64
	Orphans          int
	Widows           int
	IsTable          bool
	IsThead          bool
	IsTfoot          bool // cell of the table's footer group, repeated per page
	IsTableRow       bool
	IsTableCell      bool
	Fixed            bool
	Sticky           bool
	StickyID         int
	StickyInsets     [4]float64 // top, right, bottom, left in points
	StickySet        [4]bool    // true when the matching inset is not auto
	Overflow         string     // sticky scrollport selector (overflow keyword)
	HasCalloutChrome bool

	// Reading order, footnote and copy-into inputs for a paginating backend.
	// ReadingFlow and the two declared strings are the normalized declared
	// values ("" when unset). FlexOrder is the CSS order integer. DOMIndex is
	// the index among the parent element's DOM children, -1 when unknown.
	ReadingFlow     string
	ReadingOrder    string
	FlexOrder       int
	DOMIndex        int
	FootnoteDisplay string
	FootnotePolicy  string
	CopyInto        string
	FlowFrom        string
	// CopyAttrs holds the element attribute values named by attr(name)
	// levels of CopyInto.
	CopyAttrs map[string]string
	// RepaintBackground is nil for a box without background images.
	RepaintBackground BackgroundRepaint
	// Content-box insets and sizing, in points, for copy-into placement.
	PaddingLeft, PaddingTop             float64
	BorderLeft, BorderTop, BorderBottom float64
	BorderRight                         float64
	BorderBoxSizing                     bool
	// WritingMode is the computed CSS writing-mode. A paginating backend
	// keeps a vertical box whole.
	WritingMode string

	// Heading and CSS bookmark metadata for PDF outline / TOC builders.
	HeadingText         string
	Class               string
	BookmarkLevel       int
	BookmarkLevelSet    bool
	BookmarkLabel       string
	BookmarkLabelSet    bool
	BookmarkStateClosed bool
}

// PaginationMeta carries the lightweight box tree and root print properties
// that a paginating PDF backend needs on top of Display.Ops.
type PaginationMeta struct {
	// Boxes holds one PrintBox per box in preorder. It is empty when a
	// PaginationVisitor consumed the boxes instead.
	Boxes []PrintBox
	// Count is the number of boxes walked, whether or not they were kept.
	Count           int
	RootColorScheme string
	RootColorAdjust string
}

// PaginationVisitor receives each box as the walk builds it, in the same
// preorder and with the same index Boxes would use. The PrintBox is reused
// for the next box, so a visitor copies out anything it keeps. The root
// color fields of meta are already set.
type PaginationVisitor func(meta *PaginationMeta, idx int, box *PrintBox)

// ExtractPaginationMeta snapshots the box tree and pagination flags from res
// before res is released. Returns nil when res or res.root is nil.
//
// With a non-nil visit, boxes are handed to it one at a time and meta.Boxes
// stays empty, so a large document never holds one PrintBox per box at once.
func ExtractPaginationMeta(res *Result, visit PaginationVisitor) *PaginationMeta {
	if res == nil || res.root == nil {
		return nil
	}

	meta := &PaginationMeta{}
	if visit == nil {
		meta.Boxes = make([]PrintBox, 0, len(res.boxes))
	}

	// scratch is reused for every box so the visitor path allocates none.
	var scratch PrintBox

	if res.root.style != nil {
		meta.RootColorScheme = res.root.style.containment().ColorScheme
		meta.RootColorAdjust = res.root.style.containment().ColorAdjust
	}

	var walk func(node *box, parentIdx int)
	walk = func(node *box, parentIdx int) {
		if node == nil {
			return
		}

		idx := meta.Count
		meta.Count++

		scratch = PrintBox{
			ParentIndex:  parentIdx,
			OpStart:      node.opStart,
			OpEnd:        node.opEnd,
			X:            node.x,
			Y:            node.y,
			W:            node.w,
			H:            node.height,
			IsTable:      node.kind == boxKindTable,
			IsTableCell:  node.kind == boxKindCell,
			IsTfoot:      node.inFooter,
			Sticky:       node.sticky,
			StickyID:     node.stickyID,
			StickyInsets: [4]float64{node.stickyTop, node.stickyRight, node.stickyBottom, node.stickyLeft},
			StickySet:    [4]bool{node.stickyTopSet, node.stickyRightSet, node.stickyBottomSet, node.stickyLeftSet},
		}
		pb := &scratch
		pb.RepaintBackground = node.repaintBackground

		pb.DOMIndex = -1

		if node.node != nil {
			if parent := node.node.Parent; parent != nil {
				for idx, sib := range parent.Children {
					if sib == node.node {
						pb.DOMIndex = idx

						break
					}
				}
			}

			pb.Tag = strings.ToLower(node.node.Name)
			pb.ID = node.node.Attribute("id")
			pb.WKTarget = node.node.Attribute("data-wk-target")
			pb.IsThead = pb.Tag == "thead" || (pb.IsTableCell && cellInThead(node.node))
			pb.IsTableRow = pb.Tag == "tr"
		}

		if node.style != nil {
			frag := node.style.fragmentation()
			flx := node.style.flex()
			bdr := node.style.borders()
			pb.Display = node.style.Display
			pb.FlexWrap = flx.FlexWrap
			pb.Position = node.style.Position
			pb.WritingMode = node.style.positioning().WritingMode
			pb.Overflow = node.style.Overflow
			pb.Float = node.style.Float
			pb.PageName = frag.PageName
			pb.BreakBefore = frag.PageBreakBefore
			pb.BreakAfter = frag.PageBreakAfter
			pb.BreakInside = frag.PageBreakInside
			pb.MarginBreak = frag.MarginBreak
			pb.MarginTop = node.style.MarginTop
			pb.PaddingBottom = node.style.PaddingBottom
			pb.StyleHeight = node.style.Height
			pb.StyleHeightPct = node.style.HeightPercent
			pb.Orphans = frag.Orphans
			pb.Widows = frag.Widows
			pb.Fixed = node.style.Position == positionFixed
			pb.FlexOrder = flx.FlexOrder
			pb.FlowFrom = node.style.fragmentation().FlowFrom
			pb.PaddingLeft = node.style.PaddingLeft
			pb.PaddingTop = node.style.PaddingTop
			pb.BorderLeft = borderLayoutWidth(node.style, bdr.BorderLeft)
			pb.BorderTop = borderLayoutWidth(node.style, bdr.BorderTop)
			pb.BorderBottom = borderLayoutWidth(node.style, bdr.BorderBottom)
			pb.BorderRight = borderLayoutWidth(node.style, bdr.BorderRight)
			pb.BorderBoxSizing = node.style.geometry().BoxSizing == "border-box"

			if declared := node.style.Declared; declared != nil {
				pb.ReadingFlow = declared.ReadingFlow
				pb.ReadingOrder = declared.ReadingOrder
				pb.FootnoteDisplay = declared.FootnoteDisplay
				pb.FootnotePolicy = declared.FootnotePolicy
				pb.CopyInto = declared.CopyInto
				pb.CopyAttrs = copyIntoAttrValues(declared.CopyInto, node.node)
			}
			pb.HasCalloutChrome = (bdr.BorderRadius > 0 || bdr.BorderRadiusPercent > 0 || node.style.BGColor[3] > 0) &&
				bdr.BorderLeft.Style == solidKeyword && bdr.BorderLeft.Width > 2

			populatePrintBoxBookmark(pb, node.node, node.style)
		}

		if visit != nil {
			visit(meta, idx, pb)
		} else {
			meta.Boxes = append(meta.Boxes, *pb)
		}

		for _, child := range node.children {
			walk(child, idx)
		}
	}

	walk(res.root, -1)

	return meta
}

func cellInThead(cell *html.Node) bool {
	for cur := cell.Parent; cur != nil; cur = cur.Parent {
		switch strings.ToLower(cur.Name) {
		case "thead":
			return true
		case "table", "tbody", "tfoot":
			return false
		}
	}

	return false
}

// copyIntoAttrValues returns the attribute values that the attr(name) levels
// of a copy-into list ask for, or nil when it names none.
func copyIntoAttrValues(list string, node *html.Node) map[string]string {
	if node == nil || !strings.Contains(list, "attr(") {
		return nil
	}

	var out map[string]string

	for _, tok := range strings.Fields(strings.ReplaceAll(list, ",", " ")) {
		arg, ok := funcArgs(tok, "attr")
		if !ok || arg == "" {
			continue
		}

		if out == nil {
			out = map[string]string{}
		}

		out[arg] = node.Attribute(arg)
	}

	return out
}

func isPrintHeadingTag(tag string) bool {
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	default:
		return false
	}
}

func populatePrintBoxBookmark(pb *PrintBox, node *html.Node, style *ResolvedStyle) {
	if pb == nil || style == nil {
		return
	}

	if style.CustomProps != nil {
		if raw, ok := style.CustomProps[bookmarkLevelCustomKey]; ok {
			if lvl, err := strconv.Atoi(raw); err == nil && lvl > 0 {
				pb.BookmarkLevel = lvl
				pb.BookmarkLevelSet = true
			}
		}

		if state, ok := style.CustomProps[bookmarkStateCustomKey]; ok && state == "closed" {
			pb.BookmarkStateClosed = true
		}
	}

	if !pb.BookmarkLevelSet && style.Declared != nil &&
		strings.EqualFold(strings.TrimSpace(style.Declared.BookmarkLevel), "none") {
		pb.BookmarkLevel = 0
		pb.BookmarkLevelSet = true
	}

	if node != nil && (isPrintHeadingTag(pb.Tag) || pb.BookmarkLevelSet) {
		text := node.TextContent()
		pb.HeadingText = text
		pb.Class = node.Attribute("class")

		if style.CustomProps != nil {
			if rawLabel, ok := style.CustomProps[bookmarkLabelCustomKey]; ok {
				label, keep := parseBookmarkLabelValue(rawLabel, text)
				pb.BookmarkLabelSet = true
				if keep {
					pb.BookmarkLabel = label
				}
			}
		}
	}
}
