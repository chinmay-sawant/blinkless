package layout

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/chinmay-sawant/blinkless/css"
	icss "github.com/chinmay-sawant/blinkless/internal/css"
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	ilayout "github.com/chinmay-sawant/blinkless/internal/layout"
	"github.com/chinmay-sawant/blinkless/internal/pubstate"
)

// cssPxToPt matches css.Apply and the old bitmap viewport: 1 CSS pixel is
// 0.75 points at 96 dpi.
const cssPxToPt = 72.0 / 96.0

// fallbackViewportPx is the bitmap path's width when the caller left the
// viewport unset. Percentage heights then use that same width as their
// containing block, which is the fallback the bitmap renderer used.
const fallbackViewportPx = 1024

// printFitMinOverflowPt is the smallest content overflow (in points) that
// triggers the print width fit, the same threshold the native PDF path uses
// for its smart shrink. A hair of overflow (a fractional pixel) is noise.
const printFitMinOverflowPt = 0.1

// DisplayOp is one display-list operation. It is the internal Op under an
// exported name so a caller outside this module can read the retained
// display list that layout produces and replay it onto its own canvas
// instead of consuming a flattened bitmap.
//
// Coordinates are in canvas points, y down, and for DisplayOpText and
// DisplayOpBullet Y is the baseline. Multiply by Display.PixelPerPoint to
// reach CSS pixels.
//
// Two kinds carry no paint and must be skipped: DisplayOpNoop, which the
// clipper leaves behind when it deactivates an operation, and DisplayOpUnknown,
// which is the boundary marker for a mask, blend, or isolation group. Treat any kind
// outside the list below as inert, so a kind added later cannot be mistaken for
// a fill.
//
// Use the accessor methods (LinkURI, ImageBytes, ImageAlt, Transform,
// ProjectiveTransformValue,
// BlendModeName, Opacity, Outline, IsCanvasBackground, FontFeatures, TextLanguage, TextAutospace,
// TextTransformValue, NoFakeBoldValue, PathValue, CornerPathValue, GlyphBasisValue,
// TextFillImage, TextStrokeFillImage, TextStrokeAlpha, TextFillTint) for the
// rare payload rather than the promoted fields: the payload sits behind an embedded pointer to an
// unexported type, so a caller cannot build or inspect it, and every accessor
// answers safely when it is absent. The plain fields (Kind, X, Y, W, H, R, G,
// B, Alpha, Width, Size, LetterSpacing, Text, Font, Grid, the radii,
// StrokeMask, LineInset, RotateDeg, Bold, FakeOblique, IsJPEG, IsBackground,
// Fixed, Pinned, Positioned, StickyID, ZIndex, ZIndexSet, XformSet, ID) are
// always safe to read. A host that owns a Display exclusively (no other
// goroutine reads it, and it is not a retained base for RelayoutElement) may
// write the plain geometry and paint fields of its own ops (X, Y, W, H, Alpha,
// R, G, B, RotateDeg, XformSet) to animate them in place; that is the
// supported patch contract, so no extra setter is needed. Payload and
// derived state, and any op of a shared or retained Display, must change only
// through the Set* methods or a new layout.
//
// A text op that paints its glyphs with a CSS gradient or a url() image
// (fill-image, or stroke-image for the -webkit-text-stroke outline) answers
// TextFillImage (TextStrokeFillImage) with an OpImage-kind op in canvas
// points: the encoded gradient or image (IsJPEG set for a JPEG) and the
// rectangle it covers, already placed for the op's fill-break (bounding-box,
// slice, or clone). A host scales the image to that rectangle and draws the
// glyphs as a mask over it; the op's own R, G, B stays the flat fallback.
// A paint that sets fill-size, fill-position or fill-repeat (stroke- for the
// outline) arrives already tiled, sized and positioned: the image covers the
// rectangle and is composed over the flat color of the run (CSS paints
// fill-color under fill-image), so a glyph the tiles do not reach keeps its
// color and the host needs no tiling of its own. A paint that sets none of them
// stretches a url() image to the rectangle.
//
// The alpha of a text paint color (fill-color, a color fill-image, rgba(),
// hsla(), #rrggbbaa, transparent, and the space-separated forms) is the op's
// Alpha, which Opacity() folds in. The alpha of the outline color
// (stroke-color, a color stroke-image) is TextStrokeAlpha, 1 when opaque; a
// host that draws the outline separately applies it in place of the op's
// Alpha. A color under a gradient or image is only its fallback, and its alpha
// is not applied. A plain color fill-image is not an image: it
// already sits in the op's R, G, B. A run without an image answers false, so
// a consumer that never asks paints the flat color as before. The text-shadow
// copies of a run answer false: a shadow is the plain shadow color.
//
// A host that animates the color of such a run recolors it with
// SetTextFillTint(r, g, b, mix) and reads it back with TextFillTint: the paint
// is mixed toward the color by mix (0 is the gradient as laid out), the gradient
// image and its shared bytes stay untouched, and a host applies the tint where
// it draws the image (multiply the image by 1-mix, then add the color times mix
// and the image alpha).
//
// An element group is read through the existing Group, GroupBoundary,
// IsGroupBegin, and IsGroupEnd methods, which are also nil-safe.
//
// Font is a *pdf.Font from an internal package, so a caller cannot declare a
// variable of that type. It does not need to: the face exposes Ascent,
// UnitsPerEm, and Bytes, and a face cache can be keyed on the op.Font value
// itself. Bytes hands the raw SFNT face to an independent shaper.
type DisplayOp = ilayout.Op

