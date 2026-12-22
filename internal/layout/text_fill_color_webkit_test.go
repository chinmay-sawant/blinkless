package layout

import "testing"

// -webkit-text-fill-color paints the glyphs and, as in Chrome, their
// decoration lines. Borders keep following color, and the fill inherits over a
// child's color.
func TestWebkitTextFillColorLeavesColorAlone(t *testing.T) {
	t.Parallel()

	red, blue := [3]float64{1, 0, 0}, [3]float64{0, 0, 1}
	cases := map[string]struct {
		body   string
		text   [3]float64
		border [3]float64
	}{
		"same element":  {`<u style="color:red;-webkit-text-fill-color:blue">hi</u>`, blue, red},
		"inherited":     {`<div style="-webkit-text-fill-color:blue"><u style="color:red">hi</u></div>`, blue, red},
		"reset":         {`<div style="-webkit-text-fill-color:blue"><u style="color:red;-webkit-text-fill-color:currentcolor">hi</u></div>`, red, red},
		"inherit":       {`<div style="-webkit-text-fill-color:blue"><u style="color:red;-webkit-text-fill-color:inherit">hi</u></div>`, blue, red},
		"list marker":   {`<ul style="color:red;-webkit-text-fill-color:blue"><li><u>hi</u></li></ul>`, blue, red},
		"order swapped": {`<u style="-webkit-text-fill-color:blue;color:red">hi</u>`, blue, red},
		"border":        {`<div style="border-bottom:2px solid;color:red;-webkit-text-fill-color:blue">hi</div>`, blue, red},
	}

	for name, tc := range cases {
		res := layoutHTML(t, `<html><body style="margin:0">`+tc.body+`</body></html>`)

		for _, op := range res.Ops {
			got := [3]float64{op.R, op.G, op.B}
			want := tc.text

			if name == "border" && op.Kind == OpLine {
				want = tc.border
			}

			if (op.Kind == OpText || op.Kind == OpBullet || op.Kind == OpLine) && got != want {
				t.Errorf("%s: kind %v color %v, want %v", name, op.Kind, got, want)
			}
		}
	}

	res := layoutHTML(t, `<u style="color:red;-webkit-text-fill-color:transparent">hi</u>`)
	for _, op := range res.Ops {
		if op.Opacity() > 0.01 {
			t.Errorf("transparent fill: kind %v opacity %.3f, want 0", op.Kind, op.Opacity())
		}
	}
}
