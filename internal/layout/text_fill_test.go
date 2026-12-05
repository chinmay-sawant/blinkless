package layout

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"strings"
	"testing"
)

// fill-image, fill-color and fill-break on HTML text. A wrapped paragraph
// puts several text runs on several lines; the tests read the rectangle each
// run's gradient covers through TextFillImage, in canvas points.

// textFillParagraph lays out a narrow paragraph whose text wraps to several
// lines and returns its text ops.
func textFillParagraph(t *testing.T, style string) []Op {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;width:140px;color:#000;`+
		`font-size:16px;line-height:20px;`+style+`">alpha beta gamma delta epsilon zeta eta theta</p></body></html>`)

	var ops []Op

	for _, op := range opsOfKind(res, OpText) {
		if op.Text != "" {
			ops = append(ops, op)
		}
	}

	if len(ops) < 3 {
		t.Fatalf("paragraph wrapped to %d runs, want at least 3", len(ops))
	}

	return ops
}

type fillRect struct{ x, y, w, h float64 }

func fillRects(t *testing.T, ops []Op) []fillRect {
	t.Helper()

	out := make([]fillRect, 0, len(ops))

	for _, op := range ops {
		img, ok := op.TextFillImage()
		if !ok {
			t.Fatalf("run %q has no text fill image", op.Text)
		}

		if data, _, _ := img.ImageBytes(); len(data) == 0 {
			t.Fatalf("run %q: empty gradient image", op.Text)
		}

		out = append(out, fillRect{img.X, img.Y, img.W, img.H})
	}

	return out
}

const textFillGradient = "fill-image:linear-gradient(90deg,#ef4444,#2563eb);"

func TestTextFillBoundingBoxSharesUnionBox(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, textFillGradient+"fill-break:bounding-box")
	rects := fillRects(t, ops)

	left, right := math.Inf(1), math.Inf(-1)
	for _, op := range ops {
		left = math.Min(left, op.X)
		right = math.Max(right, op.X+op.W)
	}

	for idx, rect := range rects {
		if !near(rect.x, left) || !near(rect.w, right-left) {
			t.Errorf("run %d rect x=%.2f w=%.2f, want union x=%.2f w=%.2f", idx, rect.x, rect.w, left, right-left)
		}

		if !near(rect.y, rects[0].y) || !near(rect.h, rects[0].h) {
			t.Errorf("run %d rect y/h differ from run 0: %v vs %v", idx, rect, rects[0])
		}
	}

	if rects[0].h < 2*ops[0].Size {
		t.Errorf("union height %.2f does not span several lines of size %.2f", rects[0].h, ops[0].Size)
	}
}

func TestTextFillInitialBreakIsBoundingBox(t *testing.T) {
	t.Parallel()

	initial := fillRects(t, textFillParagraph(t, textFillGradient))
	boxed := fillRects(t, textFillParagraph(t, textFillGradient+"fill-break:bounding-box"))

	for idx := range initial {
		if initial[idx] != boxed[idx] {
			t.Errorf("run %d: default %v, bounding-box %v", idx, initial[idx], boxed[idx])
		}
	}
}

func TestTextFillCloneGivesEachLineItsOwnBox(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, textFillGradient+"fill-break:clone")
	rects := fillRects(t, ops)

	for idx, op := range ops {
		if !near(rects[idx].x, op.X) || !near(rects[idx].w, op.W) {
			t.Errorf("run %d (%q) rect x=%.2f w=%.2f, want its own x=%.2f w=%.2f",
				idx, op.Text, rects[idx].x, rects[idx].w, op.X, op.W)
		}

		if idx > 0 && near(rects[idx].y, rects[idx-1].y) {
			t.Errorf("run %d shares the line of run %d", idx, idx-1)
		}
	}
}

