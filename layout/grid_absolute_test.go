package layout_test

import "testing"

// A slide-out menu is an absolute child of a grid, pushed off the right edge.
func TestAbsoluteChildOfGrid(t *testing.T) {
	_, styled := overridePage(t, `<style>.e{position:fixed;top:0;left:0;width:200px;height:200px;display:grid;grid-template-columns:repeat(4,1fr)}`+
		`.k{position:absolute;top:0;right:0;width:120px}</style><div class="e"><div class="k">ITEM</div></div>`)
	for _, op := range layRetained(t, styled).Ops {
		// Right-aligned in a 200px container: (200-120)px = 60pt.
		if op.Text == "ITEM" && (op.X < 59 || op.X > 61) {
			t.Errorf("x = %v, want 60", op.X)
		}
	}
}
