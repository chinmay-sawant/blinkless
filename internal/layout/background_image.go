package layout

import (
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const (
	backgroundURLPrefix = "url("
	gradientFuncMark    = "gradient("
	maxBackgroundTiles  = 1024

	// backgroundAttachFixed is the background-attachment value that pins a
	// layer to the viewport instead of the box.
	backgroundAttachFixed = "fixed"
)

// backgroundPaintEnabled reports whether one element's background color and
// background-image layers may paint. Options.Background is the document-wide
// print setting (economy mode: backgrounds stay off unless requested);
// print-color-adjust: exact (or legacy color-adjust: exact) opts a single
// element out of that economy and forces its own backgrounds to paint.
//
// The background-color gates in inline_paint.go, layout_chrome.go, and
// layout_tables.go still read e.opts.Background directly and must call this
// helper instead to honor exact for fills.
func (e *engine) backgroundPaintEnabled(sty *ResolvedStyle) bool {
	if e.opts.Background {
		return true
	}

	return sty != nil && sty.containment().ColorAdjust == colorAdjustExact
}

// appendBackgroundImage paints all background-image layers (gradients, images)
// with position, size, repeat, origin, and clip.
func (e *engine) appendBackgroundImage(
	dst []Op, sty *ResolvedStyle, posX, posY, width, height float64,
) []Op {
	return e.appendBackgroundImageWithin(dst, sty, posX, posY, width, height,
		clipRect{x: posX, y: posY, w: width, h: height})
}

// appendBackgroundImageWithin lays the layers out for the box, as
// appendBackgroundImage does, but paints no further than limit.
func (e *engine) appendBackgroundImageWithin(
	dst []Op, sty *ResolvedStyle, posX, posY, width, height float64, limit clipRect,
) []Op {
	if sty == nil || !e.backgroundPaintEnabled(sty) || width <= 0 || height <= 0 || sty.background().BackgroundImage == "" {
		return dst
	}

	// background-clip:text paints the gradient through the glyphs (withTextPaint)
	// instead of as a box behind them.
	if backgroundClipsToText(sty) {
		return dst
	}

	layers := splitCommaLayers(sty.background().BackgroundImage)
	if len(layers) == 0 {
		return dst
	}
	originX, originY, originW, originH := resolveBackgroundOriginBox(sty, posX, posY, width, height)
	if originW <= 0 || originH <= 0 {
		originX, originY, originW, originH = posX, posY, width, height
	}
	// Backgrounds always paint inside the background-clip box (CSS Backgrounds).
	clipX, clipY, clipW, clipH := resolveBackgroundClipBox(sty, posX, posY, width, height)
	if clipW <= 0 || clipH <= 0 {
		clipX, clipY, clipW, clipH = posX, posY, width, height
	}
	clip := intersectClip(clipRect{x: clipX, y: clipY, w: clipW, h: clipH}, limit)
	if clip.empty() {
		return dst
	}

	// A clip-path shape on the same element keeps scroll behavior: its mask is
	// baked against the element box at layout time and cannot follow a page
	// anchor.
	_, hasClipPathShape := parseClipPathShape(sty.effects().ClipPath, sty.FontSize)
	pageStart, pageW, pageH, pageKnown := fixedPageOrigin(e, posY)

	layerStart := len(dst)
	for i := len(layers) - 1; i >= 0; i-- {
		layer := strings.TrimSpace(layers[i])
		if layer == "" || strings.EqualFold(layer, cssDisplayNone) {
			continue
		}

		// A fixed layer is positioned against the page content box, not the
		// element box (see background_fixed.go).
		originX, originY, originW, originH := originX, originY, originW, originH
		layerFixed := pageKnown && !hasClipPathShape &&
			bgAttachmentIsFixed(sty.background().BackgroundAttachment, i)
		if layerFixed {
			originX, originY, originW, originH = 0, pageStart, pageW, pageH
		}

		repeatX, repeatY := backgroundRepeatAxes(sty, i)

		if isGradientFunc(layer) {
			dst = e.appendGradientLayer(
				dst, sty, layer, i, originX, originY, originW, originH, repeatX, repeatY, clip, layerFixed,
			)

			continue
		}

		src := backgroundImageSrc(layer)
		if src == "" {
			continue
		}

		ref := e.resolveImageWith(src, sty.content().LinkParameters)
		if ref == nil || ref.data == nil {
			continue
		}

		// Bitmap pixels are CSS px; match <img> / inline image sizing (pxToPt).
		imgW := e.scalePt(pxToPt(float64(ref.w)))
		imgH := e.scalePt(pxToPt(float64(ref.h)))
		if imgW <= 0 {
			imgW = originW
		}
		if imgH <= 0 {
			imgH = originH
		}

		sizeSpec := backgroundSizeForLayer(sty.background().BackgroundSize, i)
		destW, destH := resolveBackgroundSize(sizeSpec, originW, originH, imgW, imgH)
		if (sizeSpec == "" || strings.EqualFold(sizeSpec, "auto")) &&
			(strings.EqualFold(repeatX, backgroundRepeatRepeat) ||
				strings.EqualFold(repeatY, backgroundRepeatRepeat)) {
			if imgW > 0 && imgH > 0 {
				destW, destH = imgW, imgH
			}
		}
		destX, destY := resolveBackgroundPositionForStyle(
			sty, i, originX, originY, originW, originH, destW, destH,
		)

		baseOp := (Op{
			Kind:         OpImage,
			X:            destX,
			Y:            destY,
			W:            destW,
			H:            destH,
			IsJPEG:       ref.isJPEG,
			IsBackground: true,
		}).withImage(ref.data, ref.w, ref.h, "").withImageRendering(sty.images().ImageRendering).withBlendMode(
			backgroundBlendModeForLayer(sty.background().BackgroundBlendMode, i),
		)
		if filter := e.bakedFilter(sty); filter != "" {
			filters := parseFilterList(filter, sty.Color, sty.FontSize)
			filtered := applyImageFilterToImageWithInterp(baseOp.Image, filters, sty.svg().ColorInterpolationFilters)
			baseOp.setImage(filtered, ref.w, ref.h, "")
		}

		if layerFixed && destW > 0 && destH > 0 {
			dst = appendFixedTemplate(
				dst, baseOp, clip, destX, destY, destW, destH, pageStart, pageW, pageH, repeatX, repeatY,
			)

			continue
		}

		dst = tileBackgroundRepeat(
			dst, baseOp, repeatX, repeatY, clip,
			clipRect{x: originX, y: originY, w: originW, h: originH}, destX, destY, destW, destH,
		)
	}
	// Clip every layer (including no-repeat / cover overflow) to background-clip.
	clipOpsSlice(dst[layerStart:], clip)
	maskBackgroundRadii(dst[layerStart:], sty, posX, posY, width, height, e.opts.HostRoundedBackgrounds)

	// clip-path basic shapes mask the raster layers of this element. Unsupported
	// or invalid values parse to no shape and leave the ops untouched.
	if clipShape, ok := parseClipPathShape(sty.effects().ClipPath, sty.FontSize); ok {
		maskClipPathOps(dst[layerStart:], withClipRule(clipShape, sty.svg().ClipRule), posX, posY, width, height)
	}

	return dst
}

// appendGradientLayer renders one gradient background layer, applies the
// element filter, and tiles it across the clip box.
func (e *engine) appendGradientLayer(
	dst []Op, sty *ResolvedStyle, layer string, layerIndex int,
	originX, originY, originW, originH float64,
	repeatX, repeatY string, clip clipRect, layerFixed bool,
) []Op {
	sizeSpec := backgroundSizeForLayer(sty.background().BackgroundSize, layerIndex)
	destW, destH := resolveBackgroundSize(sizeSpec, originW, originH, originW, originH)
	if sizeSpec == "" || strings.EqualFold(sizeSpec, "auto") {
		destW, destH = originW, originH
	}

	destX, destY := resolveBackgroundPositionForStyle(
		sty, layerIndex, originX, originY, originW, originH, destW, destH,
	)
	reqW, reqH := destW, destH
	// A 1px strip stretched to the box would give a clip-path mask a single
	// row, so a clipped element renders its gradient at full size.
	_, clipped := parseClipPathShape(sty.effects().ClipPath, sty.FontSize)
	if is1D, isVert := isPureLinear1D(layer); is1D && !clipped {
		if isVert {
			reqW = 1
		} else {
			reqH = 1
		}
	}
	pngData, imgW, imgH, ok := renderGradientPNGWithInterp(layer, reqW, reqH, sty.Color, sty.svg().ColorInterpolation)
	if !ok {
		return dst
	}

	baseOp := (Op{
		Kind:         OpImage,
		X:            destX,
		Y:            destY,
		W:            destW,
		H:            destH,
		IsJPEG:       false,
		IsBackground: true,
	}).withImage(pngData, imgW, imgH, "").withImageRendering(sty.images().ImageRendering)
	blendMode := backgroundBlendModeForLayer(sty.background().BackgroundBlendMode, layerIndex)
	if blendMode != "" && blendMode != blendNormal {
		baseOp = baseOp.withBlendMode(blendMode)
	}
	if filter := e.bakedFilter(sty); filter != "" {
		filters := parseFilterList(filter, sty.Color, sty.FontSize)
		filtered := applyImageFilterToImageWithInterp(baseOp.Image, filters, sty.svg().ColorInterpolationFilters)
		baseOp.setImage(filtered, imgW, imgH, "")
	}

	if layerFixed && destW > 0 && destH > 0 {
		// A fixed origin starts at the anchor page top, so originY is the
		// page start the template anchor is measured from.
		return appendFixedTemplate(
			dst, baseOp, clip, destX, destY, destW, destH, originY, originW, originH, repeatX, repeatY,
		)
	}

	return tileBackgroundRepeat(
		dst, baseOp, repeatX, repeatY, clip,
		clipRect{x: originX, y: originY, w: originW, h: originH}, destX, destY, destW, destH,
	)
}

// backgroundSizeForLayer picks the comma-separated background-size token for
// layer index (0 = first declared layer, topmost, per CSS Backgrounds).
func backgroundSizeForLayer(sizeSpec string, layerIndex int) string {
	if sizeSpec == "" {
		return ""
	}
	if !strings.Contains(sizeSpec, ",") {
		return strings.TrimSpace(sizeSpec)
	}
	parts := splitCommaLayers(sizeSpec)
	if len(parts) == 0 {
		return sizeSpec
	}
	if len(parts) == 1 {
		return strings.TrimSpace(parts[0])
	}
	if layerIndex < 0 {
		layerIndex = 0
	}
	return strings.TrimSpace(parts[layerIndex%len(parts)])
}

// backgroundAttachmentForLayer picks the background-attachment token for
// layer index. The list repeats when it is shorter than the image list.
func backgroundAttachmentForLayer(spec string, layerIndex int) string {
	return strings.ToLower(backgroundSizeForLayer(spec, layerIndex))
}

func resolveBackgroundClipBox(
	sty *ResolvedStyle, posX, posY, width, height float64,
) (float64, float64, float64, float64) {
	keyword := strings.ToLower(strings.TrimSpace(sty.background().BackgroundClip))
	if keyword == "" || keyword == "border-box" {
		return posX, posY, width, height
	}

	return backgroundBoxForKeyword(keyword, sty, posX, posY, width, height)
}

func resolveBackgroundOriginBox(
	sty *ResolvedStyle, posX, posY, width, height float64,
) (float64, float64, float64, float64) {
	keyword := strings.ToLower(strings.TrimSpace(sty.background().BackgroundOrigin))

	return backgroundBoxForKeyword(keyword, sty, posX, posY, width, height)
}

func backgroundBoxForKeyword(
	keyword string, sty *ResolvedStyle, posX, posY, width, height float64,
) (float64, float64, float64, float64) {
	switch keyword {
	case "content-box":
		x := posX + sty.borders().BorderLeft.Width + sty.PaddingLeft
		y := posY + sty.borders().BorderTop.Width + sty.PaddingTop
		w := width - sty.borders().BorderLeft.Width - sty.borders().BorderRight.Width - sty.PaddingLeft - sty.PaddingRight
		h := height - sty.borders().BorderTop.Width - sty.borders().BorderBottom.Width - sty.PaddingTop - sty.PaddingBottom

		return x, y, math.Max(0, w), math.Max(0, h)
	case "border-box":
		return posX, posY, width, height
	case "text":
		// background-clip:text clips to glyph bounds; glyph vector clipping
		// is not implemented, so we approximate as content-box (conservative).
		x := posX + sty.borders().BorderLeft.Width + sty.PaddingLeft
		y := posY + sty.borders().BorderTop.Width + sty.PaddingTop
		w := width - sty.borders().BorderLeft.Width - sty.borders().BorderRight.Width - sty.PaddingLeft - sty.PaddingRight
		h := height - sty.borders().BorderTop.Width - sty.borders().BorderBottom.Width - sty.PaddingTop - sty.PaddingBottom

		return x, y, math.Max(0, w), math.Max(0, h)
	default: // padding-box (also the background-origin initial value)
		x := posX + sty.borders().BorderLeft.Width
		y := posY + sty.borders().BorderTop.Width
		w := width - sty.borders().BorderLeft.Width - sty.borders().BorderRight.Width
		h := height - sty.borders().BorderTop.Width - sty.borders().BorderBottom.Width

		return x, y, math.Max(0, w), math.Max(0, h)
	}
}

func resolveBackgroundSize(sizeSpec string, originW, originH, imgW, imgH float64) (float64, float64) {
	spec := strings.ToLower(strings.TrimSpace(sizeSpec))
	switch spec {
	case "cover":
		scale := math.Max(originW/imgW, originH/imgH)
		return imgW * scale, imgH * scale
	case "contain":
		scale := math.Min(originW/imgW, originH/imgH)
		return imgW * scale, imgH * scale
	case "", "auto":
		return imgW, imgH
	}

	parts := strings.Fields(spec)
	if len(parts) == 1 {
		w := parseBgDim(parts[0], originW, imgW)
		h := imgH * (w / imgW)
		return w, h
	}
	if len(parts) >= 2 {
		widthAuto := parts[0] == "auto"
		heightAuto := parts[1] == "auto"

		switch {
		case widthAuto && heightAuto:
			return imgW, imgH
		case widthAuto:
			h := parseBgDim(parts[1], originH, imgH)
			if imgH > 0 {
				return imgW * (h / imgH), h
			}

			return imgW, h
		case heightAuto:
			w := parseBgDim(parts[0], originW, imgW)
			if imgW > 0 {
				return w, imgH * (w / imgW)
			}

			return w, imgH
		default:
			w := parseBgDim(parts[0], originW, imgW)
			h := parseBgDim(parts[1], originH, imgH)

			return w, h
		}
	}

	return originW, originH
}

func parseBgDim(token string, containerDim, fallback float64) float64 {
	token = strings.TrimSpace(token)
	if token == "auto" || token == "" {
		return fallback
	}
	if strings.HasSuffix(token, "%") {
		if val, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64); err == nil {
			return containerDim * val / 100.0
		}
	}
	if val, unit, ok := css.ParseLength(token); ok {
		if pt, converted := lengthToPt(val, unit, 12); converted {
			return pt
		}
		return val
	}
	return fallback
}

