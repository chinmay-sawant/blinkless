package layout

import (
	"math"
	"testing"
)

// checkSizes lays src out and compares the sizes of the boxes with the ids
// of want. A negative value is not checked. 1px is 0.75pt.
func checkSizes(t *testing.T, src, sheetSrc string, want map[string][2]float64) {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0">`+src+`</body></html>`,
		sheet(t, "table{border-spacing:0}td,th{padding:0}"+sheetSrc))

	for id, size := range want {
		box := boxByID(t, res, id)
		for i, got := range []float64{box.w, box.height} {
			if size[i] >= 0 && math.Abs(got-size[i]*0.75) > 0.01 {
				t.Errorf("%s size[%d] = %.2f, want %.2f", id, i, got, size[i]*0.75)
			}
		}
	}
}

// The HTML width and height attributes are presentational hints: any author
// declaration wins over them (measured in Chrome 143).
func TestTableSizeAttributes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, src, sheet string
		want             map[string][2]float64
	}{
		{"cell height", `<table><tr><td id="a" height="100">h</td></tr></table>`, "", map[string][2]float64{"a": {-1, 100}}},
		{"cell height with a unit", `<table><tr><td id="a" height="100px">h</td></tr></table>`, "", map[string][2]float64{"a": {-1, 100}}},
		{"row height", `<table><tr height="100"><td id="a">h</td></tr></table>`, "", map[string][2]float64{"a": {-1, 100}}},
		{"cells alike but for the attribute", `<table><tr><td id="a" height="40">h</td></tr><tr><td id="b" height="80">i</td></tr></table>`,
			"", map[string][2]float64{"a": {-1, 40}, "b": {-1, 80}}},
		{"css wins", `<table><tr><td id="a" height="100" style="height:40px">h</td></tr></table>`, "", map[string][2]float64{"a": {-1, 40}}},
		{"universal selector wins", `<table><tr><td id="a" height="100">h</td></tr></table>`, "*{height:40px}", map[string][2]float64{"a": {-1, 40}}},
		{"cell width", `<table><tr><td id="a" width="200">h</td><td>i</td></tr></table>`, "", map[string][2]float64{"a": {200, -1}}},
		{"table and cell width in percent", `<table width="400"><tr><td id="a" width="75%">h</td><td id="b">i</td></tr></table>`,
			"", map[string][2]float64{"a": {300, -1}, "b": {100, -1}}},
		{"css cell width in an auto table", `<table><tr><td id="a" style="width:200px;padding:10px">h</td><td id="b" style="width:40px">i</td></tr></table>`,
			"", map[string][2]float64{"a": {220, -1}, "b": {40, -1}}},
		{"css width narrows long content", `<table><tr><td id="a" style="width:100px">alpha beta gamma delta epsilon zeta</td></tr></table>`,
			"", map[string][2]float64{"a": {100, -1}}},
		{"header cell width", `<table><tr><th id="a" width="100">h</th></tr></table>`, "", map[string][2]float64{"a": {100, -1}}},
		{"table height", `<table height="200"><tr><td id="a">h</td></tr></table>`, "", map[string][2]float64{"a": {-1, 200}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkSizes(t, tc.src, tc.sheet, tc.want)
		})
	}
}

// Zero and unreadable attribute values are ignored.
func TestTableSizeAttributesIgnoreBadValues(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"0", "abc", "", "-5"} {
		res := layoutHTML(t, `<html><body style="margin:0"><table><tr><td id="a" height="`+value+`" width="`+value+
			`">hello</td></tr></table></body></html>`)
		plain := layoutHTML(t, `<html><body style="margin:0"><table><tr><td id="a">hello</td></tr></table></body></html>`)
		got, want := boxByID(t, res, "a"), boxByID(t, plain, "a")

		if got.w != want.w || got.height != want.height {
			t.Errorf("%q: cell %.2fx%.2f, want %.2fx%.2f", value, got.w, got.height, want.w, want.height)
		}
	}
}