// ProjectiveTransform is a perspective mapping retained for payloads that
// cannot be expressed as final vector geometry.
type ProjectiveTransform = ilayout.ProjectiveTransform

// DisplayPoint is one point in canvas coordinates.
type DisplayPoint = ilayout.DisplayPoint

// DisplayPath is straight-edged drawing geometry attached to an operation.
type DisplayPath = ilayout.DisplayPath

// PrintBox is one element box's print-pagination metadata in document preorder.
type PrintBox = ilayout.PrintBox

// PaginationMeta carries the box tree and root print properties needed by a
// paginating PDF backend on top of Display.Ops.
type PaginationMeta = ilayout.PaginationMeta

// AnchorVisiblePair is one anchor-visible target and its anchor.
type AnchorVisiblePair = ilayout.AnchorVisiblePair

// GlyphBasis describes the local direction and scale of a projected text run.
type GlyphBasis = ilayout.GlyphBasis

// CornerPath is the command list of one DisplayOpPath: the shaped outline
// of a corner-shape box. Read it with CornerPathValue.
type CornerPath = ilayout.CornerPath

// BgFixedInfo is the expansion data of a background-attachment: fixed template
// op. Read it with BgFixedValue.
type BgFixedInfo = ilayout.BgFixedInfo

// PathCmd is one command of a CornerPath: a verb with its control and end
// points.
type PathCmd = ilayout.PathCmd

// PathVerb names one CornerPath command.
type PathVerb = ilayout.PathVerb

// Path command verbs. An alias does not inherit the constants, so they are
// restated here next to the CornerPath alias.
const (
	// PathMoveTo starts a new contour at Pts[0].
	PathMoveTo = ilayout.PathMoveTo
	// PathLineTo draws a straight edge to Pts[0].
	PathLineTo = ilayout.PathLineTo
	// PathQuadTo draws a quadratic curve through control Pts[0] to Pts[1].
	PathQuadTo = ilayout.PathQuadTo
	// PathCubicTo draws a cubic curve through controls Pts[0], Pts[1] to Pts[2].
	PathCubicTo = ilayout.PathCubicTo
	// PathClose closes the current contour.
	PathClose = ilayout.PathClose
)

// DisplayGroup is the CSS element compositing group an operation belongs to.
// BackdropFilter carries CSS backdrop-filter metadata for the host painter.
type DisplayGroup = ilayout.BlendGroup

// MaskDescriptor, MaskRaster, MaskLayer, and MaskBorder describe the mask
// frames carried by a display group.
type MaskDescriptor = ilayout.MaskDescriptor
type MaskRaster = ilayout.MaskRaster
type MaskLayer = ilayout.MaskLayer
type MaskBorder = ilayout.MaskBorder

// DisplayKind is the operation kind. It is a distinct type, so a consumer
// working with kinds declares values of this type rather than plain integers.
type DisplayKind = ilayout.OpKind