func TestTextFillSliceLaysLinesEndToEnd(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, textFillGradient+"fill-break:slice")
	rects := fillRects(t, ops)

	total, offset := 0.0, 0.0
	for _, op := range ops {
		total += op.W
	}

	for idx, op := range ops {
		if !near(rects[idx].w, total) {
			t.Errorf("run %d strip width %.2f, want summed width %.2f", idx, rects[idx].w, total)
		}

		// The strip starts offset to the left of the fragment, so the slice
		// of this line sits under its own glyphs.
		if !near(rects[idx].x, op.X-offset) {
			t.Errorf("run %d strip x=%.2f, want fragment x %.2f minus earlier widths %.2f", idx, rects[idx].x, op.X, offset)
		}

		offset += op.W
	}
}

func TestTextFillRadialGradientRenders(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, "fill-image:radial-gradient(circle,#fde047,#be123c)")
	if _, ok := ops[0].TextFillImage(); !ok {
		t.Fatal("radial gradient did not produce a text fill image")
	}
}

func TestTextFillOnlyForGradientsAndRuns(t *testing.T) {
	t.Parallel()

	// A flat paint, an unparsable gradient, and no declaration leave no image.
	for _, style := range []string{
		"fill-image:#2563eb", "fill-image:linear-gradient(", "fill-color:#2563eb", "",
	} {
		for _, op := range textFillParagraph(t, style) {
			if _, ok := op.TextFillImage(); ok {
				t.Errorf("%q: run %q has a fill image, want none", style, op.Text)
			}
		}
	}
}

func TestTextFillColorPrecedence(t *testing.T) {
	t.Parallel()

	blue := [3]float64{0, 0, 1}

	run := func(style string) [3]float64 {
		op := textFillParagraph(t, style)[0]

		return [3]float64{op.R, op.G, op.B}
	}

	// color is #000 in the paragraph style; fill-color on the same element
	// loses to that ordinary rule.
	if got := run("fill-color:#0000ff"); got != ([3]float64{}) {
		t.Errorf("fill-color beside an own color = %v, want the color rule to win", got)
	}

	res := layoutHTML(t, `<html><body style="margin:0"><div style="fill-color:#0000ff"><p style="margin:0">hi</p></div>`+
		`<div style="fill-color:#0000ff"><p style="margin:0;color:#ff0000">own</p></div></body></html>`)

	for _, op := range opsOfKind(res, OpText) {
		got := [3]float64{op.R, op.G, op.B}

		switch op.Text {
		case "hi":
			if got != blue {
				t.Errorf("inherited fill-color run = %v, want blue", got)
			}
		case "own":
			if got != ([3]float64{1, 0, 0}) {
				t.Errorf("run with its own color = %v, want red", got)
			}
		}
	}
}

func TestTextFillGradientKeepsColorAsFallback(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, textFillGradient)
	if got := [3]float64{ops[0].R, ops[0].G, ops[0].B}; got != ([3]float64{}) {
		t.Errorf("run color under a gradient = %v, want the ordinary black", got)
	}
}

func TestTextStrokeColorAndImage(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, "-webkit-text-stroke-width:1px;stroke-color:#00ff00")
	if _, color, ok := ops[0].TextStroke(); !ok || color != ([3]float64{0, 1, 0}) {
		t.Errorf("stroke-color outline = %v ok=%v, want green", color, ok)
	}

	// An ordinary -webkit-text-stroke-color wins over stroke-color.
	ops = textFillParagraph(t, "-webkit-text-stroke:1px #ff0000;stroke-color:#00ff00")
	if _, color, _ := ops[0].TextStroke(); color != ([3]float64{1, 0, 0}) {
		t.Errorf("outline with an own stroke color = %v, want red", color)
	}

	ops = textFillParagraph(t, "-webkit-text-stroke-width:1px;stroke-image:linear-gradient(90deg,#fff,#000);stroke-break:clone")
	img, ok := ops[0].TextStrokeFillImage()

	if !ok || !near(img.W, ops[0].W) {
		t.Errorf("clone stroke image ok=%v w=%.2f, want the run width %.2f", ok, img.W, ops[0].W)
	}

	// No stroke width: no outline, so no stroke image.
	ops = textFillParagraph(t, "stroke-image:linear-gradient(90deg,#fff,#000)")
	if _, ok := ops[0].TextStrokeFillImage(); ok {
		t.Error("stroke image without a stroke width")
	}
}

