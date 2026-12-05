package svg

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The break tests draw a two line <text>: a wide first line and a shorter
// second line that start at the same x, painted with a red to blue gradient.
// A pixel's place along the gradient is read back from its color
// (blue / (red + blue)), so each test can say where on the gradient a line
// starts and ends.

const (
	breakDoc = `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="80" viewBox="0 0 240 80">` +
		`<defs><linearGradient id="g" x1="0%" y1="0%" x2="100%" y2="0%">` +
		`<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient></defs>`
	breakText = `<text x="8" y="30" font-size="22" font-weight="700"%s>WIDE LINE HERE` +
		`<tspan x="8" y="62">HEE</tspan></text></svg>`
	// breakSplit is the pixel row between the two lines (the raster is 2x).
	breakSplit = 72
	breakTol   = 0.09
)

// breakRaster rasterizes the document built from the attributes put on <text>
// and, when PAINT_EXT_DUMP names a directory, writes the PNG there.
func breakRaster(t *testing.T, name, attrs string) image.Image {
	t.Helper()

	doc := breakDoc + strings.Replace(breakText, "%s", attrs, 1)

	pngBytes, _, _, err := Rasterize([]byte(doc), 480)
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

// breakEdges is where one line's ink starts and ends, and the position along
// the gradient (0 red, 1 blue) just inside each end.
type breakEdges struct {
	left, right   int
	tLeft, tRight float64
}

// breakLine reads the ink of the rows y0 to y1. It returns false when the band
// holds no ink.
func breakLine(img image.Image, y0, y1 int) (breakEdges, bool) {
	bounds := img.Bounds()
	edges := breakEdges{left: -1, right: -1}

	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		for y := y0; y < y1; y++ {
			if breakInk(img, x, y) {
				if edges.left < 0 {
					edges.left = x
				}

				edges.right = x

				break
			}
		}
	}

	if edges.left < 0 {
		return edges, false
	}

	edges.tLeft = breakGradT(img, edges.left+2, edges.left+5, y0, y1)
	edges.tRight = breakGradT(img, edges.right-5, edges.right-2, y0, y1)

	return edges, true
}

func breakInk(img image.Image, x, y int) bool {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA).A > 200
}

// breakGradT averages the gradient position of the opaque pixels in a block.
func breakGradT(img image.Image, x0, x1, y0, y1 int) float64 {
	sum, count := 0.0, 0

	for x := x0; x <= x1; x++ {
		for y := y0; y < y1; y++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A > 200 && int(c.R)+int(c.B) > 0 {
				sum += float64(c.B) / float64(int(c.R)+int(c.B))
				count++
			}
		}
	}

	if count == 0 {
		return math.NaN()
	}

	return sum / float64(count)
}

// breakLines returns the two lines of a render.
func breakLines(t *testing.T, img image.Image) (breakEdges, breakEdges) {
	t.Helper()

	one, ok1 := breakLine(img, 0, breakSplit)
	two, ok2 := breakLine(img, breakSplit, img.Bounds().Dy())

	if !ok1 || !ok2 {
		t.Fatal("a line of text left no ink")
	}

	return one, two
}

func breakNear(t *testing.T, what string, got, want float64) {
	t.Helper()

	if math.IsNaN(got) || math.Abs(got-want) > breakTol {
		t.Errorf("%s: gradient position %.3f, want %.3f", what, got, want)
	}
}

// breakWant is the expected gradient position at the end of line 1 and at the
// start and end of line 2 for a break mode, worked out from the measured ink.
// Line 1 always starts at 0.
func breakWant(mode string, one, two breakEdges) (float64, float64, float64) {
	w1 := float64(one.right - one.left)
	w2 := float64(two.right - two.left)

	switch mode {
	case textBreakClone:
		return 1, 0, 1
	case textBreakSlice:
		total := w1 + w2

		return w1 / total, w1 / total, 1
	}

	// bounding-box: the union is the wide first line, which starts where the
	// second line starts.
	return 1, 0, w2 / w1
}

