package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"

	// The decoders of the formats a url() fill image can arrive in.
	_ "image/jpeg"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/tilelayout"
)

// fill-origin, fill-repeat, fill-size and fill-position on HTML text (and the
// stroke- twins).
//
// A text run has no box of its own to position an image in, so the
// positioning area is the rectangle fill-break gives the fragment: the union
// box, the slice strip, or the clone box. Every fill-origin keyword
// (match-parent, fill-box, content-box, padding-box, border-box) means that
// rectangle. stroke-box grows it by half the text stroke width on every side,
// when the run has a stroke. The three shaping properties then work as for a
// background image:
//
//	fill-size      auto (the natural size of a url() image, the whole area for
//	               a gradient), one or two lengths or percentages, cover,
//	               contain
//	fill-position  keywords, lengths, percentages and edge offsets, for the
//	               first tile
//	fill-repeat    repeat, no-repeat, repeat-x, repeat-y, space, round
//
// The tiles are drawn into one PNG that covers the rectangle, over the flat
// color of the run (CSS paints fill-color under fill-image), so a glyph the
// tiles do not reach keeps its color and a host draws the PNG through the
// glyph mask exactly as it draws a stretched image. Only the first layer of a list paints. A run
// that sets none of size, position and repeat keeps the stretched image.
// A layout of more than tilelayout.MaxTiles tiles, an invalid value or an
// image that does not decode falls back to the stretched image, as the SVG
// side falls back to the plain paint.

// textTile is the first layer of one paint's origin, repeat, size and position.
type textTile struct {
	origin, repeat, size, position string
}

// textTileOrigin names the one origin keyword that changes the rectangle.
const textTileOriginStroke = "stroke-box"

// textTileOf reads the first layer of four stored longhands.
func textTileOf(origin, repeat, size, position string) textTile {
	first := func(text string) string { return strings.ToLower(svgPaintFirst(text)) }

	return textTile{origin: first(origin), repeat: first(repeat), size: first(size), position: first(position)}
}

// shapes reports whether the tile changes the image beyond stretching it.
func (t textTile) shapes() bool {
	return t.repeat != "" || t.size != "" || t.position != ""
}

// signature identifies the tile in a group key.
func (t textTile) signature() string {
	return t.origin + "|" + t.repeat + "|" + t.size + "|" + t.position
}

// Caps on the PNG a tiled fill composes. The tiles are sampled per pixel and not
// cut out of a shape, so the tile cap is far above the SVG one (400); the pixel
// caps bound the work.
const (
	textTileMaxTiles  = 1 << 14
	textTileMaxPixels = 1 << 22
	textTileMaxDim    = 2048
	// textTilePxPerPt is one image pixel per CSS px at zoom 1.
	textTilePxPerPt = 96.0 / 72.0
)

// textTileLength reads a length token of the tile properties in points.
func textTileLength(fsize float64) tilelayout.Length {
	return func(token string) (float64, bool) {
		val, unit, ok := css.ParseLength(token)
		if !ok {
			return 0, false
		}

		pt, ok := lengthToPt(val, unit, fsize)
		if !ok || math.IsNaN(pt) || math.IsInf(pt, 0) {
			return 0, false
		}

		return pt, true
	}
}

// growTextFragments widens every frame by the half stroke width of a
// stroke-box origin.
func growTextFragments(fragments []textFragment, grow float64) {
	if grow <= 0 {
		return
	}

	for idx := range fragments {
		frag := &fragments[idx]
		frag.frameX -= grow
		frag.frameY -= grow
		frag.frameW += 2 * grow
		frag.frameH += 2 * grow
	}
}