func TestTextFillSurvivesTranslation(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, textFillGradient)
	before, _ := ops[1].TextFillImage()

	moved := ops[1]
	moved.X += 40
	moved.Y += 25

	after, _ := moved.TextFillImage()
	if !near(after.X-before.X, 40) || !near(after.Y-before.Y, 25) {
		t.Errorf("gradient moved by (%.2f, %.2f), want the op's (40, 25)", after.X-before.X, after.Y-before.Y)
	}
}

// runColor is the R, G, B of a text op.
func runColor(op Op) [3]float64 { return [3]float64{op.R, op.G, op.B} }

// textFillParagraphImages is textFillParagraph with an image resolver. asked
// collects every src the engine asked the resolver for.
func textFillParagraphImages(t *testing.T, style string, images map[string][]byte, asked *[]string) []Op {
	t.Helper()

	res, err := Layout(mustParse(t, `<html><body style="margin:0"><p style="margin:0;width:140px;color:#000;`+
		`font-size:16px;line-height:20px;`+style+`">alpha beta gamma delta epsilon zeta eta theta</p></body></html>`), Options{
		Width: testViewport, Height: 800, Background: true,
		Images: func(src string) ([]byte, error) {
			if asked != nil {
				*asked = append(*asked, src)
			}

			if data, ok := images[src]; ok {
				return data, nil
			}

			return nil, errTestNoImage
		},
	})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	var ops []Op

	for _, op := range opsOfKind(res, OpText) {
		if op.Text != "" {
			ops = append(ops, op)
		}
	}

	if len(ops) < 3 {
		t.Fatalf("paragraph wrapped to %d runs, want at least 3", len(ops))
	}

	return ops
}

var errTestNoImage = errors.New("no such image")

func TestTextFillColorValueActsLikeFillColor(t *testing.T) {
	t.Parallel()

	// fill-image with a color, a named color or currentcolor recolors the run
	// like fill-color; none and an invalid value leave the run alone.
	for style, want := range map[string][3]float64{
		"fill-image:#0000ff":        {0, 0, 1},
		"fill-image:red":            {1, 0, 0},
		"fill-image:rgb(0, 255, 0)": {0, 1, 0},
		"fill-image:none":           {},
		"fill-image:bogus":          {},
	} {
		// The paragraph has color:#000, an ordinary rule on the same element,
		// so it must win; the precedence is tested below without it.
		for _, op := range textFillParagraph(t, style) {
			if got := runColor(op); got != ([3]float64{}) {
				t.Errorf("%q beside an own color: run %q is %v, want black", style, op.Text, got)
			}
		}

		res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;`+style+`">hi</p></body></html>`)

		for _, op := range opsOfKind(res, OpText) {
			if got := runColor(op); op.Text == "hi" && got != want {
				t.Errorf("%q: run color %v, want %v", style, got, want)
			}

			if _, ok := op.TextFillImage(); ok {
				t.Errorf("%q: a flat paint produced an image", style)
			}
		}
	}
}

func TestTextFillColorValuePrecedence(t *testing.T) {
	t.Parallel()

	blue, red := [3]float64{0, 0, 1}, [3]float64{1, 0, 0}

	res := layoutHTML(t, `<html><body style="margin:0">`+
		// nearer fill-image color beats an ancestor color
		`<div style="color:#00ff00"><p style="margin:0;fill-image:#0000ff">near</p></div>`+
		// an own color beats an ancestor fill-image
		`<div style="fill-image:#0000ff"><p style="margin:0;color:#ff0000">own</p></div>`+
		// inherited fill-image
		`<div style="fill-image:#0000ff"><p style="margin:0">inherited</p></div>`+
		// fill-image over fill-color on one element
		`<p style="margin:0;fill-color:#ff0000;fill-image:#0000ff">both</p>`+
		`</body></html>`)

	want := map[string][3]float64{"near": blue, "own": red, "inherited": blue, "both": blue}

	seen := 0

	for _, op := range opsOfKind(res, OpText) {
		if w, ok := want[op.Text]; ok {
			seen++

			if got := runColor(op); got != w {
				t.Errorf("run %q is %v, want %v", op.Text, got, w)
			}
		}
	}

	if seen != len(want) {
		t.Errorf("saw %d of %d runs", seen, len(want))
	}
}

