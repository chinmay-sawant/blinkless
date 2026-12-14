package layout

import (
	"math"
	"testing"
)

func TestInsetBoxShadowSmoothFalloff(t *testing.T) {
	t.Parallel()

	doc := `<html style="margin:0"><body style="margin:0">` +
		`<div id="box" style="width:120px;height:60px;background:#fff;box-shadow:inset 0 0 10px #1f4b99"></div>` +
		`</body></html>`
	res := layoutHTML(t, doc)
	b := boxByID(t, res, "box")

	// Collect blue inset shadow fills inside the box.
	var shadowOps []Op
	for _, op := range res.Ops {
		if op.Kind == OpFillRect && op.B > 0.5 && op.R < 0.2 {
			shadowOps = append(shadowOps, op)
		}
	}
	if len(shadowOps) < boxShadowSmoothSteps*4 {
		t.Fatalf("expected >= %d inset shadow ops (4 sides x %d steps), got %d",
			boxShadowSmoothSteps*4, boxShadowSmoothSteps, len(shadowOps))
	}

	compositeAt := func(x, y float64) float64 {
		a := 0.0
		for _, op := range shadowOps {
			if x >= op.X && x <= op.X+op.W && y >= op.Y && y <= op.Y+op.H {
				a += op.Alpha * (1 - a)
			}
		}
		return a
	}

	// Check all four edges right near the border (0.1pt inside) reach near-full alpha.
	midX := b.x + b.w/2
	midY := b.y + b.height/2
	for _, pt := range []struct {
		name string
		x, y float64
	}{
		{"top", midX, b.y + 0.1},
		{"bottom", midX, b.y + b.height - 0.1},
		{"left", b.x + 0.1, midY},
		{"right", b.x + b.w - 0.1, midY},
	} {
		if got := compositeAt(pt.x, pt.y); got < 0.95 {
			t.Errorf("%s inner edge composite alpha = %.3f, want >= 0.95", pt.name, got)
		}
	}

	// Halfway across the 10px (7.5pt) blur radius should be around 0.5.
	blurPt := pxToPt(10)
	midAlpha := compositeAt(midX, b.y+blurPt*0.5)
	if midAlpha < 0.25 || midAlpha > 0.75 {
		t.Errorf("mid-blur composite alpha = %.3f, want in [0.25, 0.75]", midAlpha)
	}

	// Center of the box (30pt > 7.5pt blur) must have zero shadow alpha.
	if got := compositeAt(midX, midY); math.Abs(got) > 1e-9 {
		t.Errorf("box center composite alpha = %.3f, want 0", got)
	}
}