// Display operation kinds. These mirror the internal OpKind values; an alias
// does not inherit the constants, so they are restated here.
const (
	// DisplayOpNoop is a deactivated operation. The clipper writes it when
	// overflow removes an operation from the page, and it paints nothing.
	// Skip it. It is 255, outside the sequence below.
	DisplayOpNoop = ilayout.OpKindNoop
	// DisplayOpUnknown is the zero kind. Layout emits it only as the boundary
	// marker that opens or closes a mask, blend, or isolation group, which carries no
	// paint; test GroupBoundary to tell a marker from an unset kind. No painter
	// matches it, so treat it as inert rather than as a fill.
	DisplayOpUnknown = ilayout.OpUnknown
	// DisplayOpFillRect is a filled rectangle, with per-corner radii for a
	// rounded or elliptical box.
	DisplayOpFillRect = ilayout.OpFillRect
	// DisplayOpStrokeRect is a stroked rectangle. StrokeMask selects sides
	// when non-zero; zero means the complete rounded rectangle.
	DisplayOpStrokeRect = ilayout.OpStrokeRect
	// DisplayOpLine is one stroked segment. Width is in points.
	DisplayOpLine = ilayout.OpLine
	// DisplayOpText is one shaped text run. Y is the baseline.
	DisplayOpText = ilayout.OpText
	// DisplayOpImage is one image with its encoded payload and pixel bounds.
	// Read the payload with ImageBytes, not the promoted fields.
	DisplayOpImage = ilayout.OpImage
	// DisplayOpLinkURI is a link target; it paints nothing itself.
	DisplayOpLinkURI = ilayout.OpLinkURI
	// DisplayOpBullet is a generated list marker. Y is the baseline.
	DisplayOpBullet = ilayout.OpBullet
	// DisplayOpGridRun is one table row's collapsed border grid, carried as
	// ordered segments in Grid. Replay the segments in order.
	DisplayOpGridRun = ilayout.OpGridRun
	// DisplayOpPath is one corner-shape path for a non-round box. Read the
	// commands with CornerPathValue; the op bounds stay the border box.
	// A round box never uses this kind: it keeps the fill and stroke radii.
	DisplayOpPath = ilayout.OpPath
)

// Display is a retained display list plus the canvas it was laid out for.
type Display struct {
	// Ops are the operations in source order. Replay them in the order
	// DisplayOrder returns, not in this order, so z-index, the outline paint
	// layer, and the chrome-below-content rule are honored.
	Ops []DisplayOp
	// OpOwners maps each operation index in Ops to the nearest element box
	// that owns it. Shared operations spanning sibling boxes map to their
	// nearest common element ancestor. -1 means no element owns the operation.
	OpOwners []int

	// Order indexes Ops in paint order, ready to iterate.
	Order []int

	// Boxes are the element border boxes from the same placement, in document
	// order, in CSS pixels. A caller uses them for hit testing.
	//
	// The slice may come from an engine pool. Release clears it and hands the
	// backing array back, so a caller that keeps Boxes, or a sub-slice of it,
	// past Release must copy it first (slices.Clone). Release also sets
	// Boxes to nil, so reads through the Display itself fail visibly rather
	// than seeing zeroed or reused boxes.
	Boxes []Box

	// Keyframes are parsed @keyframes rules in stylesheet source order. When
	// names repeat, the last rule with that name is the selected rule.
	Keyframes []KeyframesRule

	// Width and Height are the canvas size in CSS pixels. Height is the
	// taller of the laid-out content and the requested minimum, converted
	// straight from points. An unset requested height does not raise the
	// canvas; it only supplies the percentage-height containing block.
	Width, Height int

	// PointsPerPixel and PixelPerPoint convert between the op coordinate space
	// (points) and the canvas size above (CSS pixels). PointsPerPixel is
	// points per CSS pixel (72/96); PixelPerPoint is CSS pixels per point
	// (96/72). They are reciprocals.
	PointsPerPixel, PixelPerPoint float64

	// ForcedBreaks holds canvas-point Y coordinates where a new page must
	// start, from page-break-before and page-break-after always. Values are
	// sorted ascending with near duplicates merged. A paginator clamps them
	// to its own page grid and ignores any at or past the content end.
	ForcedBreaks []float64

	// KeepTogether holds canvas-point [start, end] ranges that must not
	// straddle a page boundary: break-inside avoid boxes, every table row,
	// a heading and the content that follows it, and single-line blocks
	// whose line cannot fit the page it starts on, so a line moves with its
	// padding, border, and background. A paginator keeps a range on one page
	// when the range fits that page and lets taller ranges split.
	KeepTogether [][2]float64

	// Pagination holds the opt-in print-pagination box tree and root print
	// properties populated when Options.IncludePagination is true.
	Pagination *PaginationMeta

	// AnchorVisible lists absolute boxes with position-visibility
	// anchor-visible and their anchors as PaginationMeta.Boxes indices.
	// Populated with Pagination; the backend hides a target whose painted
	// pages share no page with its anchor.
	AnchorVisible []AnchorVisiblePair

	// result keeps the placement this display list was built from. A host
	// that edits the tree and asks for one element's patch hands it back to
	// the engine, so the engine re-places that element inside the layout it
	// already made. It is unexported: the public surface of a display is
	// the list itself.
	//
	// It is kept only when the caller asked for it with
	// Options.RetainState. Without that the placement is dropped when the
	// layout returns, and the display keeps nothing but the list a host
	// draws.
	result *ilayout.Result

	// zoom is the scale the layout ran at. A print layout fitted to the
	// canvas width keeps that scale here, so a later element patch uses the
	// same scale as the page it patches. Zero means no scale.
	zoom float64

	// ownsBoxes reports whether Release may clear and return Boxes to the
	// display box slice pool. Cleared when a patch shares or reuses the
	// slice on a successor display.
	ownsBoxes bool

	// boxByID lazily maps element IDs to their first index in Boxes so
	// repeated restamp frames avoid linear scans over Display.Boxes.
	boxByID map[string]int
}

