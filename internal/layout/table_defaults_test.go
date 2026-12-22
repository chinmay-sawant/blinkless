package layout

import (
	"fmt"
	"math"
	"testing"
)

// Cells are centered by default, as in Chrome 143: tbody, thead and tfoot are
// middle, and tr and td inherit it.
func TestTableCellsDefaultToMiddle(t *testing.T) {
	t.Parallel()

	const (
		row  = `<tr style="height:100px"><td id="a">x</td></tr>`
		line = 18.0 // px, one line at line-height:18px
	)

	top, middle, bottom := 0.0, (100-line)/2, 100-line

	cases := []struct {
		name, src, sheet string
		want             float64 // text box offset inside the cell, px
	}{
		{"td", `<table>` + row + `</table>`, "", middle},
		{"th", `<table><tr style="height:100px"><th id="a">x</th></tr></table>`, "", middle},
		{"thead", `<table><thead>` + row + `</thead></table>`, "", middle},
		{"tfoot", `<table><tfoot>` + row + `</tfoot></table>`, "", middle},
		{"table value stops at tbody", `<table style="vertical-align:bottom">` + row + `</table>`, "", middle},
		{"tbody rule is inherited", `<table>` + row + `</table>`, "tbody{vertical-align:bottom}", bottom},
		{"tr rule is inherited", `<table>` + row + `</table>`, "tr{vertical-align:top}", top},
		{"td rule wins", `<table>` + row + `</table>`, "td{vertical-align:top}", top},
		{"td baseline", `<table>` + row + `</table>`, "td{vertical-align:baseline}", top},
		{"td initial", `<table>` + row + `</table>`, "td{vertical-align:initial}", top},
		{"td unset", `<table>` + row + `</table>`, "td{vertical-align:unset}", top},
		{"td revert", `<table>` + row + `</table>`, "td{vertical-align:top}td{vertical-align:revert}", middle},
		{"tr revert", `<table>` + row + `</table>`, "tr{vertical-align:top}tr{vertical-align:revert}", middle},
		{"tbody revert", `<table>` + row + `</table>`, "tbody{vertical-align:top}tbody{vertical-align:revert}", middle},
		{"inline revert", `<table><tr style="height:100px"><td id="a" style="vertical-align:revert">x</td></tr></table>`,
			"td{vertical-align:top}", middle},
		{"valign", `<table><tr style="height:100px"><td id="a" valign="TOP">x</td></tr></table>`, "", top},
		{"valign on tr", `<table><tr style="height:100px" valign="bottom"><td id="a">x</td></tr></table>`, "", bottom},
		{"valign on tbody", `<table><tbody valign="top">` + row + `</tbody></table>`, "", top},
		{"css wins over valign", `<table><tr style="height:100px"><td id="a" valign="top">x</td></tr></table>`,
			"td{vertical-align:bottom}", bottom},
		{"css table", `<div style="display:table"><div style="display:table-row;height:100px">` +
			`<div id="a" style="display:table-cell">x</div></div></div>`, "", top},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0;line-height:18px">`+tc.src+`</body></html>`,
				sheet(t, "table{border-spacing:0}td,th{padding:0}"+tc.sheet))
			box := boxByID(t, res, "a")

			for _, op := range res.Ops {
				if op.Kind == OpText && op.Text == "x" {
					// The baseline of the first line, less the baseline in a
					// line at the top of a box.
					got := (op.Y - box.y) / 0.75
					plain := layoutHTML(t, `<html><body style="margin:0;line-height:18px"><div>x</div></body></html>`)
					got -= plain.Ops[0].Y / 0.75

					if math.Abs(got-tc.want) > 0.01 {
						t.Fatalf("offset %.2fpx, want %.2f", got, tc.want)
					}

					return
				}
			}

			t.Fatal("no text")
		})
	}
}

