package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

// fill-repeat, fill-size, fill-position and fill-origin on HTML text. The
// tests decode the PNG a run hands the host (TextFillImage) and read pixels at
// points of its rectangle, so they check the picture and not only the numbers.

var (
	tileRed    = color.NRGBA{R: 255, A: 255}
	tileGreen  = color.NRGBA{G: 255, A: 255}
	tileBlue   = color.NRGBA{B: 255, A: 255}
	tileYellow = color.NRGBA{R: 255, G: 255, A: 255}
	tileUnder  = color.NRGBA{A: 255} // the run color (black) the tiles are composed over
)

// textTileQuadPNG is a 4 x h image of four quadrants: red and green on top,
// blue and yellow below. h must be even.
func textTileQuadPNG(h int) []byte {
	const w = 4

	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := range h {
		for x := range w {
			switch {
			case y < h/2 && x < w/2:
				img.SetNRGBA(x, y, tileRed)
			case y < h/2:
				img.SetNRGBA(x, y, tileGreen)
			case x < w/2:
				img.SetNRGBA(x, y, tileBlue)
			default:
				img.SetNRGBA(x, y, tileYellow)
			}
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		panic(err)
	}

	return out.Bytes()
}

// textTileImage decodes the fill image of a text op and returns a reader of
// its pixels by offset in points from the top-left of the rectangle it covers.
func textTileImage(t *testing.T, op Op, stroke bool) (func(x, y float64) color.NRGBA, Op) {
	t.Helper()

	var (
		img Op
		ok  bool
	)

	if stroke {
		img, ok = op.TextStrokeFillImage()
	} else {
		img, ok = op.TextFillImage()
	}

	if !ok {
		t.Fatalf("run %q has no fill image", op.Text)
	}

	data, _, _ := img.ImageBytes()

	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode fill image: %v", err)
	}

	bounds := decoded.Bounds()

	return func(x, y float64) color.NRGBA {
		px := bounds.Min.X + int(x/img.W*float64(bounds.Dx()))
		py := bounds.Min.Y + int(y/img.H*float64(bounds.Dy()))

		return color.NRGBAModel.Convert(decoded.At(px, py)).(color.NRGBA)
	}, img
}

func wantTilePixel(t *testing.T, what string, got, want color.NRGBA) {
	t.Helper()

	dist := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}

		return int(b - a)
	}

	if dist(got.R, want.R) > 12 || dist(got.G, want.G) > 12 || dist(got.B, want.B) > 12 || got.A < 240 {
		t.Errorf("%s: pixel %+v, want %+v", what, got, want)
	}
}

// 4 CSS px are 3 pt, so a 40px tile is 30pt and a quadrant 15pt.
const textTileImages = "fill-image:url(q.png);"

func textTileParagraph(t *testing.T, style string) []Op {
	t.Helper()

	return textFillParagraphImages(t, style, map[string][]byte{"q.png": textTileQuadPNG(4)}, nil)
}

func TestTextFillTileSizeAndRepeat(t *testing.T) {
	t.Parallel()

	ops := textTileParagraph(t, textTileImages+"fill-size:40px 40px")
	at, img := textTileImage(t, ops[0], false)

	if img.W < 90 || img.H < 40 {
		t.Fatalf("rectangle %.1f x %.1f is too small for the test", img.W, img.H)
	}

	// Tile pitch 30pt: the quadrants of the first tile, then the second tile
	// to the right and the first one below.
	for _, probe := range []struct {
		x, y float64
		want color.NRGBA
	}{
		{7.5, 7.5, tileRed}, {22.5, 7.5, tileGreen}, {7.5, 22.5, tileBlue}, {22.5, 22.5, tileYellow},
		{37.5, 7.5, tileRed}, {52.5, 22.5, tileYellow}, {67.5, 7.5, tileRed}, {7.5, 37.5, tileRed},
	} {
		wantTilePixel(t, "repeat", at(probe.x, probe.y), probe.want)
	}
}

func TestTextFillTileNaturalSizeRepeats(t *testing.T) {
	t.Parallel()

	// Only the position is set: the size is auto, the natural 4x4 px (3pt),
	// and the image repeats.
	ops := textTileParagraph(t, textTileImages+"fill-position:0 0")
	if _, img := textTileImage(t, ops[0], false); img.W < 90 {
		t.Fatalf("rectangle %.1f wide is too small for the test", img.W)
	}

	at, _ := textTileImage(t, ops[0], false)

	for _, probe := range []struct {
		x, y float64
		want color.NRGBA
	}{
		{0.75, 0.75, tileRed}, {2.25, 0.75, tileGreen}, {0.75, 2.25, tileBlue}, {2.25, 2.25, tileYellow},
		{3.75, 0.75, tileRed}, {30.75, 30.75, tileRed}, {32.25, 32.25, tileYellow},
	} {
		wantTilePixel(t, "natural size", at(probe.x, probe.y), probe.want)
	}
}