// Release returns retained resources (boxes, style chunks, store chunks)
// back to their respective engine pools. It is safe to call multiple times.
//
// Ownership: Release is the end of the Display's life. Afterwards the Display
// can no longer seed RelayoutElement, Boxes is nil, and any Box slice a caller
// kept from the Display may be zeroed or reused by a later layout. Ops,
// OpOwners and Order are ordinary heap slices Release leaves alone, but they
// can reference engine state that was recycled, so treat the whole Display as
// dead. A successor Display produced by RelayoutElement that shares the Boxes
// slice owns it; releasing the predecessor never frees what the successor
// still uses. Skipping Release is always safe: the engine then simply
// allocates fresh storage and the garbage collector reclaims the old.
func (d *Display) Release() {
	if d == nil {
		return
	}

	if d.result != nil {
		d.result.Release()
		d.result = nil
	}

	if d.ownsBoxes && d.Boxes != nil {
		releaseBoxSlice(d.Boxes)
		d.Boxes = nil
		d.ownsBoxes = false
	}

	d.boxByID = nil
}

// DisplayList lays doc out and returns its display list. It does not paint
// a page bitmap. A caller replays the operations onto its own canvas and
// keeps text as glyphs. Images on the list stay encoded payloads: an
// orientation or clip that cannot stay in the source bytes is re-encoded
// as a PNG on that one operation, which is the bitmap fallback.
//
// A print layout is fitted to the canvas width: when the laid-out content
// draws past it, the document is re-laid out at a uniform scale of
// width/contentWidth, the print renderers' smart shrink (Chrome print fit,
// wkhtmltopdf smart shrinking). Without the fit an overflowing composition
// (a transformed full-page background, a wide table) produces operations
// that a paginating consumer may split across pages.
//
// DisplayList does not apply a raster pixel budget. A caller that paints
// the list should apply its own size limit.
//
// The display keeps no retained layout state, so RelayoutElement refuses it.
// A host that patches elements lays the page out with
// DisplayListOptions and Options.RetainState set.
func DisplayList(ctx context.Context, doc *css.Document) (*Display, error) {
	return DisplayListOptions(ctx, doc, Options{Images: nil, RetainState: false})
}

// DisplayListOptions is DisplayList with the optional image resolver and the
// optional retained layout state.
//
// The image resolver is the one DisplayListOptions has always taken. The
// retained state is opt-in: set Options.RetainState when the host will patch
// an element with RelayoutElement. Without it the placement the layout
// produced is dropped when the layout returns, and the display keeps only
// the operations and the boxes.
func DisplayListOptions(ctx context.Context, doc *css.Document, options Options) (*Display, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("layout: context: %w", err)
	}

	styled, ok := pubstate.StyledOf(doc)
	if !ok {
		return nil, ErrNilDocument
	}

	widthPt, heightPt := displayViewportPt(styled)

	font, err := pdf.DefaultFont()
	if err != nil {
		return nil, fmt.Errorf("layout: default font: %w", err)
	}

	layoutOpts := displayLayoutOptions(styled, font, options, widthPt, heightPt)
	if options.CullWindow != nil && options.CullWindow.BottomPx > options.CullWindow.TopPx {
		layoutOpts.ViewportCull = true
		layoutOpts.CullTopPt = options.CullWindow.TopPx * cssPxToPt
		layoutOpts.CullBottomPt = options.CullWindow.BottomPx * cssPxToPt
	}

	res, err := layoutDisplay(ctx, styled.Root, layoutOpts, options)
	if err != nil {
		return nil, fmt.Errorf("layout: display: %w", err)
	}

	// Print fit: re-lay out at the scale that fits op content to the canvas
	// width when the document draws past it. When the caller supplied an
	// explicit Zoom, keep that scale instead of overriding with print fit.
	zoom := options.Zoom
	if zoom <= 0 {
		res, zoom, err = fitPrintWidth(ctx, styled, layoutOpts, res, widthPt)
		if err != nil {
			return nil, err
		}
	}

	// CSS perspective is resolved in Blinkless. The public list carries the
	// resulting paths and text basis, leaving consumers with drawing geometry.
	if options.IncludePagination && !options.KeepProjection {
		// Print backends take the baked affine flatten, not the projective quad.
		ilayout.DropProjectiveTransforms(res.Ops)
	}

	if err := ilayout.FinalizeDisplayOps(res.Ops); err != nil {
		return nil, fmt.Errorf("layout: display geometry: %w", err)
	}

	// Canvas height is the taller of the content and the requested minimum.
	// A zero request does not raise the canvas.
	canvasPt := res.Height
	if _, minPt := displayViewportPt(styled); styled.HeightPx > 0 && minPt > canvasPt {
		canvasPt = minPt
	}

	forced, keep := ilayout.PageBreaks(res, heightPt)

	displayList := newDisplay(res, styled.Sheets, canvasPt, forced, keep, zoom, options.RetainState, options.SkipBoxes && !options.RetainState)
	if options.IncludePagination {
		displayList.Pagination = ilayout.ExtractPaginationMeta(res, ilayout.PaginationVisitor(options.PaginationVisitor))
		displayList.AnchorVisible = ilayout.ExtractAnchorVisible(res)
	}

	if !options.RetainState {
		res.Release()
	}

	return displayList, nil
}

