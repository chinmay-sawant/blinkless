package layout

import "testing"

func TestBlockBottomMarginBeforeInlineText(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h"><div class="b"></div>text</div>`,
		`.h { background: #f00; } .b { height: 10pt; margin: 4pt 0; }`)

	// The top margin collapses through .h, as in browsers.
	wantRect(t, redRect(t, res), 0, 4, testViewport, 26)
}

func TestBlockPseudoBottomMarginBeforeInlineText(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h">text</div>`,
		`.h { background: #f00; } .h::before { content: ""; display: block; height: 10pt; margin-bottom: 6pt; }`)

	wantRect(t, redRect(t, res), 0, 0, testViewport, 28)
}

// endX is where the text op that holds s ends.
func endX(t *testing.T, res *Result, s string) float64 {
	t.Helper()

	got := textOp(t, res, s)

	return got.X + got.W
}

func TestAbsoluteStaticPositionFollowsInlineText(t *testing.T) {
	t.Parallel()

	cases := map[string][2]string{
		"element at end":  {`<div>word<span class="a">X</span></div>`, `.a { position: absolute; }`},
		"element between": {`<div>word<span class="a">X</span> tail</div>`, `.a { position: absolute; }`},
		"nested":          {`<div><b>word<span class="a">X</span></b></div>`, `.a { position: absolute; }`},
		"after on block":  {`<div class="h">word</div>`, `.h::after { content: "X"; position: absolute; }`},
		"after on inline": {`<div><span class="h">word</span> tail</div>`, `.h::after { content: "X"; position: absolute; }`},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutPseudo(t, c[0], c[1])
			word, abs := textOp(t, res, "word"), textOp(t, res, "X")

			if !near(abs.X, endX(t, res, "word")) || !near(abs.Y, word.Y) {
				t.Errorf("X at (%.2f, %.2f), want (%.2f, %.2f): %q",
					abs.X, abs.Y, endX(t, res, "word"), word.Y, opText(res))
			}

			for _, paintOp := range res.Ops {
				if paintOp.Kind == OpText && !near(paintOp.Y, word.Y) {
					t.Errorf("%q left the line: y %.2f, want %.2f", paintOp.Text, paintOp.Y, word.Y)
				}
			}
		})
	}
}

func TestAbsoluteBlockStaticPositionStartsNextLine(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h">word</div>`,
		`.h::after { content: "X"; display: block; position: absolute; }`)

	word, abs := textOp(t, res, "word"), textOp(t, res, "X")
	if !near(abs.X, 0) || !near(abs.Y, word.Y+12) {
		t.Errorf("X at (%.2f, %.2f), want (0, %.2f)", abs.X, abs.Y, word.Y+12)
	}
}

func TestAbsoluteUsesPositionedInlineAncestor(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div>host <span class="t">word</span></div>`,
		`.t { position: relative; }
		.t::after { content: ""; position: absolute; left: 0; top: -10pt; width: 5pt; height: 4pt; background: #f00; }`)

	got := redRect(t, res)
	if !near(got.X, textOp(t, res, "word").X) || !near(got.Y, -10) {
		t.Errorf("rect at (%.2f, %.2f), want (%.2f, -10)", got.X, got.Y, textOp(t, res, "word").X)
	}
}

// Whitespace around an out-of-flow box makes no line.
func TestAbsoluteBetweenBlocksAddsNoLine(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h">
		<div class="a">X</div>
		<p>word</p></div>`,
		`p { margin: 0; } .a { position: absolute; top: 50pt; } .h { background: #f00; }`)

	wantRect(t, redRect(t, res), 0, 0, testViewport, 12)
}
