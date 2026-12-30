package layout

import (
	"math"
	"testing"
)

// The text of an inline-flex or inline-grid is on the line of the text beside
// it.
func TestInlineFlexBaseline(t *testing.T) {
	t.Parallel()

	for _, box := range []string{
		"", "padding: 4px", "padding-bottom: 20px", "height: 60px; align-items: center",
		"border: 3px solid", "margin-top: 7px", "align-items: baseline",
	} {
		for _, display := range []string{"inline-block", "inline-flex", "inline-grid"} {
			for _, inner := range []string{"<b>inner</b>", "inner", "<b>inner</b><u>small</u>", "<b>inner<br>second</b>"} {
				if (display == "inline-block" && inner == "<b>inner<br>second</b>") || (display == "inline-grid" && inner == "inner") {
					continue // the last line counts there, and a grid draws no bare text
				}

				t.Run(display+" "+box+" "+inner, func(t *testing.T) {
					t.Parallel()

					res := layoutHTML(t, `<div>outer<p>`+inner+`</p></div>`, sheet(t,
						`body { margin: 0; font-size: 16px; line-height: 20px } b, u { font-weight: 400; text-decoration: none } p { margin: 0; display: `+
							display+`; `+box+` }`))
					if outer, in := textLine(t, res, "outer"), textLine(t, res, "inner"); math.Abs(outer-in) > 0.1 {
						t.Errorf("text at %v beside %v", in/0.75, outer/0.75)
					}
				})
			}
		}
	}
}

// Without text the first item stands on the line with its bottom edge.
func TestInlineFlexBaselineIcon(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<div>outer<p><i></i><b>label</b></p></div>`, sheet(t,
		`body { margin: 0; font-size: 16px; line-height: 20px } p { margin: 0; display: inline-flex; align-items: center; height: 60px } i { width: 10px; height: 10px }`))
	icon := findBox(t, res, "i")

	if got, want := textLine(t, res, "outer"), icon.y+icon.height; math.Abs(got-want) > 0.1 {
		t.Errorf("text at %v, the icon ends at %v", got/0.75, want/0.75)
	}
}

func textLine(t *testing.T, res *Result, text string) float64 {
	t.Helper()

	for _, op := range res.Ops {
		if op.Text == text {
			return op.Y
		}
	}

	t.Fatalf("no text %q", text)

	return 0
}
