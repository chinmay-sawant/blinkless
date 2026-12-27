package layout

import (
	"math"
	"strings"
	"testing"
)

// A viewBox drawing keeps its shape in a box of another shape, and a percent
// width is measured against the container.
func TestInlineSVGKeepsViewBoxShape(t *testing.T) {
	t.Parallel()

	const square = `<svg viewBox="0 0 10 10" %s><rect width="10" height="10"/></svg>`

	for name, c := range map[string]struct {
		attrs   string
		x, w, h float64
	}{
		"centered":        {`style="width:100pt;height:20pt"`, 40, 20, 20},
		"aligned left":    {`preserveAspectRatio="xMinYMid meet" style="width:100pt;height:20pt"`, 0, 20, 20},
		"stretch allowed": {`preserveAspectRatio="none" style="width:100pt;height:20pt"`, 0, 100, 20},
		"percent width":   {`preserveAspectRatio="none" style="width:100%;height:20pt"`, 0, 60, 20},
	} {
		res := layoutHTML(t, `<body style="margin:0"><div style="width:60pt">`+
			strings.Replace(square, "%s", c.attrs, 1)+`</div></body>`)

		found := false
		for _, op := range res.Ops {
			if op.Kind != OpImage {
				continue
			}
			found = true
			if math.Abs(op.X-c.x) > 0.01 || math.Abs(op.W-c.w) > 0.01 || math.Abs(op.H-c.h) > 0.01 {
				t.Errorf("%s: x=%v w=%v h=%v, want %v %v %v", name, op.X, op.W, op.H, c.x, c.w, c.h)
			}
		}
		if !found {
			t.Errorf("%s: no image painted", name)
		}
	}
}