// resolveBackgroundPositionForStyle resolves the background position for one
// layer of an element. background-position-block/inline share BackgroundPosX/Y with the
// physical longhands (style_properties.go maps inline to X and block to Y),
// so in a vertical writing mode the stored pair is swapped at resolve time:
// the inline axis is physical Y and the block axis is physical X there.
// Trade-off: physical x/y positions in vertical writing swap too, because
// the shared fields cannot tell the two spellings apart. The exact fix is
// separate logical fields in style.go plus a writing-mode-aware applier in
// style_properties.go; until that lands, the swap covers the logical
// longhands this row is about.
func resolveBackgroundPositionForStyle(
	sty *ResolvedStyle, layer int, originX, originY, originW, originH, destW, destH float64,
) (float64, float64) {
	specX := backgroundSizeForLayer(sty.background().BackgroundPosX, layer)
	specY := backgroundSizeForLayer(sty.background().BackgroundPosY, layer)

	if backgroundRepeatIsVerticalWritingMode(sty.positioning().WritingMode) {
		specX, specY = specY, specX
	}

	return resolveBackgroundPosition(
		specX, specY, originX, originY, originW, originH, destW, destH,
	)
}

func resolveBackgroundPosition(
	posSpecX, posSpecY string, originX, originY, originW, originH, destW, destH float64,
) (float64, float64) {
	specX := strings.ToLower(strings.TrimSpace(posSpecX))
	specY := strings.ToLower(strings.TrimSpace(posSpecY))

	// A combined 3- or 4-token position stored in one field (the form the
	// style_properties.go split patch will produce from
	// "right 10pt bottom 12pt") is split into per-axis specs here. The
	// current applier keeps only the first two tokens, so this path is
	// reached today only through the per-axis longhands.
	if len(strings.Fields(specX)) >= 3 {
		if x, y, ok := ParseBackgroundPosition(specX); ok {
			specX, specY = x, y
		}
	} else if len(strings.Fields(specY)) >= 3 {
		if x, y, ok := ParseBackgroundPosition(specY); ok {
			specX, specY = x, y
		}
	}

	// Two-value keyword order may put the vertical keyword first
	// ("bottom right"), and a lone vertical keyword ("top") leaves the
	// implied center in the Y slot. Normalize the pair before the axis
	// switches so those forms land on the intended axes.
	if (specX == "top" || specX == "bottom") &&
		(specY == "left" || specY == "right" || specY == "center" || specY == "") {
		specX, specY = specY, specX
	}

	offX := backgroundAxisOffset(specX, originW, destW, true)
	offY := backgroundAxisOffset(specY, originH, destH, false)

	return originX + offX, originY + offY
}

