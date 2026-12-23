package layout

import (
	"image"
	"image/color"
	"math"
	"strings"
)

// fill-image, fill-color, fill-break and their stroke partners (CSS Fill and
// Stroke 3) on HTML text.
//
// The pinned rasterizer paints these for SVG (svg_paint_ext.go). HTML text
// does not go through it, so an OpText carries the paint itself:
//
//   - fill-color, when no ordinary color rule is closer, replaces the run
//     color (R, G, B) of the op, and its alpha becomes the op's Alpha (the
//     alpha of a gradient or image fallback color is not applied).
//   - fill-image with a CSS gradient (linear, radial or conic, repeating or
//     not) rides on the op as a TextFill: a PNG of the gradient and the
//     rectangle it covers. The host draws the glyphs as a mask over that
//     image. The run color stays on the op as the flat fallback and as the
//     paint under a gradient with transparent stops.
//   - fill-image with a url(...) raster or SVG image rides on the op the same
//     way. The image comes from the same resolver and decoder as
//     background-image: url(), so the engine opens nothing a background could
//     not. It is stretched to the rectangle of its fill-break group unless
//     fill-repeat, fill-size or fill-position is set; then the image arrives
//     sized, positioned and tiled inside that rectangle (text_fill_tile.go). A
//     url() that does not load paints its fallback color (url(x) #rrggbb) when
//     it has one, and the run color otherwise.
//   - fill-image with a plain color (or none) is a flat paint and obeys the
//     same precedence as fill-color: it recolors the run unless an ordinary
//     color rule is closer, and it layers above fill-color on one element.
//   - stroke-color and stroke-image do the same for the -webkit-text-stroke
//     outline (Op.TextStrokeFill), when the run has a stroke width; the alpha
//     of the outline color is Op.TextStrokeAlpha.
//
// The rectangle depends on fill-break and on how the text wrapped, so an op
// first records a pending request at emit time and resolveTextFills turns
// every request of one inline formatting context into its final rectangle
// once all lines are placed. A rectangle is stored relative to the op's own
// X and Y, so a later translation of the display list moves paint and glyphs
// together.
//
// fill-break names how one element's gradient spreads over its line
// fragments. A fragment is the union of the glyph boxes the element has on one
// line; a box spans the font ascent above the baseline to its descent below.
//
//	bounding-box (initial): one gradient over the union box of all fragments.
//	slice: the fragments sit end to end in one strip as wide as their summed
//	       widths; each fragment shows the next slice of one gradient.
//	clone: each fragment gets a whole gradient over its own box.
//
// Consecutive text runs with the same paint form one element's group: a run
// with a different or no text paint, between two runs, ends the group. The
// text-shadow copies of a run are not text paint of the element and do not
// end a group (they are marked on the op and skipped); a shadow stays the
// plain shadow color, as CSS says.

// textPaintLayer selects the glyph fill or the glyph outline.
type textPaintLayer uint8

const (
	textPaintFill textPaintLayer = iota
	textPaintStroke
)

// TextFill is a gradient image that paints the glyphs of one text op.
//
// Image is the encoded PNG (shared by the ops of one group, never changed).
// X, Y, W and H are the rectangle the image covers, in points, relative to the
// op's own X and Y (Y is the baseline), so a host places it with the op's
// position at paint time. A host draws the glyph mask, keeps the image where
// the mask is opaque, and scales the image to the rectangle.
type TextFill struct {
	Image      []byte
	ImgW, ImgH int
	// JPEG reports that Image holds a JPEG, not a PNG; an url() image keeps
	// the bytes the resolver returned.
	JPEG       bool
	X, Y, W, H float64

	pend *textFillPending
}

