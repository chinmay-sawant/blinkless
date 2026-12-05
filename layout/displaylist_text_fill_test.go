package layout_test

import (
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