const maxPooledIntSliceCap = 65536

// intSlicePool stores typed slice headers; intSliceHdrPool recycles empty
// *[]int headers so rent and release never box headers or discard backings.
var (
	intSlicePool    = sync.Pool{}
	intSliceHdrPool = sync.Pool{}
)

func rentIntSlice(need int) []int {
	if need <= 0 {
		return nil
	}

	if hdr, ok := intSlicePool.Get().(*[]int); ok {
		scratch := *hdr
		*hdr = nil

		intSliceHdrPool.Put(hdr)

		if cap(scratch) >= need {
			return scratch[:need]
		}
	}

	return make([]int, need)
}

// releaseIntSlice returns an int scratch to the pool. The stored header comes
// back from intSliceHdrPool, or is created once on a cold return, so the slice
// header is not boxed into a fresh allocation per call.
func releaseIntSlice(scratch []int) {
	if cap(scratch) == 0 || cap(scratch) > maxPooledIntSliceCap {
		return
	}

	scratch = scratch[:0]

	header, ok := intSliceHdrPool.Get().(*[]int)
	if !ok {
		header = new([]int)
	}

	*header = scratch
	intSlicePool.Put(header)
}

const maxPooledBoxSliceCap = 8192

// boxSlicePool stores cleared Box backing slices released from Display.Release.
// boxSliceHdrPool recycles the *[]Box headers so Put never boxes a slice header.
var (
	boxSlicePool    = sync.Pool{}
	boxSliceHdrPool = sync.Pool{}
)

// rentBoxSlice returns a zero-length Box slice with room for at least need
// entries, reusing a released backing when its capacity fits without pinning
// an oversized slice.
func rentBoxSlice(need int) []Box {
	if need <= 0 {
		return nil
	}

	if need <= maxPooledBoxSliceCap {
		if hdr, ok := boxSlicePool.Get().(*[]Box); ok {
			scratch := *hdr
			*hdr = nil

			boxSliceHdrPool.Put(hdr)

			if cap(scratch) >= need && cap(scratch) <= need*2 {
				return scratch[:0]
			}
		}
	}

	return make([]Box, 0, need)
}

// releaseBoxSlice clears and returns an owned Display.Boxes backing to
// boxSlicePool when its capacity is within maxPooledBoxSliceCap.
func releaseBoxSlice(scratch []Box) {
	if cap(scratch) == 0 || cap(scratch) > maxPooledBoxSliceCap {
		return
	}

	clear(scratch[:cap(scratch)])
	scratch = scratch[:0]

	header, ok := boxSliceHdrPool.Get().(*[]Box)
	if !ok {
		header = new([]Box)
	}

	*header = scratch
	boxSlicePool.Put(header)
}

func collectPlacedBoxes(res *ilayout.Result, zoom float64, skipBoxes bool) ([]Box, []int) {
	boxCount := 0
	if res != nil {
		boxCount = res.BoxCount()
	}

	var boxes []Box
	if !skipBoxes {
		boxes = rentBoxSlice(boxCount)
	}

	var parents []int

	if boxCount > 0 {
		parents = rentIntSlice(boxCount)[:0]
	}

	options := ilayout.WalkPlacedOptions{IncludeText: true, LayoutScale: zoom}

	ilayout.WalkPlacedWithOptions(res, options, func(item *ilayout.PlacedElement) {
		if !skipBoxes {
			idx := len(boxes)
			boxes = append(boxes, Box{})
			fillBoxFrom(&boxes[idx], item)
		}

		parents = append(parents, item.ParentIndex)
	})

	return boxes, parents
}

// maxCanvasPixels caps Display.Width and Height. A host multiplies the two
// to check a memory budget, so each must stay a positive int that cannot
// overflow in the product on a 64-bit host.
const maxCanvasPixels = 1 << 30