func TestTextStrokeImageColor(t *testing.T) {
	t.Parallel()

	ops := textFillParagraph(t, "-webkit-text-stroke-width:1px;stroke-image:#00ff00;stroke-color:#ff0000")
	if _, color, ok := ops[0].TextStroke(); !ok || color != ([3]float64{0, 1, 0}) {
		t.Errorf("stroke-image color outline = %v ok=%v, want green over stroke-color", color, ok)
	}

	if _, ok := ops[0].TextStrokeFillImage(); ok {
		t.Error("a color stroke-image produced an image")
	}

	ops = textFillParagraph(t, "-webkit-text-stroke:1px #ff0000;stroke-image:#00ff00")
	if _, color, _ := ops[0].TextStroke(); color != ([3]float64{1, 0, 0}) {
		t.Errorf("outline with an own stroke color = %v, want red", color)
	}
}

func TestTextFillURLImageFillsTheGroup(t *testing.T) {
	t.Parallel()

	data := tinyPNG(4, 2)
	images := map[string][]byte{"tile.png": data}

	ops := textFillParagraphImages(t, "fill-image:url(tile.png);fill-break:bounding-box", images, nil)

	left, right := math.Inf(1), math.Inf(-1)
	for _, op := range ops {
		left = math.Min(left, op.X)
		right = math.Max(right, op.X+op.W)
	}

	for idx, op := range ops {
		img, ok := op.TextFillImage()
		if !ok {
			t.Fatalf("run %d (%q) has no url() image", idx, op.Text)
		}

		got, w, h := img.ImageBytes()
		if !bytes.Equal(got, data) || w != 4 || h != 2 {
			t.Errorf("run %d image %d bytes %dx%d, want the source PNG 4x2", idx, len(got), w, h)
		}

		// A 4x2 image is stretched to the whole union box.
		if !near(img.X, left) || !near(img.W, right-left) || img.H < 2*op.Size {
			t.Errorf("run %d rect x=%.2f w=%.2f h=%.2f, want union x=%.2f w=%.2f over several lines",
				idx, img.X, img.W, img.H, left, right-left)
		}
	}
}

func TestTextFillURLImageBreaks(t *testing.T) {
	t.Parallel()

	images := map[string][]byte{"tile.png": tinyPNG(3, 3)}

	clone := textFillParagraphImages(t, "fill-image:url(tile.png);fill-break:clone", images, nil)
	for idx, op := range clone {
		img, ok := op.TextFillImage()
		if !ok || !near(img.X, op.X) || !near(img.W, op.W) {
			t.Errorf("clone run %d (%q) rect x=%.2f w=%.2f ok=%v, want its own x=%.2f w=%.2f",
				idx, op.Text, img.X, img.W, ok, op.X, op.W)
		}
	}

	slice := textFillParagraphImages(t, "fill-image:url(tile.png);fill-break:slice", images, nil)

	total := 0.0
	for _, op := range slice {
		total += op.W
	}

	offset := 0.0

	for idx, op := range slice {
		img, ok := op.TextFillImage()
		if !ok || !near(img.W, total) || !near(img.X, op.X-offset) {
			t.Errorf("slice run %d strip x=%.2f w=%.2f ok=%v, want x=%.2f w=%.2f", idx, img.X, img.W, ok, op.X-offset, total)
		}

		offset += op.W
	}
}

func TestTextFillURLImageJPEG(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	pic := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			pic.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}

	if err := jpeg.Encode(&buf, pic, nil); err != nil {
		t.Fatal(err)
	}

	ops := textFillParagraphImages(t, "fill-image:url('photo.jpg')", map[string][]byte{"photo.jpg": buf.Bytes()}, nil)

	img, ok := ops[0].TextFillImage()
	if !ok || !img.IsJPEG {
		t.Errorf("jpeg url() image ok=%v IsJPEG=%v, want a JPEG image op", ok, img.IsJPEG)
	}
}

