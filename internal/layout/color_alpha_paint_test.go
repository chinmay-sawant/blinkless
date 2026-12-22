package layout

import "testing"

// Decoration colors, text stroke colors and borders keep the alpha of their
// color, and currentColor (the initial border color) follows color.
func TestDecorationStrokeAndBorderColorAlpha(t *testing.T) {
	t.Parallel()

	red, green := [3]float64{1, 0, 0}, [3]float64{0, 1, 0}
	cases := map[string]struct {
		style string
		color [3]float64
		alpha float64
	}{
		"decoration longhand":     {"text-decoration:underline;text-decoration-color:rgba(255,0,0,.3)", red, 0.3},
		"decoration shorthand":    {"text-decoration:underline rgba(255,0,0,.3)", red, 0.3},
		"decoration currentcolor": {"text-decoration:underline currentColor;color:rgba(255,0,0,.3)", red, 0.3},
		"border shorthand":        {"border:2px solid rgba(255,0,0,.3)", red, 0.3},
		"border color":            {"border:2px solid;border-color:rgba(255,0,0,.3)", red, 0.3},
		"border side color":       {"border:2px solid;border-top-color:#0f0;border-color:rgba(255,0,0,.3)", red, 0.3},
		"border currentcolor":     {"border:2px solid currentColor;color:rgba(255,0,0,.3)", red, 0.3},
		"border initial color":    {"border:2px solid;color:rgba(255,0,0,.3)", red, 0.3},
		"border longhands":        {"border-style:solid;border-width:2px;color:#0f0", green, 1},
		"border mixed widths":     {"border-style:solid;border-width:2px 4px;color:rgba(255,0,0,.3)", red, 0.3},
		"border dashed":           {"border:2px dashed rgba(255,0,0,.3)", red, 0.3},
		"border rounded":          {"border:2px solid rgba(255,0,0,.3);border-radius:6px", red, 0.3},
		"border rounded mixed":    {"border:solid rgba(255,0,0,.3);border-width:2px 6px;border-radius:9px", red, 0.3},
		"border double":           {"border:6px double rgba(255,0,0,.3)", red, 0.3},
	}

	for name, tc := range cases {
		res := layoutHTML(t, `<html><body style="margin:0"><div style="`+tc.style+`">hi</div></body></html>`)
		painted := 0

		for _, op := range res.Ops {
			if op.Kind == OpText {
				continue
			}

			painted++

			if got := [3]float64{op.R, op.G, op.B}; got != tc.color || !closeTo(op.Opacity(), tc.alpha) {
				t.Errorf("%s: kind %v color %v alpha %.3f, want %v %.3f", name, op.Kind, got, op.Opacity(), tc.color, tc.alpha)
			}
		}

		if painted == 0 {
			t.Errorf("%s: nothing painted", name)
		}
	}

	for name, markup := range map[string]string{
		"table":    `<table style="border-collapse:collapse"><tr><td style="border:2px solid rgba(255,0,0,.3)">a</td><td style="border:2px solid rgba(255,0,0,.3)">b</td></tr></table>`,
		"inline":   `<span style="border:2px solid rgba(255,0,0,.3)">a</span>`,
		"inherit":  `<div style="color:blue;border:2px solid"><div style="border:inherit;color:rgba(255,0,0,.3)">a</div></div>`,
		"hr":       `<hr style="border:0;border-top:2px solid rgba(255,0,0,.3)">`,
		"collapse": `<table style="border-collapse:collapse;color:rgba(255,0,0,.3)"><tr><td style="border:2px solid">a</td></tr></table>`,
	} {
		res := layoutHTML(t, `<html><body style="margin:0">`+markup+`</body></html>`)
		faded := 0

		for _, op := range res.Ops {
			if op.Kind != OpText && op.R == 1 && op.G == 0 && op.B == 0 && closeTo(op.Opacity(), 0.3) {
				faded++
			} else if op.Kind != OpText && op.R == 1 && op.G == 0 {
				t.Errorf("%s: opaque red op kind %v", name, op.Kind)
			}
		}

		if faded == 0 {
			t.Errorf("%s: no translucent border ops", name)
		}
	}

	res := layoutHTML(t, `<p style="-webkit-text-stroke:2px rgba(255,0,0,.3)">hi</p>`)
	for _, op := range opsOfKind(res, OpText) {
		if got := op.TextStrokeAlpha(); !closeTo(got, 0.3) || op.Opacity() != 1 {
			t.Errorf("stroke alpha %.3f fill %.3f, want 0.3 and 1", got, op.Opacity())
		}
	}
}