// tileTextFragment composes the tiled image of one fragment into frag. It
// reports false when it cannot, and the caller keeps the stretched image.
func tileTextFragment(frag *textFragment, spec *textFillPending, source image.Image) bool {
	if frag.frameW <= tilelayout.Epsilon || frag.frameH <= tilelayout.Epsilon {
		return false
	}

	box := tilelayout.Rect{X0: 0, Y0: 0, X1: frag.frameW, Y1: frag.frameH}
	nat := tilelayout.Natural{W: spec.natW, H: spec.natH}

	tiles, ok := tilelayout.Rects(
		tilelayout.Spec{Repeat: spec.tile.repeat, Size: spec.tile.size, Position: spec.tile.position},
		box, box, nat, textTileLength(spec.fsize), textTileMaxTiles,
	)
	if !ok {
		return false
	}

	ppu := spec.ppu
	if area := frag.frameW * frag.frameH * ppu * ppu; area > textTileMaxPixels {
		ppu *= math.Sqrt(textTileMaxPixels / area)
	}

	ppu = math.Min(ppu, math.Min(textTileMaxDim/frag.frameW, textTileMaxDim/frag.frameH))
	outW, outH := int(math.Ceil(frag.frameW*ppu)), int(math.Ceil(frag.frameH*ppu))

	if outW < 1 || outH < 1 {
		return false
	}

	tile := tiles[0]
	if source == nil {
		var drawn bool

		source, drawn = spec.gradientTile(int(math.Ceil((tile.X1-tile.X0)*ppu)), int(math.Ceil((tile.Y1-tile.Y0)*ppu)))
		if !drawn {
			return false
		}
	}

	data, drawn := composeTextTiles(
		source, tiles, spec.under, 1-spec.underClear, outW, outH, float64(outW)/frag.frameW, float64(outH)/frag.frameH,
	)
	if !drawn {
		return false
	}

	frag.image, frag.imgW, frag.imgH, frag.jpeg = data, outW, outH, false

	return true
}

// gradientTile renders the gradient of the spec at one tile's pixel size.
func (spec *textFillPending) gradientTile(width, height int) (image.Image, bool) {
	data, _, _, ok := renderGradientPNGWithInterp(
		spec.layer, float64(max(width, 1)), float64(max(height, 1)), spec.current, spec.interp,
	)
	if !ok {
		return nil, false
	}

	img, err := png.Decode(bytes.NewReader(data))

	return img, err == nil
}

// decodeTextTileImage reads the pixels of a url() fill image, or nil.
func decodeTextTileImage(data []byte) image.Image {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}

	return img
}

// textTileAxis maps the pixels of one axis onto tiles: tile[i] is the tile
// index the pixel centre falls in (-1 for a gap) and frac[i] the position in
// that tile, 0..1.
type textTileAxis struct {
	tile []int
	frac []float64
}

// axisOfTiles finds, for each of count pixels, the tile along one axis. lo and
// hi give the tile edges per index.
func axisOfTiles(count int, ppu float64, lo, hi []float64) textTileAxis {
	axis := textTileAxis{tile: make([]int, count), frac: make([]float64, count)}

	for pix := range count {
		centre := (float64(pix) + 0.5) / ppu
		axis.tile[pix] = -1

		for idx := range lo {
			if centre >= lo[idx] && centre < hi[idx] {
				axis.tile[pix] = idx
				axis.frac[pix] = (centre - lo[idx]) / (hi[idx] - lo[idx])

				break
			}
		}
	}

	return axis
}