// Percentages in a table with width:auto size the columns and the table as in
// Chrome 143. Contents are fixed-width blocks, so no font is involved.
func TestAutoTablePercentageWidths(t *testing.T) {
	t.Parallel()

	block := func(px int) string {
		return fmt.Sprintf(`<div style="width:%dpx;height:5px"></div>`, px)
	}
	cell := func(width string, content int) string {
		style := ""
		if width != "" {
			style = ` style="width:` + width + `"`
		}

		return `<td` + style + `>` + block(content) + `</td>`
	}

	cases := []struct {
		name  string
		rows  []string
		table float64
		cols  []float64 // px
	}{
		{"share beside content", []string{cell("50%", 10) + cell("", 60)}, 120, []float64{60, 60}},
		{"share around content", []string{cell("50%", 100) + cell("", 20)}, 200, []float64{100, 100}},
		{"small share", []string{cell("20%", 10) + cell("", 100)}, 125, []float64{25, 100}},
		{"large share", []string{cell("80%", 10) + cell("", 100)}, 500, []float64{400, 100}},
		{"all shares", []string{cell("30%", 30) + cell("70%", 35)}, 100, []float64{30, 70}},
		{"shares under 100 scale up", []string{cell("30%", 30) + cell("30%", 60)}, 200, []float64{100, 100}},
		{"shares over 100 are clipped", []string{cell("80%", 30) + cell("80%", 30)}, 150, []float64{120, 30}},
		{"no room left fills the line", []string{cell("100%", 100) + cell("", 50)}, 600, []float64{550, 50}},
		{"one column", []string{cell("50%", 100)}, 200, []float64{200}},
		{"with a fixed column", []string{cell("25%", 10) + cell("120px", 10) + cell("", 30)}, 200, []float64{50, 120, 30}},
		{"largest share of a column", []string{cell("20%", 10) + cell("", 100), cell("40%", 10) + cell("", 10)}, 500.0 / 3,
			[]float64{200.0 / 3, 100}},
		{"zero is auto", []string{cell("0%", 40) + cell("", 20)}, 60, []float64{40, 20}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rows := ""
			for _, row := range tc.rows {
				rows += "<tr>" + row + "</tr>"
			}

			res := layoutHTML(t, `<html><body style="margin:0"><div style="width:600px"><table id="t">`+rows+
				`</table></div></body></html>`, sheet(t, "table{border-spacing:0}td{padding:0}"))
			table := boxByID(t, res, "t")

			if math.Abs(table.w/0.75-tc.table) > 0.01 {
				t.Errorf("table width %.2f, want %.2f", table.w/0.75, tc.table)
			}

			for i, want := range tc.cols {
				if got := table.rows[0][i].w / 0.75; math.Abs(got-want) > 0.01 {
					t.Errorf("column %d width %.2f, want %.2f", i, got, want)
				}
			}
		})
	}
}

// A table of spacer rows alone is as tall as they are; spacing does not apply
// without columns.
func TestSpacerOnlyTableHasHeight(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, src     string
		width, height float64 // px
	}{
		{"one row", `<table id="t"><tr style="height:40px"></tr></table>`, 0, 40},
		{"two rows", `<table id="t" style="border-spacing:4px"><tr style="height:40px"></tr><tr height="10"></tr></table>`, 0, 50},
		{"width and border", `<table id="t" style="width:200px;border:5px solid"><tr style="height:40px"></tr></table>`, 200, 50},
		{"table height", `<table id="t" style="height:100px"><tr style="height:40px"></tr></table>`, 0, 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0">`+tc.src+`<div id="n">after</div></body></html>`)
			table := boxByID(t, res, "t")

			if math.Abs(table.w-tc.width*0.75) > 0.01 || math.Abs(table.height-tc.height*0.75) > 0.01 {
				t.Errorf("table %.2fx%.2f, want %.2fx%.2f", table.w, table.height, tc.width*0.75, tc.height*0.75)
			}

			if got := boxByID(t, res, "n").y; math.Abs(got-tc.height*0.75) > 0.01 {
				t.Errorf("next block at %.2f, want %.2f", got, tc.height*0.75)
			}
		})
	}
}

// A spacer row after the last row with cells is kept too.
func TestTrailingSpacerRowIsKept(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><table id="t"><tr><td id="a">x</td></tr>`+
		`<tr style="height:40px"></tr></table></body></html>`, sheet(t, "table{border-spacing:0}td{padding:0}"))

	if got, cell := boxByID(t, res, "t").height, boxByID(t, res, "a").height; math.Abs(got-cell-30) > 0.01 {
		t.Fatalf("table %.2f, cell %.2f, want 30 more", got, cell)
	}
}

// A cell line holding only an inline-block still has the cell's line height, as
// in any block, so it shares a baseline with its neighbors.
func TestCellAtomicOnlyLineHasStrut(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0;font-size:16px;line-height:2"><table><tr>`+
		`<td id="a"><span style="display:inline-block;font-size:8px">x</span></td></tr></table>`+
		`<table><tr><td id="b"><span style="display:inline-block;font-size:8px">y</span></td><td>z</td></tr></table>`+
		`</body></html>`, sheet(t, "table{border-spacing:0}td{padding:0}"))

	if got := boxByID(t, res, "a").height; math.Abs(got-24) > 0.01 {
		t.Errorf("cell height %.2f, want the 24pt line", got)
	}

	baseline := map[string]float64{}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			baseline[op.Text] = op.Y
		}
	}

	if math.Abs(baseline["y"]-baseline["z"]) > 0.01 {
		t.Errorf("baselines %.2f and %.2f differ", baseline["y"], baseline["z"])
	}
}

// An inline-block with text sits on its own last baseline while a row is
// measured too, so the row is as tall as the box and no taller (Chrome 143).
func TestCellInlineBlockBaselineWhenMeasured(t *testing.T) {
	t.Parallel()

	badge := `<span style="display:inline-block;padding:3px 0 2px">PASS</span>`
	nested := `<span style="display:inline-block;padding:3px 0 2px"><div>PASS</div></span>`

	for _, content := range []string{badge, nested} {
		res := layoutHTML(t, `<html><body style="margin:0;line-height:16px"><table><tr>`+
			`<td id="a">`+content+`</td><td>text</td></tr></table></body></html>`,
			sheet(t, "table{border-spacing:0}td{padding:0}"))

		if got := boxByID(t, res, "a").height / 0.75; math.Abs(got-21) > 0.01 {
			t.Errorf("row height %.2fpx, want 21", got)
		}
	}
}