// textFillPending is a gradient request that has no rectangle yet.
type textFillPending struct {
	key     string
	layer   string
	current [3]float64
	interp  string
	brk     string
	// asc and desc are the font ascent and descent in points; lineRel is the
	// distance from the baseline to the line box top. All three are
	// independent of where the line sits, so they survive a shift.
	asc, desc, lineRel float64
	// ref is the decoded image of a url() fill; nil for a gradient.
	ref *imageRef
	// tile is the first layer of origin, repeat, size and position
	// (text_fill_tile.go). grow is the half stroke width a stroke-box origin
	// adds to the rectangle, fsize the font size for em lengths, ppu the image
	// pixels per point of a tiled image, and natW and natH the natural size of
	// a url() image in points.
	tile       textTile
	grow       float64
	fsize, ppu float64
	natW, natH float64
	// under is the flat color of the run (the outline color for a stroke
	// layer). A tiled image is composed over it, as CSS paints fill-color under
	// fill-image, so a glyph the tiles do not reach keeps its color.
	under [3]float64
	// underClear is 1 minus the alpha of under.
	underClear float64
	// over is the translucent text color painted over a clipped background
	// (text_fill_clip.go).
	over color.NRGBA
}

// Break values of fill-break and stroke-break.
const (
	textBreakBoundingBox = "bounding-box"
	textBreakSlice       = "slice"
	textBreakClone       = "clone"
)

// textFillColorProp is the property that overrides a flat color; the same
// name as the SVG longhand.
const textFillColorProp = "fill-color"

// textFillImageProp is fill-image; a plain color there acts like fill-color.
const textFillImageProp = "fill-image"

// inheritTextFillColor computes TextColorWins: an own color declaration is an
// ordinary rule and wins over fill-color, an own fill-color without one does
// not, and otherwise the parent decides.
func inheritTextFillColor(dst, parent *ResolvedStyle, raw map[string]string) {
	if _, ok := raw["color"]; !ok {
		setColorClear(dst, parent.inlineText().ColorClear)
	}

	wins := parent.inlineText().TextColorWins

	if _, ok := raw["color"]; ok {
		wins = true
	} else if _, ok = raw[textFillColorProp]; ok {
		wins = false
	} else if image, ok := raw[textFillImageProp]; ok && isFlatPaintItem(image) {
		wins = false
	}

	// Most elements keep the initial false; writing it would copy the group.
	if dst.inlineText().TextColorWins != wins {
		dst.editInlineText().TextColorWins = wins
	}
}

