package layout

import (
	"math"
	"testing"
)

// Auto columns take the width of their content first. What is left goes to
// them only when justify-content does not place it.
func TestGridAutoColumnsSizeToContent(t *testing.T) {
	t.Parallel()

	const small, large = 20.0, 60.0 // the content of the two columns, px

	for _, test := range []struct {
		columns, justify string
		first, second    float64
	}{
		{"auto auto", "normal", 80, 120},
		{"auto auto", "center", small, large},
		{"auto auto", "space-between", small, large},
		{"min-content auto", "normal", small, 180},
		{"min-content minmax(0, auto)", "normal", small, 180},
		{"min-content minmax(0, auto)", "center", small, large},
		{"min-content min-content", "normal", small, large},
		{"max-content max-content", "normal", small, large},
		{"auto 1fr", "normal", small, 180},
		{"auto 100px", "normal", 100, 100},
		{"auto 100px", "end", small, 100},
		{"minmax(50px, auto) auto", "center", 50, large},
	} {
		t.Run(test.columns+" "+test.justify, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<div><p><i></i></p><section><b></b></section></div>`, sheet(t,
				`body, p { margin: 0 } div { display: grid; width: 200px; grid-template-columns: `+test.columns+
					`; justify-content: `+test.justify+` } i, b { display: inline-block; width: 20px; height: 9px } b { width: 60px }`))

			got := [2]float64{findBox(t, res, "p").w / 0.75, findBox(t, res, "section").w / 0.75}
			if math.Abs(got[0]-test.first) > 0.1 || math.Abs(got[1]-test.second) > 0.1 {
				t.Errorf("columns %v, want %v and %v", got, test.first, test.second)
			}
		})
	}
}

// An item over several columns has its share in their content too.
func TestGridAutoColumnsUnderSpans(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, columns, items string
		want                 float64
	}{
		{"alone", "auto auto", `<h1><b></b><b></b></h1>`, 120},
		{"over small items", "auto auto", `<h1><b></b><b></b></h1><p><i></i></p><p><i></i></p>`, 120},
		{"over large items", "auto auto", `<h1><i></i></h1><p><b></b></p><p><b></b></p>`, 120},
		{"gap", "auto auto; column-gap: 10px", `<h1><b></b><b></b></h1>`, 120},
		{"beside a fixed column", "50px auto", `<h1><b></b><b></b></h1>`, 120},
		{"max-content", "max-content auto", `<h1><b></b><b></b></h1>`, 120},
		{"min-content only", "min-content 80px", `<h1><i></i></h1>`, 80},
		{"image", "auto auto", `<h1><img width="60" height="9" style="width: 100%"></h1>`, 60},
		{"wider than the grid", "auto auto", `<h1><b></b><b></b><b></b><b></b></h1>`, 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<div>`+test.items+`</div>`, sheet(t,
				`body, p, h1 { margin: 0 } h1 { grid-column: 1 / span 2 } div { display: grid; width: 200px; justify-content: center; grid-template-columns: `+
					test.columns+` } i, b { display: inline-block; width: 20px; height: 9px } b { width: 60px }`))
			if got := findBox(t, res, "h1").w / 0.75; math.Abs(got-test.want) > 0.1 {
				t.Errorf("width %v, want %v", got, test.want)
			}
		})
	}
}