// canvasPixels converts a canvas extent in points to whole pixels, rounding
// up so content is not cut, and clamps it to [0, maxCanvasPixels]. A
// conversion of a huge or non-finite float to int is implementation defined,
// so the clamp runs on the float. The epsilon keeps a float error such as
// 800.0000000001 from adding a pixel.
func canvasPixels(pt float64) int {
	px := math.Ceil(pt*ptToPx - 1e-6)
	if math.IsNaN(px) || px < 0 {
		return 0
	}

	if px > maxCanvasPixels {
		return maxCanvasPixels
	}

	return int(px)
}

// parallelOrderOps is the operation count from which a second goroutine sorts
// the paint order. Below it the sort costs about as much as the handoff.
const parallelOrderOps = 2048

// placeAndOrder walks the boxes of res and derives the operation owners and
// the paint order. The order needs the operations only, so a large page sorts
// them while the walk runs.
func placeAndOrder(res *ilayout.Result, zoom float64, skipBoxes bool) (boxes []Box, parents, owners, order []int) {
	if res == nil || len(res.Ops) < parallelOrderOps {
		boxes, parents = collectPlacedBoxes(res, zoom, skipBoxes)
		owners, order = emitOwnersAndOrder(res, parents)

		return boxes, parents, owners, order
	}

	var sorting sync.WaitGroup

	sorting.Go(func() {
		order = ilayout.PaintOrderBuf(res.Ops, rentIntSlice(len(res.Ops)))
	})

	boxes, parents = collectPlacedBoxes(res, zoom, skipBoxes)
	owners = ilayout.OperationOwnersFromParentsBuf(res, parents, rentIntSlice(len(res.Ops)))

	sorting.Wait()

	return boxes, parents, owners, order
}

// newDisplay builds the public display list from a placement.
//
// The retained layout state is opt-in. Without it the placement is dropped
// here, so the resolved styles and the box tree the layout built become
// garbage instead of living as long as the display does.
func newDisplay(
	res *ilayout.Result,
	sheets []*icss.Stylesheet,
	canvasPt float64,
	forced []float64,
	keep [][2]float64,
	zoom float64,
	retain bool,
	skipBoxes bool,
) *Display {
	boxes, parents, owners, order := placeAndOrder(res, zoom, skipBoxes)

	if parents != nil {
		releaseIntSlice(parents)
	}

	display := &Display{
		Ops:            res.Ops,
		OpOwners:       owners,
		Order:          order,
		Boxes:          boxes,
		Keyframes:      keyframesFrom(sheets),
		Width:          canvasPixels(res.Width),
		Height:         canvasPixels(canvasPt),
		PointsPerPixel: 1 / ptToPx,
		PixelPerPoint:  ptToPx,
		ForcedBreaks:   forced,
		KeepTogether:   keep,
		result:         nil,
		zoom:           0,
		ownsBoxes:      boxes != nil,
	}

	if retain {
		display.result = res
		display.zoom = zoom

		res.Retain()
	}

	return display
}

// newDisplayForPatch builds the display of a patched placement from the
// display it replaces. A patch re-places a subtree inside the page it already
// laid out, so everything the page keeps is carried over from prev instead of
// being derived again: the @keyframes rules of the document, the canvas size,
// the point and pixel scale, and the retained zoom.
//
// Page breaks are supplied by the caller because a patch can change them and
// only the caller knows whether it did.
//
// deriveOwners says whether this build derives the operation owners and the
// paint order. The single-element path does. The batch path maintains both
// incrementally across its splices and installs them on the returned display,
// so it passes false and pays for neither the placed-parent slice nor the two
// derivations.
//
// When boxCount matches len(prev.Boxes), the boxes slice from prev is reused
// in place without allocating. The parents slice is rented from a pool and
// released immediately after emission. When deriving owners, the operation
// owners and paint order slices from prev are reused when their capacity fits.
func newDisplayForPatch(
	res *ilayout.Result,
	prev *Display,
	forced []float64,
	keep [][2]float64,
	deriveOwners bool,
) *Display {
	if res == nil {
		return nil
	}

	boxCount := res.BoxCount()

	boxes, parents := collectPatchBoxes(res, deriveOwners, patchBoxes(deriveOwners, prev, boxCount), prev.zoom)

	display := &Display{
		Ops:            res.Ops,
		OpOwners:       nil,
		Order:          nil,
		Boxes:          boxes,
		Keyframes:      prev.Keyframes,
		Width:          prev.Width,
		Height:         prev.Height,
		PointsPerPixel: prev.PointsPerPixel,
		PixelPerPoint:  prev.PixelPerPoint,
		ForcedBreaks:   forced,
		KeepTogether:   keep,
		result:         res,
		zoom:           prev.zoom,
		ownsBoxes:      boxes != nil,
	}

	if deriveOwners {
		var prevOwners, prevOrder []int
		if prev != nil {
			prevOwners = prev.OpOwners
			prevOrder = prev.Order
		}

		display.OpOwners, display.Order = emitOwnersAndOrder(res, parents, prevOwners, prevOrder)

		if parents != nil {
			releaseIntSlice(parents)
		}
	}

	if prev != nil && prev.result != nil && prev.result != res {
		prev.result.TransferChunksTo(res)
	}

	res.Retain()

	return display
}