// TestTextBreakFillModes places a fill gradient over two lines for each mode
// and checks where each line starts and ends on the gradient.
func TestTextBreakFillModes(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"", textBreakBox, textBreakSlice, textBreakClone} {
		attrs := ` fill="url(#g)"`
		want := mode

		if mode != "" {
			attrs += ` fill-break="` + mode + `"`
		} else {
			want = textBreakBox // the initial value
		}

		img := breakRaster(t, "text_break_fill_"+want+"_"+map[bool]string{true: "default", false: "set"}[mode == ""], attrs)
		one, two := breakLines(t, img)

		if math.Abs(float64(one.left-two.left)) > 3 {
			t.Fatalf("%s: both lines should start at the same x, got %d and %d", want, one.left, two.left)
		}

		r1, l2, r2 := breakWant(want, one, two)
		breakNear(t, want+" line 1 start", one.tLeft, 0)
		breakNear(t, want+" line 1 end", one.tRight, r1)
		breakNear(t, want+" line 2 start", two.tLeft, l2)
		breakNear(t, want+" line 2 end", two.tRight, r2)
	}
}

// TestTextBreakModesDiffer: the three modes are three different pictures, so
// the property is not a no-op.
func TestTextBreakModesDiffer(t *testing.T) {
	t.Parallel()

	pics := map[string]image.Image{}

	for _, mode := range []string{textBreakBox, textBreakSlice, textBreakClone} {
		pics[mode] = breakRaster(t, "text_break_differ_"+mode, ` fill="url(#g)" fill-break="`+mode+`"`)
	}

	for _, pair := range [][2]string{{textBreakBox, textBreakSlice}, {textBreakBox, textBreakClone}, {textBreakSlice, textBreakClone}} {
		if breakSame(pics[pair[0]], pics[pair[1]]) {
			t.Errorf("%s and %s drew the same picture", pair[0], pair[1])
		}
	}
}

func breakSame(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}

	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				return false
			}
		}
	}

	return true
}

// TestTextBreakStrokeModes does the same for a stroke gradient on text with no
// fill, and checks stroke-break is read apart from fill-break.
func TestTextBreakStrokeModes(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{textBreakBox, textBreakSlice, textBreakClone} {
		// fill-break says the opposite, to show the stroke does not read it.
		other := textBreakSlice
		if mode == textBreakSlice {
			other = textBreakClone
		}

		img := breakRaster(t, "text_break_stroke_"+mode,
			` fill="none" stroke="url(#g)" stroke-width="3" stroke-break="`+mode+`" fill-break="`+other+`"`)
		one, two := breakLines(t, img)

		r1, l2, r2 := breakWant(mode, one, two)
		// The stroke is 3 wide and sits half outside the glyph, so allow for its width.
		breakNear(t, mode+" stroke line 1 start", one.tLeft, 0)
		breakNear(t, mode+" stroke line 1 end", one.tRight, r1)
		breakNear(t, mode+" stroke line 2 start", two.tLeft, l2)
		breakNear(t, mode+" stroke line 2 end", two.tRight, r2)
	}
}

// TestTextBreakFillAndStrokeIndependent paints a fill and a stroke with
// different breaks on the same text: the stroke ring of the second line runs to
// blue while its fill, sliced, stops short.
func TestTextBreakFillAndStrokeIndependent(t *testing.T) {
	t.Parallel()

	img := breakRaster(t, "text_break_both",
		` fill="url(#g)" fill-break="slice" stroke="url(#g)" stroke-break="clone" stroke-width="4"`)
	_, two := breakLines(t, img)

	// The outermost pixels of the last letter are stroke (clone: blue at the end).
	breakNear(t, "stroke at the end of line 2", two.tRight, 1)

	// Well inside the last letter's stem the fill shows through at the slice position.
	mid := breakGradT(img, two.right-12, two.right-9, breakSplit+10, breakSplit+40)
	if math.IsNaN(mid) || mid > 0.97 {
		t.Errorf("fill near the end of line 2 should be short of full blue, got %.3f", mid)
	}
}