func TestTextFillURLImageSVG(t *testing.T) {
	t.Parallel()

	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"><rect width="10" height="10" fill="#f00"/>` +
		`<rect x="10" width="10" height="10" fill="#00f"/></svg>`)

	ops := textFillParagraphImages(t, "fill-image:url(art.svg)", map[string][]byte{"art.svg": svg}, nil)

	img, ok := ops[0].TextFillImage()
	if !ok {
		t.Fatal("an SVG url() produced no text fill image")
	}

	data, _, _ := img.ImageBytes()
	if !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Error("an SVG url() fill is not rasterized to a PNG")
	}
}

func TestTextFillURLImageFallsBack(t *testing.T) {
	t.Parallel()

	var asked []string

	// A url() that does not load paints its fallback color, or the run color.
	ops := textFillParagraphImages(t, "color:#000;fill-image:url(missing.png) #0000ff", nil, &asked)
	if _, ok := ops[0].TextFillImage(); ok {
		t.Error("a missing image produced a fill image")
	}

	if len(asked) == 0 || asked[0] != "missing.png" {
		t.Errorf("resolver asked for %v, want missing.png", asked)
	}

	// An own color beats the fallback; check it without one.
	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;fill-image:url(missing.png) #0000ff">hi</p>`+
		`<p style="margin:0;fill-image:url(missing.png)">bye</p></body></html>`)

	for _, op := range opsOfKind(res, OpText) {
		switch op.Text {
		case "hi":
			if got := runColor(op); got != ([3]float64{0, 0, 1}) {
				t.Errorf("fallback color run = %v, want blue", got)
			}
		case "bye":
			if got := runColor(op); got != ([3]float64{}) {
				t.Errorf("failed image without fallback = %v, want the run color", got)
			}
		}
	}
}

func TestTextFillURLImageSkipsPaintServerReferences(t *testing.T) {
	t.Parallel()

	var asked []string

	// url(#id) names an SVG paint server, not a file; it never reaches the
	// resolver and leaves the run alone.
	ops := textFillParagraphImages(t, "fill-image:url(#grad)", map[string][]byte{"#grad": tinyPNG(2, 2)}, &asked)
	if _, ok := ops[0].TextFillImage(); ok || len(asked) != 0 {
		t.Errorf("url(#grad): image=%v, resolver asked %v; want neither", ok, asked)
	}
}

func TestTextFillURLImageNeedsAResolver(t *testing.T) {
	t.Parallel()

	// Without Options.Images the engine loads nothing, as for backgrounds.
	for _, op := range textFillParagraph(t, "fill-image:url(https://example.com/a.png)") {
		if _, ok := op.TextFillImage(); ok {
			t.Errorf("run %q has an image though no resolver is set", op.Text)
		}
	}
}

func TestTextStrokeURLImage(t *testing.T) {
	t.Parallel()

	images := map[string][]byte{"tile.png": tinyPNG(2, 2)}

	ops := textFillParagraphImages(t, "-webkit-text-stroke-width:1px;stroke-image:url(tile.png);stroke-break:clone", images, nil)

	img, ok := ops[0].TextStrokeFillImage()
	if !ok || !near(img.W, ops[0].W) {
		t.Errorf("clone stroke url image ok=%v w=%.2f, want the run width %.2f", ok, img.W, ops[0].W)
	}

	// No stroke width: no outline, and the image is never fetched.
	var asked []string

	textFillParagraphImages(t, "stroke-image:url(tile.png)", images, &asked)

	if len(asked) != 0 {
		t.Errorf("stroke-image without a stroke width fetched %v", asked)
	}
}

// textShadowParagraph lays out a wrapped paragraph with a text-shadow and
// returns the text runs that carry the glyphs and the shadow copies apart.
func textShadowParagraph(t *testing.T, style string) (runs, shadows []Op) {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;width:140px;color:#000;`+
		`font-size:16px;line-height:20px;text-shadow:3px 4px 0 #888888;`+style+
		`">alpha beta gamma delta epsilon zeta eta theta</p></body></html>`)

	for _, op := range opsOfKind(res, OpText) {
		switch {
		case op.Text == "":
		case op.isTextShadow():
			shadows = append(shadows, op)
		default:
			runs = append(runs, op)
		}
	}

	if len(runs) < 3 || len(shadows) != len(runs) {
		t.Fatalf("%d runs and %d shadows, want at least 3 runs with one shadow each", len(runs), len(shadows))
	}

	return runs, shadows
}