// patchBoxes picks the box slice for a patch: the previous display's boxes in
// place when their length or near capacity matches, otherwise a fresh slice.
func patchBoxes(deriveOwners bool, prev *Display, boxCount int) []Box {
	if deriveOwners && prev != nil {
		if len(prev.Boxes) == boxCount {
			prev.ownsBoxes = false

			return prev.Boxes[:0]
		}

		if cap(prev.Boxes) >= boxCount && cap(prev.Boxes) <= boxCount*2 {
			if boxCount < len(prev.Boxes) {
				clear(prev.Boxes[boxCount:])
			}

			prev.ownsBoxes = false

			return prev.Boxes[:0]
		}
	}

	if boxCount == 0 {
		return nil
	}

	return rentBoxSlice(boxCount)
}

// collectPatchBoxes fills the box slice from the placement and, when owners
// are derived, rents and fills the parent index scratch beside it.
func collectPatchBoxes(res *ilayout.Result, deriveOwners bool, boxes []Box, zoom float64) ([]Box, []int) {
	boxCount := res.BoxCount()

	var parents []int

	if deriveOwners && boxCount > 0 {
		parents = rentIntSlice(boxCount)[:0]
	}

	if boxCount > 0 {
		options := ilayout.WalkPlacedOptions{IncludeText: true, LayoutScale: zoom}

		ilayout.WalkPlacedWithOptions(res, options, func(item *ilayout.PlacedElement) {
			idx := len(boxes)
			boxes = append(boxes, Box{})
			fillBoxFrom(&boxes[idx], item)

			if deriveOwners {
				parents = append(parents, item.ParentIndex)
			}
		})
	}

	return boxes, parents
}

// emitOwnersAndOrder derives the per-operation element owners and the paint
// order from one shared op slice capture, so display construction sizes both
// slices from the count known before emission and issues the two derivations
// as one emission step. The owners mapping is the one
// OperationOwnersFromParents computes and the order is the one PaintOrder
// computes; fusing the step changes no op, ID, owner, order, or box.
//
// An optional destination buffer pair (owners, order) can be passed in dest;
// when provided with sufficient capacity, both slices are reused in place
// without allocating.
func emitOwnersAndOrder(res *ilayout.Result, parents []int, dest ...[]int) ([]int, []int) {
	if res == nil {
		return nil, nil
	}

	ops := res.Ops
	opCount := len(ops)

	var owners, order []int

	var ownersBuf, orderBuf []int
	if len(dest) > 0 {
		ownersBuf = dest[0]
	}

	if len(dest) > 1 {
		orderBuf = dest[1]
	}

	if cap(ownersBuf) >= opCount {
		ownersBuf = ownersBuf[:opCount]
	} else {
		if ownersBuf != nil {
			releaseIntSlice(ownersBuf)
		}

		ownersBuf = rentIntSlice(opCount)
	}

	if cap(orderBuf) >= opCount {
		orderBuf = orderBuf[:opCount]
	} else {
		if orderBuf != nil {
			releaseIntSlice(orderBuf)
		}

		orderBuf = rentIntSlice(opCount)
	}

	owners = ilayout.OperationOwnersFromParentsBuf(res, parents, ownersBuf)
	order = ilayout.PaintOrderBuf(ops, orderBuf)

	return owners, order
}

func keyframesFrom(sheets []*icss.Stylesheet) []KeyframesRule {
	total := 0

	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		total += len(sheet.Keyframes)
	}

	var rules []KeyframesRule

	if total > 0 {
		rules = make([]KeyframesRule, 0, total)
	}

	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		for _, source := range sheet.Keyframes {
			rule := KeyframesRule{Name: source.Name, Keyframes: make([]Keyframe, len(source.Keyframes))}

			for frameIndex, frame := range source.Keyframes {
				declarations := make([]KeyframeDeclaration, 0, len(frame.Declarations))

				for _, declaration := range frame.Declarations {
					if declaration.Important {
						continue
					}

					declarations = append(declarations, KeyframeDeclaration{
						Property: declaration.Prop,
						Value:    declaration.Value,
					})
				}

				rule.Keyframes[frameIndex] = Keyframe{Offset: frame.Offset, Declarations: declarations}
			}

			rules = append(rules, rule)
		}
	}

	return rules
}

