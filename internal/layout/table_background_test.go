package layout

import "testing"

// Backgrounds of a table, a row group, a row and a cell. A row or row group
// paints only behind cells but sizes its picture against its own box, as
// Chrome does.
func TestTableBackgroundLayers(t *testing.T) {
	t.Parallel()

	const css = `body { margin: 0; } table { width: 100pt; border-spacing: 4pt; }
		td { padding: 0; height: 10pt; }
		.g { background: linear-gradient(to right, red, blue); }`

	cells := `<td>a</td><td>b</td>`

	cases := map[string]struct {
		table string
		// left edge and width of each gradient op
		want [][2]float64
	}{
		"table": {`<table class="g"><tr>` + cells + `</tr></table>`, [][2]float64{{0, 100}}},
		"row": {
			`<table><tr class="g">` + cells + `</tr></table>`,
			[][2]float64{{4, 44}, {52, 44}},
		},
		"row group": {
			`<table><tbody class="g"><tr>` + cells + `</tr></tbody></table>`,
			[][2]float64{{4, 44}, {52, 44}},
		},
		"cell": {`<table><tr><td class="g">a</td><td>b</td></tr></table>`, [][2]float64{{4, 44}}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<body>`+tc.table+`</body>`, sheet(t, css))

			var got [][2]float64

			for _, op := range res.Ops {
				if op.Kind == OpImage && op.IsBackground {
					got = append(got, [2]float64{op.X, op.W})
				}
			}

			if len(got) != len(tc.want) {
				t.Fatalf("gradient ops = %v, want %v", got, tc.want)
			}

			for i := range got {
				if !withinPt(got[i][0], tc.want[i][0]) || !withinPt(got[i][1], tc.want[i][1]) {
					t.Fatalf("gradient ops = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// A row group colour shows behind the cells of rows that have none.
func TestTableRowGroupColor(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<table><thead style="background:#0f0"><tr><th>h</th></tr></thead>`+
		`<tbody style="background:#f00"><tr><td>a</td></tr><tr style="background:#00f"><td>b</td></tr></tbody></table>`)

	var got [][3]float64

	for _, op := range res.Ops {
		if op.Kind == OpFillRect {
			got = append(got, [3]float64{op.R, op.G, op.B})
		}
	}

	want := [][3]float64{{0, 1, 0}, {1, 0, 0}, {0, 0, 1}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("fills = %v, want %v", got, want)
	}
}

func withinPt(a, b float64) bool { return a-b < 0.05 && b-a < 0.05 }
