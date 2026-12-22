package layout

import (
	"strconv"
	"testing"
)

// Percentages on colspan cells of auto tables. The expected column widths are
// Chrome's for the same documents.
func TestAutoTableSpanningPercentWidths(t *testing.T) {
	t.Parallel()

	const css = `body { margin: 0; } table { border-spacing: 0; }
		td { padding: 0; height: 10pt; } i { display: block; height: 4pt; }`

	box := func(width int) string { return `<td><i style="width:` + strconv.Itoa(width) + `pt"></i></td>` }
	pct := func(span int, percent string, width int) string {
		return `<td colspan="` + strconv.Itoa(span) + `" style="width:` + percent +
			`"><i style="width:` + strconv.Itoa(width) + `pt"></i></td>`
	}
	row := func(cells ...string) string {
		out := "<tr>"
		for _, cell := range cells {
			out += cell
		}

		return out + "</tr>"
	}

	cases := map[string]struct {
		rows string
		last []float64 // column widths, read off the last row
	}{
		"even split": {
			row(pct(2, "80%", 10), box(10)) + row(box(10), box(10), box(10)),
			[]float64{20, 20, 10},
		},
		"by content": {
			row(pct(2, "60%", 10), box(10)) + row(box(60), box(20), box(10)),
			[]float64{60, 20, 53.33},
		},
		"one column has its own": {
			row(pct(2, "60%", 10), box(10)) + row(pct(1, "20%", 10), box(40), box(10)),
			[]float64{20, 40, 40},
		},
		"columns already ask for more": {
			row(pct(2, "30%", 10), box(10)) + row(pct(1, "25%", 10), pct(1, "25%", 10), box(10)),
			[]float64{10, 10, 20},
		},
		"nested spans": {
			row(pct(3, "90%", 10), box(10)) + row(pct(2, "40%", 10), box(10), box(10)) +
				row(box(10), box(10), box(10), box(10)),
			[]float64{20, 20, 50, 10},
		},
		"wide spanning content": {
			row(pct(2, "50%", 150), box(10)) + row(box(30), box(10), box(10)),
			[]float64{112.5, 37.5, 150},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<body><div style="width:400pt"><table>`+tc.rows+`</table></div></body>`,
				sheet(t, css))

			var got []float64

			for _, b := range res.boxes {
				if b.node != nil && b.node.Name == displayTable {
					for _, cell := range b.rows[len(b.rows)-1] {
						got = append(got, cell.w)
					}
				}
			}

			if len(got) != len(tc.last) {
				t.Fatalf("columns = %v, want %v", got, tc.last)
			}

			for i := range got {
				if diff := got[i] - tc.last[i]; diff > 0.05 || diff < -0.05 {
					t.Fatalf("columns = %.2f, want %.2f", got, tc.last)
				}
			}
		})
	}
}

// Percentages on colspan cells of tables with a given width, fixed and auto.
// The expected column widths are Chrome's.
func TestDefiniteTableSpanningWidths(t *testing.T) {
	t.Parallel()

	const css = `body { margin: 0; } table { width: 300pt; border-spacing: 0; }
		td { padding: 0; height: 10pt; } .fixed { table-layout: fixed; }`

	const three = `<tr><td>c</td><td>d</td><td>e</td></tr>`

	cases := map[string]struct {
		table string
		last  []float64 // column widths, read off the last row
	}{
		"fixed percent": {
			`<table class="fixed"><tr><td colspan="2" style="width:80%">a</td><td>b</td></tr>` + three + `</table>`,
			[]float64{120, 120, 60},
		},
		"fixed length": {
			`<table class="fixed"><tr><td colspan="2" style="width:250pt">a</td><td>b</td></tr>` + three + `</table>`,
			[]float64{125, 125, 50},
		},
		"fixed reads the first row": {
			`<table class="fixed"><tr><td>a</td><td>a</td><td>a</td></tr>` +
				`<tr><td colspan="2" style="width:80%">x</td><td>y</td></tr></table>`,
			[]float64{200, 100},
		},
		"auto layout": {
			`<table><tr><td colspan="2" style="width:60%">a</td><td>b</td></tr>` +
				`<tr><td><i style="display:block;width:10pt"></i></td>` +
				`<td><i style="display:block;width:170pt"></i></td><td>e</td></tr></table>`,
			[]float64{10, 170, 120},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<body>`+tc.table+`</body>`, sheet(t, css))

			var got []float64

			for _, b := range res.boxes {
				if b.node != nil && b.node.Name == displayTable {
					for _, cell := range b.rows[len(b.rows)-1] {
						got = append(got, cell.w)
					}
				}
			}

			if len(got) != len(tc.last) {
				t.Fatalf("columns = %v, want %v", got, tc.last)
			}

			for i := range got {
				if !withinPt(got[i], tc.last[i]) {
					t.Fatalf("columns = %.2f, want %.2f", got, tc.last)
				}
			}
		})
	}
}