// displayLayoutOptions builds the layout options for one display run: the
// fixed viewport, the document's registry, sheets, media, and state, the
// caller's image resolver, zoom, and background setting.
func displayLayoutOptions(
	styled pubstate.Styled,
	font *pdf.Font,
	options Options,
	widthPt, heightPt float64,
) ilayout.Options {
	return ilayout.Options{
		Width:                  widthPt,
		Height:                 heightPt,
		Font:                   font,
		Registry:               styled.Registry,
		Sheets:                 styled.Sheets,
		Media:                  styled.Media,
		State:                  styled.State,
		Images:                 options.Images,
		Zoom:                   options.Zoom,
		Background:             !options.NoBackground,
		NormalLineHeightRatio:  options.NormalLineHeightRatio,
		PaginatedPDF:           options.IncludePagination,
		HostFilters:            options.HostFilters,
		HostRoundedBackgrounds: options.HostRoundedBackgrounds,
		InsideBorders:          options.InsideBorders,
	}
}

// fitPrintWidth re-lays a print result out at width/contentWidth when its
// content draws past the canvas width, the print renderers' smart shrink.
// A screen result and a fitting print result return unchanged. The returned
// scale is the one the layout ran at, zero when no fit applied.
func fitPrintWidth(
	ctx context.Context,
	styled pubstate.Styled,
	opts ilayout.Options,
	res *ilayout.Result,
	widthPt float64,
) (*ilayout.Result, float64, error) {
	zoom, fit := printFitZoom(styled.Media, widthPt, res.MaxContentX)
	if !fit {
		return res, 0, nil
	}

	if err := ctx.Err(); err != nil {
		return nil, 0, fmt.Errorf("layout: context: %w", err)
	}

	opts.Zoom = zoom

	fitted, err := ilayout.LayoutContext(ctx, styled.Root, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("layout: display: %w", err)
	}

	return fitted, zoom, nil
}

// printFitZoom returns the uniform scale that fits op content to the canvas
// width for a print layout, or false when no fit applies. Print renderers
// shrink an overflowing composition to the paper width (Chrome's print fit,
// wkhtmltopdf's smart shrinking); the native PDF path applies the same
// width/contentWidth factor before painting. Only print media fits, because
// a screen renderer keeps overflowing content at its authored scale.
func printFitZoom(media string, widthPt, contentX float64) (float64, bool) {
	if !strings.EqualFold(strings.TrimSpace(media), "print") {
		return 0, false
	}

	if widthPt <= 0 || math.IsNaN(widthPt) || math.IsInf(widthPt, 0) ||
		contentX <= widthPt+printFitMinOverflowPt {
		return 0, false
	}

	zoom := widthPt / contentX
	if zoom <= 0 || zoom >= 1 {
		return 0, false
	}

	return zoom, true
}

// displayViewportPt returns the viewport width and height in points for a
// styled document. An unset width falls back to fallbackViewportPx, and an
// unset height uses that resolved width.
func displayViewportPt(styled pubstate.Styled) (float64, float64) {
	if styled.ViewportWidthPt > 0 {
		heightPt := styled.ViewportHeightPt
		if heightPt <= 0 {
			heightPt = float64(styled.HeightPx) * cssPxToPt
		}

		if heightPt <= 0 {
			heightPt = styled.ViewportWidthPt
		}

		return styled.ViewportWidthPt, heightPt
	}

	widthPx := float64(styled.WidthPx)
	if widthPx <= 0 {
		widthPx = fallbackViewportPx
	}

	// Unset height uses the viewport width, in points. That is the bitmap
	// renderer's containing-block fallback for percentage heights.
	heightPt := float64(styled.HeightPx) * cssPxToPt
	if heightPt <= 0 {
		heightPt = widthPx * cssPxToPt
	}

	return widthPx * cssPxToPt, heightPt
}

// DisplayOrder returns the indices that put ops in paint order. It is the
// same policy the PDF writer and the rasterizer use, so a replay matches
// their layering.
func DisplayOrder(ops []DisplayOp) []int {
	return ilayout.PaintOrder(ops)
}

// DisplayFakeBold reports whether a text op must synthesize weight by
// double-striking, because its face is upright but the op is bold. The check
// is CJK-aware and honors the no-fake-bold gate, so a caller should ask rather
// than test op.Bold itself.
func DisplayFakeBold(op *DisplayOp) bool {
	return ilayout.FakeBoldFor(op)
}

// DisplayWordSpacing returns the extra advance after each space in a
// text op, in points, or 0 when the run declares no word-spacing. A
// host painter adds it after every space glyph on top of the normal
// advance and any letter-spacing.
func DisplayWordSpacing(op *DisplayOp) float64 {
	return op.TextWordSpacing()
}

// DisplayTransformText applies the CSS text-transform named by an op and
// returns the text to draw. It returns the input unchanged for "none" and for
// an unrecognized value.
func DisplayTransformText(text, transform string) string {
	return ilayout.TransformInlineText(text, transform)
}