// backgroundAxisOffset resolves one axis spec. A spec is a single token
// (keyword, percentage, or length) or a keyword plus offset pair such as
// "right 10pt" from the edge-offset position syntax: the offset moves the
// tile inward from the named edge, with percentages taken over the free
// space (area minus tile size), matching the plain percentage form.
func backgroundAxisOffset(spec string, originDim, destDim float64, horizontal bool) float64 {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(spec)))
	free := originDim - destDim

	if len(fields) == 2 {
		if offset, ok := backgroundPairOffset(fields[1], free); ok {
			switch fields[0] {
			case backgroundStartKeyword(horizontal):
				return offset
			case backgroundEndKeyword(horizontal):
				return free - offset
			case "center":
				return free/2.0 + offset
			}
		}

		fields = fields[:1]
	}

	if len(fields) == 0 {
		return 0
	}

	switch fields[0] {
	case "center", "50%":
		return free / 2.0
	case backgroundEndKeyword(horizontal), "100%", "end":
		return free
	case backgroundStartKeyword(horizontal), "0%", "", "start":
		return 0
	default:
		if strings.HasSuffix(fields[0], "%") {
			if val, err := strconv.ParseFloat(strings.TrimSuffix(fields[0], "%"), 64); err == nil {
				return free * val / 100.0
			}

			return 0
		}

		if val, unit, ok := css.ParseLength(fields[0]); ok {
			if pt, converted := lengthToPt(val, unit, 12); converted {
				return pt
			}
		}

		return 0
	}
}

