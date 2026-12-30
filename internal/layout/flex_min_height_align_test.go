package layout

import (
	"math"
	"testing"
)

// The only line of a flex row is as tall as the container's min-height, so its
// items are aligned and stretched in all of it.
func TestFlexRowMinHeightAlign(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, container, item string
		top, height, outer    float64
	}{
		{"center", "min-height: 60px; align-items: center", "height: 20px", 20, 20, 60},
		{"end", "min-height: 60px; align-items: flex-end", "height: 20px", 40, 20, 60},
		{"start", "min-height: 60px; align-items: flex-start", "height: 20px", 0, 20, 60},
		{"stretch", "min-height: 60px", "", 0, 60, 60},
		{"align-self", "min-height: 60px", "height: 20px; align-self: center", 20, 20, 60},
		{"auto margins", "min-height: 60px", "height: 20px; margin: auto 0", 20, 20, 60},
		{"border-box", "min-height: 60px; padding: 10px 0; box-sizing: border-box; align-items: center", "height: 20px", 20, 20, 60},
		{"content-box", "min-height: 60px; padding: 10px 0; align-items: center", "height: 20px", 30, 20, 80},
		{"taller item", "min-height: 60px; align-items: center", "height: 90px", 0, 90, 90},
		{"taller content", "min-height: 60px", "padding-top: 90px", 0, 90, 90},
		{"height wins", "min-height: 60px; height: 100px; align-items: center", "height: 20px", 40, 20, 100},
		{"no min-height", "align-items: center", "height: 20px", 0, 20, 20},
	} {
		for _, display := range []string{"flex", "inline-flex"} {
			for _, second := range []string{"", "<i></i>"} {
				t.Run(test.name+" "+display+second, func(t *testing.T) {
					t.Parallel()

					res := layoutHTML(t, `<div><p></p>`+second+`</div>`, sheet(t,
						`body, p { margin: 0 } i { width: 9px; height: 10px } p { width: 9px; `+test.item+` } div { display: `+
							display+`; `+test.container+` }`))
					outer, item := findBox(t, res, "div"), findBox(t, res, "p")

					for _, pair := range [][2]float64{
						{(item.y - outer.y) / 0.75, test.top}, {item.height / 0.75, test.height}, {outer.height / 0.75, test.outer},
					} {
						if math.Abs(pair[0]-pair[1]) > 0.1 {
							t.Fatalf("item at %v, %v high in %v, want %v, %v and %v", (item.y-outer.y)/0.75,
								item.height/0.75, outer.height/0.75, test.top, test.height, test.outer)
						}
					}
				})
			}
		}
	}
}
