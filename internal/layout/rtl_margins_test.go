package layout

import "testing"

// TestRTLContainingBlockPlacesNarrowBoxesAtRight pins CSS 2.1 section 10.3.3:
// in a right-to-left containing block the left margin gives way, so a narrow
// block or table sits at the right edge, as in Chrome.
func TestRTLContainingBlockPlacesNarrowBoxesAtRight(t *testing.T) {
	t.Parallel()

	const css = `body{margin:0;width:300pt} div,table{margin:0;border-collapse:collapse} .w{width:90pt}`

	res := layoutHTML(t, `<html><body dir="rtl"><table id="table"><tr><td>AA</td></tr></table>`+
		`<div class="w" id="block">a</div><div class="w" id="centre" style="margin:0 auto">a</div>`+
		`<div class="w" id="right-auto" style="margin-right:auto">a</div>`+
		`<div class="w" id="margin" style="margin-right:30pt">a</div>`+
		`<div style="direction:ltr;width:200pt" id="ltr"><div class="w" id="inner">a</div></div></body></html>`,
		sheet(t, css))

	body := boxByID(t, res, "ltr")
	// The body is 300pt wide at the right edge of the viewport.
	left := body.x + body.w - 300

	if left <= 0 {
		t.Errorf("body starts at %.2f, want it at the right of the viewport", left)
	}

	table := boxByID(t, res, "table")
	if !near(table.x+table.w, left+300) {
		t.Errorf("table ends at %.2f, want %.2f", table.x+table.w, left+300)
	}

	for id, want := range map[string]float64{
		"block": 210, "centre": 105, "right-auto": 0, "margin": 180, "ltr": 100, "inner": 100,
	} {
		if got := boxByID(t, res, id).x - left; !near(got, want) {
			t.Errorf("%s: x %.2f, want %.2f", id, got, want)
		}
	}
}
