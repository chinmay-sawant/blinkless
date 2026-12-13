package svg

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/tdewolff/canvas"
)

const paintExtHead = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" viewBox="0 0 120 80">`

const paintExtGradDefs = `<defs><linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%">` +
	`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient></defs>`

// paintExtRaster rasterizes one 120x80 SVG body. When PAINT_EXT_DUMP names a
// directory the PNG is written there under name, so a person can look at it.
func paintExtRaster(t *testing.T, name, body string) image.Image {
	t.Helper()

	pngBytes, _, _, err := Rasterize([]byte(paintExtHead+body+`</svg>`), 480)
	if err != nil {
		t.Fatalf("%s: rasterize: %v", name, err)
	}

	if dir := os.Getenv("PAINT_EXT_DUMP"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, name+".png"), pngBytes, 0o600); err != nil { //nolint:gosec // dev-only dump into a directory the developer names
			t.Fatalf("dump: %v", err)
		}
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("%s: decode: %v", name, err)
	}

	return img
}

// paintExtAt returns the pixel at a logical (120x80) position.
func paintExtAt(img image.Image, x, y float64) color.NRGBA {
	b := img.Bounds()
	px := b.Min.X + int(x*float64(b.Dx())/120)
	py := b.Min.Y + int(y*float64(b.Dy())/80)

	return color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA)
}

func paintExtPainted(img image.Image, x, y float64) bool { return paintExtAt(img, x, y).A > 128 }

func paintExtCount(img image.Image) int {
	count := 0
	b := img.Bounds()

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a>>8 > 128 {
				count++
			}
		}
	}

	return count
}

// paintExtProbe is one point and whether each alignment paints it.
type paintExtProbe struct {
	x, y                 float64
	center, inner, outer bool
}

// TestPaintExtStrokeAlignment checks where a wide stroke lands for the three
// alignments on a rect, a circle and a polygon.
func TestPaintExtStrokeAlignment(t *testing.T) {
	t.Parallel()

	const stroke = ` fill="none" stroke="#cc0000" stroke-width="12"`

	shapes := []struct {
		name, tag string
		points    []paintExtProbe
	}{
		{"rect", `<rect x="20" y="20" width="60" height="40"` + stroke, []paintExtProbe{
			{11, 40, false, false, true},  // 9 left of the edge
			{17, 40, true, false, true},   // 3 left of the edge
			{23, 40, true, true, false},   // 3 right of the edge
			{29, 40, false, true, false},  // 9 right of the edge
			{50, 40, false, false, false}, // the middle
		}},
		{"circle", `<circle cx="60" cy="40" r="30"` + stroke, []paintExtProbe{
			{60 + 27, 40, true, true, false},  // 3 inside the rim
			{60 + 33, 40, true, false, true},  // 3 outside the rim
			{60 + 39, 40, false, false, true}, // 9 outside the rim
			{60 + 21, 40, false, true, false}, // 9 inside the rim
		}},
		{"polygon", `<polygon points="60,10 100,70 20,70"` + stroke, []paintExtProbe{
			{60, 7, true, false, true},    // 3 above the apex
			{60, 14, true, true, false},   // inside the apex
			{60, 50, false, false, false}, // the middle
			{60, 74, true, false, true},   // 4 below the base
			{60, 66, true, true, false},   // 4 above the base
		}},
	}

	for _, shape := range shapes {
		for _, align := range []string{"center", "inner", "outer"} {
			img := paintExtRaster(t, "align_"+shape.name+"_"+align, shape.tag+` stroke-alignment="`+align+`"/>`)

			for _, pt := range shape.points {
				want := map[string]bool{"center": pt.center, "inner": pt.inner, "outer": pt.outer}[align]
				if got := paintExtPainted(img, pt.x, pt.y); got != want {
					t.Errorf("%s %s at (%g,%g): painted = %v, want %v", shape.name, align, pt.x, pt.y, got, want)
				}
			}
		}
	}
}

