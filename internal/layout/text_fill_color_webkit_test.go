package layout

import "testing"

// -webkit-text-fill-color paints the glyphs only: underlines, outlines and
// borders keep following color, and the fill inherits over a child's color.
func TestWebkitTextFillColorLeavesColorAlone(t *testing.T) {
	t.Parallel()

	red, blue := [3]float64{1, 0, 0}, [3]float64{0, 0, 1}
	cases := map[string]struct {
		body string
		text [3]float64
		line [3]float64
	}{
		"same element":  {`<u style="color:red;-webkit-text-fill-color:blue">hi</u>`, blue, red},
		"transparent":   {`<u style="color:red;-webkit-text-fill-color:transparent">hi</u>`, red, red},
		"inherited":     {`<div style="-webkit-text-fill-color:blue"><u style="color:red">hi</u></div>`, blue, red},
		"reset":         {`<div style="-webkit-text-fill-color:blue"><u style="color:red;-webkit-text-fill-color:currentcolor">hi</u></div>`, red, red},
		"inherit":       {`<div style="-webkit-text-fill-color:blue"><u style="color:red;-webkit-text-fill-color:inherit">hi</u></div>`, blue, red},
		"list marker":   {`<ul style="color:red;-webkit-text-fill-color:blue"><li><u>hi</u></li></ul>`, blue, red},
		"order swapped": {`<u style="-webkit-text-fill-color:blue;color:red">hi</u>`, blue, red},
	}

	for name, tc := range cases {
		res := layoutHTML(t, `<html><body style="margin:0">`+tc.body+`</body></html>`)

		for _, op := range res.Ops {
			got := [3]float64{op.R, op.G, op.B}

			switch op.Kind {
			case OpText:
				if op.Opacity() > 0.5 && got != tc.text {
					t.Errorf("%s: text %q color %v, want %v", name, op.Text, got, tc.text)
				}

				if name == "transparent" && op.Opacity() > 0.01 {
					t.Errorf("%s: text opacity %.3f, want 0", name, op.Opacity())
				}
			case OpBullet:
				if got != tc.text {
					t.Errorf("%s: marker color %v, want %v", name, got, tc.text)
				}
			case OpLine:
				if got != tc.line || op.Opacity() != 1 {
					t.Errorf("%s: line color %v opacity %.3f, want %v opaque", name, got, op.Opacity(), tc.line)
				}
			}
		}
	}
}