// withTextPaint records fill-color, fill-image, stroke-color and stroke-image
// on one text run. ascent and descent are the run's font metrics in points,
// lineTop is the top of its line box, baseline its baseline. A run that
// declares none of them is returned unchanged and pays nothing.
func (op Op) withTextPaint(e *engine, style *ResolvedStyle, ascent, descent, lineTop, baseline float64) Op {
	if style == nil {
		return op
	}

	clipImage := backgroundClipTextImage(style)
	colorAlpha := 1 - style.inlineText().ColorClear
	if style.Declared == nil && clipImage == "" {
		return op.withColorAlpha(style)
	}

	declared := *style.declared()
	clipped := declared.FillImage == "" && clipImage != ""

	if declared.FillImage == "" {
		declared.FillImage = clipImage
	}

	if declared.FillColor == "" && declared.FillImage == "" &&
		declared.StrokeColor == "" && declared.StrokeImage == "" {
		return op.withColorAlpha(style)
	}

	fillTile := textTileOf(declared.FillOrigin, declared.FillRepeat, declared.FillSize, declared.FillPosition)
	fillSrc := e.textPaintSource(style, declared.FillImage, declared.FillBreak, fillTile, ascent, descent, lineTop-baseline)
	fillAlpha := colorAlpha

	if inline := style.inlineText(); inline.TextFillSet {
		// -webkit-text-fill-color beats both color and fill-color.
		op.R, op.G, op.B = inline.TextFillColor[0], inline.TextFillColor[1], inline.TextFillColor[2]
		fillAlpha = 1 - inline.TextFillClear
	} else if !inline.TextColorWins {
		if color, alpha, ok := parseUsedColorAlpha(declared.FillColor, style.Color); ok {
			op.R, op.G, op.B = color[0], color[1], color[2]
			fillAlpha = alpha
		}

		// fill-image paints above fill-color on one element.
		if fillSrc.hasFlat {
			op.R, op.G, op.B = fillSrc.flat[0], fillSrc.flat[1], fillSrc.flat[2]
			fillAlpha = fillSrc.alpha
		}

	}

	// Under a gradient or image the color is only the fallback behind
	// transparent stops: its alpha does not fade the picture, so it is kept
	// apart (TextFlatAlpha).
	if fillSrc.pending == nil {
		op = op.withTextAlpha(fillAlpha)
	}

	var strokeSrc textPaintSource

	if style.inlineText().TextStrokeWidth > 0 {
		strokeTile := textTileOf(declared.StrokeOrigin, declared.StrokeRepeat, declared.StrokeSize, declared.StrokePosition)
		strokeSrc = e.textPaintSource(
			style, declared.StrokeImage, declared.StrokeBreak, strokeTile, ascent, descent, lineTop-baseline,
		)
		op = op.withStrokeColor(style, strokeSrc)
		if !strokeSrc.hasFlat && declared.StrokeColor == "" {
			op = op.withOutlineAlpha(style, colorAlpha)
		}
	}

	// A run with a baked transform keeps the flat color. A quarter-turned run
	// (vertical writing, RotateDeg) keeps its gradient: the rectangle is
	// stored in the run's own unrotated text space, as for a run under a CSS
	// transform, and the host turns glyphs and rectangle together about the
	// baseline origin, so the gradient runs along the text.
	if op.XformSet {
		// No gradient on this run, so the color alpha paints it after all.
		if fillSrc.pending != nil {
			op = op.withTextAlpha(fillAlpha)
		}

		return op
	}

	fill := fillSrc.pending

	stroke := strokeSrc.pending

	if fill != nil && clipped {
		fill, fillAlpha = clipTextUnder(fill, [3]float64{op.R, op.G, op.B}, fillAlpha)
		if fill == nil {
			op = op.withTextAlpha(1)
		}
	}

	if fill == nil && stroke == nil {
		return op
	}

	if fill != nil {
		fill.pend.under = [3]float64{op.R, op.G, op.B}
		fill.pend.underClear = 1 - fillAlpha
	}

	if stroke != nil {
		_, stroke.pend.under, _ = op.TextStroke()
		// A translucent outline color is left out of a tiled image: the host
		// paints it beneath, and baking it too would apply its alpha twice.
		if op.TextStrokeAlpha() < 1 {
			stroke.pend.underClear = 1
		}
	}

	extra := op.detachedExtraCopy()
	extra.TextFill = fill
	if fill != nil && fillAlpha < 1 {
		extra.TextFlatAlpha = textAlphaValue(fillAlpha)
	}
	extra.TextStrokeFill = stroke
	op.opExtra = extra

	return op
}

// backgroundClipTextImage returns the gradient layer that background-clip:text
// turns into the glyph fill of the element's own text, or "" when the style
// does not clip a gradient background to text. The box background is skipped
// by backgroundClipsToText, so the gradient shows only through the glyphs.
func backgroundClipTextImage(style *ResolvedStyle) string {
	if !backgroundClipsToText(style) {
		return ""
	}

	return svgPaintFirst(style.background().BackgroundImage)
}

// backgroundClipsToText reports background-clip:text with a gradient image.
func backgroundClipsToText(style *ResolvedStyle) bool {
	bg := style.background()
	if strings.TrimSpace(bg.BackgroundClip) != "text" {
		return false
	}

	return isGradientFunc(strings.ToLower(svgPaintFirst(bg.BackgroundImage)))
}

// minTextAlpha is the smallest alpha a text op carries. An Alpha of 0 means
// "unset" on an op, so a fully transparent paint stores a value below one 8-bit
// step, which every painter rounds to 0.
const minTextAlpha = 1.0 / 512

// textAlphaValue maps a color alpha onto the value an op stores.
func textAlphaValue(alpha float64) float64 {
	if math.IsNaN(alpha) {
		return 1
	}

	return math.Max(alpha, minTextAlpha)
}

// withTextAlpha applies the alpha of a text paint color to the run. A color
// with alpha 1 (the common case) leaves the op alone. The op's Alpha is the
// same factor an element opacity multiplies into, and every painter reads it
// through Opacity().
func (op Op) withTextAlpha(alpha float64) Op {
	if alpha >= 1 {
		return op
	}

	alpha = textAlphaValue(alpha)
	if op.Alpha > 0 && op.Alpha < 1 {
		alpha *= op.Alpha
	}

	op.Alpha = alpha

	return op
}

