package layout

import "testing"

// boxFill returns the first fill painted in the given gray.
func boxFill(t *testing.T, res *Result, gray float64) Op {
	t.Helper()

	for _, op := range res.Ops {
		if op.Kind == OpFillRect && approx(op.R, gray) && approx(op.G, gray) {
			return op
		}
	}

	t.Fatalf("no fill with gray %v in %d ops", gray, len(res.Ops))

	return Op{}
}

func TestAutoSizedControlsGetChromeSizes(t *testing.T) {
	t.Parallel()

	css := `input,textarea{background:#808080}`
	gray := 128.0 / 255

	for _, testCase := range []struct {
		html          string
		width, height float64 // Chrome's border box in px
	}{
		{`<input>`, 205, 21},
		{`<input size="8">`, 109, 21},
		{`<div><input style="display:block"></div>`, 205, 21},
		{`<div style="display:flex"><input></div>`, 205, 21},
		{`<input style="max-width:75pt">`, 108, 21},
		{`<input type="range">`, 129, 16},
	} {
		res := layoutHTML(t, `<html><body>`+testCase.html+`</body></html>`, sheet(t, css))
		got := boxFill(t, res, gray)

		if !approx(got.W, pxToPt(testCase.width)) || !approx(got.H, pxToPt(testCase.height)) {
			t.Errorf("%s: box %.2f x %.2f pt, want %.2f x %.2f",
				testCase.html, got.W, got.H, pxToPt(testCase.width), pxToPt(testCase.height))
		}
	}
}

func TestButtonInputsFitTheirLabel(t *testing.T) {
	t.Parallel()

	for _, html := range []string{
		`<input type="button" value="A long button label">`,
		`<input type="submit">`,
		`<table><tr><td><input type="reset"></td></tr></table>`,
	} {
		res := layoutHTML(t, `<html><body>`+html+`</body></html>`, nil)
		face := boxFill(t, res, 239.0/255)

		var label Op

		for _, op := range res.Ops {
			if op.Kind == OpText {
				label = op
			}
		}

		if label.Text == "" || label.X < face.X || label.X+label.W > face.X+face.W {
			t.Errorf("%s: label %q at %.2f+%.2f outside face %.2f+%.2f",
				html, label.Text, label.X, label.W, face.X, face.W)
		}
	}
}

func TestRangeProgressAndMeterPaintTracks(t *testing.T) {
	t.Parallel()

	for _, html := range []string{
		`<input type="range" min="0" max="10" value="0">`,
		`<progress></progress>`,
		`<meter value="0"></meter>`,
	} {
		res := layoutHTML(t, `<html><body>`+html+`</body></html>`, nil)
		if track := boxFill(t, res, 239.0/255); track.W <= 0 || track.H <= 0 {
			t.Errorf("%s: empty track %+v", html, track)
		}
	}
}

func TestTurnedControlKeepsPhysicalSides(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"vertical-rl", "sideways-lr"} {
		res := layoutHTML(t, `<html><body><div><input></div></body></html>`,
			sheet(t, `div{writing-mode:`+mode+`;height:400pt}
input{border:0 solid;border-top:8pt solid red;background:#808080;padding:0;min-height:200pt}`))
		face := boxFill(t, res, 128.0/255)

		if face.H < 200 {
			t.Errorf("%s: height %.2f ignores min-height", mode, face.H)
		}

		var found bool

		for _, op := range res.Ops {
			if op.Kind == OpLine && op.R == 1 {
				found = true

				if op.LineInset != LineInsetTop || op.H != 0 || !approx(op.Y, face.Y) || !approx(op.W, face.W) {
					t.Errorf("%s: top border %+v not on the top of %+v", mode, op, face)
				}
			}
		}

		if !found {
			t.Errorf("%s: no red border", mode)
		}
	}
}
