package layout

import "testing"

// A parent's trim reaches the first and last lines of nested blocks, and stops
// at padding, borders and flex containers, as in Chrome.
func TestTextBoxTrimReachesNestedBlocks(t *testing.T) {
	t.Parallel()

	after := func(inner string) float64 {
		res := layoutHTML(t, `<html><body style="margin:0;font-size:16px;line-height:2">`+
			`<div style="text-box:trim-both cap alphabetic">`+inner+`</div><div>Zz</div></body></html>`)

		for _, op := range res.Ops {
			if op.Text == "Zz" {
				return op.Y
			}
		}

		t.Fatalf("no Zz for %q", inner)

		return 0
	}

	direct := after("Aa")

	for _, inner := range []string{
		`<div>Aa</div>`,
		`<div><div>Aa</div></div>`,
		`<div style="display:flow-root">Aa</div>`,
		`<div style="text-box-trim:none">Aa</div>`,
	} {
		if got := after(inner); got < direct-0.01 || got > direct+0.01 {
			t.Errorf("%s: next baseline %g, want %g", inner, got, direct)
		}
	}

	for _, inner := range []string{
		`<div style="padding:1px 0">Aa</div>`,
		`<div style="border-top:1px solid;border-bottom:1px solid">Aa</div>`,
		`<div style="display:flex">Aa</div>`,
	} {
		if got := after(inner); got < direct+5 {
			t.Errorf("%s: next baseline %g was trimmed (direct %g)", inner, got, direct)
		}
	}

}