// TestPaintExtAlignmentAliasesAndKeepsFill covers the stroke-align spelling, a
// style attribute, and that the fill is still painted under an inner stroke.
func TestPaintExtAlignmentAliasesAndKeepsFill(t *testing.T) {
	t.Parallel()

	inset := paintExtRaster(t, "align_inset",
		`<rect x="20" y="20" width="60" height="40" fill="#ffffcc" stroke="#cc0000" stroke-width="12" stroke-align="inset"/>`)
	styled := paintExtRaster(t, "align_style",
		`<rect x="20" y="20" width="60" height="40" fill="#ffffcc" stroke="#cc0000" stroke-width="12" style="stroke-alignment:inner"/>`)

	for name, img := range map[string]image.Image{"stroke-align inset": inset, "style attribute": styled} {
		if paintExtPainted(img, 17, 40) {
			t.Errorf("%s: stroke spills outside the rect", name)
		}

		if c := paintExtAt(img, 23, 40); c.R < 150 || c.G > 80 {
			t.Errorf("%s: inner stroke color at (23,40) = %+v, want red", name, c)
		}

		if c := paintExtAt(img, 50, 40); c.R < 200 || c.G < 200 || c.B > 230 {
			t.Errorf("%s: fill at the middle = %+v, want pale yellow", name, c)
		}
	}

	outset := paintExtRaster(t, "align_outset",
		`<rect x="20" y="20" width="60" height="40" fill="none" stroke="#cc0000" stroke-width="12" stroke-align="outset"/>`)
	if !paintExtPainted(outset, 17, 40) || paintExtPainted(outset, 23, 40) {
		t.Error("stroke-align outset should paint only outside the rect")
	}
}

// TestPaintExtAlignmentLeavesWhatItCannotAlign pins the cases that keep the
// original tag: an open shape has no inside, a round cap on a dashed stroke
// would grow at double width, and a clip-path or paint-order is not combined.
func TestPaintExtAlignmentLeavesWhatItCannotAlign(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"open line":     `<line x1="10" y1="10" x2="100" y2="10" stroke="#000" stroke-width="6" stroke-alignment="inner"/>`,
		"open polyline": `<polyline points="10,10 50,50 90,10" fill="none" stroke="#000" stroke-width="6" stroke-alignment="outer"/>`,
		"round dashes": `<rect x="10" y="10" width="60" height="40" fill="none" stroke="#000" stroke-width="4" ` +
			`stroke-linecap="round" stroke-dasharray="2 2" stroke-alignment="inner"/>`,
		"paint order": `<rect x="10" y="10" width="60" height="40" fill="none" stroke="#000" stroke-width="4" ` +
			`paint-order="stroke" stroke-alignment="inner"/>`,
		"no stroke": `<rect x="10" y="10" width="60" height="40" fill="#000" stroke-alignment="inner"/>`,
	} {
		in := []byte(paintExtHead + body + `</svg>`)
		if out := emulatePresentationForTest(in); !bytes.Equal(out, in) {
			t.Errorf("%s: tag was rewritten:\n%s", name, out)
		}
	}
}

