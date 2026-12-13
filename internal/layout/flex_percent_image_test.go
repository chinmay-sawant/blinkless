package layout

import "testing"

// A width:100% image in a flex:1 item is a cyclic percentage while the item
// is sized, so it resolves as auto. It used to resolve against the viewport
// and stretch the item (and the page) far past the flex container.
func TestFlexItemPercentWidthImageStaysInContainer(t *testing.T) {
	t.Parallel()

	ops := imageRenderingOps(t,
		`<div style="display:flex;width:300px"><div style="flex:1"><img src="a.png" style="width:100%"></div></div>`, ``)
	if len(ops) != 1 {
		t.Fatalf("image ops = %d, want 1", len(ops))
	}

	const containerPt = 300 * 0.75
	if ops[0].X+ops[0].W > containerPt+0.5 {
		t.Errorf("image right edge %.1fpt passes the %.1fpt flex container", ops[0].X+ops[0].W, containerPt)
	}
}