func backgroundStartKeyword(horizontal bool) string {
	if horizontal {
		return "left"
	}

	return "top"
}

func backgroundEndKeyword(horizontal bool) string {
	if horizontal {
		return "right"
	}

	return "bottom"
}

// backgroundPairOffset resolves the offset token of an edge-offset pair.
// Percentages are over the free space on that axis.
func backgroundPairOffset(token string, free float64) (float64, bool) {
	if strings.HasSuffix(token, "%") {
		val, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)
		if err != nil {
			return 0, false
		}

		return free * val / 100.0, true
	}

	val, unit, ok := css.ParseLength(token)
	if !ok {
		return 0, false
	}

	pt, converted := lengthToPt(val, unit, 12)

	return pt, converted
}

// ParseBackgroundPosition splits a 1- to 4-token background-position value
// into per-axis specs understood by resolveBackgroundPosition: a plain axis
// token, or a keyword plus offset pair ("right 10pt"). It reports false for
// values outside the position grammar the cascade gate accepts
// (validBackgroundPositionValue). Exported for the style_properties.go
// applier patch: that applier currently keeps only the first two tokens of
// "right 10pt bottom 12pt", dropping the vertical pair entirely.
func ParseBackgroundPosition(value string) (string, string, bool) {
	toks := strings.Fields(strings.ToLower(strings.TrimSpace(value)))

	switch len(toks) {
	case 0:
		return "", "", false
	case 1:
		return toks[0], "center", true
	case 2:
		return toks[0], toks[1], true
	case 3:
		return parseBackgroundPositionTriple(toks)
	case 4:
		return parseBackgroundPositionQuad(toks)
	default:
		return "", "", false
	}
}

