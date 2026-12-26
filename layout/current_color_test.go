package layout_test

import "testing"

// Sites undo the default link color with color: currentColor.
func TestLinkCurrentColor(t *testing.T) {
	_, styled := overridePage(t, `<style>.p a{color:currentColor}</style><div class="p" style="color:#f00"><a href="#">LINK</a></div>`)
	for _, op := range layRetained(t, styled).Ops {
		if op.Text == "LINK" && (op.R != 1 || op.B != 0) {
			t.Errorf("link color = %v %v %v, want the parent's red", op.R, op.G, op.B)
		}
	}
}