// height on a table is its least border-box height; the surplus goes to body
// rows without a height, in proportion to their content.
func TestTableHeight(t *testing.T) {
	t.Parallel()

	const tall = `<table style="height:200px">`

	cases := []struct {
		name, src, sheet string
		want             map[string][2]float64
	}{
		{"in proportion to content", tall + `<tr><td id="a">h</td></tr><tr><td id="b">i<br>i<br>i</td></tr></table>`,
			"td{line-height:15px}", map[string][2]float64{"a": {-1, 50}, "b": {-1, 150}}},
		{"rows with a height keep it", tall + `<tr style="height:100px"><td id="a">h</td></tr><tr><td id="b">i</td></tr><tr><td id="c">j</td></tr></table>`,
			"", map[string][2]float64{"a": {-1, 100}, "b": {-1, 50}, "c": {-1, 50}}},
		{"all rows have a height", tall + `<tr><td id="a" style="height:40px">h</td></tr><tr><td id="b" style="height:40px">i</td></tr></table>`,
			"", map[string][2]float64{"a": {-1, 100}, "b": {-1, 100}}},
		{"header rows stay", tall + `<thead><tr><th id="a">h</th></tr></thead><tbody><tr><td id="b">i</td></tr></tbody></table>`,
			"th,td{line-height:15px}", map[string][2]float64{"a": {-1, 15}, "b": {-1, 185}}},
		{"spacing, border and padding are inside", `<table id="t" style="height:200px;border:10px solid;padding:5px;border-spacing:10px">` +
			`<tr><td id="a">h</td></tr><tr><td id="b">i</td></tr></table>`,
			"", map[string][2]float64{"t": {-1, 200}, "a": {-1, 70}, "b": {-1, 70}}},
		{"content taller", `<table id="t" style="height:5px"><tr><td id="a" style="line-height:15px">h</td></tr></table>`,
			"", map[string][2]float64{"t": {-1, 15}}},
		{"percent of a definite height", `<div style="height:400px"><table id="t" style="height:50%"><tr><td>h</td></tr></table></div>`,
			"", map[string][2]float64{"t": {-1, 200}}},
		{"percent of an auto height", `<div><table id="t" style="height:50%"><tr><td style="line-height:15px">h</td></tr></table></div>`,
			"", map[string][2]float64{"t": {-1, 15}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkSizes(t, tc.src, tc.sheet, tc.want)
		})
	}
}

// An empty row with a height is a spacer and keeps its place.
func TestEmptyRowWithHeightIsKept(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, src string
		top       float64 // of cell a, in px
	}{
		{"leading", `<tr style="height:40px"></tr><tr><td id="a">x</td></tr>`, 40},
		{"attribute", `<tr height="40"></tr><tr><td id="a">x</td></tr>`, 40},
		{"between", `<tr><td style="height:20px">w</td></tr><tr style="height:40px"></tr><tr><td id="a">x</td></tr>`, 60},
		{"in the header", `<thead><tr style="height:40px"></tr><tr><th style="height:20px">w</th></tr></thead><tr><td id="a">x</td></tr>`, 60},
		{"without a height", `<tr></tr><tr><td id="a">x</td></tr>`, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0"><table id="t">`+tc.src+`</table></body></html>`,
				sheet(t, "table{border-spacing:0}td,th{padding:0}"))
			if got := boxByID(t, res, "a").y - boxByID(t, res, "t").y; math.Abs(got-tc.top*0.75) > 0.01 {
				t.Errorf("cell top %.2f, want %.2f", got, tc.top*0.75)
			}
		})
	}
}

// A spacer row does not stop a leading row of th cells being the header.
func TestSpacerRowKeepsHeaderRows(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><table id="t"><tr style="height:10px"></tr><tr><th>H</th></tr>`+
		`<tr><td>x</td></tr></table></body></html>`)
	if got := boxByID(t, res, "t").headerRows; got != 2 {
		t.Fatalf("headerRows = %d, want the spacer and the th row", got)
	}
}
