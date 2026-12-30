package layout

import (
	"math"
	"strings"
	"testing"
)

// The margins of an icon are part of the width of a box sized by its content.
func TestIconMarginsInContentWidth(t *testing.T) {
	t.Parallel()

	const label = `<b></b>`

	for _, test := range []struct {
		name, icon string
		want       float64
	}{
		{"svg", `<svg width="16" height="16" style="margin-right: 8px"></svg>`, 54},
		{"img", `<img width="16" height="16" style="margin-right: 8px">`, 54},
		{"both sides", `<img width="16" height="16" style="margin: 0 8px 0 4px">`, 58},
		{"negative", `<svg width="16" height="16" style="margin-right: -6px"></svg>`, 40},
		{"none", `<svg width="16" height="16"></svg>`, 46},
		{"vertical only", `<svg width="16" height="16" style="margin: 9px 0"></svg>`, 46},
		{"checkbox", `<input type="checkbox" style="margin: 0 8px; width: 16px; height: 16px">`, 62},
	} {
		for _, box := range []string{"float: left", "display: inline-block", "position: absolute"} {
			if strings.HasPrefix(test.icon, "<img") && box != "display: inline-block" {
				continue // sized by the image alone, for thumbnails with a caption
			}

			t.Run(test.name+" "+box, func(t *testing.T) {
				t.Parallel()

				res := layoutHTML(t, `<div style="`+box+`">`+test.icon+label+`</div>`,
					sheet(t, `body { margin: 0 } b { display: inline-block; width: 30px; height: 9px }`))
				if got := findBox(t, res, "div").w / 0.75; math.Abs(got-test.want) > 0.1 {
					t.Errorf("width %v, want %v", got, test.want)
				}
			})
		}
	}
}

// An image measured by itself gets its margins from whoever asked, once.
func TestIconMarginsCountOnce(t *testing.T) {
	t.Parallel()

	for _, display := range []string{"inline-flex", "inline-grid; grid-template-columns: auto"} {
		res := layoutHTML(t, `<div style="float: left"><p style="display: `+display+
			`"><img width="16" height="16" style="margin: 0 8px"></p></div>`, sheet(t, `body, p { margin: 0 }`))
		if got := findBox(t, res, "p").w / 0.75; math.Abs(got-32) > 0.1 {
			t.Errorf("%s: width %v, want 32", display, got)
		}
	}
}
