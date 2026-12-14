package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

func wrappedSpan(t *testing.T, mode, extra string) *layout.Display {
	t.Helper()

	return displayOf(t, `<html><body style="margin:0"><div style="width:120px;font-size:12px;`+extra+`">`+
		`<span style="background:#c96;padding:0 8px;border:2px solid #333;box-decoration-break:`+mode+`">`+
		`a span that wraps over several lines</span></div></body></html>`)
}

// sideBorders counts the vertical border strokes of a display list.
func sideBorders(display *layout.Display) int {
	n := 0

	for i := range display.Ops {
		if op := display.Ops[i]; op.Kind == layout.DisplayOpLine && op.W == 0 && op.H > 0 {
			n++
		}
	}

	return n
}

func fills(display *layout.Display) []layout.DisplayOp {
	var out []layout.DisplayOp

	for i := range display.Ops {
		if display.Ops[i].Kind == layout.DisplayOpFillRect {
			out = append(out, display.Ops[i])
		}
	}

	return out
}

// TestBoxDecorationBreakSliceCutsTheBreakEdges: slice lays the span out
// unbroken and cuts it at the line breaks, so only the first fragment has the
// start border and padding and only the last has the end ones. clone repeats
// both on every fragment.
func TestBoxDecorationBreakSliceCutsTheBreakEdges(t *testing.T) {
	t.Parallel()

	slice, clone := wrappedSpan(t, "slice", ""), wrappedSpan(t, "clone", "")

	lines := len(fills(slice))
	if lines < 3 {
		t.Fatalf("the span wrapped onto %d lines, want at least 3", lines)
	}

	if got := sideBorders(slice); got != 2 {
		t.Errorf("slice paints %d side borders, want 2 (start of the first fragment, end of the last)", got)
	}

	if got, want := sideBorders(clone), 2*len(fills(clone)); got != want {
		t.Errorf("clone paints %d side borders, want %d (both on every fragment)", got, want)
	}

	// A continuation fragment has no start padding, so its text starts at the
	// container's left edge. clone keeps the padding on every line.
	startsAtEdge := func(display *layout.Display) []bool {
		var out []bool

		for i := range display.Ops {
			if op := display.Ops[i]; op.Kind == layout.DisplayOpText {
				out = append(out, op.X < 0.01)
			}
		}

		return out
	}

	sliceEdge, cloneEdge := startsAtEdge(slice), startsAtEdge(clone)

	for i := 1; i < len(sliceEdge); i++ {
		if !sliceEdge[i] {
			t.Errorf("slice line %d starts away from the edge, want no start padding", i)
		}

		if cloneEdge[i] {
			t.Errorf("clone line %d starts at the edge, want its start padding", i)
		}
	}

	if sliceEdge[0] {
		t.Error("slice first line starts at the edge, want its start padding")
	}
}

// TestBoxDecorationBreakSliceSquaresCutCorners: a rounded slice keeps the
// rounded corners only on the outer edges of the whole span.
func TestBoxDecorationBreakSliceSquaresCutCorners(t *testing.T) {
	t.Parallel()

	display := displayOf(t, `<html><body style="margin:0"><div style="width:120px;font-size:12px">`+
		`<span style="background:#c96;padding:0 8px;border-radius:6px;box-decoration-break:slice">`+
		`a span that wraps over several lines</span></div></body></html>`)

	boxes := fills(display)
	if len(boxes) < 3 {
		t.Fatalf("the span wrapped onto %d lines, want at least 3", len(boxes))
	}

	first, last := boxes[0], boxes[len(boxes)-1]
	if first.RadiusTopLeft <= 0 || first.RadiusBottomLeft <= 0 || first.RadiusTopRight != 0 || first.RadiusBottomRight != 0 {
		t.Errorf("first fragment radii = %+v, want rounded on the left only", first)
	}

	if last.RadiusTopRight <= 0 || last.RadiusBottomRight <= 0 || last.RadiusTopLeft != 0 || last.RadiusBottomLeft != 0 {
		t.Errorf("last fragment radii = %+v, want rounded on the right only", last)
	}

	for _, middle := range boxes[1 : len(boxes)-1] {
		if middle.RadiusTopLeft != 0 || middle.RadiusTopRight != 0 || middle.RadiusBottomLeft != 0 || middle.RadiusBottomRight != 0 {
			t.Errorf("middle fragment %+v has a rounded corner, want square", middle)
		}
	}
}

// TestBoxDecorationBreakSliceUnbrokenKeepsBothEdges: a span that does not wrap
// has no break, so it keeps the start and end chrome of the whole element.
func TestBoxDecorationBreakSliceUnbrokenKeepsBothEdges(t *testing.T) {
	t.Parallel()

	display := displayOf(t, `<html><body style="margin:0"><div style="width:400px;font-size:12px">`+
		`<span style="background:#c96;padding:0 8px;border:2px solid #333;box-decoration-break:slice">two words</span></div></body></html>`)

	if got := sideBorders(display); got != 2 {
		t.Errorf("unbroken span paints %d side borders, want 2", got)
	}

	if got := len(fills(display)); got != 1 {
		t.Errorf("unbroken span paints %d background boxes, want 1", got)
	}
}

// TestBoxDecorationBreakSliceRTLStartsOnTheRight: under direction:rtl the start
// edge is the right edge, so the first fragment keeps the right border.
func TestBoxDecorationBreakSliceRTLStartsOnTheRight(t *testing.T) {
	t.Parallel()

	display := wrappedSpan(t, "slice", "direction:rtl;")

	boxes := fills(display)
	if len(boxes) < 3 {
		t.Fatalf("the span wrapped onto %d lines, want at least 3", len(boxes))
	}

	if got := sideBorders(display); got != 2 {
		t.Fatalf("rtl slice paints %d side borders, want 2", got)
	}

	// The first fragment's side border sits on its right edge.
	first := boxes[0]
	found := false

	for i := range display.Ops {
		op := display.Ops[i]
		if op.Kind == layout.DisplayOpLine && op.W == 0 && op.H > 0 &&
			op.Y >= first.Y-0.01 && op.Y+op.H <= first.Y+first.H+0.01 {
			found = op.X > first.X+first.W/2

			break
		}
	}

	if !found {
		t.Error("rtl first fragment has its border on the left, want the right (inline-start)")
	}
}

// TestAdjacentSlicedSpansKeepTheirOwnBoxes: two separate elements with the same
// style are two boxes, each with its own start and end chrome. Coalescing merges
// runs of one element, never the end of one element into the start of the next.
func TestAdjacentSlicedSpansKeepTheirOwnBoxes(t *testing.T) {
	t.Parallel()

	span := `<span style="background:#c96;padding:0 8px;border:2px solid #333">word</span>`
	display := displayOf(t, `<html><body style="margin:0"><div style="width:400px;font-size:12px">`+span+span+`</div></body></html>`)

	if got := len(fills(display)); got != 2 {
		t.Errorf("two adjacent spans paint %d background boxes, want 2", got)
	}

	if got := sideBorders(display); got != 4 {
		t.Errorf("two adjacent spans paint %d side borders, want 4", got)
	}
}