func backgroundKeywordAxis(token string) byte {
	switch token {
	case "left", "right":
		return 'x'
	case "top", "bottom":
		return 'y'
	case "center":
		return 'c'
	default:
		return 0
	}
}

func parseBackgroundPositionTriple(toks []string) (string, string, bool) {
	first, second, third := toks[0], toks[1], toks[2]
	firstAxis, secondAxis, thirdAxis := backgroundKeywordAxis(first),
		backgroundKeywordAxis(second), backgroundKeywordAxis(third)

	// "left 10pt top" and "10pt bottom 12pt": the offset pairs with the
	// keyword next to it and the lone keyword owns the other axis.
	if firstAxis == 'x' && secondAxis == 0 && thirdAxis == 'y' {
		return first + " " + second, third, true
	}

	if firstAxis == 0 && secondAxis == 'y' && thirdAxis == 0 {
		return first, second + " " + third, true
	}

	if firstAxis == 'y' && secondAxis == 0 && thirdAxis == 'x' {
		return third, first + " " + second, true
	}

	// "left top 10pt": the trailing offset pairs with the vertical keyword.
	if firstAxis == 'x' && secondAxis == 'y' && thirdAxis == 0 {
		return first, second + " " + third, true
	}

	if firstAxis == 'y' && secondAxis == 'x' && thirdAxis == 0 {
		return second + " " + third, first, true
	}

	return "", "", false
}

