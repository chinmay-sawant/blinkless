package layout

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

func TestNestedListUARules(t *testing.T) {
	t.Parallel()

	// Lines of a nested list are evenly spaced, as in browsers.
	for _, outer := range []string{"ul", "ol", "menu", "dir", "dl"} {
		for _, inner := range []string{"ul", "ol", "menu", "dir", "dl"} {
			src := "<" + outer + "><li>a<" + inner + "><li>b</li></" + inner + "></li><li>c</li></" + outer + ">"
			res := layoutHTML(t, src)

			y := map[string]float64{}
			for _, op := range res.Ops {
				if op.Kind == OpText {
					y[op.Text] = op.Y
				}
			}

			if gap := (y["b"] - y["a"]) - (y["c"] - y["b"]); math.Abs(gap) > 0.01 || y["b"] <= y["a"] {
				t.Errorf("%s in %s: uneven lines a=%v b=%v c=%v", inner, outer, y["a"], y["b"], y["c"])
			}
		}
	}

	// An author rule still beats the nesting rules.
	sheet, err := css.Parse("@layer base { ul { margin: 20px 0 } }")
	if err != nil {
		t.Fatal(err)
	}

	plain := layoutHTML(t, "<ul><li>a<ul><li>b</li></ul></li></ul>")
	styled := layoutHTML(t, "<ul><li>a<ul><li>b</li></ul></li></ul>", sheet)

	if lastTextY(styled) <= lastTextY(plain) {
		t.Errorf("author margin lost: styled %v, plain %v", lastTextY(styled), lastTextY(plain))
	}
}

func lastTextY(res *Result) (y float64) {
	for _, op := range res.Ops {
		if op.Kind == OpText {
			y = max(y, op.Y)
		}
	}

	return y
}
