package layout

import (
	"math"
	"testing"
)

// Width hints in a fixed table. The expected column widths are Chrome's for the
// same documents, in pt instead of px.
func TestFixedTableHintedColumnWidths(t *testing.T) {
	t.Parallel()

	const css = `body { margin: 0; } table { table-layout: fixed; border-spacing: 0; }
		td { padding: 0 10pt; height: 10pt; }`

	cases := map[string]struct {
		table string // style of the table
		cells []string
		want  []float64
	}{
		"percent adds padding": {"", []string{"width:25%", "width:25%", ""}, []float64{95, 95, 110}},
		"border-box percent": {
			"", []string{"width:25%;box-sizing:border-box", "width:75%;box-sizing:border-box"},
			[]float64{75, 225},
		},
		"percents overflow":   {"", []string{"width:25%", "width:75%"}, []float64{83.82, 216.18}},
		"percents underfill":  {"", []string{"width:10%", "width:30%"}, []float64{93.75, 206.25}},
		"only percents yield": {"", []string{"width:100pt", "width:75%"}, []float64{120, 180}},
		"points take the rest": {
			"", []string{"width:50pt", "width:10%", "width:30%"}, []float64{140, 50, 110},
		},
		"points underfill": {"", []string{"width:50pt", "width:100pt"}, []float64{110.53, 189.47}},
		"separate borders": {
			"border-collapse:separate", []string{"width:25%;border:.5pt solid", "width:25%;border:.5pt solid", ""},
			[]float64{96, 96, 108},
		},
		"collapsed borders": {
			"border-collapse:collapse", []string{"width:25%;border:1.5pt solid", "width:25%;border:1.5pt solid", "border:1.5pt solid"},
			[]float64{96.5, 96.5, 107},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			row := ""
			for _, cell := range tc.cells {
				row += `<td style="` + cell + `">x</td>`
			}

			width := "300pt"
			if name == "collapsed borders" {
				width = "301.5pt" // the outer half borders come off the columns' share
			}

			res := layoutHTML(t, `<body><table style="width:`+width+`;`+tc.table+`"><tr>`+row+`</tr></table></body>`,
				sheet(t, css))

			var got []float64

			for _, b := range res.boxes {
				if b.kind == boxKindCell {
					got = append(got, b.w)
				}
			}

			if len(got) != len(tc.want) {
				t.Fatalf("columns = %v, want %v", got, tc.want)
			}

			for i := range got {
				if math.Abs(got[i]-tc.want[i]) > 0.3 {
					t.Fatalf("columns = %v, want %v", got, tc.want)
				}
			}
		})
	}
}