func TestTextFillShadowDoesNotSplitTheGroup(t *testing.T) {
	t.Parallel()

	runs, shadows := textShadowParagraph(t, textFillGradient+"fill-break:bounding-box")

	left, right := math.Inf(1), math.Inf(-1)
	for _, op := range runs {
		left = math.Min(left, op.X)
		right = math.Max(right, op.X+op.W)
	}

	rects := fillRects(t, runs)
	for idx, rect := range rects {
		if !near(rect.x, left) || !near(rect.w, right-left) {
			t.Errorf("run %d rect x=%.2f w=%.2f, want one union x=%.2f w=%.2f", idx, rect.x, rect.w, left, right-left)
		}

		if !near(rect.y, rects[0].y) || !near(rect.h, rects[0].h) {
			t.Errorf("run %d rect %v differs from run 0 %v", idx, rect, rects[0])
		}
	}

	if rects[0].h < 2*runs[0].Size {
		t.Errorf("union height %.2f does not span the lines", rects[0].h)
	}

	// The shadows stay the plain shadow color and carry no gradient.
	for idx, shadow := range shadows {
		if _, ok := shadow.TextFillImage(); ok {
			t.Errorf("shadow %d carries a gradient", idx)
		}

		if got := runColor(shadow); !near(got[0], 0x88/255.0) || got[0] != got[1] || got[1] != got[2] {
			t.Errorf("shadow %d color %v, want #888888", idx, got)
		}

		if !near(shadow.X-runs[idx].X, 2.25) || !near(shadow.Y-runs[idx].Y, 3) {
			t.Errorf("shadow %d offset (%.2f, %.2f), want (2.25, 3)", idx, shadow.X-runs[idx].X, shadow.Y-runs[idx].Y)
		}
	}
}

func TestTextFillShadowKeepsSliceAndClone(t *testing.T) {
	t.Parallel()

	runs, _ := textShadowParagraph(t, textFillGradient+"fill-break:slice")

	total := 0.0
	for _, op := range runs {
		total += op.W
	}

	for idx, rect := range fillRects(t, runs) {
		if !near(rect.w, total) {
			t.Errorf("slice run %d strip %.2f wide, want the summed run widths %.2f", idx, rect.w, total)
		}
	}

	runs, _ = textShadowParagraph(t, textFillGradient+"fill-break:clone;text-shadow:2px 2px 4px #000")

	for idx, rect := range fillRects(t, runs) {
		if !near(rect.x, runs[idx].X) || !near(rect.w, runs[idx].W) {
			t.Errorf("clone run %d rect %v, want its own run box", idx, rect)
		}
	}
}

func TestTextFillShadowOfAnotherElementEndsTheGroup(t *testing.T) {
	t.Parallel()

	// A shadowed run with a different paint between two gradient runs still
	// ends the group: the shadows are skipped, not the neighbours.
	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;width:400px;color:#000;`+
		`fill-image:linear-gradient(90deg,#f00,#00f)">one <span style="fill-image:linear-gradient(90deg,#0f0,#000);`+
		`text-shadow:1px 1px 0 #888">two</span> three</p></body></html>`)

	rects := map[string]fillRect{}

	for _, op := range opsOfKind(res, OpText) {
		if img, ok := op.TextFillImage(); ok {
			rects[strings.TrimSpace(op.Text)] = fillRect{img.X, img.Y, img.W, img.H}
		}
	}

	if len(rects) != 3 {
		t.Fatalf("got %d gradient runs (%v), want 3", len(rects), rects)
	}

	if rects["two"] == rects["one"] || rects["one"] == rects["three"] {
		t.Errorf("runs of different paints share a rectangle: %v", rects)
	}
}
