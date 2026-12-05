package layout

import (
	"math"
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