// TestTextBreakSingleFragment: a text with one line has nothing to break, so
// every mode paints the same picture.
func TestTextBreakSingleFragment(t *testing.T) {
	t.Parallel()

	one := func(mode string) image.Image {
		doc := breakDoc + `<text x="8" y="30" font-size="22" font-weight="700" fill="url(#g)" fill-break="` + mode + `">WIDE LINE HERE</text></svg>`

		pngBytes, _, _, err := Rasterize([]byte(doc), 480)
		if err != nil {
			t.Fatal(err)
		}

		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatal(err)
		}

		return img
	}

	box := one(textBreakBox)
	if !breakSame(box, one(textBreakSlice)) || !breakSame(box, one(textBreakClone)) {
		t.Error("a single line drew different pictures for different breaks")
	}

	edges, ok := breakLine(box, 0, 80)
	if !ok {
		t.Fatal("single line left no ink")
	}

	breakNear(t, "single line start", edges.tLeft, 0)
	breakNear(t, "single line end", edges.tRight, 1)
}

// TestTextBreakKeepsFlatColors: a tspan with its own color stays that color
// while the rest of the text takes the gradient, and a text with a plain color
// paints as before whatever the break says.
func TestTextBreakKeepsFlatColors(t *testing.T) {
	t.Parallel()

	doc := breakDoc + `<text x="8" y="30" font-size="22" font-weight="700" fill="url(#g)" fill-break="slice">GRAD` +
		`<tspan x="8" y="62" fill="#00aa00">GREEN</tspan></text></svg>`

	pngBytes, _, _, err := Rasterize([]byte(doc), 480)
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}

	green := 0

	for y := breakSplit; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA); c.A > 200 && c.G > 140 && c.R < 40 && c.B < 40 {
				green++
			}
		}
	}

	if green < 200 {
		t.Errorf("the green tspan painted only %d green pixels", green)
	}

	plain := func(extra string) []byte {
		doc := breakDoc + `<text x="8" y="30" font-size="22" fill="#cc0000"` + extra + `>one<tspan x="8" y="62">two</tspan></text></svg>`

		out, _, _, err := Rasterize([]byte(doc), 480)
		if err != nil {
			t.Fatal(err)
		}

		return out
	}

	if !bytes.Equal(plain(""), plain(` fill-break="clone" stroke-break="slice"`)) {
		t.Error("a break changed a text painted with a plain color")
	}
}

// TestTextBreakLeavesShapes: a shape is one fragment, so a break attribute on
// it changes nothing.
func TestTextBreakLeavesShapes(t *testing.T) {
	t.Parallel()

	rect := func(extra string) image.Image {
		return paintExtRaster(t, "text_break_rect", paintExtGradDefs+
			`<rect x="10" y="10" width="100" height="50" fill="url(#g)" stroke="url(#g)" stroke-width="6"`+extra+`/>`)
	}

	if !breakSame(rect(""), rect(` fill-break="slice" stroke-break="clone"`)) {
		t.Error("a break changed a rect")
	}
}

// TestTextBreakReadsStyleAndMissingGradient reads the break from a style
// attribute, and a url paint with no gradient behind it does not panic.
func TestTextBreakReadsStyleAndMissingGradient(t *testing.T) {
	t.Parallel()

	styled := breakRaster(t, "text_break_style", ` fill="url(#g)" style="fill-break:clone"`)
	attr := breakRaster(t, "text_break_attr", ` fill="url(#g)" fill-break="clone"`)

	if !breakSame(styled, attr) {
		t.Error("fill-break in a style attribute should act like the attribute")
	}

	if _, _, _, err := Rasterize([]byte(breakDoc+`<text x="8" y="30" font-size="22" fill="url(#nope)" fill-break="slice">a`+
		`<tspan x="8" y="60">b</tspan></text></svg>`), 480); err != nil {
		t.Errorf("missing gradient: %v", err)
	}
}
