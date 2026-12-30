package layout

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"  // Register GIF decoder for cropBorderImage via image.Decode.
	_ "image/jpeg" // Register JPEG decoder for cropBorderImage via image.Decode.
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// errBorderImageExtremeDims rejects border images whose header dimensions
// exceed the pixel budget before decoding.
var errBorderImageExtremeDims = errors.New("decode border image: invalid or extreme dimensions")

const (
	// minBorderImageTile is the smallest repeat step that still advances the
	// float cursor. A smaller tile is painted as one stretched slice.
	minBorderImageTile  = 0.5
	maxBorderImageTiles = 1024
)

// applyBorderImageProps handles border-image and its longhands.
func applyBorderImageProps(style *ResolvedStyle, prop, value string) bool {
	switch prop {
	case "border-image":
		parseBorderImageShorthand(style, value)
	case "border-image-source":
		trimmed := strings.TrimSpace(value)
		low := strings.ToLower(trimmed)
		if low == cssDisplayNone || cssWideKeyword(low) {
			style.editBorders().BorderImageSource = ""
		} else if imageValueShape(trimmed) {
			style.editBorders().BorderImageSource = trimmed
		}
	case "border-image-slice":
		style.editBorders().BorderImageSlice = strings.TrimSpace(value)
	case "border-image-width":
		style.editBorders().BorderImageWidth = strings.TrimSpace(value)
	case "border-image-outset":
		style.editBorders().BorderImageOutset = strings.TrimSpace(value)
	case "border-image-repeat":
		style.editBorders().BorderImageRepeat = strings.TrimSpace(value)
	default:
		return false
	}

	return true
}

const (
	maxBorderImageRepeatTokens = 2
	borderRepeatRound          = "round"
	borderRepeatRepeat         = "repeat"
	borderRepeatSpace          = "space"

	borderImageFullCount   = 4
	borderImagePairCount   = 2
	borderImageTripleCount = 3

	borderImageSliceSection  = 0
	borderImageWidthSection  = 1
	borderImageOutsetSection = 2

	borderImageTopEdge    = 0
	borderImageBottomEdge = 2

	borderImagePercentDivisor      = 100
	fallbackBorderImageThicknessPx = 6
)

func parseBorderImageShorthand(style *ResolvedStyle, value string) {
	trimmed := strings.TrimSpace(value)
	style.editBorders().BorderImageSource = ""
	style.editBorders().BorderImageSlice = ""
	style.editBorders().BorderImageWidth = ""
	style.editBorders().BorderImageOutset = ""
	style.editBorders().BorderImageRepeat = ""

	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return
	}

	source, nonURL := borderImageSourceAndRemainder(trimmed)
	style.editBorders().BorderImageSource = source

	normalized := strings.ReplaceAll(nonURL, "/", " / ")
	cleanedSections, repeatTokens := splitBorderImageSections(normalized)

	if len(cleanedSections) > borderImageSliceSection {
		style.editBorders().BorderImageSlice = strings.TrimSpace(cleanedSections[borderImageSliceSection])
	}

	if len(cleanedSections) > borderImageWidthSection {
		style.editBorders().BorderImageWidth = strings.TrimSpace(cleanedSections[borderImageWidthSection])
	}

	if len(cleanedSections) > borderImageOutsetSection {
		style.editBorders().BorderImageOutset = strings.TrimSpace(cleanedSections[borderImageOutsetSection])
	}

	if len(repeatTokens) > 0 {
		style.editBorders().BorderImageRepeat = strings.Join(repeatTokens, " ")
	}
}

// borderImageSourceAndRemainder extracts the border-image-source URL or CSS
// gradient function and the remaining shorthand text without that token.
func borderImageSourceAndRemainder(trimmed string) (string, string) {
	source := ""

	if url, ok := firstCSSUrl(trimmed); ok {
		source = url
	} else if strings.HasPrefix(trimmed, "url(") {
		source = urlFunctionTarget(trimmed)
	}

	nonURL := trimmed
	lower := strings.ToLower(trimmed)
	if start := strings.Index(lower, "url("); start >= 0 {
		end := strings.Index(trimmed[start:], ")")

		if end >= 0 {
			nonURL = trimmed[:start] + " " + trimmed[start+end+1:]
		}

		return source, nonURL
	}

	if grad, rest, ok := extractBorderImageGradient(trimmed, lower); ok {
		return grad, rest
	}

	return source, nonURL
}