func TestPaintExtFitDashesMath(t *testing.T) {
	t.Parallel()

	near := func(got, want []float64) bool {
		if len(got) != len(want) {
			return false
		}

		for i := range got {
			if math.Abs(got[i]-want[i]) > 1e-9 {
				return false
			}
		}

		return true
	}

	cases := []struct {
		name         string
		dashes       []float64
		length       float64
		closed       bool
		mode, target string
		want         []float64 // nil means the list must come back unchanged
	}{
		{"closed stretch both", []float64{10, 10}, 110, true, "stretch", "", []float64{11, 11}},
		{"closed compress both", []float64{10, 10}, 110, true, "compress", "", []float64{110.0 / 12, 110.0 / 12}},
		{"closed stretch gaps", []float64{10, 10}, 110, true, "stretch", "gaps", []float64{10, 12}},
		{"closed compress dashes", []float64{10, 10}, 110, true, "compress", "dashes", []float64{110.0/6 - 10, 10}},
		{"open stretch gaps", []float64{6, 3}, 56, false, "stretch", "gaps", []float64{6, 4}},
		{"open compress dashes", []float64{6, 3}, 56, false, "compress", "dashes", []float64{38.0 / 7, 3}},
		{"no mode", []float64{6, 3}, 56, false, "", "", nil},
		{"too short to stretch", []float64{6, 3}, 7, true, "stretch", "", nil},
		{"zero gaps cannot stretch gaps", []float64{5, 0}, 52, true, "stretch", "gaps", nil},
	}

	for _, tc := range cases {
		got := paintExtFitDashes(tc.dashes, tc.length, tc.closed, tc.mode, tc.target)
		want := tc.want

		if want == nil {
			want = tc.dashes
		}

		if !near(got, want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, want)
		}
	}
}

// TestPaintExtDashJustify renders a dashed line with unit stroke width, where
// the canvas dash multiplier is 1, and reads which positions are dashes.
func TestPaintExtDashJustify(t *testing.T) {
	t.Parallel()

	line := func(extra string) string {
		return `<path d="M4 20 H60" fill="none" stroke="#000" stroke-width="1" stroke-dasharray="6 3"` + extra + `/>`
	}

	base := paintExtRaster(t, "dash_base", line(""))
	stretched := paintExtRaster(t, "dash_stretch_gaps", line(` stroke-dash-justify="stretch gaps"`))
	adjust := paintExtRaster(t, "dash_adjust", line(` stroke-dashadjust="stretch gaps"`))

	// Base: dashes at 4-10, 13-19, 22-28 ... and a short last dash at 58-60.
	// Stretched gaps (period 10): dashes at 4-10, 14-20 ... and 54-60.
	for _, x := range []float64{19.5, 56.5} {
		if paintExtPainted(base, x, 20) == paintExtPainted(stretched, x, 20) {
			t.Errorf("x=%g: base and stretched agree", x)
		}
	}

	if !paintExtPainted(stretched, 19.5, 20) || !paintExtPainted(stretched, 56.5, 20) || !paintExtPainted(stretched, 59.5, 20) {
		t.Error("stretched pattern should fill 14-20 and 54-60 and end on a dash")
	}

	if paintExtPainted(stretched, 12, 20) {
		t.Error("stretched gap 10-14 should be empty at x=12")
	}

	if paintExtCount(adjust) != paintExtCount(stretched) {
		t.Errorf("stroke-dashadjust painted %d, stroke-dash-justify %d: same value should paint the same",
			paintExtCount(adjust), paintExtCount(stretched))
	}

	none := paintExtRaster(t, "dash_none", line(` stroke-dash-justify="none"`))
	if paintExtCount(none) != paintExtCount(base) {
		t.Error("justify none must leave the native dashes")
	}
}

