package layout_test

import "testing"

// Nothing is an ancestor of html, so "* html" rules never apply.
func TestStarHTMLMatchesNothing(t *testing.T) {
	_, styled := overridePage(t, `<style>* html p{display:none}</style><p>ITEM</p>`)
	for _, op := range layRetained(t, styled).Ops {
		if op.Text == "ITEM" {
			return
		}
	}
	t.Error(`"* html p" matched`)
}
