package layout

import (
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
//     color (R, G, B) of the op.
//   - fill-image with a CSS gradient (linear, radial or conic, repeating or
//     not) rides on the op as a TextFill: a PNG of the gradient and the
//     rectangle it covers. The host draws the glyphs as a mask over that
//     image. The run color stays on the op as the flat fallback and as the
//     paint under a gradient with transparent stops.
//   - stroke-color and stroke-image do the same for the -webkit-text-stroke
//     outline (Op.TextStrokeFill), when the run has a stroke width.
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
// with a different or no text paint, between two runs, ends the group.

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

// inheritTextFillColor computes TextColorWins: an own color declaration is an
// ordinary rule and wins over fill-color, an own fill-color without one does
// not, and otherwise the parent decides.
func inheritTextFillColor(dst, parent *ResolvedStyle, raw map[string]string) {
	wins := parent.inlineText().TextColorWins

	if _, ok := raw["color"]; ok {
		wins = true
	} else if _, ok = raw[textFillColorProp]; ok {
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
func (op Op) withTextPaint(style *ResolvedStyle, ascent, descent, lineTop, baseline float64) Op {
	if style == nil || style.Declared == nil {
		return op
	}

	declared := style.Declared
	if declared.FillColor == "" && declared.FillImage == "" &&
		declared.StrokeColor == "" && declared.StrokeImage == "" {
		return op
	}

	if declared.FillColor != "" && !style.inlineText().TextColorWins {
		if color, ok := parseUsedColor(declared.FillColor, style.Color); ok {
			op.R, op.G, op.B = color[0], color[1], color[2]
		}
	}

	op = op.withStrokeColor(style)

	// A rotated or scaled run keeps the flat color: the image rectangle is
	// axis-aligned in layout space.
	if op.RotateDeg != 0 || op.XformSet {
		return op
	}

	fill := pendingTextFill(style, declared.FillImage, declared.FillBreak, ascent, descent, lineTop-baseline)

	var stroke *TextFill

	if style.inlineText().TextStrokeWidth > 0 {
		stroke = pendingTextFill(style, declared.StrokeImage, declared.StrokeBreak, ascent, descent, lineTop-baseline)
	}

	if fill == nil && stroke == nil {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextFill = fill
	extra.TextStrokeFill = stroke
	op.opExtra = extra

	return op
}

// withStrokeColor lets stroke-color color the outline when the run has a
// stroke width and no -webkit-text-stroke-color of its own.
func (op Op) withStrokeColor(style *ResolvedStyle) Op {
	declared := style.Declared
	if declared.StrokeColor == "" || style.inlineText().TextStrokeWidth <= 0 ||
		style.inlineText().TextStrokeColorSet {
		return op
	}

	color, ok := parseUsedColor(svgPaintFirst(declared.StrokeColor), style.Color)
	if !ok {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.TextStrokeColor = color
	op.opExtra = extra

	return op
}

// pendingTextFill builds the request for the first layer of an image list, or
// nil when that layer is not a gradient.
func pendingTextFill(style *ResolvedStyle, images, brk string, ascent, descent, lineRel float64) *TextFill {
	if images == "" {
		return nil
	}

	layers := splitCommaRespectParens(images)
	if len(layers) == 0 {
		return nil
	}

	layer := strings.TrimSpace(layers[0])
	if !isGradientFunc(layer) {
		return nil
	}

	switch brk {
	case textBreakSlice, textBreakClone:
	default:
		brk = textBreakBoundingBox
	}

	interp := style.svg().ColorInterpolation

	return &TextFill{pend: &textFillPending{
		key:     brk + "|" + layer + "|" + interp,
		layer:   layer,
		current: style.Color,
		interp:  interp,
		brk:     brk,
		asc:     ascent, desc: descent, lineRel: lineRel,
	}}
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

func (op Op) textFillImage(layer textPaintLayer) (Op, bool) {
	fill := op.textFillOf(layer)
	if fill == nil || fill.pend != nil || len(fill.Image) == 0 {
		return Op{}, false
	}

	image := Op{
		Kind: OpImage, X: op.X + fill.X, Y: op.Y + fill.Y, W: fill.W, H: fill.H,
		Alpha: op.Alpha, IsBackground: true,
	}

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
}

// resolveTextFills gives every pending text paint among e.ops[start:] its
// rectangle and image. layoutInlineFloats calls it once all lines of the
// formatting context are placed, so the fragments are final.
func (e *engine) resolveTextFills(start int) {
	if e.noEmit || start < 0 || start >= len(e.ops) {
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
			if ops[next].Kind != OpText {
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
// size, so the fragments of a bounding-box or slice group share one image.
func renderTextFragments(fragments []textFragment, spec *textFillPending) {
	type size struct{ w, h float64 }

	type rendered struct {
		data []byte
		w, h int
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
			Image: frag.image, ImgW: frag.imgW, ImgH: frag.imgH,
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