func extractBorderImageGradient(trimmed, lower string) (string, string, bool) {
	prefixes := []string{
		"repeating-linear-gradient(",
		"linear-gradient(",
		"repeating-radial-gradient(",
		"radial-gradient(",
		"repeating-conic-gradient(",
		"conic-gradient(",
	}

	start := -1
	for _, p := range prefixes {
		if idx := strings.Index(lower, p); idx >= 0 && (start < 0 || idx < start) {
			start = idx
		}
	}

	if start < 0 {
		return "", trimmed, false
	}

	depth := 0
	end := -1
	for i := start; i < len(trimmed); i++ {
		switch trimmed[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}

		if end >= 0 {
			break
		}
	}

	if end < 0 {
		return "", trimmed, false
	}

	grad := strings.TrimSpace(trimmed[start : end+1])
	rest := trimmed[:start] + " " + trimmed[end+1:]

	return grad, rest, true
}

// splitBorderImageSections splits slash-separated slice/width/outset sections
// and pulls repeat keywords into repeatTokens.
func splitBorderImageSections(normalized string) ([]string, []string) {
	sections := strings.Split(normalized, "/")
	cleanedSections := make([]string, 0, len(sections))
	repeatTokens := make([]string, 0, maxBorderImageRepeatTokens)

	for _, section := range sections {
		cleaned, updated := extractBorderImageRepeats(section, repeatTokens)
		repeatTokens = updated

		cleanedSections = append(cleanedSections, cleaned)
	}

	return cleanedSections, repeatTokens
}

// extractBorderImageRepeats separates one section into its kept content and
// the repeat keywords it contains.
func extractBorderImageRepeats(section string, repeatTokens []string) (string, []string) {
	fields := strings.Fields(section)
	kept := make([]string, 0, len(fields))

	for _, tok := range fields {
		cleaned := strings.Trim(tok, ",")
		lowered := strings.ToLower(cleaned)

		if isBorderImageRepeatToken(lowered) {
			repeatTokens = appendBorderImageRepeat(repeatTokens, lowered)

			continue
		}

		kept = append(kept, cleaned)
	}

	return strings.Join(kept, " "), repeatTokens
}

// appendBorderImageRepeat records one repeat keyword up to the two-token cap.
func appendBorderImageRepeat(repeatTokens []string, token string) []string {
	if len(repeatTokens) >= maxBorderImageRepeatTokens {
		return repeatTokens
	}

	return append(repeatTokens, token)
}

// isBorderImageRepeatToken reports whether a lowercased token is a
// border-image repeat keyword rather than slice/width/outset content.
func isBorderImageRepeatToken(token string) bool {
	switch token {
	case fxStretch, borderRepeatRepeat, borderRepeatRound, borderRepeatSpace:
		return true
	default:
		return false
	}
}

type borderImageDimension struct {
	value      float64
	set        bool
	multiplier bool
	auto       bool
	// percent marks a percentage token: value is the number before "%"
	// and resolution happens at paint time against the corresponding
	// border width (see borderImageThickness and borderImageOutset).
	percent bool
}

// appendBorderImage renders border-image when BorderImageSource is set and resolvable.
// Implements basic 9-slice: outset expands bounds, slice determines corner/edge
// geometry, width determines border thickness, repeat controls stretch vs tiled edges.
func (e *engine) appendBorderImage(
	dst []Op, sty *ResolvedStyle, posX, posY, width, height float64,
) []Op {
	return e.appendBorderImageWithRef(dst, sty, posX, posY, width, height, nil)
}

// borderImageRef resolves the source image for one border image: a
// caller override wins, then a rendered gradient, then image lookup.
func (e *engine) borderImageRef(
	src string, ow, oh float64, sty *ResolvedStyle, refOverride *imageRef,
) *imageRef {
	switch {
	case refOverride != nil:
		return refOverride
	default:
		if data, gw, gh, ok := renderGradientPNG(src, ow, oh, sty.Color); ok && len(data) > 0 {
			return &imageRef{data: data, w: gw, h: gh} //nolint:exhaustruct // paint-only gradient ref
		}

		return e.resolveImage(src)
	}
}