// TestPaintExtDashCorner draws a dashed rect whose corners all fall in gaps,
// and checks that stroke-dash-corner paints a dash of the given length centered
// on each corner (CSS Fill and Stroke 3), reaching along both sides.
func TestPaintExtDashCorner(t *testing.T) {
	t.Parallel()

	rect := func(extra string) string {
		return `<rect x="8" y="8" width="40" height="20" fill="none" stroke="#000" stroke-width="1" stroke-dasharray="2 10"` +
			extra + `/>`
	}

	base := paintExtRaster(t, "corner_base", rect(""))
	covered := paintExtRaster(t, "corner_6", rect(` stroke-dash-corner="6"`))
	alias := paintExtRaster(t, "corner_alias", rect(` stroke-dashcorner="6"`))
	none := paintExtRaster(t, "corner_none", rect(` stroke-dash-corner="none"`))

	if paintExtPainted(base, 48.2, 8) {
		t.Fatal("base: corner should be bare, check the test geometry")
	}

	// The corner dash is 6 long, centered: 3 along each side from the vertex.
	for _, pt := range [][2]float64{
		{48, 8}, {46, 8}, {48, 10}, // top right
		{8, 8}, {10, 8}, {8, 10}, // top left
		{48, 28}, {46, 28}, {48, 26}, // bottom right
		{8, 28}, {10, 28}, {8, 26}, // bottom left
	} {
		if !paintExtPainted(covered, pt[0], pt[1]) {
			t.Errorf("corner 6: nothing painted at %v", pt)
		}
	}

	if paintExtCount(alias) != paintExtCount(covered) {
		t.Error("stroke-dashcorner should paint like stroke-dash-corner")
	}

	if paintExtCount(none) != paintExtCount(base) {
		t.Error("stroke-dash-corner none must leave the native dashes")
	}
}

// TestPaintExtCutDashesMatchNative checks that a dash property with nothing to
// change draws the same dashes as the canvas: the cut geometry must not shift
// a shape that the property does not move.
func TestPaintExtCutDashesMatchNative(t *testing.T) {
	t.Parallel()

	// The 42 x 18 rect is 120 around, ten whole periods of a 2 on, 10 off
	// array, so stretching changes nothing but still cuts the dashes.
	rect := func(extra string) string {
		return `<rect x="8" y="8" width="42" height="18" fill="none" stroke="#000" stroke-width="2" stroke-dasharray="2 10"` +
			extra + `/>`
	}

	native := paintExtCount(paintExtRaster(t, "match_native", rect("")))
	cut := paintExtCount(paintExtRaster(t, "match_cut", rect(` stroke-dash-justify="stretch"`)))

	if math.Abs(float64(native-cut)) > 0.02*float64(native) {
		t.Errorf("cut dashes painted %d, native %d: should agree within 2%%", cut, native)
	}
}

func TestPaintExtTileRects(t *testing.T) {
	t.Parallel()

	box := canvas.Rect{X0: 10, Y0: 10, X1: 110, Y1: 70} // 100 x 60
	cases := []struct {
		name       string
		tile       paintExtTile
		cols, rows int
		x0         float64 // x of the first tile
	}{
		{"repeat", paintExtTile{size: "25px 60px"}, 4, 1, 10},
		{"no-repeat", paintExtTile{size: "25px 60px", repeat: "no-repeat"}, 1, 1, 10},
		{"repeat-x", paintExtTile{size: "30px 30px", repeat: "repeat-x"}, 4, 1, 10},
		{"repeat-y", paintExtTile{size: "30px 30px", repeat: "repeat-y"}, 1, 2, 10},
		{"round", paintExtTile{size: "30px 30px", repeat: "round"}, 3, 2, 10},
		{"space", paintExtTile{size: "30px 30px", repeat: "space"}, 3, 2, 10},
		{"positioned", paintExtTile{size: "25px 60px", repeat: "no-repeat", position: "right center"}, 1, 1, 85},
		{"percent size", paintExtTile{size: "50% 100%"}, 2, 1, 10},
		{"edge offset", paintExtTile{size: "20px 20px", repeat: "no-repeat", position: "right 10px bottom 5px"}, 1, 1, 80},
		{"position shifts the grid", paintExtTile{size: "30px 60px", position: "5px 0"}, 5, 1, -15},
	}

	for _, tc := range cases {
		rects, ok := paintExtTileRects(tc.tile, box, box)
		if !ok {
			t.Errorf("%s: layout failed", tc.name)

			continue
		}

		cols, rows := 0, 0
		minX := math.MaxFloat64

		for _, r := range rects {
			minX = math.Min(minX, r.X0)

			if r.Y0 == rects[0].Y0 {
				cols++
			}

			if r.X0 == rects[0].X0 {
				rows++
			}
		}

		if cols != tc.cols || rows != tc.rows || math.Abs(minX-tc.x0) > 1e-9 {
			t.Errorf("%s: %d cols x %d rows from x=%g, want %d x %d from x=%g",
				tc.name, cols, rows, minX, tc.cols, tc.rows, tc.x0)
		}
	}

	// space: three 30 tiles in 100 leave two gaps of 5.
	rects, _ := paintExtTileRects(paintExtTile{size: "30px 60px", repeat: "space"}, box, box)
	if len(rects) != 3 || math.Abs(rects[1].X0-45) > 1e-9 || math.Abs(rects[2].X0-80) > 1e-9 {
		t.Errorf("space layout = %+v", rects)
	}

	// round: 100/30 rounds to 3 tiles of 33.33.
	rects, _ = paintExtTileRects(paintExtTile{size: "30px 60px", repeat: "round"}, box, box)
	if math.Abs(rects[0].W()-100.0/3) > 1e-9 {
		t.Errorf("round tile width = %g, want 33.33", rects[0].W())
	}

	for _, bad := range []paintExtTile{{size: "0px 10px"}, {repeat: "bogus"}, {position: "left top bottom"}, {size: "1px 1px 1px"}} {
		if _, ok := paintExtTileRects(bad, box, box); ok {
			t.Errorf("%+v should not lay out", bad)
		}
	}

	// A layout of more than paintExtMaxTiles tiles is refused, not truncated.
	if _, ok := paintExtTileRects(paintExtTile{size: "1px 1px"}, box, box); ok {
		t.Error("6000 tiles should be refused")
	}
}

