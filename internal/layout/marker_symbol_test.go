package layout

import (
	"math"
	"testing"
)

// The symbol marker geometry is Blink's: at 16px with a 14px ascent the shape
// is 5px, its top 12px above the baseline and its left edge 16px outside.
func TestMarkerShapeGeometry(t *testing.T) {
	op := Op{Kind: OpBullet, Text: bulletDisc, X: 10, Y: 20, W: 3.75, H: 6, Width: 0.75}

	shape, ok := op.MarkerShape()
	if !ok || shape.Kind != OpFillRect || shape.Y != 14 || shape.W != 3.75 || shape.H != 3.75 || shape.Radius != 1.875 {
		t.Fatalf("disc = %+v ok %v", shape, ok)
	}

	op.Text = formatCounter(0, listStyleCircle)
	if ring, _ := op.MarkerShape(); ring.Kind != OpStrokeRect || math.Abs(ring.W-3) > 1e-9 || ring.Width != 0.75 {
		t.Fatalf("circle = %+v", ring)
	}

	op.Text = formatCounter(0, listStyleSquare)
	if square, _ := op.MarkerShape(); square.Kind != OpFillRect || square.Radius != 0 {
		t.Fatalf("square = %+v", square)
	}

	if _, ok := (Op{Kind: OpBullet, Text: "1."}).MarkerShape(); ok {
		t.Fatal("a numbered marker is text")
	}
}
