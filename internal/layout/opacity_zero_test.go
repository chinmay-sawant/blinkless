package layout

import "testing"

// Hover overlays rest at opacity 0. They must not paint.
func TestOpacityZeroIsInvisible(t *testing.T) {
	t.Parallel()

	for _, css := range []string{"opacity:0", "opacity:0%", "filter:opacity(0)"} {
		res := layoutHTML(t, `<body><div style="width:40pt;height:40pt;background:#000;`+css+`"></div></body>`)
		for _, op := range res.Ops {
			if op.Kind == OpFillRect && op.W == 40 && op.Opacity() > 0.01 {
				t.Errorf("%s: painted with opacity %v", css, op.Opacity())
			}
		}
	}
}