func TestTextFillTileNoRepeatPosition(t *testing.T) {
	t.Parallel()

	ops := textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-repeat:no-repeat;fill-position:right bottom")
	at, img := textTileImage(t, ops[0], false)

	wantTilePixel(t, "top-left shows the run color", at(5, 5), tileUnder)
	wantTilePixel(t, "left of the tile", at(img.W-35, img.H-15), tileUnder)
	wantTilePixel(t, "above the tile", at(img.W-15, img.H-35), tileUnder)

	// The 30pt tile sits in the bottom-right corner; the run color shows around it.
	wantTilePixel(t, "tile red", at(img.W-22.5, img.H-22.5), tileRed)
	wantTilePixel(t, "tile green", at(img.W-7.5, img.H-22.5), tileGreen)
	wantTilePixel(t, "tile blue", at(img.W-22.5, img.H-7.5), tileBlue)
	wantTilePixel(t, "tile yellow", at(img.W-7.5, img.H-7.5), tileYellow)

	// Edge offsets and percentages place it as background-position does.
	ops = textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-repeat:no-repeat;fill-position:left 30px top 15px")
	at, _ = textTileImage(t, ops[0], false)

	wantTilePixel(t, "offset origin shows the run color", at(5, 5), tileUnder)
	wantTilePixel(t, "offset tile red", at(22.5+7.5, 11.25+7.5), tileRed)
}

func TestTextFillTileRepeatXAndY(t *testing.T) {
	t.Parallel()

	ops := textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-repeat:repeat-x")
	at, _ := textTileImage(t, ops[0], false)

	wantTilePixel(t, "row 1", at(37.5, 7.5), tileRed)
	wantTilePixel(t, "below the row", at(7.5, 37.5), tileUnder)

	ops = textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-repeat:repeat-y")
	at, _ = textTileImage(t, ops[0], false)

	wantTilePixel(t, "column 1", at(7.5, 37.5), tileRed)
	wantTilePixel(t, "beside the column", at(37.5, 7.5), tileUnder)
}

func TestTextFillTileSpaceAndRound(t *testing.T) {
	t.Parallel()

	// space: whole tiles from edge to edge, the leftover shared as gaps.
	ops := textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-repeat:space no-repeat")
	at, img := textTileImage(t, ops[0], false)

	count := math.Floor(img.W / 30)
	gap := (img.W - count*30) / (count - 1)

	wantTilePixel(t, "first tile at the left edge", at(7.5, 7.5), tileRed)
	wantTilePixel(t, "last tile at the right edge", at(img.W-22.5, 7.5), tileRed)
	wantTilePixel(t, "gap", at(30+gap/2, 7.5), tileUnder)
	wantTilePixel(t, "second tile", at(30+gap+7.5, 7.5), tileRed)

	// round: the tile stretches so a whole number of them fills the width.
	ops = textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-repeat:round no-repeat")
	at, img = textTileImage(t, ops[0], false)

	across := math.Max(1, math.Round(img.W/30))
	tileW := img.W / across

	wantTilePixel(t, "round first", at(tileW*0.25, 7.5), tileRed)
	wantTilePixel(t, "round green", at(tileW*0.75, 7.5), tileGreen)
	wantTilePixel(t, "round last", at(img.W-tileW*0.75, 7.5), tileRed)
	wantTilePixel(t, "round has no gap", at(tileW*1.01, 7.5), tileRed)
}

func TestTextFillTileCoverAndContain(t *testing.T) {
	t.Parallel()

	// A 4x2 image: contain fits it inside the box of the wrapped paragraph and
	// cover fills the box, so contain leaves the far side to the run color without a repeat.
	images := map[string][]byte{"q.png": textTileQuadPNG(2)}

	paragraph := func(style string) (func(x, y float64) color.NRGBA, Op) {
		ops := textFillParagraphImages(t, textTileImages+"fill-repeat:no-repeat;"+style, images, nil)

		return textTileImage(t, ops[0], false)
	}

	at, img := paragraph("fill-size:contain")
	tileW := math.Min(img.W/3*3, img.H*2) // the image is 3pt x 1.5pt: ratio 2:1

	wantTilePixel(t, "contain left", at(tileW*0.25, img.H*0.25), tileRed)
	wantTilePixel(t, "contain right half of the tile", at(tileW*0.75, img.H*0.75), tileYellow)

	if tileW < img.W-1 {
		wantTilePixel(t, "contain leaves the far side to the run color", at(img.W-1, img.H/2), tileUnder)
	}

	at, img = paragraph("fill-size:cover")

	wantTilePixel(t, "cover top-left", at(1, 1), tileRed)
	wantTilePixel(t, "cover top-right", at(img.W-1, 1), tileGreen)
	wantTilePixel(t, "cover reaches the bottom edge", at(img.W/4, img.H-1), tileBlue)
}