// appendBorderImageWithRef is appendBorderImage with a caller-supplied
// source image. A non-nil override replaces the gradient/url resolution:
// the mask-border luminance path passes a ref whose alpha already carries
// the baked luminance, so every slice crop encodes from those pixels.
func (e *engine) appendBorderImageWithRef(
	dst []Op, sty *ResolvedStyle, posX, posY, width, height float64, refOverride *imageRef,
) []Op {
	if sty.borders().BorderImageSource == "" || width <= 0 || height <= 0 {
		return dst
	}

	src := backgroundImageSrc(sty.borders().BorderImageSource)

	// A url() with no address loads nothing. Do not fall back to its text.
	if src == "" && css.IndexASCIIFold(sty.borders().BorderImageSource, "url(") < 0 {
		src = sty.borders().BorderImageSource
	}

	outsetSpec := parseBorderImageDimensionFour(sty.borders().BorderImageOutset, sty.FontSize)
	widthSpec := parseBorderImageDimensionFour(sty.borders().BorderImageWidth, sty.FontSize)
	repeat := strings.ToLower(strings.TrimSpace(sty.borders().BorderImageRepeat))

	borderWidths := borderWidthsOf(sty)
	thick := borderImageThickness(widthSpec, borderWidths)
	outset := borderImageOutset(outsetSpec, thick, borderWidths)
	ox, oy, ow, oh := borderImageOuterBounds(e, posX, posY, width, height, outset)

	if ow <= 0 || oh <= 0 {
		return dst
	}

	ref := e.borderImageRef(src, ow, oh, sty, refOverride)

	if ref == nil || ref.data == nil {
		return dst
	}

	sliceFracs, hasSlice, hasFill := parseBorderImageSliceFracs(sty.borders().BorderImageSlice, ref.w, ref.h)
	scaled := scaleBorderImageThickness(e, thick, ow, oh)

	if !hasSlice {
		return append(dst, newBorderImageOp(ox, oy, ow, oh, ref.data, ref.w, ref.h, ref.isJPEG))
	}

	return appendBorderImageByRepeat(dst, ref, ox, oy, ow, oh, scaled, sliceFracs, repeat, hasFill)
}

// borderWidthsOf reads the painted widths of the four borders in top, right,
// bottom, left order.
func borderWidthsOf(sty *ResolvedStyle) [4]float64 {
	return [4]float64{
		borderPaint(sty.borders().BorderTop), borderPaint(sty.borders().BorderRight),
		borderPaint(sty.borders().BorderBottom), borderPaint(sty.borders().BorderLeft),
	}
}

// borderImageThickness resolves the border-image-width spec against the painted
// border widths, keeping the historical 6px fallback when all are unusable.
// A percentage resolves against the corresponding border width at paint
// time (task directive for row 100.2.6; plainLength with a zero container
// used to resolve every percentage to 0). Note the spec text differs:
// CSS Backgrounds/Borders resolves border-image-width percentages against
// the border-image area, so the integrator should confirm this base.
// borderImageSpecThickness resolves one width spec against its
// painted border width.
func borderImageSpecThickness(spec borderImageDimension, borderWidth float64) float64 {
	switch {
	case !spec.set || spec.auto:
		return borderWidth
	case spec.percent:
		return borderWidth * spec.value / borderImagePercentDivisor
	case spec.multiplier:
		return borderWidth * spec.value
	default:
		return spec.value
	}
}

func borderImageThickness(widthSpec [4]borderImageDimension, borderWidths [4]float64) [4]float64 {
	var thick [4]float64

	for idx, spec := range widthSpec {
		thick[idx] = borderImageSpecThickness(spec, borderWidths[idx])
	}

	if thick[0] <= 0 && thick[1] <= 0 && thick[2] <= 0 && thick[3] <= 0 {
		def := pxToPt(fallbackBorderImageThicknessPx)
		thick = [4]float64{def, def, def, def}
	}

	return thick
}

// borderImageOutset resolves the border-image-outset spec: numbers are
// multipliers of the used border-image thickness, percentages resolve
// against the corresponding border width at paint time (task directive
// for row 100.2.2; formerly every percentage resolved to 0). Borders 4
// gives outset no percentage form, so the integrator should confirm the
// percentage base before closing the row.
func borderImageOutset(
	outsetSpec [4]borderImageDimension, thick, borderWidths [4]float64,
) [4]float64 {
	var outset [4]float64

	for idx, spec := range outsetSpec {
		if !spec.set {
			continue
		}

		switch {
		case spec.percent:
			outset[idx] = borderWidths[idx] * spec.value / borderImagePercentDivisor
		case spec.multiplier:
			outset[idx] = spec.value * thick[idx]
		default:
			outset[idx] = spec.value
		}
	}

	return outset
}

// borderImageOuterBounds expands the border box by the outset on each side.
func borderImageOuterBounds(
	e *engine, posX, posY, width, height float64, outset [4]float64,
) (float64, float64, float64, float64) {
	ox := posX - e.scalePt(outset[3])
	oy := posY - e.scalePt(outset[0])
	ow := width + e.scalePt(outset[1]+outset[3])
	oh := height + e.scalePt(outset[0]+outset[2])

	return ox, oy, ow, oh
}