func parseBackgroundPositionQuad(toks []string) (string, string, bool) {
	pairA := toks[0] + " " + toks[1]
	pairB := toks[2] + " " + toks[3]
	axisA := backgroundKeywordAxis(toks[0])
	axisB := backgroundKeywordAxis(toks[2])

	// Both offset tokens must be lengths or percentages, not keywords.
	if backgroundKeywordAxis(toks[1]) != 0 || backgroundKeywordAxis(toks[3]) != 0 {
		return "", "", false
	}

	switch {
	case axisA == 'x' && axisB == 'y':
		return pairA, pairB, true
	case axisA == 'y' && axisB == 'x':
		return pairB, pairA, true
	case axisA == 'c' && axisB == 'y':
		return pairA, pairB, true
	case axisA == 'c' && axisB == 'x':
		return pairB, pairA, true
	case axisA == 'y' && axisB == 'c':
		return pairB, pairA, true
	case axisA == 'x' && axisB == 'c':
		return pairA, pairB, true
	default:
		return "", "", false
	}
}

// tileBackgroundRepeat lays out the tiles of one layer. Tiling is anchored on
// the positioned tile (destX/destY, resolved against the background-origin
// positioning area) and covers the background-clip painting area. space and
// round distribute tiles over the positioning area (origin). The origin box is
// never a clip bound: a no-repeat image may overflow the positioning area and
// paint out to the clip edge.
func tileBackgroundRepeat(
	dst []Op, baseOp Op, repeatX, repeatY string,
	clip, origin clipRect, destX, destY, destW, destH float64,
) []Op {
	if destW <= 0 || destH <= 0 {
		return append(dst, baseOp)
	}

	axisX := backgroundTileAxis(repeatX, destX, origin.x, origin.w, clip.x, clip.w, destW)
	axisY := backgroundTileAxis(repeatY, destY, origin.y, origin.h, clip.y, clip.h, destH)
	emitted := 0

	// Repeated tiles share baseOp's payload pointer unless each gets its own
	// extra: later passes (opacity folding, transforms, clip-path masks) write
	// per-op payload fields. One slab holds all tile extras so a tile grid pays
	// one allocation instead of one per tile. A single tile keeps sharing
	// baseOp's extra because baseOp is not emitted anywhere else.
	var (
		tileExtras []opExtra
		baseExtra  opExtra
		perTile    bool
	)
	if axisX.count*axisY.count > 1 && baseOp.opExtra != nil && baseOp.opExtra != emptyExtra {
		baseExtra = *baseOp.opExtra
		perTile = true
		tileCap := axisX.count * axisY.count
		if tileCap > maxBackgroundTiles {
			tileCap = maxBackgroundTiles
		}
		tileExtras = make([]opExtra, 0, tileCap)
	}

	for yi := range axisY.count {
		for xi := range axisX.count {
			if emitted >= maxBackgroundTiles {
				return dst
			}

			op := baseOp
			if perTile {
				if len(tileExtras) < cap(tileExtras) {
					tileExtras = append(tileExtras, baseExtra)
					op.opExtra = &tileExtras[len(tileExtras)-1]
				} else {
					op.ownExtraCopy()
				}
			}
			op.X = axisX.first + float64(xi)*axisX.step
			op.W = axisX.size
			op.Y = axisY.first + float64(yi)*axisY.step
			op.H = axisY.size
			clipOpToPaintArea(&op, clip)

			if op.W > 0 && op.H > 0 {
				dst = append(dst, op)
				emitted++
			}
		}
	}

	return dst
}