func TestTextFillTileGradient(t *testing.T) {
	t.Parallel()

	grad := "fill-image:linear-gradient(90deg,#ff0000,#0000ff);"

	// Two half-width tiles: the gradient restarts at the middle.
	ops := textFillParagraph(t, grad+"fill-size:50% 100%")
	at, img := textTileImage(t, ops[0], false)

	first, second := at(img.W*0.02, img.H/2), at(img.W*0.98, img.H/2)
	left, right := at(img.W*0.48, img.H/2), at(img.W*0.52, img.H/2)

	if first.R < 200 || left.B < 200 || right.R < 200 || second.B < 200 {
		t.Errorf("gradient tiles: start %+v mid-left %+v mid-right %+v end %+v", first, left, right, second)
	}

	// No-repeat, auto size is the whole area: the same picture as untiled.
	plain := fillRects(t, textFillParagraph(t, grad))[0]
	ops = textFillParagraph(t, grad+"fill-repeat:no-repeat")
	_, img = textTileImage(t, ops[0], false)

	if !near(img.W, plain.w) || !near(img.H, plain.h) {
		t.Errorf("auto-sized gradient rect %.2f x %.2f, want %.2f x %.2f", img.W, img.H, plain.w, plain.h)
	}

	// A smaller tile with no-repeat leaves the rest to the run color.
	ops = textFillParagraph(t, grad+"fill-size:30px 20px;fill-repeat:no-repeat;fill-position:center")
	at, img = textTileImage(t, ops[0], false)

	wantTilePixel(t, "outside the centered tile", at(2, 2), tileUnder)

	if got := at(img.W/2-9, img.H/2); got.R < 200 || got.A < 240 {
		t.Errorf("left edge of the centered gradient tile: %+v", got)
	}
}

func TestTextFillTileBreaks(t *testing.T) {
	t.Parallel()

	// clone: every line is its own positioning area, so each line shows a
	// whole tile at its own top-left, and its picture is as wide as the line.
	ops := textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-repeat:no-repeat;fill-break:clone")

	for idx, op := range ops {
		at, img := textTileImage(t, op, false)
		if !near(img.W, op.W) {
			t.Errorf("run %d picture is %.2f wide, want the run width %.2f", idx, img.W, op.W)
		}

		wantTilePixel(t, "clone red", at(7.5, 7.5), tileRed)
	}

	// slice: the strip is as wide as all lines end to end, each line shows its
	// part of one tiling: the second line starts where the first ended.
	ops = textTileParagraph(t, textTileImages+"fill-size:40px 40px;fill-break:slice")
	_, first := textTileImage(t, ops[0], false)
	at, second := textTileImage(t, ops[1], false)

	shift := ops[1].X + second.X - (ops[0].X + first.X)
	if shift >= 0 || first.W <= ops[0].W {
		t.Errorf("slice strip: width %.2f, offset of line 2 %.2f", first.W, shift)
	}

	wantTilePixel(t, "slice tile start", at(7.5, 7.5), tileRed)
}

func TestTextFillTileStrokeBoxGrowsTheRectangle(t *testing.T) {
	t.Parallel()

	base := "-webkit-text-stroke-width:4px;stroke-image:url(q.png);stroke-break:clone;stroke-size:40px 40px;"

	_, plain := textTileImage(t, textTileParagraph(t, base)[0], true)
	_, grown := textTileImage(t, textTileParagraph(t, base+"stroke-origin:stroke-box")[0], true)
	_, border := textTileImage(t, textTileParagraph(t, base+"stroke-origin:border-box")[0], true)

	// 4px is 3pt, so half of it is 1.5pt on every side.
	if !near(grown.W-plain.W, 3) || !near(grown.H-plain.H, 3) || !near(plain.X-grown.X, 1.5) || !near(plain.Y-grown.Y, 1.5) {
		t.Errorf("stroke-box rect %+v, plain %+v: want it 1.5pt wider on each side", grown, plain)
	}

	if !near(border.W, plain.W) || !near(border.H, plain.H) {
		t.Errorf("border-box rect %+v, want the plain %+v", border, plain)
	}

	// The fill layer is not grown by the stroke origin, and the stroke
	// origin does nothing when the run has no stroke.
	ops := textTileParagraph(t, textTileImages+"stroke-origin:stroke-box;fill-size:40px 40px")
	if _, fill := textTileImage(t, ops[0], false); fill.W > plain.W*10 {
		t.Errorf("unexpected fill rectangle %+v", fill)
	}
}

