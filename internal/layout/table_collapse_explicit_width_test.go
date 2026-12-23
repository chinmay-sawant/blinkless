package layout

import (
	"math"
	"testing"
)

// Chrome makes a 200px cell with 8px collapsed borders 208px wide: the width
// plus half of each shared edge.
func TestCollapsedCellExplicitWidth(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<table style="border-collapse:collapse"><tr>`+
		`<td style="width:200px;border:8px solid #000;padding:0">a</td>`+
		`<td style="border:8px solid #000;padding:0">bbbb</td></tr></table>`)

	got := findBox(t, res, "td").w
	want := pxToPt(208)

	if math.Abs(got-want) > 0.5 {
		t.Errorf("cell width = %g, want %g", got, want)
	}
}
