package layout_test

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// A raster painter strokes centred on an operation's geometry, so with
// InsideBorders every border stroke must lie within the border box.
func TestInsideBordersKeepsStrokesInTheBox(t *testing.T) {
	t.Parallel()

	const source = `<body style="margin:0"><div style="border:1px solid;width:100px;height:20px"></div>` +
		`<div style="border:1px solid;width:100px;height:20px;border-radius:5px"></div>`

	// Both boxes are 102px by 22px border boxes, in points.
	const right, bottom = 102 * 0.75, 44 * 0.75

	display, err := layout.DisplayListOptions(t.Context(), styledOf(t, source), layout.Options{InsideBorders: true})
	if err != nil {
		t.Fatal(err)
	}

	strokes := 0

	for i := range display.Ops {
		op := &display.Ops[i]
		x, y, w, h, width := op.X, op.Y, op.W, op.H, op.Width

		switch op.Kind {
		case layout.DisplayOpLine:
			x, y, w, h, width = op.PaintLineGeometry()
		case layout.DisplayOpStrokeRect:
		default:
			continue
		}

		strokes++
		half := width / 2

		// Line ends are square caps, so the same bounds hold on both axes.
		if math.Min(x, y)-half < -1e-6 || x+w+half > right+1e-6 || y+h+half > bottom+1e-6 {
			t.Errorf("stroke %v %v %v %v width %v leaves the border boxes", x, y, w, h, width)
		}
	}

	if strokes != 5 {
		t.Fatalf("strokes = %d, want 4 lines and 1 rounded rectangle", strokes)
	}
}
