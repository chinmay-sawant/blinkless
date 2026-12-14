package layout_test

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// TestBlurredShadowOnRoundedBoxStaysCircular: every blurred shadow layer grows
// both corner axes by the same amount, so a circular border-radius must not
// turn elliptical. A fill with unequal x and y radii cannot be replayed as a
// vector op by painters that draw circular arcs only.
func TestBlurredShadowOnRoundedBoxStaysCircular(t *testing.T) {
	t.Parallel()

	display := displayOf(t, `<html><body style="margin:0"><div style="margin:20px;width:160px;height:100px;`+
		`border-radius:9px;box-shadow:0 4px 12px rgba(0,0,0,.4)"></div></body></html>`)

	layers := 0

	for i := range display.Ops {
		op := display.Ops[i]
		if op.Kind != layout.DisplayOpFillRect || op.RadiusTopLeft <= 0 {
			continue
		}

		layers++

		corners := [][2]float64{
			{op.RadiusTopLeft, op.RadiusTopLeftY},
			{op.RadiusTopRight, op.RadiusTopRightY},
			{op.RadiusBottomRight, op.RadiusBottomRightY},
			{op.RadiusBottomLeft, op.RadiusBottomLeftY},
		}

		for _, c := range corners {
			if c[0] > 0 && c[1] > 0 && math.Abs(c[0]-c[1]) > 1e-9 {
				t.Fatalf("op %d: elliptical corner rx=%v ry=%v", i, c[0], c[1])
			}
		}
	}

	if layers < 2 {
		t.Fatalf("expected several rounded shadow layers, got %d", layers)
	}
}
