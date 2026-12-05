package svg

import (
	"strings"

	"github.com/tdewolff/canvas"
)

// paintExtTag writes one self-closed tag from attrs without the dropped names
// (and without them inside a style attribute), then the set pairs in order.
func paintExtTag(name string, attrs []emulateAttr, drop []string, set [][2]string) string {
	names := make([]string, 0, len(drop)+len(set))
	names = append(names, drop...)

	for _, pair := range set {
		names = append(names, pair[0])
	}

	var out strings.Builder

	out.WriteByte('<')
	out.WriteString(name)

	for _, attr := range paintExtCleanAttrs(attrs, names) {
		out.WriteString(` ` + attr.name + `="` + attr.value + `"`)
	}

	for _, pair := range set {
		out.WriteString(` ` + pair[0] + `="` + pair[1] + `"`)
	}

	out.WriteString("/>")

	return out.String()
}

// paintExtGeometryNames are the attributes that describe the shape itself.
func paintExtGeometryNames() []string {
	return []string{"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r", "x1", "y1", "x2", "y2"}
}

// paintExtPlan is what one shape needs, worked out before any text is written.
type paintExtPlan struct {
	spec       paintExtSpec
	stroke     paintExtStrokeSpec
	shape      *canvas.Path
	area       *canvas.Path
	bounds     canvas.Rect
	fillPaint  string
	fillVisble bool
	align      string
	dashWork   bool
	fillGrad   *paintExtGradient
	strokeGrad *paintExtGradient
}

// emulatePaintExt rewrites one leaf shape that asks for stroke alignment,
// dash fitting, corner dashes or a tiled gradient paint. It reports no change
// when the shape or the values are outside what it can paint.
func emulatePaintExt(
	name string, attrs []emulateAttr, index map[string]string, ctx *paintExtCtx,
) (out string, handled bool) {
	if ctx == nil {
		return "", false
	}

	defer func() {
		if recover() != nil {
			out, handled = "", false
		}
	}()

	reader := newPaintExtReader(index)
	if reader.get("clip-path") != "" || reader.get("paint-order") != "" {
		return "", false
	}

	plan, ok := paintExtMakePlan(name, index, reader, ctx)
	if !ok {
		return "", false
	}

	fillPieces, fillDone := plan.fillPieces(attrs, ctx)
	strokePieces, strokeDone := plan.strokePieces(attrs, ctx)

	if !fillDone && !strokeDone {
		return "", false
	}

	var text strings.Builder

	text.WriteString(fillPieces)
	text.WriteString(plan.baseTag(name, attrs, index, fillDone, strokeDone))
	text.WriteString(strokePieces)

	return text.String(), true
}

// paintExtMakePlan reads the shape and the properties.
func paintExtMakePlan(
	name string, index map[string]string, reader paintExtReader, ctx *paintExtCtx,
) (paintExtPlan, bool) {
	plan := paintExtPlan{spec: paintExtRead(reader)}
	if !plan.spec.any() {
		return plan, false
	}

	plan.shape = paintExtShape(name, index)
	if plan.shape == nil || plan.shape.Empty() {
		return plan, false
	}

	plan.stroke = paintExtReadStroke(reader)
	plan.bounds = plan.shape.Bounds()

	rule := canvas.NonZero
	if emulateEvenOddRequested(index) {
		rule = canvas.EvenOdd
	}

	plan.area = emulateSafeSettle(plan.shape, rule)

	if fields := strings.Fields(reader.get(paintExtFill)); len(fields) > 0 {
		plan.fillPaint = fields[0]
	} else {
		plan.fillPaint = "black"
	}

	plan.fillVisble = !strings.EqualFold(plan.fillPaint, paintExtNone)

	plan.align = plan.spec.align
	if plan.area == nil || plan.area.Empty() || !paintExtAllClosed(plan.shape) ||
		(len(plan.stroke.dashes) > 0 && !plan.stroke.butt) {
		plan.align = ""
	}

	plan.dashWork = len(plan.stroke.dashes) > 0 && (plan.spec.justify != "" || plan.spec.corner > 0)

	if plan.spec.fill.active() && plan.fillVisble {
		plan.fillGrad = ctx.gradientFor(plan.fillPaint)
	}

	if plan.spec.stroke.active() && plan.stroke.visible() {
		plan.strokeGrad = ctx.gradientFor(plan.stroke.paint)
	}

	return plan, true
}

// tilePieces cuts region into one piece per tile and writes each piece with a
// gradient copy mapped to its tile. ok is false when the layout is not
// possible or equals the untiled paint.
func (p *paintExtPlan) tilePieces(
	region *canvas.Path, tile paintExtTile, grad *paintExtGradient, cover canvas.Rect, ctx *paintExtCtx,
	write func(d, defs, ref string) string,
) (string, bool) {
	box := paintExtOriginBox(tile.origin, p.bounds, p.stroke.width)

	rects, ok := paintExtTileRects(tile, box, cover)
	if !ok {
		return "", false
	}

	if len(rects) == 1 && paintExtSameRect(rects[0], p.bounds) {
		return "", false
	}

	var text strings.Builder

	for _, rect := range rects {
		piece := paintExtSafe(func() *canvas.Path {
			return region.And(canvas.Rectangle(rect.W(), rect.H()).Translate(rect.X0, rect.Y0))
		})
		if piece == nil || piece.Empty() {
			continue
		}

		defs, ref, mapped := ctx.mapGradient(grad, rect, piece.FastBounds())
		if !mapped {
			continue
		}

		text.WriteString(write(piece.ToSVG(), defs, ref))
	}

	return text.String(), true
}