// reddish and blueish classify a painted pixel of the red-to-blue gradient.
func reddish(img image.Image, x, y float64) bool {
	c := paintExtAt(img, x, y)

	return c.A > 128 && int(c.R) > int(c.B)+60
}

func blueish(img image.Image, x, y float64) bool {
	c := paintExtAt(img, x, y)

	return c.A > 128 && int(c.B) > int(c.R)+60
}

// TestPaintExtGradientTiles paints a horizontal red-to-blue gradient in tiles.
func TestPaintExtGradientTiles(t *testing.T) {
	t.Parallel()

	rect := func(extra string) string {
		return paintExtGradDefs + `<rect x="10" y="10" width="100" height="60" fill="url(#g)"` + extra + `/>`
	}

	plain := paintExtRaster(t, "tile_plain", rect(""))
	if !reddish(plain, 12, 40) || !blueish(plain, 108, 40) || blueish(plain, 40, 40) {
		t.Fatal("untiled gradient should run red to blue once")
	}

	tiled := paintExtRaster(t, "tile_repeat", rect(` fill-size="25px 60px"`))
	// Tiles start at 10, 35, 60, 85: red right after each start, blue just before the next.
	for _, start := range []float64{10, 35, 60, 85} {
		if !reddish(tiled, start+1.5, 40) || !blueish(tiled, start+23.5, 40) {
			t.Errorf("tile at %g: not red at its start and blue at its end", start)
		}
	}

	single := paintExtRaster(t, "tile_norepeat", rect(` fill-size="40px 60px" fill-repeat="no-repeat"`))
	if !reddish(single, 11.5, 40) || !blueish(single, 48.5, 40) || paintExtPainted(single, 70, 40) {
		t.Error("no-repeat: one 40 wide tile at the left, empty after it")
	}

	centered := paintExtRaster(t, "tile_center", rect(` fill-size="40px 60px" fill-repeat="no-repeat" fill-position="center"`))
	if paintExtPainted(centered, 20, 40) || !reddish(centered, 41.5, 40) || !blueish(centered, 78.5, 40) ||
		paintExtPainted(centered, 100, 40) {
		t.Error("position center: tile at 40-80, empty either side")
	}

	space := paintExtRaster(t, "tile_space", rect(` fill-size="30px 60px" fill-repeat="space"`))
	if !reddish(space, 11.5, 40) || paintExtPainted(space, 42, 40) || !reddish(space, 46.5, 40) || paintExtPainted(space, 77, 40) {
		t.Error("space: tiles at 10, 45, 80 with empty gaps of 5 between")
	}

	round := paintExtRaster(t, "tile_round", rect(` fill-size="30px 60px" fill-repeat="round"`))
	// 100/30 rounds to 3 tiles of 33.3: starts 10, 43.3, 76.7.
	if !reddish(round, 45, 40) || !blueish(round, 42, 40) || !reddish(round, 78, 40) || !blueish(round, 75, 40) {
		t.Error("round: three tiles of 33.3 should meet at 43.3 and 76.7")
	}

	rows := paintExtRaster(t, "tile_rows", rect(` fill-size="100px 20px"`))
	for _, y := range []float64{11.5, 31.5, 51.5} {
		if !reddish(rows, 12, y) {
			t.Errorf("100 x 20 tiles: the red start should repeat at y=%g", y)
		}
	}
}