// withStrokeColor lets stroke-image (a plain color or the fallback of a
// url() that did not load) and stroke-color color the outline when the run has
// a stroke width and no -webkit-text-stroke-color of its own, and records the
// alpha of that color (TextStrokeAlpha). An outline with no paint of its own
// keeps following currentcolor, which is the run color and not fill-color.
func (op Op) withStrokeColor(style *ResolvedStyle, src textPaintSource) Op {
	declared := style.Declared
	if style.inlineText().TextStrokeWidth <= 0 || style.inlineText().TextStrokeColorSet {
		return op
	}

	color, alpha, ok := src.flat, src.alpha, src.hasFlat
	if !ok {
		color, alpha, ok = parseUsedColorAlpha(svgPaintFirst(declared.StrokeColor), style.Color)
	}

	if !ok {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextStrokeColor = color

	if alpha < 1 {
		extra.TextStrokeAlpha = textAlphaValue(alpha)
	}

	op.opExtra = extra

	return op
}

// textPaintSource is what the first item of a fill-image or stroke-image list
// asks of one run: a gradient or image to lay over the glyphs (pending), or a
// flat color (flat).
type textPaintSource struct {
	pending *TextFill
	flat    [3]float64
	// alpha is the alpha of flat, 0..1.
	alpha   float64
	hasFlat bool
}

// flatPaintItem reads a plain color item of a <paint> list with its alpha, or
// false for none, a gradient, a url() or anything that is no color.
func flatPaintItem(item string, current [3]float64) ([3]float64, float64, bool) {
	lower := strings.ToLower(strings.TrimSpace(item))
	if lower == "" || lower == "none" || strings.HasPrefix(lower, "url(") ||
		strings.HasPrefix(lower, "context-") || isGradientFunc(lower) {
		return [3]float64{}, 0, false
	}

	return parseUsedColorAlpha(item, current)
}

// isFlatPaintItem reports whether the first item of a paint list is a color.
func isFlatPaintItem(images string) bool {
	_, _, ok := flatPaintItem(svgPaintFirst(images), [3]float64{})

	return ok
}

// textPaintSource resolves the first layer of an image list. Only the first
// item paints, as for SVG.
func (e *engine) textPaintSource(
	style *ResolvedStyle, images, brk string, tile textTile, ascent, descent, lineRel float64,
) textPaintSource {
	layer := svgPaintFirst(images)
	if layer == "" {
		return textPaintSource{}
	}

	switch brk {
	case textBreakSlice, textBreakClone:
	default:
		brk = textBreakBoundingBox
	}

	interp := style.svg().ColorInterpolation
	pend := textFillPending{
		layer: layer, current: style.Color, interp: interp, brk: brk,
		asc: ascent, desc: descent, lineRel: lineRel,
		tile: tile, fsize: style.FontSize, ppu: textTilePxPerPt * e.scaleOrOne(),
	}

	if tile.origin == textTileOriginStroke {
		pend.grow = style.inlineText().TextStrokeWidth / 2
	}

	switch {
	case isGradientFunc(layer):
		pend.key = textTileKey(brk+"|"+layer+"|"+interp, tile, pend.fsize, pend.grow)
		e.textFillAny = true

		return textPaintSource{pending: &TextFill{pend: &pend}}
	case strings.HasPrefix(strings.ToLower(layer), "url("):
		return e.textImageSource(style, layer, &pend)
	}

	color, alpha, ok := flatPaintItem(layer, style.Color)

	return textPaintSource{flat: color, alpha: alpha, hasFlat: ok}
}

// textImageSource loads the image of a url(...) layer through the resolver
// background-image uses. A reference that is not an image, or an image that
// does not load, leaves the optional fallback color after the url().
func (e *engine) textImageSource(style *ResolvedStyle, layer string, pend *textFillPending) textPaintSource {
	var src textPaintSource

	if end := strings.Index(layer, ")"); end >= 0 {
		src.flat, src.alpha, src.hasFlat = flatPaintItem(layer[end+1:], style.Color)
	}

	target := backgroundImageSrc(layer)
	if target == "" || strings.HasPrefix(target, "#") || e == nil {
		return src
	}

	ref := e.resolveImageWith(target, style.content().LinkParameters)
	if ref == nil || len(ref.data) == 0 || ref.w <= 0 || ref.h <= 0 {
		return src
	}

	pend.ref = ref
	pend.natW = e.scalePt(pxToPt(float64(ref.w)))
	pend.natH = e.scalePt(pxToPt(float64(ref.h)))
	pend.key = textTileKey(
		pend.brk+"|url|"+imageCacheKey(target, style.content().LinkParameters), pend.tile, pend.fsize, pend.grow,
	)

	// A loaded image paints; the fallback color is for a failed load only.
	e.textFillAny = true

	return textPaintSource{pending: &TextFill{pend: pend}}
}

// textFillOf returns the payload of one layer, or nil.
func (op *Op) textFillOf(layer textPaintLayer) *TextFill {
	if op.opExtra == nil {
		return nil
	}

	if layer == textPaintStroke {
		return op.opExtra.TextStrokeFill
	}

	return op.opExtra.TextFill
}

// TextFillImage returns the gradient that paints the glyphs of a text op as an
// image op placed in canvas points (Kind OpImage, IsBackground set), or false
// when the run has none. A host reads the image through ImageBytes, draws the
// glyphs as a mask over it, and applies the text op's own opacity.
func (op Op) TextFillImage() (Op, bool) {
	return op.textFillImage(textPaintFill)
}

// TextStrokeFillImage is TextFillImage for the -webkit-text-stroke outline of
// the run (stroke-image). It is nil-safe: a run without a stroke has none.
func (op Op) TextStrokeFillImage() (Op, bool) {
	return op.textFillImage(textPaintStroke)
}

// SetTextFillTint asks a host to paint the gradient or image of a text op
// (TextFillImage) mixed toward the color r, g, b, each 0..1, by mix 0..1: at
// 0 the paint is the gradient as laid out, at 1 every pixel of it is that
// color, and its alpha is kept. The mix is in premultiplied space, so a
// gradient with transparent stops fades its tint with it. It changes no
// layout and no image bytes (those are shared by the ops of a group and stay
// as laid out), only this op, so a host animates the recolor by rewriting the
// four numbers each frame. A mix of 0 or below, or a value that is not finite,
// clears the tint. Out-of-range values clamp. Setting a tint on an op that has
// no TextFillImage changes nothing a host paints.
//
// The write goes through the op's own extra payload, allocating it once; a
// repeated write allocates nothing. The stroke image of a run
// (TextStrokeFillImage) is not tinted.
func (op *Op) SetTextFillTint(r, g, b, mix float64) {
	if !finiteTint(r, g, b, mix) || mix <= 0 {
		if op.opExtra == nil || op.opExtra == emptyExtra {
			return
		}

		op.detachExtra().TextFillTint = [4]float64{}

		return
	}

	op.detachExtra().TextFillTint = [4]float64{clampUnit(r), clampUnit(g), clampUnit(b), clampUnit(mix)}
}

// TextFillTint returns the tint SetTextFillTint recorded as red, green, blue
// and mix, each 0..1. A mix of 0 means the paint is not tinted; an op without
// an extra payload answers 0, 0, 0, 0.
func (op Op) TextFillTint() (float64, float64, float64, float64) {
	if op.opExtra == nil {
		return 0, 0, 0, 0
	}

	t := op.opExtra.TextFillTint

	return t[0], t[1], t[2], t[3]
}

func finiteTint(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}

	return true
}

