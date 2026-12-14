package layout

import (
	"math"
	"testing"
)

func TestRoundedDashedAndDottedBorderOps(t *testing.T) {
	for _, style := range []string{"dashed", "dotted"} {
		t.Run(style, func(t *testing.T) {
			doc := `<html style="margin:0"><body style="margin:0">` +
				`<div id="box" style="width:120px;height:60px;border:4px ` + style + ` #1f4b99;border-radius:16px"></div>` +
				`</body></html>`
			res := layoutHTML(t, doc)
			b := boxByID(t, res, "box")

			var pathOp *Op
			var lineCount int
			for i := b.opStart; i <= b.opEnd && i < len(res.Ops); i++ {
				op := &res.Ops[i]
				if op.Kind == OpPath {
					pathOp = op
				}
				if op.Kind == OpLine {
					lineCount++
				}
			}
			if lineCount != 0 {
				t.Fatalf("%s rounded border emitted %d straight OpLine ops, want 0", style, lineCount)
			}
			if pathOp == nil {
				t.Fatalf("%s rounded border emitted no OpPath", style)
			}
			corner, ok := pathOp.CornerPathValue()
			if !ok || corner == nil || !corner.Stroke {
				t.Fatalf("%s rounded border OpPath missing stroked CornerPath", style)
			}

			moves := 0
			minX, minY := math.Inf(1), math.Inf(1)
			for _, cmd := range corner.Cmds {
				if cmd.Verb == PathMoveTo {
					moves++
				}
				if cmd.Verb == PathMoveTo || cmd.Verb == PathLineTo {
					p := cmd.Pts[0]
					minX = math.Min(minX, p.X)
					minY = math.Min(minY, p.Y)
					// No dash point should sit at the unrounded square corner (b.x, b.y).
					if p.X < b.x+3 && p.Y < b.y+3 {
						t.Fatalf("%s rounded border has point (%v,%v) inside square top-left corner of box (%v,%v)",
							style, p.X, p.Y, b.x, b.y)
					}
				}
			}
			if moves < 8 {
				t.Fatalf("%s rounded border emitted only %d dash contours, want >= 8", style, moves)
			}
			if math.Abs(pathOp.X-minX) > 1e-6 || math.Abs(pathOp.Y-minY) > 1e-6 {
				t.Fatalf("%s rounded border Op origin (%v,%v) != cmd min (%v,%v); bitmap rebase would shift dashes",
					style, pathOp.X, pathOp.Y, minX, minY)
			}
		})
	}
}
