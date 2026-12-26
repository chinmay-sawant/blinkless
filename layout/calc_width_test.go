package layout_test

import "testing"

// calc(100% - 2rem) is how sites leave a gutter around the page.
func TestCalcPercentWidth(t *testing.T) {
	for _, css := range []string{"", "display:flex;", "max-width:900px;"} {
		_, styled := overridePage(t, `<style>body{margin:0}.i{`+css+`width:calc(100% - 2rem);margin:0 auto}</style>`+
			`<div style="width:200px"><div class="i"><div>ITEM</div></div></div>`)
		for _, op := range layRetained(t, styled).Ops {
			// Centered with 16px each side: 12pt.
			if op.Text == "ITEM" && (op.X < 11 || op.X > 13) {
				t.Errorf("%q: x = %v, want 12", css, op.X)
			}
		}
	}
}