func clampUnit(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func (op Op) textFillImage(layer textPaintLayer) (Op, bool) {
	fill := op.textFillOf(layer)
	if fill == nil || fill.pend != nil || len(fill.Image) == 0 {
		return Op{}, false
	}

	image := Op{
		Kind: OpImage, X: op.X + fill.X, Y: op.Y + fill.Y, W: fill.W, H: fill.H,
		Alpha: op.Alpha, IsBackground: true,
	}

	image.IsJPEG = fill.JPEG

	return image.withImage(fill.Image, fill.ImgW, fill.ImgH, ""), true
}

// textFragment is the union box of one element's glyphs on one line.
type textFragment struct {
	key            int64
	left, right    float64
	top, bottom    float64
	members        []int
	frameX, frameY float64
	frameW, frameH float64
	image          []byte
	imgW, imgH     int
	jpeg           bool
}

// resolveTextFills gives every pending text paint among e.ops[start:] its
// rectangle and image. layoutInlineFloats calls it once all lines of the
// formatting context are placed, so the fragments are final.
func (e *engine) resolveTextFills(start int) {
	// Every block calls this once its content is placed, so a page without
	// gradient text must not rescan the ops.
	if e.noEmit || !e.textFillAny || start < 0 || start >= len(e.ops) {
		return
	}

	for _, layer := range [2]textPaintLayer{textPaintFill, textPaintStroke} {
		resolveTextPaintLayer(e.ops[start:], layer)
	}
}

// resolveTextPaintLayer resolves the pending paints of one layer.
func resolveTextPaintLayer(ops []Op, layer textPaintLayer) {
	for idx := 0; idx < len(ops); {
		first := pendingOf(&ops[idx], layer)
		if first == nil {
			idx++

			continue
		}

		members := []int{idx}
		next := idx + 1

		for ; next < len(ops); next++ {
			if ops[next].Kind != OpText || ops[next].isTextShadow() {
				continue
			}

			pend := pendingOf(&ops[next], layer)
			if pend == nil || pend.key != first.key {
				break
			}

			members = append(members, next)
		}

		resolveTextGroup(ops, members, layer, first)
		idx = next
	}
}

// isTextShadow reports whether the op is a text-shadow copy of a run.
func (op *Op) isTextShadow() bool {
	return op.opExtra != nil && op.opExtra.TextShadow
}

func pendingOf(op *Op, layer textPaintLayer) *textFillPending {
	if op.Kind != OpText {
		return nil
	}

	if fill := op.textFillOf(layer); fill != nil {
		return fill.pend
	}

	return nil
}

// resolveTextGroup places one element's runs: it builds the fragments, lays
// the gradient over them as fill-break says, and stores the result on every
// member.
func resolveTextGroup(ops []Op, members []int, layer textPaintLayer, spec *textFillPending) {
	fragments := textFragments(ops, members, layer)

	switch spec.brk {
	case textBreakClone:
		for idx := range fragments {
			frag := &fragments[idx]
			frag.frameX, frag.frameY = frag.left, frag.top
			frag.frameW, frag.frameH = frag.right-frag.left, frag.bottom-frag.top
		}
	case textBreakSlice:
		sliceTextFragments(fragments)
	default:
		boundTextFragments(fragments)
	}

	renderTextFragments(fragments, spec)

	for idx := range fragments {
		frag := &fragments[idx]

		for _, member := range frag.members {
			storeTextFill(&ops[member], layer, frag)
		}
	}
}

// textFragments groups the members by line, in order of first appearance.
func textFragments(ops []Op, members []int, layer textPaintLayer) []textFragment {
	var fragments []textFragment

	for _, member := range members {
		op := &ops[member]
		pend := op.textFillOf(layer).pend
		key := int64(math.Round((op.Y + pend.lineRel) * 100))
		left, right := op.X, op.X+op.W
		top, bottom := op.Y-pend.asc, op.Y+pend.desc

		// An upright run is a column: X is its baseline, Y its top and W its
		// length, and its glyphs are not turned, so neither is the gradient.
		if op.UprightText() {
			left, right = op.X-pend.desc, op.X+pend.asc
			top, bottom = op.Y, op.Y+op.W
			key = int64(math.Round(op.X * 100))
		}

		found := -1

		for idx := range fragments {
			if fragments[idx].key == key {
				found = idx

				break
			}
		}

		if found < 0 {
			fragments = append(fragments, textFragment{
				key: key, left: left, right: right, top: top, bottom: bottom,
				members: []int{member},
			})

			continue
		}

		frag := &fragments[found]
		frag.left = math.Min(frag.left, left)
		frag.right = math.Max(frag.right, right)
		frag.top = math.Min(frag.top, top)
		frag.bottom = math.Max(frag.bottom, bottom)
		frag.members = append(frag.members, member)
	}

	return fragments
}

// boundTextFragments gives every fragment the union box of all of them.
func boundTextFragments(fragments []textFragment) {
	left, top := math.Inf(1), math.Inf(1)
	right, bottom := math.Inf(-1), math.Inf(-1)

	for idx := range fragments {
		left = math.Min(left, fragments[idx].left)
		top = math.Min(top, fragments[idx].top)
		right = math.Max(right, fragments[idx].right)
		bottom = math.Max(bottom, fragments[idx].bottom)
	}

	for idx := range fragments {
		frag := &fragments[idx]
		frag.frameX, frag.frameY = left, top
		frag.frameW, frag.frameH = right-left, bottom-top
	}
}

// sliceTextFragments lays the fragments end to end in one strip. Fragment i
// covers the part of the strip after the widths of fragments 0..i-1, so its
// rectangle starts that far left of the fragment and spans the whole strip.
func sliceTextFragments(fragments []textFragment) {
	total, height := 0.0, 0.0

	for idx := range fragments {
		total += fragments[idx].right - fragments[idx].left
		height = math.Max(height, fragments[idx].bottom-fragments[idx].top)
	}

	offset := 0.0

	for idx := range fragments {
		frag := &fragments[idx]
		frag.frameX = frag.left - offset
		frag.frameY = frag.top
		frag.frameW, frag.frameH = total, height
		offset += frag.right - frag.left
	}
}

// renderTextFragments rasterizes the gradient once per distinct rectangle
// size, so the fragments of a bounding-box or slice group share one image. A
// paint that sets fill-size, fill-position or fill-repeat composes its tiles
// into the image instead (text_fill_tile.go).
func renderTextFragments(fragments []textFragment, spec *textFillPending) {
	type size struct{ w, h float64 }

	type rendered struct {
		data []byte
		w, h int
	}

	growTextFragments(fragments, spec.grow)

	var source image.Image

	if ref := spec.ref; ref != nil {
		if spec.tile.shapes() {
			source = decodeTextTileImage(ref.data)
		}

		// An image is stretched to each rectangle by the host, so the
		// source bytes serve every fragment that is not tiled as they are.
		for idx := range fragments {
			frag := &fragments[idx]
			frag.image, frag.imgW, frag.imgH, frag.jpeg = ref.data, ref.w, ref.h, ref.isJPEG

			if source != nil {
				tileTextFragment(frag, spec, source)
			}
		}

		return
	}

	cache := map[size]rendered{}

	for idx := range fragments {
		frag := &fragments[idx]
		dims := size{frag.frameW, frag.frameH}

		img, ok := cache[dims]
		if !ok {
			data, imgW, imgH, drawn := renderGradientPNGWithInterp(
				spec.layer, frag.frameW, frag.frameH, spec.current, spec.interp,
			)
			if drawn && spec.tile.shapes() && tileTextFragment(frag, spec, nil) {
				data, imgW, imgH = frag.image, frag.imgW, frag.imgH
			}

			if drawn {
				data = overPNG(data, spec.over)
			}

			if drawn {
				img = rendered{data: data, w: imgW, h: imgH}
			}

			cache[dims] = img
		}

		frag.image, frag.imgW, frag.imgH = img.data, img.w, img.h
	}
}

// storeTextFill writes the resolved rectangle on one member. A gradient that
// did not render leaves no payload, so the run paints its flat color.
func storeTextFill(op *Op, layer textPaintLayer, frag *textFragment) {
	extra := op.detachedExtraCopy()

	var resolved *TextFill

	if len(frag.image) > 0 {
		resolved = &TextFill{
			Image: frag.image, ImgW: frag.imgW, ImgH: frag.imgH, JPEG: frag.jpeg,
			X: frag.frameX - op.X, Y: frag.frameY - op.Y, W: frag.frameW, H: frag.frameH,
		}
	}

	if layer == textPaintStroke {
		extra.TextStrokeFill = resolved
	} else {
		extra.TextFill = resolved
	}

	op.opExtra = extra
}
