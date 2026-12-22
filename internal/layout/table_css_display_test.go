package layout

import "testing"

// TestCSSTableFromDivsGetsTableLayout checks that a display:table host made of
// div rows lays its cells side by side, and that a host with stray content
// keeps block layout so nothing is dropped.
func TestCSSTableFromDivsGetsTableLayout(t *testing.T) {
	t.Parallel()

	const head = `<html><body>`

	cssSheet := sheet(t, `.t{display:table}.r{display:table-row}`+
		`.c{display:table-cell}.g{display:table-row-group}`)

	for _, rows := range []string{
		`<div class="r"><div class="c">Left</div><div class="c">Right</div></div>`,
		`<div class="g"><div class="r"><div class="c">Left</div><div class="c">Right</div></div></div>`,
	} {
		res := layoutHTML(t, head+`<div class="t">`+rows+`</div></body></html>`, cssSheet)
		left, _ := findTextOp(res, "Left")
		right, _ := findTextOp(res, "Right")

		if !near(left.Y, right.Y) || right.X <= left.X {
			t.Errorf("%s: cells not side by side: left=(%.1f,%.1f) right=(%.1f,%.1f)",
				rows, left.X, left.Y, right.X, right.Y)
		}
	}

	res := layoutHTML(t, head+`<div class="t"><div class="r"><div class="c">Left</div></div>`+
		`<p>Stray</p></div></body></html>`, cssSheet)
	for _, word := range []string{"Left", "Stray"} {
		if _, ok := findTextOp(res, word); !ok {
			t.Errorf("%q not painted", word)
		}
	}
}
