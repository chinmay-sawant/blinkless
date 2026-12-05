package layout_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// TestTextFillImageReachesTheDisplayList pins the public read of a gradient
// text paint: a wrapped paragraph with fill-image carries one image per run,
// and the zero op answers without a panic.
func TestTextFillImageReachesTheDisplayList(t *testing.T) {
	t.Parallel()

	var zero layout.DisplayOp
	if _, ok := zero.TextFillImage(); ok {
		t.Error("zero op reports a text fill image")
	}

	if _, ok := zero.TextStrokeFillImage(); ok {
		t.Error("zero op reports a text stroke image")
	}

	display := displayOf(t, `<html><body style="margin:0"><p style="margin:0;width:140px;`+
		`fill-image:linear-gradient(90deg,#ef4444,#2563eb);fill-break:slice">`+
		`alpha beta gamma delta epsilon zeta eta theta</p></body></html>`)

	runs := 0

	for idx := range display.Ops {
		op := &display.Ops[idx]
		if op.Kind != layout.DisplayOpText || op.Text == "" {
			continue
		}

		runs++

		img, ok := op.TextFillImage()
		if !ok {
			t.Fatalf("run %q has no fill image", op.Text)
		}

		data, w, h := img.ImageBytes()
		if len(data) == 0 || w <= 0 || h <= 0 || img.Kind != layout.DisplayOpImage {
			t.Errorf("run %q image: %d bytes %dx%d kind %v", op.Text, len(data), w, h, img.Kind)
		}
	}

	if runs < 3 {
		t.Fatalf("saw %d text runs, want a wrapped paragraph", runs)
	}
}

// TestTextFillShadowSharesOneRectangle pins the public read of a shadowed
// gradient paragraph: every glyph run answers the same union rectangle (the
// shadow copies between them do not split the group), and a shadow copy,
// which is drawn in the plain shadow color, answers none.
func TestTextFillShadowSharesOneRectangle(t *testing.T) {
	t.Parallel()

	display := displayOf(t, `<html><body style="margin:0"><p style="margin:0;width:140px;`+
		`text-shadow:2px 2px 0 #444;fill-image:linear-gradient(90deg,#ef4444,#2563eb)">`+
		`alpha beta gamma delta epsilon zeta eta theta</p></body></html>`)

	var rects [][4]float64

	shadows := 0

	for idx := range display.Ops {
		op := &display.Ops[idx]
		if op.Kind != layout.DisplayOpText || op.Text == "" {
			continue
		}

		img, ok := op.TextFillImage()
		if !ok {
			shadows++

			continue
		}

		rects = append(rects, [4]float64{img.X, img.Y, img.W, img.H})
	}

	if len(rects) < 3 || shadows != len(rects) {
		t.Fatalf("%d gradient runs and %d shadow copies, want a wrapped paragraph with one shadow per run", len(rects), shadows)
	}

	for idx := 1; idx < len(rects); idx++ {
		if rects[idx] != rects[0] {
			t.Errorf("run %d rectangle %v, want the one shared %v", idx, rects[idx], rects[0])
		}
	}
}

// TestTextFillURLImageReachesTheDisplayList pins a url() fill-image: the
// resolver's encoded bytes come back untouched through TextFillImage.
func TestTextFillURLImageReachesTheDisplayList(t *testing.T) {
	t.Parallel()

	var pic bytes.Buffer

	img := image.NewNRGBA(image.Rect(0, 0, 6, 3))
	for x := range 6 {
		for y := range 3 {
			img.SetNRGBA(x, y, color.NRGBA{R: 40, G: 90, B: 200, A: 255})
		}
	}

	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}

	styled := styledOf(t, `<html><body style="margin:0"><p style="margin:0;width:140px;`+
		`fill-image:url(wash.png)">alpha beta gamma delta epsilon</p></body></html>`)

	display, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{
		Images: func(src string) ([]byte, error) {
			if src != "wash.png" {
				return nil, errors.New("unexpected image " + src)
			}

			return pic.Bytes(), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	runs := 0

	for idx := range display.Ops {
		op := &display.Ops[idx]
		if op.Kind != layout.DisplayOpText || op.Text == "" {
			continue
		}

		runs++

		fill, ok := op.TextFillImage()
		if !ok {
			t.Fatalf("run %q has no url() fill image", op.Text)
		}

		data, w, h := fill.ImageBytes()
		if !bytes.Equal(data, pic.Bytes()) || w != 6 || h != 3 {
			t.Errorf("run %q image is %d bytes %dx%d, want the resolver's PNG 6x3", op.Text, len(data), w, h)
		}
	}

	if runs < 2 {
		t.Fatalf("saw %d runs, want a wrapped paragraph", runs)
	}
}

// TestTextPaintAlphaReachesTheDisplayList pins the public read of a color
// alpha on text: fill-color alpha is the op's Opacity, the outline alpha is
// TextStrokeAlpha, a space-separated color parses, and the zero op answers 1.
func TestTextPaintAlphaReachesTheDisplayList(t *testing.T) {
	t.Parallel()

	var zero layout.DisplayOp
	if got := zero.TextStrokeAlpha(); got != 1 {
		t.Errorf("zero op stroke alpha %v, want 1", got)
	}

	display := displayOf(t, `<html><body style="margin:0"><p style="margin:0;`+
		`-webkit-text-stroke-width:1px;fill-color:rgb(0 255 0 / 50%);stroke-color:hsl(240 100% 50% / 25%)">hi</p></body></html>`)

	found := false

	for idx := range display.Ops {
		op := &display.Ops[idx]
		if op.Kind != layout.DisplayOpText || op.Text != "hi" {
			continue
		}

		found = true

		if op.R != 0 || op.G != 1 || op.B != 0 {
			t.Errorf("fill color %v %v %v, want green", op.R, op.G, op.B)
		}

		if got := op.Opacity(); got < 0.49 || got > 0.51 {
			t.Errorf("fill opacity %v, want 0.5", got)
		}

		if got := op.TextStrokeAlpha(); got < 0.24 || got > 0.26 {
			t.Errorf("outline alpha %v, want 0.25", got)
		}

		if _, color, ok := op.TextStroke(); !ok || color != [3]float64{0, 0, 1} {
			t.Errorf("outline color %v ok=%v, want blue", color, ok)
		}
	}

	if !found {
		t.Fatal("run not found")
	}
}