// composeTextTiles draws source into every tile and encodes the result. The
// tiles of one layout share their edges, so the distinct columns and rows are
// found once and each pixel samples its column and row.
func composeTextTiles(
	source image.Image, tiles []tilelayout.Rect, under [3]float64, underAlpha float64, outW, outH int, ppuX, ppuY float64,
) ([]byte, bool) {
	var xLo, xHi, yLo, yHi []float64

	colOf, rowOf := map[float64]struct{}{}, map[float64]struct{}{}

	for _, tile := range tiles {
		if _, ok := colOf[tile.X0]; !ok {
			colOf[tile.X0] = struct{}{}
			xLo, xHi = append(xLo, tile.X0), append(xHi, tile.X1)
		}

		if _, ok := rowOf[tile.Y0]; !ok {
			rowOf[tile.Y0] = struct{}{}
			yLo, yHi = append(yLo, tile.Y0), append(yHi, tile.Y1)
		}
	}

	cols := axisOfTiles(outW, ppuX, xLo, xHi)
	rows := axisOfTiles(outH, ppuY, yLo, yHi)

	src := textTileNRGBA(source)
	bounds := src.Bounds()

	if bounds.Dx() < 1 || bounds.Dy() < 1 {
		return nil, false
	}

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	backdrop := color.NRGBA{
		R: textTileChannel(under[0]), G: textTileChannel(under[1]), B: textTileChannel(under[2]), A: textTileChannel(underAlpha),
	}

	for py := range outH {
		for px := range outW {
			pix := backdrop

			if rows.tile[py] >= 0 && cols.tile[px] >= 0 {
				pix = overBackdrop(sampleBilinear(src, cols.frac[px], rows.frac[py]), backdrop)
			}

			out.SetNRGBA(px, py, pix)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, false
	}

	return buf.Bytes(), true
}

// textTileNRGBA returns img as straight-alpha pixels with the origin at 0,0.
func textTileNRGBA(img image.Image) *image.NRGBA {
	bounds := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))

	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			out.Set(x, y, color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)))
		}
	}

	return out
}

// sampleBilinear reads src at the fraction (u, v) of its size, blending the
// four nearest pixels in premultiplied alpha.
func sampleBilinear(src *image.NRGBA, u, v float64) color.NRGBA {
	width, height := src.Bounds().Dx(), src.Bounds().Dy()
	fx := math.Min(math.Max(u*float64(width)-0.5, 0), float64(width-1))
	fy := math.Min(math.Max(v*float64(height)-0.5, 0), float64(height-1))
	x0, y0 := int(fx), int(fy)
	x1, y1 := min(x0+1, width-1), min(y0+1, height-1)
	tx, ty := fx-float64(x0), fy-float64(y0)

	var red, green, blue, alpha float64

	for _, tap := range [4]struct {
		x, y   int
		weight float64
	}{
		{x0, y0, (1 - tx) * (1 - ty)}, {x1, y0, tx * (1 - ty)},
		{x0, y1, (1 - tx) * ty}, {x1, y1, tx * ty},
	} {
		pix := src.NRGBAAt(tap.x, tap.y)
		opacity := float64(pix.A) / 255 * tap.weight
		red += float64(pix.R) * opacity
		green += float64(pix.G) * opacity
		blue += float64(pix.B) * opacity
		alpha += opacity
	}

	if alpha <= 0 {
		return color.NRGBA{}
	}

	return color.NRGBA{
		R: uint8(math.Round(red / alpha)), G: uint8(math.Round(green / alpha)),
		B: uint8(math.Round(blue / alpha)), A: uint8(math.Round(alpha * 255)),
	}
}

// textTileKey adds the tile to the key that groups runs of one paint.
func textTileKey(key string, tile textTile, fsize, grow float64) string {
	if tile.signature() == "|||" && grow == 0 {
		return key
	}

	return key + "|tile:" + tile.signature() + "|" + strconv.FormatFloat(fsize, 'g', -1, 64) +
		"|" + strconv.FormatFloat(grow, 'g', -1, 64)
}

// scaleOrOne is the zoom of the layout, 1 when there is none.
func (e *engine) scaleOrOne() float64 {
	if e == nil || e.scale <= 0 {
		return 1
	}

	return e.scale
}

// textTileChannel maps a 0..1 color channel to a byte.
func textTileChannel(value float64) uint8 {
	return uint8(math.Round(math.Min(math.Max(value, 0), 1) * 255))
}

// overBackdrop composites a straight-alpha pixel over an opaque backdrop.
func overBackdrop(src, back color.NRGBA) color.NRGBA {
	alpha := float64(src.A) / 255
	behind := float64(back.A) / 255 * (1 - alpha)
	total := alpha + behind

	if total <= 0 {
		return color.NRGBA{}
	}

	mix := func(top, bottom uint8) uint8 {
		return uint8(math.Round((float64(top)*alpha + float64(bottom)*behind) / total))
	}

	return color.NRGBA{R: mix(src.R, back.R), G: mix(src.G, back.G), B: mix(src.B, back.B), A: textTileChannel(total)}
}
