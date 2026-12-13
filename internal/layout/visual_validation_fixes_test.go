package layout

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func TestBackdropFilterGroupMarkFollowsFlexCenterShift(t *testing.T) {
	t.Parallel()

	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="width:120px;height:64px;display:flex;align-items:center;justify-content:center;">` +
		`<div style="width:60px;height:24px;background:rgba(255,255,255,0.35);backdrop-filter:blur(6px);"></div>` +
		`</div></body></html>`

	res := layoutHTML(t, src)

	var markY, fillY float64
	var gotMark, gotFill bool

	for i := range res.Ops {
		op := &res.Ops[i]
		if op.Group() == nil || op.Group().BackdropFilter == "" {
			continue
		}

		if op.IsGroupBegin() {
			markY = op.Y
			gotMark = true
		}

		if op.Kind == OpFillRect {
			fillY = op.Y
			gotFill = true
		}
	}

	if !gotMark || !gotFill {
		t.Fatalf("missing backdrop group ops: gotMark=%v gotFill=%v", gotMark, gotFill)
	}

	// Centered 24px box inside 64px flex container sits at 20px = 15pt.
	if math.Abs(markY-fillY) > 1e-3 {
		t.Fatalf("backdrop group begin mark Y = %g, fill Y = %g (want equal)", markY, fillY)
	}

	if markY < 10 {
		t.Fatalf("backdrop group begin mark Y = %g, expected flex-centered (~15pt)", markY)
	}
}

func TestClipOpToPaintAreaCropsImagePixels(t *testing.T) {
	t.Parallel()

	src := image.NewNRGBA(image.Rect(0, 0, 100, 20))
	yellow := color.NRGBA{R: 0xf2, G: 0xb7, B: 0x05, A: 0xff}

	for y := range 20 {
		for x := range 50 {
			src.SetNRGBA(x, y, yellow)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	op := Op{Kind: OpImage, X: 0, Y: 0, W: 100, H: 20}
	op.setImage(buf.Bytes(), 100, 20, "")

	clipOpToPaintArea(&op, clipRect{x: 60, y: 0, w: 40, h: 20})

	if op.X != 60 || op.Y != 0 || op.W != 40 || op.H != 20 {
		t.Fatalf("clipped rect = (%g,%g %gx%g), want (60,0 40x20)", op.X, op.Y, op.W, op.H)
	}

	decoded, err := decodeImageBytes(op.Image)
	if err != nil {
		t.Fatalf("decode cropped image: %v", err)
	}

	got := toNRGBA(decoded)
	if got.Bounds().Dx() != 40 || got.Bounds().Dy() != 20 {
		t.Fatalf("cropped dimensions = %dx%d, want 40x20", got.Bounds().Dx(), got.Bounds().Dy())
	}

	for y := range got.Bounds().Dy() {
		for x := range got.Bounds().Dx() {
			if px := got.NRGBAAt(x, y); px.A != 0 {
				t.Fatalf("unexpected non-transparent pixel at (%d,%d): %+v", x, y, px)
			}
		}
	}
}

func TestClipBorderOpsPreservesExactVisualGap(t *testing.T) {
	t.Parallel()

	const (
		gapStartPt   = 20.0
		gapLenPt     = 12.0
		coordEpsilon = 1e-3
	)

	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="box-sizing:border-box;width:100pt;height:40pt;border:3px solid #1f4b99;border-block-clip:20pt 12pt;"></div>` +
		`</body></html>`

	res := layoutHTML(t, src)

	var topSegs []Op
	for _, op := range res.Ops {
		if op.Kind != OpLine {
			continue
		}

		if op.LineInset == 0 {
			t.Fatalf("clipped box border line missing LineInset: %+v", op)
		}

		if op.H == 0 && math.Abs(op.Y) <= coordEpsilon {
			topSegs = append(topSegs, op)
		}
	}

	if len(topSegs) != 2 {
		t.Fatalf("top segment count = %d, want 2 (%+v)", len(topSegs), topSegs)
	}

	x0, _, w0, _, sw0 := topSegs[0].PaintLineGeometry()
	x1, _, _, _, sw1 := topSegs[1].PaintLineGeometry()

	seg0VisualEnd := x0 + w0 + sw0/2
	seg1VisualStart := x1 - sw1/2
	visualGap := seg1VisualStart - seg0VisualEnd

	if math.Abs(seg0VisualEnd-gapStartPt) > coordEpsilon {
		t.Errorf("seg0 visual end = %g, want %g", seg0VisualEnd, gapStartPt)
	}

	if math.Abs(seg1VisualStart-(gapStartPt+gapLenPt)) > coordEpsilon {
		t.Errorf("seg1 visual start = %g, want %g", seg1VisualStart, gapStartPt+gapLenPt)
	}

	if math.Abs(visualGap-gapLenPt) > coordEpsilon {
		t.Errorf("visual gap = %g, want %g", visualGap, gapLenPt)
	}
}