// scaleBorderImageThickness converts thickness to device units and clamps it
// to non-negative values within half the outer box to avoid overlap.
func scaleBorderImageThickness(e *engine, thick [4]float64, ow, oh float64) [4]float64 {
	scaled := [4]float64{
		e.scalePt(thick[0]), e.scalePt(thick[1]),
		e.scalePt(thick[2]), e.scalePt(thick[3]),
	}

	for idx := range scaled {
		if scaled[idx] < 0 {
			scaled[idx] = 0
		}
	}

	if scaled[3]+scaled[1] > ow && ow > 0 {
		scale := ow / (scaled[3] + scaled[1])
		scaled[3] *= scale
		scaled[1] *= scale
	}

	if scaled[0]+scaled[2] > oh && oh > 0 {
		scale := oh / (scaled[0] + scaled[2])
		scaled[0] *= scale
		scaled[2] *= scale
	}

	return scaled
}

// appendBorderImageByRepeat dispatches tiled repeat modes to the repeated
// painter and everything else to the stretched painter. The repeat value
// carries one mode for both axes or two (horizontal, then vertical); an
// axis set to stretch keeps its stretched edges under the repeated painter.
func appendBorderImageByRepeat(
	dst []Op,
	ref *imageRef,
	ox, oy, ow, oh float64,
	thick [4]float64,
	sliceFracs [4]float64,
	repeat string,
	hasFill bool,
) []Op {
	hMode, vMode := borderImageRepeatModes(repeat)

	if hMode != fxStretch || vMode != fxStretch {
		return appendBorderImageRepeated(dst, ref, ox, oy, ow, oh, thick, sliceFracs, hMode, vMode, hasFill)
	}

	return appendBorderImageStretched(dst, ref, ox, oy, ow, oh, thick, sliceFracs, hasFill)
}

// borderImageRepeatModes splits the repeat value into its horizontal
// (top/bottom edges) and vertical (left/right edges) modes. One token
// applies to both axes; a missing or unrecognized value is stretch.
func borderImageRepeatModes(repeat string) (string, string) {
	var modes []string

	for _, tok := range strings.Fields(strings.ToLower(strings.TrimSpace(repeat))) {
		if isBorderImageRepeatToken(tok) {
			modes = append(modes, tok)
		}

		if len(modes) == maxBorderImageRepeatTokens {
			break
		}
	}

	switch len(modes) {
	case 0:
		return fxStretch, fxStretch
	case 1:
		return modes[0], modes[0]
	default:
		return modes[0], modes[1]
	}
}

func newBorderImageOp(x, y, w, h float64, data []byte, imgW, imgH int, isJPEG bool) Op {
	return (Op{ //nolint:exhaustruct // intentional zero fields
		Kind:         OpImage,
		X:            x,
		Y:            y,
		W:            w,
		H:            h,
		IsJPEG:       isJPEG,
		IsBackground: true,
	}).withImage(data, imgW, imgH, "")
}

// appendBorderImageStretched paints the 3x3 slice grid with each source slice
// mapped to one destination corner or edge, leaving the center transparent
// unless fill was requested. This is the supported mode used by fixture 60.
func appendBorderImageStretched(
	dst []Op,
	ref *imageRef,
	ox, oy, ow, oh float64,
	thick [4]float64,
	sliceFracs [4]float64,
	hasFill bool,
) []Op {
	slice := borderImageSlicePixels(sliceFracs, ref.w, ref.h)
	innerW, innerH := clampBorderImageInner(ow, oh, thick)
	srcX, srcY, srcW, srcH := borderImageSourceGrid(ref, slice)
	dstX, dstY, dstW, dstH := borderImageDestGrid(ox, oy, ow, oh, thick, innerW, innerH)

	for row := range 3 {
		for col := range 3 {
			dst = appendBorderImageCell(
				dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
			)
		}
	}

	return dst
}

// clampBorderImageInner derives the center-cell size, floored at zero.
func clampBorderImageInner(ow, oh float64, thick [4]float64) (float64, float64) {
	innerW := ow - thick[3] - thick[1]
	innerH := oh - thick[0] - thick[2]

	if innerW < 0 {
		innerW = 0
	}

	if innerH < 0 {
		innerH = 0
	}

	return innerW, innerH
}

// borderImageSourceGrid maps slice pixels to source column/row origins and sizes.
func borderImageSourceGrid(ref *imageRef, slice [4]int) ([3]int, [3]int, [3]int, [3]int) {
	srcTop, srcRight, srcBottom, srcLeft := slice[0], slice[1], slice[2], slice[3]

	srcX := [3]int{0, srcLeft, ref.w - srcRight}
	srcY := [3]int{0, srcTop, ref.h - srcBottom}
	srcW := [3]int{srcLeft, ref.w - srcLeft - srcRight, srcRight}
	srcH := [3]int{srcTop, ref.h - srcTop - srcBottom, srcBottom}

	return srcX, srcY, srcW, srcH
}

