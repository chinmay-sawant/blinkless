package layout

import (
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
	IsTableRow       bool
	IsTableCell      bool
	Fixed            bool
	Sticky           bool
	StickyID         int
	StickyInsets     [4]float64 // top, right, bottom, left in points
	StickySet        [4]bool    // true when the matching inset is not auto
	Overflow         string     // sticky scrollport selector (overflow keyword)
	HasCalloutChrome bool
}

// PaginationMeta carries the lightweight box tree and root print properties
// that a paginating PDF backend needs on top of Display.Ops.
type PaginationMeta struct {
	Boxes           []PrintBox
	RootColorScheme string
	RootColorAdjust string
}

// ExtractPaginationMeta snapshots the box tree and pagination flags from res
// before res is released. Returns nil when res or res.root is nil.
func ExtractPaginationMeta(res *Result) *PaginationMeta {
	if res == nil || res.root == nil {
		return nil
	}

	meta := &PaginationMeta{
		Boxes: make([]PrintBox, 0, len(res.boxes)),
	}

	if res.root.style != nil {
		meta.RootColorScheme = res.root.style.containment().ColorScheme
		meta.RootColorAdjust = res.root.style.containment().ColorAdjust
	}

	var walk func(node *box, parentIdx int)
	walk = func(node *box, parentIdx int) {
		if node == nil {
			return
		}

		idx := len(meta.Boxes)
		pb := PrintBox{
			ParentIndex:  parentIdx,
			OpStart:      node.opStart,
			OpEnd:        node.opEnd,
			X:            node.x,
			Y:            node.y,
			W:            node.w,
			H:            node.height,
			IsTable:      node.kind == boxKindTable,
			IsTableCell:  node.kind == boxKindCell,
			Sticky:       node.sticky,
			StickyID:     node.stickyID,
			StickyInsets: [4]float64{node.stickyTop, node.stickyRight, node.stickyBottom, node.stickyLeft},
			StickySet:    [4]bool{node.stickyTopSet, node.stickyRightSet, node.stickyBottomSet, node.stickyLeftSet},
		}

		if node.node != nil {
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
			pb.HasCalloutChrome = (bdr.BorderRadius > 0 || bdr.BorderRadiusPercent > 0 || node.style.BGColor[3] > 0) &&
				bdr.BorderLeft.Style == solidKeyword && bdr.BorderLeft.Width > 2
		}

		meta.Boxes = append(meta.Boxes, pb)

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