func TestTextStrokeTile(t *testing.T) {
	t.Parallel()

	ops := textTileParagraph(t, "-webkit-text-stroke-width:1px;stroke-image:url(q.png);stroke-break:clone;"+
		"stroke-size:40px 40px;stroke-repeat:no-repeat;stroke-position:right bottom")
	at, img := textTileImage(t, ops[0], true)

	wantTilePixel(t, "stroke outline color in the corner", at(2, 2), tileUnder)
	wantTilePixel(t, "stroke tile", at(img.W-7.5, img.H-7.5), tileYellow)
}

func TestTextFillTileFallsBack(t *testing.T) {
	t.Parallel()

	source := textTileQuadPNG(4)

	// More than the tile cap: the image stays stretched, as the SVG side
	// keeps the plain paint.
	ops := textTileParagraph(t, textTileImages+"fill-size:0.1px 0.1px")
	img, ok := ops[0].TextFillImage()

	if data, _, _ := img.ImageBytes(); !ok || !bytes.Equal(data, source) {
		t.Errorf("a layout over the tile cap should keep the source image; got %d bytes ok=%v", len(data), ok)
	}

	// A broken image cannot be tiled either.
	images := map[string][]byte{"q.png": []byte("not an image")}

	for _, op := range textFillParagraphImages(t, textTileImages+"fill-size:40px 40px", images, nil) {
		if _, ok := op.TextFillImage(); ok {
			t.Errorf("run %q painted a broken image", op.Text)
		}
	}
}

func TestTextFillTileUntiledStaysStretched(t *testing.T) {
	t.Parallel()

	source := textTileQuadPNG(4)

	// fill-origin alone does not shape the image: the source bytes serve it.
	for _, style := range []string{textTileImages, textTileImages + "fill-origin:border-box"} {
		img, ok := textTileParagraph(t, style)[0].TextFillImage()

		if data, _, _ := img.ImageBytes(); !ok || !bytes.Equal(data, source) {
			t.Errorf("%q: want the source bytes, got %d bytes ok=%v", style, len(data), ok)
		}
	}
}

func TestTextFillTileZoomKeepsPixelsPerPoint(t *testing.T) {
	t.Parallel()

	// The composed image has one pixel per CSS px at zoom 1.
	_, img := textTileImage(t, textTileParagraph(t, textTileImages+"fill-size:40px 40px")[0], false)
	data, w, h := img.ImageBytes()

	if len(data) == 0 || math.Abs(float64(w)-img.W*96/72) > 1.5 || math.Abs(float64(h)-img.H*96/72) > 1.5 {
		t.Errorf("image %dx%d for a %.1f x %.1f pt rectangle, want about 4/3 px per pt", w, h, img.W, img.H)
	}
}

// textTileColorless is textTileParagraph without the paragraph's own color
// rule, so fill-color is not outranked.
func textTileColorless(t *testing.T, style string, img []byte) []Op {
	t.Helper()

	res, err := Layout(mustParse(t, `<html><body style="margin:0"><p style="margin:0;width:140px;`+
		`font-size:16px;line-height:20px;`+style+`">alpha beta gamma delta epsilon zeta eta theta</p></body></html>`), Options{
		Width: testViewport, Height: 800, Background: true,
		Images: func(string) ([]byte, error) { return img, nil },
	})
	if err != nil {
		t.Fatal(err)
	}

	return opsOfKind(res, OpText)
}

func TestTextFillTileUnderColor(t *testing.T) {
	t.Parallel()

	// Where no tile reaches, the glyphs keep the flat color of the run: the
	// fill-color of the element, as CSS paints fill-color under fill-image.
	tile := "fill-size:40px 40px;fill-repeat:no-repeat;fill-position:right bottom"
	ops := textTileColorless(t, "fill-color:#00ff00;"+textTileImages+tile, textTileQuadPNG(4))
	at, _ := textTileImage(t, ops[0], false)

	wantTilePixel(t, "fill-color under the tile", at(3, 3), tileGreen)

	// The outline layer sits over the outline color.
	ops = textTileColorless(t, "-webkit-text-stroke-width:1px;stroke-color:#0000ff;stroke-image:url(q.png);"+
		"stroke-break:clone;stroke-size:40px 40px;stroke-repeat:no-repeat;stroke-position:right bottom", textTileQuadPNG(4))
	at, _ = textTileImage(t, ops[0], true)

	wantTilePixel(t, "stroke-color under the tile", at(1, 1), tileBlue)

	// An image with transparent pixels shows the run color through them.
	half := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 2 {
			half.SetNRGBA(x, y, tileRed)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, half); err != nil {
		t.Fatal(err)
	}

	ops = textTileColorless(t, "fill-color:#00ff00;"+textTileImages+"fill-size:40px 40px", buf.Bytes())
	at, _ = textTileImage(t, ops[0], false)

	wantTilePixel(t, "opaque half", at(7.5, 15), tileRed)
	wantTilePixel(t, "transparent half shows the color", at(22.5, 15), tileGreen)
}
