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
