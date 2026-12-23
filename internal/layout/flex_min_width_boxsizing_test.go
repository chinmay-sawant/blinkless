package layout

import "testing"

// TestFlexMinWidthFollowsBoxSizing: a row item's min-width is a content-box
// size unless box-sizing is border-box, so its padding and border add to it.
// Chrome places .b of the content-box row at x = 400 - 142px.
func TestFlexMinWidthFollowsBoxSizing(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, css string
		want      float64
	}{
		{"content-box", "min-width:120px", 106.5},
		{"border-box", "min-width:120px;box-sizing:border-box", 90},
		{"percent", "min-width:30%", 106.5},
	} {
		res := layoutHTML(t, `<html><body style="margin:0">`+
			`<div id="row" style="display:flex;justify-content:space-between;width:400px">`+
			`<div>left</div><div id="b" style="border:1px solid;padding:6px 10px;`+tc.css+`">XZ</div>`+
			`</div></body></html>`)

		row := boxByID(t, res, "row")
		item := boxByID(t, res, "b")

		if !near(item.w, tc.want) || !near(item.x-row.x, 300-tc.want) {
			t.Errorf("%s: width %.2f at %.2f, want %.2f at %.2f", tc.name, item.w, item.x-row.x, tc.want, 300-tc.want)
		}
	}
}

// TestFlexMaxWidthFollowsBoxSizing is the same rule for a growing item's cap.
func TestFlexMaxWidthFollowsBoxSizing(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, css string
		want      float64
	}{
		{"content-box", "max-width:100px", 91.5},
		{"border-box", "max-width:100px;box-sizing:border-box", 75},
	} {
		res := layoutHTML(t, `<html><body style="margin:0"><div style="display:flex;width:400px">`+
			`<div id="b" style="flex-grow:1;border:1px solid;padding:6px 10px;`+tc.css+`">XZ</div>`+
			`</div></body></html>`)

		if item := boxByID(t, res, "b"); !near(item.w, tc.want) {
			t.Errorf("%s: width %.2f, want %.2f", tc.name, item.w, tc.want)
		}
	}
}