// borderImageDestGrid maps thickness and inner size to destination origins and sizes.
func borderImageDestGrid(
	ox, oy, ow, oh float64, thick [4]float64, innerW, innerH float64,
) ([3]float64, [3]float64, [3]float64, [3]float64) {
	dstX := [3]float64{ox, ox + thick[3], ox + ow - thick[1]}
	dstY := [3]float64{oy, oy + thick[0], oy + oh - thick[2]}
	dstW := [3]float64{thick[3], innerW, thick[1]}
	dstH := [3]float64{thick[0], innerH, thick[2]}

	return dstX, dstY, dstW, dstH
}

// appendBorderImageCell paints one of the nine stretched grid cells, skipping
// the transparent center unless fill was requested and any empty slice.
func appendBorderImageCell(
	dst []Op,
	ref *imageRef,
	srcX, srcY, srcW, srcH [3]int,
	dstX, dstY, dstW, dstH [3]float64,
	row, col int,
	hasFill bool,
) []Op {
	if row == 1 && col == 1 && !hasFill {
		return dst
	}

	if srcW[col] <= 0 || srcH[row] <= 0 || dstW[col] <= 0 || dstH[row] <= 0 {
		return dst
	}

	srcRect := image.Rect(srcX[col], srcY[row], srcX[col]+srcW[col], srcY[row]+srcH[row])

	return appendBorderImagePart(dst, ref, srcRect, dstX[col], dstY[row], dstW[col], dstH[row])
}

func appendBorderImageRepeated(
	dst []Op,
	ref *imageRef,
	ox, oy, ow, oh float64,
	thick [4]float64,
	sliceFracs [4]float64,
	hMode, vMode string,
	hasFill bool,
) []Op {
	// Repeat-like values tile the middle slice of each edge instead of
	// stretching one slice across the whole edge. Corners and the optional
	// fill center keep the stretched single-cell geometry, so they stay
	// identical to the stretch frame. Traversal stays row-major like the
	// stretched painter.
	slice := borderImageSlicePixels(sliceFracs, ref.w, ref.h)
	innerW, innerH := clampBorderImageInner(ow, oh, thick)
	srcX, srcY, srcW, srcH := borderImageSourceGrid(ref, slice)
	dstX, dstY, dstW, dstH := borderImageDestGrid(ox, oy, ow, oh, thick, innerW, innerH)

	for row := range 3 {
		for col := range 3 {
			switch {
			case row == 1 && col == 1:
				dst = appendBorderImageCell(
					dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
				)
			case row == 1 || col == 1:
				mode := hMode
				if row == 1 {
					mode = vMode
				}

				if mode == fxStretch {
					dst = appendBorderImageCell(
						dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
					)
				} else {
					dst = appendBorderImageTiledEdge(
						dst, ref, borderImageEdgeSource(srcX, srcY, srcW, srcH, row, col),
						dstX[col], dstY[row], dstW[col], dstH[row], row != 1, mode,
					)
				}
			default:
				dst = appendBorderImageCell(
					dst, ref, srcX, srcY, srcW, srcH, dstX, dstY, dstW, dstH, row, col, hasFill,
				)
			}
		}
	}

	return dst
}

// borderImageEdgeSource returns the middle source slice for one edge cell of
// the 3x3 grid: the middle column slice for top/bottom rows, the middle row
// slice for left/right columns.
func borderImageEdgeSource(
	srcX, srcY, srcW, srcH [3]int, row, col int,
) image.Rectangle {
	if row != 1 {
		return image.Rect(srcX[1], srcY[row], srcX[1]+srcW[1], srcY[row]+srcH[row])
	}

	return image.Rect(srcX[col], srcY[1], srcX[col]+srcW[col], srcY[1]+srcH[1])
}

// appendBorderImageTiledEdge paints one edge region along the edge in the
// requested mode. horizontal selects top/bottom edges (tiles run along x)
// versus left/right edges (tiles run along y). Every tile spans the border
// thickness across the edge; the natural tile length along the edge keeps
// the slice aspect ratio. repeat clips a trailing partial tile (the Chrome
// 143.0.7499.40 shape the existing tests pin). round rescales the tile so
// an integer count fills the span exactly, with no partial tile. space
// keeps the natural tile size, fits as many whole tiles as the span
// allows, and distributes the leftover as even gaps between them, first
// and last tiles flush with the edge ends; a span holding less than one
// tile paints one clipped tile. All modes reuse the crop cache in
// borderImageSliceBytes, so each distinct source rect encodes once.
// borderImageTileGeometry returns the source dimensions along and
// across the edge, the destination thickness across it, and the
// span along it, swapped for vertical edges.
func borderImageTileGeometry(
	src image.Rectangle, w, h float64, horizontal bool,
) (int, int, float64, float64) {
	along, across, cross := src.Dx(), src.Dy(), h
	span := w

	if !horizontal {
		along, across, cross = src.Dy(), src.Dx(), w
		span = h
	}

	return along, across, cross, span
}

