package layout

import "testing"

type mathText struct{ x, y, size float64 }

func mathTexts(t *testing.T, body string) map[string]mathText {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0;font-size:16px"><div style="width:400px">`+body+`</div></body></html>`)
	out := map[string]mathText{}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			out[op.Text] = mathText{op.X, op.Y, op.Size}
		}
	}

	return out
}

func TestMathMLFractionStacksWithBar(t *testing.T) {
	t.Parallel()

	got := mathTexts(t, `<math><mfrac><mi>b</mi><mi>c</mi></mfrac></math>`)
	if got["b"].y >= got["c"].y {
		t.Fatalf("numerator must sit above denominator: b.y=%.1f c.y=%.1f", got["b"].y, got["c"].y)
	}

	normal := mathTexts(t, `<math style="math-style:normal"><mfrac><mi>b</mi><mi>c</mi></mfrac></math>`)
	if normal["b"].size <= got["b"].size {
		t.Fatalf("normal style fraction parts (%.2f) must be larger than compact (%.2f)", normal["b"].size, got["b"].size)
	}
}

func TestMathMLDepthScalesFontAndScriptsRise(t *testing.T) {
	t.Parallel()

	flat := mathTexts(t, `<math><mi>x</mi><mo>+</mo><mrow><mi>y</mi></mrow></math>`)
	deep := mathTexts(t, `<math><mi>x</mi><mo>+</mo><mrow style="math-depth:2;font-size:math"><mi>y</mi></mrow></math>`)

	if deep["y"].size >= flat["y"].size*0.6 {
		t.Fatalf("math-depth 2 font %.2f should be about half of %.2f", deep["y"].size, flat["y"].size)
	}

	sup := mathTexts(t, `<math><msup><mi>x</mi><mn>2</mn></msup></math>`)
	if sup["2"].y >= sup["x"].y+sup["x"].size*0.2 {
		t.Fatalf("superscript must sit higher than the base: 2.y=%.1f x.y=%.1f", sup["2"].y, sup["x"].y)
	}

	compact := mathTexts(t, `<math style="math-shift:compact"><msup><mi>x</mi><mn>2</mn></msup></math>`)
	if compact["2"].y <= sup["2"].y {
		t.Fatalf("compact math-shift must lower the superscript: %.2f vs %.2f", compact["2"].y, sup["2"].y)
	}
}

func TestMathMLSubSupStacksVertically(t *testing.T) {
	t.Parallel()

	got := mathTexts(t, `<math><msubsup><mi>x</mi><mn>0</mn><mn>2</mn></msubsup></math>`)
	base, sub, sup := got["x"], got["0"], got["2"]
	if base.size == 0 || sub.size == 0 || sup.size == 0 {
		t.Fatalf("missing msubsup glyphs: %+v", got)
	}
	if sub.x <= base.x || sup.x <= base.x {
		t.Fatalf("scripts must sit to the right of base: base.x=%.2f sub.x=%.2f sup.x=%.2f", base.x, sub.x, sup.x)
	}
	if absDiff(sub.x, sup.x) > 2.0 {
		t.Fatalf("subscript and superscript must share x column (stacked, not side-by-side): sub.x=%.2f sup.x=%.2f", sub.x, sup.x)
	}
	if sup.y >= sub.y {
		t.Fatalf("superscript must sit above subscript: sup.y=%.2f sub.y=%.2f", sup.y, sub.y)
	}
}

func TestMathMLSqrtAndMrootDrawRadicalAndOverbar(t *testing.T) {
	t.Parallel()

	sqrtRes := layoutHTML(t, `<html><body style="margin:0;font-size:16px"><div style="width:400px"><math><msqrt><mi>x</mi><mo>+</mo><mn>1</mn></msqrt></math></div></body></html>`)
	sqrtLines := opsOfKind(sqrtRes, OpLine)
	if len(sqrtLines) < 4 {
		t.Fatalf("expected 4 radical stroke lines for msqrt, got %d", len(sqrtLines))
	}
	// Last line is the horizontal overbar spanning above the radicand.
	overbar := sqrtLines[len(sqrtLines)-1]
	if absDiff(overbar.Y, overbar.H) > 0.1 || overbar.W <= overbar.X+5 {
		t.Fatalf("expected horizontal overbar spanning radicand, got (%.2f,%.2f)->(%.2f,%.2f)", overbar.X, overbar.Y, overbar.W, overbar.H)
	}

	mrootRes := layoutHTML(t, `<html><body style="margin:0;font-size:16px"><div style="width:400px"><math><mroot><mi>x</mi><mn>3</mn></mroot></math></div></body></html>`)
	mrootLines := opsOfKind(mrootRes, OpLine)
	if len(mrootLines) < 4 {
		t.Fatalf("expected 4 radical stroke lines for mroot, got %d", len(mrootLines))
	}
	texts := map[string]Op{}
	for _, op := range mrootRes.Ops {
		if op.Kind == OpText {
			texts[op.Text] = op
		}
	}
	if texts["3"].X >= texts["x"].X {
		t.Fatalf("mroot index '3' (x=%.2f) must sit to the left of radicand 'x' (x=%.2f)", texts["3"].X, texts["x"].X)
	}
	if texts["3"].Size >= texts["x"].Size {
		t.Fatalf("mroot index '3' (size=%.2f) must be smaller than radicand 'x' (size=%.2f)", texts["3"].Size, texts["x"].Size)
	}
}
