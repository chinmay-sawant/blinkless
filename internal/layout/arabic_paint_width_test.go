package layout

import (
	"math"
	"testing"
)

// Each painted Arabic word must be as wide as the same word alone, joined,
// wherever bidi reordering moved its space. Letter spacing does not apply.
func TestArabicPaintWidthMatchesJoinedMeasure(t *testing.T) {
	t.Parallel()

	widths := func(body string) map[string]float64 {
		res := layoutHTML(t, `<html><body style="margin:0;font:16pt 'DejaVu Sans'">`+body+`</body></html>`)
		out := map[string]float64{}

		for _, op := range opsOfKind(res, OpText) {
			out[op.Text] = op.W
		}

		return out
	}

	const word = "\u0627\u0644\u0639\u0631\u0628\u064a"

	alone := widths(`<div dir="rtl">` + word + `</div>`)[word]

	for _, style := range []string{"", "letter-spacing:4pt"} {
		got := widths(`<div dir="rtl" style="` + style + `">` + word + " " + word + `</div>`)

		for text, w := range got {
			space := 0.0
			if text != word {
				space = 0.318 * 16 // a DejaVu space
			}

			if math.Abs(w-alone-space) > 4 {
				t.Errorf("%q: %q is %.1fpt wide, the word alone %.1fpt", style, text, w, alone)
			}
		}
	}
}