func appendBorderImageTiledEdge(
	dst []Op,
	ref *imageRef,
	src image.Rectangle,
	x, y, w, h float64,
	horizontal bool,
	mode string,
) []Op {
	if w <= 0 || h <= 0 || src.Dx() <= 0 || src.Dy() <= 0 {
		return dst
	}

	along, across, cross, span := borderImageTileGeometry(src, w, h, horizontal)

	tile := cross * float64(along) / float64(across)

	// A tiny tile stops the cursor (pos += tile stays put) and would spin.
	// One stretched slice covers the edge. A legal tile is still capped.
	if !(tile >= minBorderImageTile) {
		return appendBorderImagePart(dst, ref, src, x, y, w, h)
	}

	paintTile := func(pos, used float64) {
		if horizontal {
			dst = appendBorderImageTile(dst, ref, src, x+pos, y, used, h, used/tile, true)
		} else {
			dst = appendBorderImageTile(dst, ref, src, x, y+pos, w, used, used/tile, false)
		}
	}

	switch mode {
	case borderRepeatRound:
		appendBorderImageRoundTiles(span, tile, paintTile)
	case borderRepeatSpace:
		appendBorderImageSpaceTiles(span, tile, paintTile)
	default: // repeat
		appendBorderImageRepeatTiles(span, tile, paintTile)
	}

	return dst
}

// appendBorderImageRoundTiles paints an integer count of tiles at a
// rescaled size so they fill the span exactly.
func appendBorderImageRoundTiles(span, tile float64, paintTile func(pos, used float64)) {
	count := int(math.Round(span / tile))
	if count < 1 {
		count = 1
	}

	if count > maxBorderImageTiles {
		count = maxBorderImageTiles
	}

	step := span / float64(count)

	for i := range count {
		paintTile(float64(i)*step, step)
	}
}

// appendBorderImageSpaceTiles paints whole natural-size tiles with
// the leftover distributed as even gaps between them.
func appendBorderImageSpaceTiles(span, tile float64, paintTile func(pos, used float64)) {
	count := int(math.Floor(span / tile))
	if count < 1 {
		paintTile(0, min(tile, span))

		return
	}

	if count > maxBorderImageTiles {
		count = maxBorderImageTiles
	}

	gap := 0.0
	if count > 1 {
		gap = (span - float64(count)*tile) / float64(count-1)
	}

	for i := range count {
		paintTile(float64(i)*(tile+gap), tile)
	}
}

// appendBorderImageRepeatTiles paints natural-size tiles along the
// span, clipping a trailing partial tile.
func appendBorderImageRepeatTiles(span, tile float64, paintTile func(pos, used float64)) {
	for pos, n := 0.0, 0; pos < span && n < maxBorderImageTiles; n++ {
		used := min(tile, span-pos)

		if !(used > 0) {
			break
		}

		paintTile(pos, used)

		next := pos + used

		if !(next > pos) {
			break
		}

		pos = next
	}
}

// appendBorderImageTile paints one repeat tile of an edge, clipping the
// source slice in proportion to a partial tile so the cut edge shows the
// leading slice pixels rather than a squeezed full slice.
func appendBorderImageTile(
	dst []Op,
	ref *imageRef,
	src image.Rectangle,
	x, y, w, h, frac float64,
	horizontal bool,
) []Op {
	part := src

	if horizontal {
		width := int(math.Round(float64(src.Dx()) * frac))
		part.Max.X = part.Min.X + clampBorderImagePixel(max(width, 1), src.Dx())
	} else {
		height := int(math.Round(float64(src.Dy()) * frac))
		part.Max.Y = part.Min.Y + clampBorderImagePixel(max(height, 1), src.Dy())
	}

	if part.Empty() {
		return dst
	}

	return appendBorderImagePart(dst, ref, part, x, y, w, h)
}

func appendBorderImagePart(
	dst []Op,
	ref *imageRef,
	src image.Rectangle,
	x, y, w, h float64,
) []Op {
	data, err := borderImageSliceBytes(ref, src)
	if err != nil {
		return dst
	}

	return append(dst, newBorderImageOp(x, y, w, h, data, src.Dx(), src.Dy(), false))
}

// borderImageSliceBytes returns the encoded PNG for one source slice of ref,
// encoding each distinct source rect once per ref. Bytes are reused as-is.
func borderImageSliceBytes(ref *imageRef, src image.Rectangle) ([]byte, error) {
	if data, ok := ref.crops[src]; ok {
		return data, nil
	}

	data, err := cropBorderImage(ref.data, ref.pixelRect(src))
	if err != nil {
		return nil, err
	}

	if ref.crops == nil {
		ref.crops = map[image.Rectangle][]byte{}
	}

	ref.crops[src] = data

	return data, nil
}

