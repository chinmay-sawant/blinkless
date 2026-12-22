package layout

import (
	"math"
	"regexp"
	"testing"
)

var heightDecl = regexp.MustCompile(`height:[0-9]+(px|%)`)

// CSS height on a cell or a row is the least the row may be, as in browsers
// (measured in Chrome 143). 100px is 75pt.
func TestCSSHeightIsAMinimumRowHeight(t *testing.T) {
	t.Parallel()

	const long = "one<br>two<br>three"

	cases := []struct {
		name, rows string
		want       []float64 // heights of the cells with ids a, b
	}{
		{"cell", `<tr><td id="a" style="height:100px">h</td><td id="b">i</td></tr>`, []float64{75, 75}},
		{"cell content box", `<tr><td id="a" style="height:100px;padding:10px;border:4px solid">h</td></tr>`, []float64{96}},
		{"cell border box", `<tr><td id="a" style="height:100px;padding:10px;border:4px solid;box-sizing:border-box">h</td></tr>`, []float64{75}},
		{"row", `<tr style="height:100px"><td id="a">h</td><td id="b" style="padding:10px">i</td></tr>`, []float64{75, 75}},
		{"empty cell", `<tr><td id="a" style="height:100px"></td></tr><tr><td id="b">x</td></tr>`, []float64{75, 0}},
		{"empty row cell", `<tr style="height:100px"><td id="a"></td></tr>`, []float64{75}},
		{"row span", `<tr><td id="a" rowspan="2" style="height:100px">h</td><td id="b">i</td></tr><tr><td>j</td></tr>`, []float64{75, 37.5}},
		{"header cell", `<thead><tr><th id="a" style="height:100px">h</th></tr></thead>`, []float64{75}},
		{"css table", `<div style="display:table-row;height:100px"><div id="a" style="display:table-cell">h</div></div>`, []float64{75}},
		// Content taller than the height, and percentages against an auto
		// table, leave the row at its content height.
		{"smaller than content", `<tr><td id="a" style="height:1px">` + long + `</td><td id="b">i</td></tr>`, nil},
		{"percent cell", `<tr><td id="a" style="height:50%">h</td><td id="b">i</td></tr>`, nil},
		{"percent row", `<tr style="height:50%"><td id="a">h</td><td id="b">i</td></tr>`, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			open, end := `<table style="border-spacing:0">`, `</table>`
			if tc.name == "css table" {
				open, end = `<div style="display:table;border-spacing:0">`, `</div>`
			}

			src := `<html><body style="margin:0;height:600px">` + open + tc.rows + end + `</body></html>`
			reset := sheet(t, "td,th{padding:0}")
			res := layoutHTML(t, src, reset)

			want := tc.want
			if want == nil {
				// The same table without any height.
				plain := layoutHTML(t, `<html><body style="margin:0">`+open+heightDecl.ReplaceAllString(tc.rows, "")+end+`</body></html>`, reset)
				want = []float64{boxByID(t, plain, "a").height, boxByID(t, plain, "b").height}
			}

			for i, height := range want {
				if height == 0 {
					continue
				}

				id := string(rune('a' + i))
				if got := boxByID(t, res, id).height; math.Abs(got-height) > 0.01 {
					t.Errorf("cell %s height %.2f, want %.2f", id, got, height)
				}
			}
		})
	}
}
