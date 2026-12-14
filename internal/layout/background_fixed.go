package layout

import (
	"math"
	"strings"
)

// background-attachment: fixed in a paginated engine.
//
// The positioning area of a fixed layer is the page content box (Options
// Width and Height), not the element box. The display list carries one
// template op per fixed layer instead of final tiles, plus a BgFixedInfo that
// says where the tile sits on its page and how the element clip box relates
// to the template rect. A paginating host (the PDF writer) expands each
// template into one set of tiles per page the element fragments across, all
// at the same page-relative anchor and clipped to the element fragment.
// A consumer that never paginates paints the template as is: it is the tile
// clipped to the element clip box and to the anchor page band, so it still
// lands inside the element.

// BgFixedInfo is the data a host needs to expand one fixed-layer template op.
type BgFixedInfo struct {
	// AnchorX and AnchorY are the page-relative positioned tile origin:
	// AnchorX is a canvas X (pages share the content-left origin) and
	// AnchorY is measured from the page content top.
	AnchorX, AnchorY float64
	TileW, TileH     float64
	// PageW and PageH are the page content box the size and position
	// percentages resolved against.
	PageW, PageH float64
	// ClipDX and ClipDY are the clip box origin minus the template rect
	// origin at layout time. Uniform pagination shifts move both by the same
	// delta, so the offset recovers the final clip box later.
	ClipDX, ClipDY float64
	ClipW, ClipH   float64
	RepeatX        string
	RepeatY        string
}

// BgFixedValue returns the fixed-layer template data of op, or nil.
func (op Op) BgFixedValue() *BgFixedInfo {
	if op.opExtra == nil {
		return nil
	}

	return op.opExtra.BgFixed
}

func (op *Op) setBgFixed(info *BgFixedInfo) {
	op.detachExtra().BgFixed = info
}

// fixedPageOrigin returns the page content box of the page holding posY. ok is
// false when the page geometry is unknown, in which case fixed layers keep
// scroll behavior.
func fixedPageOrigin(e *engine, posY float64) (float64, float64, float64, bool) {
	pageW, pageH := e.opts.Width, e.opts.Height
	if pageW <= 0 || pageH <= 0 || math.IsNaN(posY) || math.IsInf(posY, 0) {
		return 0, 0, 0, false
	}

	page := 0
	if posY > 0 {
		page = int(posY / pageH)
	}

	return float64(page) * pageH, pageW, pageH, true
}

func intersectClipRects(a, b clipRect) clipRect {
	x1 := math.Max(a.x, b.x)
	y1 := math.Max(a.y, b.y)
	x2 := math.Min(a.x+a.w, b.x+b.w)
	y2 := math.Min(a.y+a.h, b.y+b.h)

	return clipRect{x: x1, y: y1, w: math.Max(0, x2-x1), h: math.Max(0, y2-y1)}
}

// appendFixedTemplate emits the single template op for one fixed layer.
// destX and destY are canvas coordinates on the anchor page (the page holding
// the element top at layout time); pageStart is that page top.
func appendFixedTemplate(
	dst []Op, baseOp Op, clip clipRect,
	destX, destY, destW, destH, pageStart, pageW, pageH float64,
	repeatX, repeatY string,
) []Op {
	if destW <= 0 || destH <= 0 || clip.w <= 0 || clip.h <= 0 {
		return dst
	}

	tile := clipRect{x: destX, y: destY, w: destW, h: destH}
	band := clipRect{x: 0, y: pageStart, w: pageW, h: pageH}
	rect := intersectClipRects(intersectClipRects(tile, clip), band)

	template := baseOp
	if rect.w > clipPointTolerance && rect.h > clipPointTolerance {
		template.X, template.Y, template.W, template.H = rect.x, rect.y, rect.w, rect.h
	} else {
		// The tile misses the element on the anchor page. Keep a sliver
		// inside the first fragment so clipping and pagination passes retain
		// the op; the stored clip offset still recovers the element clip box.
		frag := intersectClipRects(clip, band)
		if frag.w <= clipPointTolerance || frag.h <= clipPointTolerance {
			frag = clip
		}

		template.X, template.Y = frag.x, frag.y
		template.W = math.Min(1, frag.w)
		template.H = math.Min(1, frag.h)

		if template.W <= clipPointTolerance {
			template.W = frag.w
		}

		if template.H <= clipPointTolerance {
			template.H = frag.h
		}
	}

	template.setBgFixed(&BgFixedInfo{
		AnchorX: destX, AnchorY: destY - pageStart,
		TileW: destW, TileH: destH,
		PageW: pageW, PageH: pageH,
		ClipDX: clip.x - template.X, ClipDY: clip.y - template.Y,
		ClipW: clip.w, ClipH: clip.h,
		RepeatX: repeatX, RepeatY: repeatY,
	})

	return append(dst, template)
}

// bgAttachmentIsFixed reports whether the attachment token for layer index is
// fixed. Unknown tokens read as scroll.
func bgAttachmentIsFixed(value string, layerIndex int) bool {
	return strings.EqualFold(strings.TrimSpace(backgroundAttachmentForLayer(value, layerIndex)), backgroundAttachFixed)
}
