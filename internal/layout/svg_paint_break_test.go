package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
	"github.com/chinmay-sawant/blinkless/internal/svg"
)

// svgBreakText is a wide first line and a short second line that start at the
// same x, so the three break modes paint three different pictures.
const svgBreakText = `<text id="t" x="4" y="24" font-size="20" font-weight="700">WIDE LINE HERE` +
	`<tspan x="4" y="56">HEE</tspan></text>`

// svgBreakRender serializes one inline svg that holds svgBreakText under the
// stylesheet and returns the XML and the decoded raster.
func svgBreakRender(t *testing.T, sheetText, inner string) (string, image.Image) {
	t.Helper()

	root := mustParse(t, `<html><body style="margin:0">`+
		`<svg width="160" height="64" viewBox="0 0 160 64" xmlns="http://www.w3.org/2000/svg">`+
		svgPaintDefs+inner+`</svg></body></html>`)
	styles := resolveStyles(root, []*css.Stylesheet{sheet(t, sheetText)}, "print", testViewport, 800)
	eng := &engine{styles: styles, scale: 1}

	var svgNode *html.Node

	root.Walk(func(node *html.Node) {
		if svgNode == nil && node.Type == html.ElementNode && node.Name == "svg" {
			svgNode = node
		}
	})

	if svgNode == nil {
		t.Fatal("svg missing")
	}

	xml := eng.serializeInlineSVG(svgNode)

	pngBytes, _, _, err := svg.Rasterize(xml, 320)
	if err != nil {
		t.Fatalf("rasterize: %v", err)
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	return string(xml), img
}

// svgBreakEnds returns the gradient position (0 red, 1 blue) just inside the
// left and right end of the ink in the pixel rows y0 to y1.
func svgBreakEnds(t *testing.T, img image.Image, y0, y1 int) (float64, float64) {
	t.Helper()

	left, right := -1, -1
	bounds := img.Bounds()

	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		for y := y0; y < y1; y++ {
			if color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA).A > 200 {
				if left < 0 {
					left = x
				}

				right = x

				break
			}
		}
	}

	if left < 0 {
		t.Fatal("a line of text left no ink")
	}

	at := func(x0, x1 int) float64 {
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

	return at(left+1, left+3), at(right-3, right-1)
}

// TestSvgPaintBreakWritesAttrsOnText: the two break longhands reach a <text>
// as attributes, and stay off a shape, which is one fragment.
func TestSvgPaintBreakWritesAttrsOnText(t *testing.T) {
	t.Parallel()

	xml, _ := svgBreakRender(t, `#t{fill-image:url(#g);fill-break:slice;stroke-break:clone}`,
		svgBreakText+`<rect id="r" x="100" y="40" width="20" height="10"/>`)

	_, rest, _ := strings.Cut(xml, "<text")
	textTag, _, _ := strings.Cut(rest, ">")

	if !strings.Contains(textTag, `fill-break="slice"`) || !strings.Contains(textTag, `stroke-break="clone"`) {
		t.Errorf("text tag lacks the break attributes: %s", textTag)
	}

	if strings.Contains(textTag, "bounding-box") {
		t.Errorf("unset break should not be written: %s", textTag)
	}

	xml, _ = svgBreakRender(t, `#r{fill-break:slice;stroke-break:clone}`, svgBreakText+`<rect id="r" x="100" y="40" width="20" height="10"/>`)
	if strings.Contains(svgPaintExtRectTag(xml), "-break") {
		t.Errorf("a shape should not carry a break attribute: %s", svgPaintExtRectTag(xml))
	}
}

// TestSvgPaintBreakFillPaints draws fill-image on a two line text through the
// stylesheet. Row 0-31 is line 1 and row 32 on is line 2 of the 160x64 svg.
func TestSvgPaintBreakFillPaints(t *testing.T) {
	t.Parallel()

	split := 64 * 320 / 160 / 2 // raster rows are 320 / 160 times the svg rows

	ends := func(mode string) [4]float64 {
		_, img := svgBreakRender(t, `#t{fill-image:url(#g);fill-break:`+mode+`}`, svgBreakText)
		l1, r1 := svgBreakEnds(t, img, 0, split)
		l2, r2 := svgBreakEnds(t, img, split, img.Bounds().Dy())

		return [4]float64{l1, r1, l2, r2}
	}

	box, slice, clone := ends("bounding-box"), ends("slice"), ends("clone")

	// bounding-box: line 2 is short, so it only reaches the early part of the one gradient.
	if box[0] > 0.2 || box[1] < 0.8 || box[2] > 0.2 || box[3] > 0.6 {
		t.Errorf("bounding-box ends = %.2f, want line 1 red to blue and line 2 red to a middle", box)
	}

	// slice: line 2 carries on where line 1 stopped, and ends on blue.
	if slice[1] > 0.95 || slice[2] < 0.5 || slice[3] < 0.85 || math.Abs(slice[1]-slice[2]) > 0.15 {
		t.Errorf("slice ends = %.2f, want line 2 to start near where line 1 ended", slice)
	}

	// clone: every line runs the whole gradient.
	if clone[0] > 0.2 || clone[1] < 0.8 || clone[2] > 0.2 || clone[3] < 0.8 {
		t.Errorf("clone ends = %.2f, want both lines red to blue", clone)
	}

	// No fill-break is the initial value, bounding-box.
	_, plain := svgBreakRender(t, `#t{fill-image:url(#g)}`, svgBreakText)
	_, boxed := svgBreakRender(t, `#t{fill-image:url(#g);fill-break:bounding-box}`, svgBreakText)

	if svgPaintPixelsOf(plain) != svgPaintPixelsOf(boxed) {
		t.Error("an unset fill-break should paint like bounding-box")
	}
}

// TestSvgPaintBreakStrokePaints draws stroke-image with stroke-break on a text
// that has no fill.
func TestSvgPaintBreakStrokePaints(t *testing.T) {
	t.Parallel()

	split := 64 * 320 / 160 / 2

	line2 := func(mode string) (float64, float64) {
		_, img := svgBreakRender(t, `#t{fill:none;stroke-image:url(#g);stroke-width:1.5;stroke-break:`+mode+`}`, svgBreakText)

		return svgBreakEnds(t, img, split, img.Bounds().Dy())
	}

	left, right := line2("clone")
	if left > 0.25 || right < 0.75 {
		t.Errorf("clone stroke on line 2 runs %.2f to %.2f, want red to blue", left, right)
	}

	left, right = line2("slice")
	if left < 0.45 || right < 0.75 {
		t.Errorf("slice stroke on line 2 runs %.2f to %.2f, want it to start in the middle", left, right)
	}

	_, right = line2("bounding-box")
	if right > 0.6 {
		t.Errorf("bounding-box stroke on line 2 ends at %.2f, want an early part of the gradient", right)
	}
}