func cropBorderImage(data []byte, src image.Rectangle) ([]byte, error) {
	width, height, _, ok := imageDims(data)
	if !ok || !validImageSize(width, height) {
		return nil, errBorderImageExtremeDims
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode border image: %w", err)
	}

	src = src.Intersect(img.Bounds())

	if src.Empty() {
		return nil, image.ErrFormat
	}

	cropped := image.NewRGBA(image.Rect(0, 0, src.Dx(), src.Dy()))
	draw.Draw(cropped, cropped.Bounds(), img, src.Min, draw.Src)

	var out bytes.Buffer
	if err := pooledPNGEncoder.Encode(&out, cropped); err != nil {
		return nil, fmt.Errorf("encode border image slice: %w", err)
	}

	return out.Bytes(), nil
}

func borderImageSlicePixels(fracs [4]float64, imgW, imgH int) [4]int {
	var pixels [4]int
	pixels[0] = clampBorderImagePixel(int(math.Round(fracs[0]*float64(imgH))), imgH)
	pixels[1] = clampBorderImagePixel(int(math.Round(fracs[1]*float64(imgW))), imgW)
	pixels[2] = clampBorderImagePixel(int(math.Round(fracs[2]*float64(imgH))), imgH)
	pixels[3] = clampBorderImagePixel(int(math.Round(fracs[3]*float64(imgW))), imgW)

	if pixels[0]+pixels[2] > imgH {
		scale := float64(imgH) / float64(pixels[0]+pixels[2])
		pixels[0] = int(math.Round(float64(pixels[0]) * scale))
		pixels[2] = imgH - pixels[0]
	}

	if pixels[1]+pixels[3] > imgW {
		scale := float64(imgW) / float64(pixels[1]+pixels[3])
		pixels[1] = int(math.Round(float64(pixels[1]) * scale))
		pixels[3] = imgW - pixels[1]
	}

	return pixels
}

func clampBorderImagePixel(value, limit int) int {
	if value < 0 {
		return 0
	}

	if value > limit {
		return limit
	}

	return value
}

func parseBorderImageSliceFracs(s string, imgW, imgH int) ([4]float64, bool, bool) {
	trimmed := strings.TrimSpace(s)

	if trimmed == "" {
		return [4]float64{}, false, false
	}

	withoutFill, hasFill := stripBorderImageFill(trimmed)
	toks := strings.Fields(withoutFill)

	if len(toks) == 0 {
		return [4]float64{}, false, hasFill
	}

	vals, isPct := parseBorderImageSliceValues(toks)

	if len(vals) == 0 {
		return [4]float64{}, false, hasFill
	}

	exp, expPct := expandBorderImageSliceValues(vals, isPct)

	return sliceFracsFromExpanded(exp, expPct, imgW, imgH), true, hasFill
}

// stripBorderImageFill removes fill keywords and slash separators, reporting
// whether the fill keyword was present.
func stripBorderImageFill(trimmed string) (string, bool) {
	hasFill := strings.Contains(strings.ToLower(trimmed), "fill")
	withoutFill := strings.ReplaceAll(trimmed, "fill", " ")
	withoutFill = strings.ReplaceAll(withoutFill, "Fill", " ")
	withoutFill = strings.ReplaceAll(withoutFill, "FILL", " ")
	// Remove slash separators.
	withoutFill = strings.ReplaceAll(withoutFill, "/", " ")

	return withoutFill, hasFill
}

// parseBorderImageSliceValues reads up to four numeric slice tokens,
// tracking which were percentages.
func parseBorderImageSliceValues(toks []string) ([]float64, []bool) {
	vals := make([]float64, 0, borderImageFullCount)
	isPct := make([]bool, 0, borderImageFullCount)

	for _, tok := range toks {
		if tok == "" {
			continue
		}

		vals, isPct = appendBorderImageSliceValue(vals, isPct, tok)

		if len(vals) >= borderImageFullCount {
			break
		}
	}

	return vals, isPct
}

// appendBorderImageSliceValue parses one slice token as a percent or a bare
// number, appending it to vals when valid.
func appendBorderImageSliceValue(
	vals []float64, isPct []bool, tok string,
) ([]float64, []bool) {
	if strings.HasSuffix(tok, "%") {
		numStr := strings.TrimSuffix(tok, "%")
		value, err := strconv.ParseFloat(numStr, 64)

		if err == nil {
			vals = append(vals, value)
			isPct = append(isPct, true)
		}

		return vals, isPct
	}

	value, err := strconv.ParseFloat(tok, 64)

	if err == nil {
		vals = append(vals, value)
		isPct = append(isPct, false)
	}

	return vals, isPct
}

