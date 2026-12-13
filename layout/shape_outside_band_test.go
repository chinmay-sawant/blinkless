package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// TestShapeOutsideCircleLineBand: a 100px circle float's contour at the top of
// the first 20px line is far narrower than at the bottom of that line. The
// text must clear the widest part under the line, so the first line starts at
// the contour at y=20 (x=90px), not at the contour at y=0 (x=50px). Display
// ops are in points (0.75 per px), so the thresholds are 67.5 and 37.5.
func TestShapeOutsideCircleLineBand(t *testing.T) {
	t.Parallel()

	page := `<body style="margin:0"><div style="float:left;width:100px;height:100px;` +
		`shape-outside:circle(50%)"></div><p style="margin:0;font-size:16px;line-height:20px">` +
		`Wrap</p></body>`

	display, err := layout.DisplayList(t.Context(), styledOf(t, page))
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range display.Ops {
		if op.Kind == layout.DisplayOpText {
			if op.X < 66 {
				t.Errorf("first line x = %.2f, want >= 66 pt (circle edge at the line bottom)", op.X)
			}

			return
		}
	}

	t.Fatal("no text op")
}

// TestShapeOutsideGradientThreshold: a gradient given to shape-outside is the
// shape, cut where its alpha passes shape-image-threshold. A black to clear
// fade at threshold 0.5 covers about the left half of the float, so the text
// sits closer than at threshold 0.1.
func TestShapeOutsideGradientThreshold(t *testing.T) {
	t.Parallel()

	textX := func(threshold string) float64 {
		page := `<body style="margin:0"><div style="float:left;width:80px;height:80px;` +
			`shape-outside:linear-gradient(90deg,#000,transparent);shape-image-threshold:` + threshold +
			`"></div><p style="margin:0">Text beside the float</p></body>`

		display, err := layout.DisplayList(t.Context(), styledOf(t, page))
		if err != nil {
			t.Fatal(err)
		}

		for _, op := range display.Ops {
			if op.Kind == layout.DisplayOpText {
				return op.X
			}
		}

		t.Fatal("no text op")

		return 0
	}

	low, high := textX("0.1"), textX("0.5")
	if low < 50 || high > 40 || low-high < 10 {
		t.Errorf("text x at threshold 0.1 = %.1f, at 0.5 = %.1f; want about 54 and 30 (points)", low, high)
	}
}

// TestShapeInsideLineOutsideContourMovesDown: shape-padding shrinks the circle
// so the first line of the box sits above it. That line must move down to
// where the shape is, and be centered there, not stay as a zero-width line at
// the left edge of the box.
func TestShapeInsideLineOutsideContourMovesDown(t *testing.T) {
	t.Parallel()

	page := `<body style="margin:0"><div style="width:200px;height:84px;box-sizing:border-box;` +
		`padding:6px 18px;font-size:11.33px;text-align:center;` +
		`shape-inside:circle(40px at 50% 50%);shape-padding:6px">Words laid out inside the round shape</div></body>`

	display, err := layout.DisplayList(t.Context(), styledOf(t, page))
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range display.Ops {
		if op.Kind == layout.DisplayOpText && op.X < 30 {
			t.Errorf("text %q starts at x=%.1f pt, at the left edge outside the circle", op.Text, op.X)
		}
	}
}