func paintExtSameRect(a, b canvas.Rect) bool {
	return abs(a.X0-b.X0) < paintExtEpsilon*1e3 && abs(a.Y0-b.Y0) < paintExtEpsilon*1e3 &&
		abs(a.X1-b.X1) < paintExtEpsilon*1e3 && abs(a.Y1-b.Y1) < paintExtEpsilon*1e3
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}

	return v
}

// fillPieces writes the tiled fill, or reports false.
func (p *paintExtPlan) fillPieces(attrs []emulateAttr, ctx *paintExtCtx) (string, bool) {
	if p.fillGrad == nil || p.area == nil || p.area.Empty() {
		return "", false
	}

	drop := append(append(paintExtDropNames(), paintExtStrokeNames()...), "fill", "fill-opacity")

	keep := ""

	for _, attr := range attrs {
		if strings.EqualFold(attr.name, "fill-opacity") {
			keep = attr.value
		}
	}

	return p.tilePieces(p.area, p.spec.fill, p.fillGrad, p.bounds, ctx, func(d, defs, ref string) string {
		set := [][2]string{{"d", d}, {paintExtFill, ref}, {paintExtStroke, paintExtNone}}
		if keep != "" {
			set = append(set, [2]string{"fill-opacity", keep})
		}

		return defs + paintExtTag(emulatePathTag, attrs, drop, set)
	})
}

// strokePieces writes the stroke as geometry, or reports false.
func (p *paintExtPlan) strokePieces(attrs []emulateAttr, ctx *paintExtCtx) (string, bool) {
	if !p.stroke.visible() {
		return "", false
	}

	tiled := p.strokeGrad != nil
	if p.align == "" && !p.dashWork && !tiled {
		return "", false
	}

	centerline, ok := paintExtCenterline(p.shape, p.stroke, p.spec)
	if !ok || centerline == nil {
		return "", false
	}

	if p.align == "" && !tiled {
		return p.dashedCenter(attrs, centerline), true
	}

	region := p.strokeRegion(centerline)
	if region == nil {
		return "", false
	}

	if region.Empty() {
		return "", p.align != ""
	}

	drop := append(append(paintExtDropNames(), paintExtStrokeNames()...), "fill", "fill-opacity")
	write := func(d, defs, ref string) string {
		set := [][2]string{{"d", d}, {paintExtFill, ref}, {paintExtStroke, paintExtNone}}
		if p.stroke.opaque != "" {
			set = append(set, [2]string{"fill-opacity", p.stroke.opaque})
		}

		return defs + paintExtTag(emulatePathTag, attrs, drop, set)
	}

	if tiled {
		cover := paintExtOriginBox("stroke-box", p.bounds, p.stroke.width*2)

		if text, ok := p.tilePieces(region, p.spec.stroke, p.strokeGrad, cover, ctx, write); ok {
			return text, true
		}

		if p.align == "" {
			return "", false
		}
	}

	ref, defs := p.stroke.paint, ""

	if grad := ctx.gradientFor(p.stroke.paint); grad != nil {
		if mapped, id, ok := ctx.mapGradient(grad, p.bounds, region.FastBounds()); ok {
			defs, ref = mapped, id
		}
	}

	return write(region.ToSVG(), defs, ref), true
}

// dashedCenter writes a centered stroke whose dashes were cut out as geometry.
func (p *paintExtPlan) dashedCenter(attrs []emulateAttr, centerline *canvas.Path) string {
	drop := append(paintExtDropNames(), "stroke-dashoffset", "fill-opacity", "fill", "stroke-dasharray")
	set := [][2]string{{"d", centerline.ToSVG()}, {paintExtFill, paintExtNone}, {"stroke-dasharray", paintExtNone}}

	return paintExtTag(emulatePathTag, attrs, drop, set)
}

// strokeRegion builds the area the stroke covers: the centerline stroked at
// its width, or at double width and cut to the inside or outside of the shape
// for an inner or outer stroke.
func (p *paintExtPlan) strokeRegion(centerline *canvas.Path) *canvas.Path {
	width := p.stroke.width
	if p.align != "" {
		width *= 2
	}

	region := paintExtSafe(func() *canvas.Path {
		return centerline.Stroke(width, p.stroke.capper, p.stroke.joiner, canvas.Tolerance)
	})
	if region == nil {
		return nil
	}

	switch p.align {
	case paintExtInner:
		return paintExtSafe(func() *canvas.Path { return region.And(p.area) })
	case paintExtOuter:
		return paintExtSafe(func() *canvas.Path { return region.Not(p.area) })
	}

	return region
}

// baseTag writes the original shape for the parts that stay as they were:
// the fill unless it was tiled, the stroke unless it was rewritten, and the
// markers.
func (p *paintExtPlan) baseTag(name string, attrs []emulateAttr, index map[string]string, fillDone, strokeDone bool) string {
	hasFill := p.fillVisble && !fillDone
	hasStroke := p.stroke.visible() && !strokeDone
	hasMarkers := index["marker-start"] != "" || index["marker-mid"] != "" || index["marker-end"] != ""

	if !hasFill && !hasStroke && !hasMarkers {
		return ""
	}

	drop := paintExtPropNames()

	var set [][2]string

	if !hasFill {
		set = append(set, [2]string{paintExtFill, paintExtNone})
	}

	if !hasStroke {
		set = append(set, [2]string{paintExtStroke, paintExtNone})
	}

	return paintExtTag(name, attrs, drop, set)
}
