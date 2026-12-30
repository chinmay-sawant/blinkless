package layout

import (
	"math"
	"strings"
	"testing"
)

// A box around a grid is as wide as the grid's columns together, not as its
// widest item.
func TestGridIntrinsicWidth(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, grid, items string
		want              float64
	}{
		{"auto columns", "auto auto", "", 80},
		{"min-content", "min-content min-content", "", 80},
		{"minmax", "min-content minmax(0, auto)", "", 80},
		{"gap", "auto auto; column-gap: 10px", "", 90},
		{"padding", "auto auto; padding: 0 5px", "", 90},
		{"fixed", "100px auto", "", 160},
		{"fixed and empty", "100px auto 30px", "", 190},
		{"equal fr", "1fr 1fr", "", 120},
		{"uneven fr", "1fr 3fr", "", 80},
		{"percent", "50% auto", "", 80},
		{"one column", "auto", "", 60},
		{"rows", "auto auto", "<p><b></b></p><p><b></b></p>", 120},
		{"areas", `auto auto; grid-template-areas: "b a"; `, "", 80},
		{"span", "10px 10px", `<p style="grid-column: 1 / span 2"><b></b></p>`, 60},
		{"image alone", "auto", `<p><img width="70" height="9" style="width: 100%"></p>`, 70},
		{"image over two", "10px 10px", `<p style="grid-column: 1 / span 2"><img width="70" height="9" style="width: 100%"></p>`, 70},
		{"margin", "auto auto", `<p style="margin: 0 5px"><i></i></p>`, 90},
		{"absolute item", "auto auto", `<p style="position: absolute; width: 500px"></p>`, 80},
		{"column flow", "auto; grid-auto-flow: column", "", 80},
	} {
		items := `<p><i></i></p><p><b></b></p>` + test.items

		for _, body := range []struct{ kind, html string }{
			{"inline-block", `<div style="display: inline-block"><section>` + items + `</section></div>`},
			{"inline-flex", `<div style="display: inline-flex"><section>` + items + `</section></div>`},
			{"float", `<div style="float: left"><section>` + items + `</section></div>`},
			{"inline-grid", `<div style="float: left"><section style="display: inline-grid">` + items + `</section></div>`},
			{"nested", `<div style="float: left"><ul><section>` + items + `</section></ul></div>`},
		} {
			if strings.Contains(test.items, "<img") && strings.Contains(body.html, "float") {
				continue // a float with an image has a width rule of its own
			}

			t.Run(test.name+" in "+body.kind, func(t *testing.T) {
				t.Parallel()

				res := layoutHTML(t, body.html, sheet(t, `body, p, ul { margin: 0; padding: 0 } section { display: grid; grid-template-columns: `+
					test.grid+` } i, b { display: inline-block; width: 20px; height: 9px } b { width: 60px }`))
				if got := findBox(t, res, "div").w / 0.75; math.Abs(got-test.want) > 0.1 {
					t.Errorf("width %v, want %v", got, test.want)
				}
			})
		}
	}
}