// bgTileAxis lays out the tiles on one axis: first tile origin, step between
// tile origins, tile size, and tile count. Arithmetic only; no allocation.
type bgTileAxis struct {
	first float64
	step  float64
	size  float64
	count int
}

// backgroundTileAxis resolves repeat, space, round and no-repeat on one axis.
// space and round lay tiles out against the positioning area (areaStart,
// areaLen); repeat covers the paint area (clipStart, clipLen) on the grid fixed
// by the positioned tile at anchor.
func backgroundTileAxis(
	mode string, anchor, areaStart, areaLen, clipStart, clipLen, tile float64,
) bgTileAxis {
	switch mode {
	case backgroundRepeatRepeat:
		first := tileCoverStart(anchor, clipStart, tile)
		count := int(math.Ceil((clipStart + clipLen - first) / tile))

		if count < 1 {
			count = 1
		}

		return bgTileAxis{first: first, step: tile, size: tile, count: count}
	case "space":
		count := int(math.Floor(areaLen / tile))

		if count <= 1 {
			// One tile at most fits whole: it keeps the positioned
			// anchor and the clip cuts any overflow.
			return bgTileAxis{first: anchor, step: tile, size: tile, count: 1}
		}

		gap := (areaLen - float64(count)*tile) / float64(count-1)

		return bgTileAxis{first: areaStart, step: tile + gap, size: tile, count: count}
	case borderRepeatRound:
		count := int(math.Round(areaLen / tile))

		if count < 1 {
			count = 1
		}

		size := areaLen / float64(count)

		return bgTileAxis{first: areaStart, step: size, size: size, count: count}
	default: // no-repeat and unrecognized modes paint the one positioned tile
		return bgTileAxis{first: anchor, step: tile, size: tile, count: 1}
	}
}

// tileCoverStart returns the first tile position at or before coverStart on
// the grid fixed by the positioned tile at pos, so repeat runs fill the
// painting area on both sides of the positioned tile.
func tileCoverStart(pos, coverStart, tile float64) float64 {
	return pos - math.Ceil((pos-coverStart)/tile)*tile
}

func clipOpToPaintArea(op *Op, clip clipRect) {
	origX, origY, origW, origH := op.X, op.Y, op.W, op.H

	if op.X < clip.x {
		op.W -= clip.x - op.X
		op.X = clip.x
	}

	if op.Y < clip.y {
		op.H -= clip.y - op.Y
		op.Y = clip.y
	}

	if op.X+op.W > clip.x+clip.w {
		op.W = clip.x + clip.w - op.X
	}

	if op.Y+op.H > clip.y+clip.h {
		op.H = clip.y + clip.h - op.Y
	}

	if op.Kind != OpImage || len(op.Image) == 0 || op.W <= 0 || op.H <= 0 || origW <= 0 || origH <= 0 {
		return
	}

	if op.X == origX && op.Y == origY && op.W == origW && op.H == origH {
		return
	}

	cropBackgroundImageOp(op, origX, origY, origW, origH)
}