// expandBorderImageSliceValues expands one to four values to clockwise order.
func expandBorderImageSliceValues(vals []float64, isPct []bool) ([4]float64, [4]bool) {
	var (
		exp    [4]float64
		expPct [4]bool
	)

	switch len(vals) {
	case 1:
		exp = [4]float64{vals[0], vals[0], vals[0], vals[0]}
		expPct = [4]bool{isPct[0], isPct[0], isPct[0], isPct[0]}
	case borderImagePairCount:
		exp = [4]float64{vals[0], vals[1], vals[0], vals[1]}
		expPct = [4]bool{isPct[0], isPct[1], isPct[0], isPct[1]}
	case borderImageTripleCount:
		exp = [4]float64{vals[0], vals[1], vals[2], vals[1]}
		expPct = [4]bool{isPct[0], isPct[1], isPct[2], isPct[1]}
	default:
		exp = [4]float64{vals[0], vals[1], vals[2], vals[3]}
		expPct = [4]bool{isPct[0], isPct[1], isPct[2], isPct[3]}
	}

	return exp, expPct
}

// sliceFracsFromExpanded converts expanded slice values to fractions,
// resolving bare numbers against the image dimensions.
func sliceFracsFromExpanded(
	exp [4]float64, expPct [4]bool, imgW, imgH int,
) [4]float64 {
	var frac [4]float64

	for idx := range borderImageFullCount {
		if expPct[idx] {
			frac[idx] = exp[idx] / borderImagePercentDivisor
		} else {
			frac[idx] = numericBorderImageFrac(exp[idx], idx, imgW, imgH)
		}

		if frac[idx] < 0 {
			frac[idx] = 0
		}

		if frac[idx] > 1 {
			frac[idx] = 1
		}
	}

	return frac
}

// numericBorderImageFrac resolves a bare slice number against the relevant
// image dimension, falling back to percent semantics when unknown.
func numericBorderImageFrac(value float64, idx, imgW, imgH int) float64 {
	dim := imgW

	if idx == borderImageTopEdge || idx == borderImageBottomEdge {
		dim = imgH
	}

	if dim > 0 {
		return value / float64(dim)
	}

	return value / borderImagePercentDivisor
}

func parseBorderImageDimensionFour(s string, fsize float64) [4]borderImageDimension {
	toks := strings.Fields(strings.ReplaceAll(s, "/", " "))

	if len(toks) == 0 {
		return [4]borderImageDimension{}
	}

	values := make([]borderImageDimension, 0, borderImageFullCount)

	for _, tok := range toks {
		if value, ok := parseBorderImageDimension(tok, fsize); ok {
			values = append(values, value)
		}

		if len(values) >= borderImageFullCount {
			break
		}
	}

	return expandBorderImageDimensions(values)
}

func parseBorderImageDimension(tok string, fsize float64) (borderImageDimension, bool) {
	tok = strings.TrimSpace(tok)

	if tok == "" {
		return borderImageDimension{value: 0, set: false, multiplier: false, auto: false, percent: false}, false
	}

	if strings.EqualFold(tok, "auto") {
		return borderImageDimension{value: 0, set: true, multiplier: false, auto: true, percent: false}, true
	}

	if value, err := strconv.ParseFloat(tok, 64); err == nil {
		return borderImageDimension{value: value, set: true, multiplier: true, auto: false, percent: false}, true
	}

	if pct, ok := strings.CutSuffix(tok, "%"); ok {
		value, err := strconv.ParseFloat(pct, 64)
		if err != nil || value < 0 {
			return borderImageDimension{value: 0, set: false, multiplier: false, auto: false, percent: false}, false
		}

		return borderImageDimension{value: value, set: true, multiplier: false, auto: false, percent: true}, true
	}

	if v, ok := plainLength(tok, fsize, 0); ok {
		return borderImageDimension{value: v, set: true, multiplier: false, auto: false, percent: false}, true
	}

	return borderImageDimension{value: 0, set: false, multiplier: false, auto: false, percent: false}, false
}

func expandBorderImageDimensions(values []borderImageDimension) [4]borderImageDimension {
	if len(values) == 0 {
		return [4]borderImageDimension{}
	}

	if len(values) == 1 {
		return [4]borderImageDimension{values[0], values[0], values[0], values[0]}
	}

	if len(values) == borderImagePairCount {
		return [4]borderImageDimension{values[0], values[1], values[0], values[1]}
	}

	if len(values) == borderImageTripleCount {
		return [4]borderImageDimension{values[0], values[1], values[2], values[1]}
	}

	return [4]borderImageDimension{values[0], values[1], values[2], values[3]}
}
