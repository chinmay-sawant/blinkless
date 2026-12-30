package layout

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// A box that is as wide as its content counts all of it, not only its widest
// image. A figcaption still wraps under its picture.
func TestShrinkToFitWithImage(t *testing.T) {
	t.Parallel()

	const icon = `<img src="i.png" width="20" height="20">`

	const bar = `<div style="width: 200px; height: 10px"></div>`

	for _, box := range []string{"float: left", "float: right", "position: absolute", "position: fixed; right: 10px"} {
		for _, tc := range []struct {
			name, content string
			want          float64
		}{
			{"image alone", icon, 20},
			{"images in a row", icon + icon + icon, 60},
			{"image in a wide block", `<div style="width: 200px">` + icon + `</div>`, 200},
			{"image above a wide block", icon + bar, 200},
			{"image deep inside", `<div><p>` + icon + `</p></div>` + bar, 200},
			{"wide image", `<img src="i.png" width="300" height="20">` + bar, 300},
			{"caption", icon + `<figcaption>` + bar + `</figcaption>`, 20},
			{"nested caption", `<div>` + icon + `<figcaption>words that wrap</figcaption></div>`, 20},
		} {
			t.Run(box+"/"+tc.name, func(t *testing.T) {
				t.Parallel()

				root, err := html.Parse(`<html><body><section>` + tc.content + `</section></body></html>`)
				if err != nil {
					t.Fatal(err)
				}

				res, err := Layout(root, Options{
					Width: 600, Height: 600,
					Sheets: []*css.Stylesheet{sheet(t, `body, p { margin: 0; font-size: 0 } section { `+box+` }`)},
				})
				if err != nil {
					t.Fatal(err)
				}

				if got := findBox(t, res, "section").w / 0.75; math.Abs(got-tc.want) > 0.1 {
					t.Errorf("width = %.1fpx, want %.1fpx", got, tc.want)
				}
			})
		}
	}
}