func cropBackgroundImageOp(op *Op, origX, origY, origW, origH float64) {
	srcImg, err := decodeImageBytes(op.Image)
	if err != nil {
		return
	}

	src := toNRGBA(srcImg)
	bounds := src.Bounds()
	imgW, imgH := bounds.Dx(), bounds.Dy()
	if imgW < 1 || imgH < 1 {
		return
	}

	u0 := clamp01((op.X - origX) / origW)
	v0 := clamp01((op.Y - origY) / origH)
	u1 := clamp01((op.X + op.W - origX) / origW)
	v1 := clamp01((op.Y + op.H - origY) / origH)

	px0 := int(math.Round(u0 * float64(imgW)))
	py0 := int(math.Round(v0 * float64(imgH)))
	px1 := int(math.Round(u1 * float64(imgW)))
	py1 := int(math.Round(v1 * float64(imgH)))

	if px1 <= px0 {
		if px0 < imgW {
			px1 = px0 + 1
		} else {
			px0 = imgW - 1
			px1 = imgW
		}
	}

	if py1 <= py0 {
		if py0 < imgH {
			py1 = py0 + 1
		} else {
			py0 = imgH - 1
			py1 = imgH
		}
	}

	if px0 == 0 && py0 == 0 && px1 == imgW && py1 == imgH {
		return
	}

	cropW, cropH := px1-px0, py1-py0
	out := image.NewNRGBA(image.Rect(0, 0, cropW, cropH))
	for y := range cropH {
		srcOff := src.PixOffset(bounds.Min.X+px0, bounds.Min.Y+py0+y)
		dstOff := out.PixOffset(0, y)
		copy(out.Pix[dstOff:dstOff+cropW*4], src.Pix[srcOff:srcOff+cropW*4])
	}

	data := encodeGradPNG(out)
	if data == nil {
		return
	}

	// Callers pass an op whose payload is owned by this tile (tileBackgroundRepeat
	// gives multi-tile grids one extra each, and nil/emptyExtra detaches on write).
	op.IsJPEG = false
	op.setImage(data, cropW, cropH, "")
}

// backgroundImageSrc returns the fetch target for a layer. Accepts url("x"),
// url('x'), url(x), or a bare path. empty / none / gradients yield "".
func backgroundImageSrc(layer string) string {
	// A bare data: URI carries commas that are not layer separators.
	if trimmed := strings.TrimSpace(layer); strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		return strings.Trim(trimmed, `"'`)
	}

	layers := splitCommaLayers(layer)
	if len(layers) > 1 {
		layer = layers[0]
	}
	layer = strings.TrimSpace(layer)
	if layer == "" || strings.EqualFold(layer, cssDisplayNone) {
		return ""
	}

	lower := strings.ToLower(layer)
	if idx := strings.Index(lower, backgroundURLPrefix); idx >= 0 {
		return urlFunctionTarget(layer[idx:])
	}

	if strings.Contains(layer, "(") {
		return ""
	}

	switch lower {
	case inheritKeyword, cssKeywordInitial, cssKeywordUnset, cssKeywordRevert:
		return ""
	}

	return strings.Trim(layer, `"'`)
}

// splitCommaLayers splits raw by top-level commas, not splitting commas inside
// quotes or parentheses. Delegates to splitParenArgs helper.
func splitCommaLayers(raw string) []string {
	return splitParenArgs(raw)
}

func urlFunctionTarget(layer string) string {
	start := len(backgroundURLPrefix)
	if len(layer) < start {
		return ""
	}

	inQuote := byte(0)

	for idx := start; idx < len(layer); idx++ {
		char := layer[idx]
		if inQuote != 0 {
			if char == inQuote {
				inQuote = 0
			}

			continue
		}

		switch char {
		case '"', '\'':
			inQuote = char
		case ')':
			inner := strings.TrimSpace(layer[start:idx])

			return strings.Trim(inner, `"'`)
		}
	}

	return ""
}
