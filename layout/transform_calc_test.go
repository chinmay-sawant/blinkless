package layout_test

import "testing"

// Slide-out menus hide themselves with translateX(calc(var(--d, 1) * 100%)).
func TestTranslateCalcIsApplied(t *testing.T) {
	for _, value := range []string{"calc(100%)", "calc(var(--d, 1) * 100%)", "calc(100% * -1)", "calc(2 * 10px)", "min(10px, 20px)"} {
		_, styled := overridePage(t, `<style>.d{transform:translateX(`+value+`)}</style><div class="d">ITEM</div>`)
		moved := false
		for _, op := range layRetained(t, styled).Ops {
			if op.Text == "ITEM" {
				moved = op.XformSet && op.XformValue().E != 0
			}
		}
		if !moved {
			t.Errorf("%s did not move the box", value)
		}
	}
}