// TestPaintExtStrokeGradientTiles tiles a stroke gradient and checks the
// stroke is cut to its outline: nothing is painted inside the rect.
func TestPaintExtStrokeGradientTiles(t *testing.T) {
	t.Parallel()

	body := `<defs><linearGradient id="v" x1="0%" y1="0%" x2="0%" y2="100%"><stop offset="0" stop-color="#ff0000"/>` +
		`<stop offset="1" stop-color="#0000ff"/></linearGradient></defs>` +
		`<rect x="20" y="20" width="80" height="40" fill="none" stroke="url(#v)" stroke-width="10" stroke-size="20px 20px"/>`
	img := paintExtRaster(t, "tile_stroke", body)

	if paintExtPainted(img, 60, 40) {
		t.Fatal("inside of the rect must stay empty")
	}

	// Left edge x 15-25. Tile rows start at 20 and 40.
	if !reddish(img, 18, 21.5) || !blueish(img, 18, 38.5) || !reddish(img, 18, 41.5) || !blueish(img, 18, 58.5) {
		t.Error("each 20 high tile should run red at the top to blue at the bottom")
	}
}

// TestPaintExtTileLeavesWhatItCannotTile pins the cases that keep the tag.
func TestPaintExtTileLeavesWhatItCannotTile(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"color fill":    `<rect x="10" y="10" width="100" height="60" fill="#ff0000" fill-size="25px 60px"/>`,
		"unknown paint": `<rect x="10" y="10" width="100" height="60" fill="url(#missing)" fill-size="25px 60px"/>`,
		"user space gradient": `<defs><linearGradient id="u" gradientUnits="userSpaceOnUse" x1="0" x2="100">` +
			`<stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient></defs>` +
			`<rect x="10" y="10" width="100" height="60" fill="url(#u)" fill-size="25px 60px"/>`,
		"origin only":      paintExtGradDefs + `<rect x="10" y="10" width="100" height="60" fill="url(#g)" fill-origin="fill-box"/>`,
		"single full tile": paintExtGradDefs + `<rect x="10" y="10" width="100" height="60" fill="url(#g)" fill-size="100px 60px"/>`,
	} {
		in := []byte(paintExtHead + body + `</svg>`)
		if out := emulatePresentationForTest(in); !bytes.Equal(out, in) {
			t.Errorf("%s: tag was rewritten:\n%s", name, out)
		}
	}
}

// TestPaintExtLeavesPlainShapes: a document with none of the properties is
// returned untouched.
func TestPaintExtLeavesPlainShapes(t *testing.T) {
	t.Parallel()

	in := []byte(paintExtHead + `<rect x="1" y="1" width="10" height="10" stroke="#000" stroke-width="2"/></svg>`)
	if out := emulatePresentationForTest(in); !bytes.Equal(out, in) {
		t.Error("a document without the properties changed")
	}
}
