package layout

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const pseudoReset = `body { margin: 0; font-size: 10pt; line-height: 12pt; }`

// pseudoRects returns the background rects painted with a pure colour.
func pseudoRects(res *Result, r, g, b float64) []Op {
	var out []Op

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpFillRect && near(paintOp.R, r) && near(paintOp.G, g) && near(paintOp.B, b) {
			out = append(out, paintOp)
		}
	}

	return out
}

func redRect(t *testing.T, res *Result) Op {
	t.Helper()

	rects := pseudoRects(res, 1, 0, 0)
	if len(rects) != 1 {
		t.Fatalf("red rects = %d, want 1: %+v", len(rects), rects)
	}

	return rects[0]
}

func wantRect(t *testing.T, got Op, x, y, w, h float64) {
	t.Helper()

	if !near(got.X, x) || !near(got.Y, y) || !near(got.W, w) || !near(got.H, h) {
		t.Errorf("rect = (%.2f, %.2f, %.2f, %.2f), want (%.2f, %.2f, %.2f, %.2f)",
			got.X, got.Y, got.W, got.H, x, y, w, h)
	}
}

func opText(res *Result) string {
	var out []string

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpText {
			out = append(out, paintOp.Text)
		}
	}

	return strings.Join(out, "|")
}

func textOp(t *testing.T, res *Result, text string) Op {
	t.Helper()

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpText && strings.Contains(paintOp.Text, text) {
			return paintOp
		}
	}

	t.Fatalf("no text %q in %q", text, opText(res))

	return Op{}
}

func layoutPseudo(t *testing.T, body, cssSrc string) *Result {
	t.Helper()

	return layoutHTML(t, "<html><body>"+body+"</body></html>", sheet(t, pseudoReset+cssSrc))
}

func TestPseudoBlockBoxTakesSizeMarginAndBackground(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div>host</div>`,
		`div::before { content: ""; display: block; width: 100pt; height: 20pt;
		margin: 5pt 0 5pt 10pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 10, 5, 100, 20)

	if got := textOp(t, res, "host").Y; got < 30 {
		t.Errorf("host text baseline = %.2f, want below the 30pt the box takes", got)
	}
}

func TestPseudoBlockBoxPaddingAndBorderFillWidth(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div>host</div>`,
		`div::after { content: "x"; display: block; padding: 4pt; border: 2pt solid #000; background: #f00; }`)

	wantRect(t, redRect(t, res), 0, 12, testViewport, 24)
}

func TestPseudoEmptyBlockAddsToHostHeight(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h">host</div>`,
		`.h { background: #f00; } .h::after { content: ""; display: block; height: 30pt; }`)

	wantRect(t, redRect(t, res), 0, 0, testViewport, 42)
}

func TestPseudoClearfixEnclosesFloat(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="c"><div class="f"></div></div>`,
		`.c { background: #f00; } .c::after { content: ""; display: table; clear: both; }
		.f { float: left; width: 40pt; height: 50pt; }`)

	wantRect(t, redRect(t, res), 0, 0, testViewport, 50)
}

func TestPseudoAbsoluteDecorativeBox(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h"></div>`,
		`.h { position: relative; width: 200pt; height: 100pt; }
		.h::before { content: ""; position: absolute; right: 0; bottom: 0;
		width: 30pt; height: 10pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 170, 90, 30, 10)
}

func TestPseudoAbsoluteUsesPositionedAncestorAndInsets(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="p"><div class="h">t</div></div>`,
		`.p { position: relative; width: 200pt; height: 100pt; }
		.h { margin-left: 50pt; }
		.h::after { content: ""; position: absolute; left: 0; right: 0; top: 40pt; height: 2pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 0, 40, 200, 2)
}

func TestPseudoInlineBlockBox(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div><span class="s">after</span></div>`,
		`.s::before { content: ""; display: inline-block; width: 8pt; height: 8pt; background: #f00; }`)

	got := redRect(t, res)
	if !near(got.W, 8) || !near(got.H, 8) || !near(got.X, 0) {
		t.Errorf("rect = %+v, want 8x8 at x 0", got)
	}

	if x := textOp(t, res, "after").X; !near(x, 8) {
		t.Errorf("text x = %.2f, want 8", x)
	}
}

func TestPseudoFloatBox(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h">words</div>`,
		`.h::before { content: ""; float: left; width: 25pt; height: 12pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 0, 0, 25, 12)

	if x := textOp(t, res, "words").X; !near(x, 25) {
		t.Errorf("text x = %.2f, want 25 beside the float", x)
	}
}

func TestPseudoIsAFlexItem(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h"><span>item</span></div>`,
		`.h { display: flex; } .h::before { content: ""; width: 40pt; height: 6pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 0, 0, 40, 6)

	if x := textOp(t, res, "item").X; !near(x, 40) {
		t.Errorf("item x = %.2f, want 40", x)
	}
}

func TestPseudoCountsTowardShrinkToFitWidth(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h"></div>`,
		`.h { float: left; background: #f00; }
		.h::before { content: ""; display: block; width: 60pt; height: 5pt; }`)

	wantRect(t, redRect(t, res), 0, 0, 60, 5)
}

func TestPseudoInlineAppearsOnceAroundMixedContent(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h">one<p>two</p>three</div>`,
		`p { margin: 0; } .h::before { content: "B"; } .h::after { content: "A"; }`)

	got := strings.ReplaceAll(opText(res), "|", "")
	if got != "BonetwothreeA" {
		t.Errorf("text = %q, want BonetwothreeA", got)
	}
}

func TestPseudoKeepsCounterAttrAndVarContent(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<ol><li data-x="q">item</li></ol>`,
		`ol { list-style: none; counter-reset: c; } li { counter-increment: c; --s: ")"; }
		li::before { content: counter(c) var(--s) " "; display: inline-block; }
		li::after { content: " " attr(data-x); }`)

	got := strings.ReplaceAll(opText(res), "|", "")
	for _, want := range []string{"1)", "item", "q"} {
		if !strings.Contains(got, want) {
			t.Errorf("text = %q, want %q", got, want)
		}
	}
}

func TestPseudoNoneAndNormalMakeNoBox(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div>host</div>`,
		`div::before { content: none; display: block; height: 9pt; background: #f00; }
		div::after { content: normal; display: block; height: 9pt; background: #f00; }`)

	if got := pseudoRects(res, 1, 0, 0); len(got) != 0 {
		t.Errorf("rects = %+v, want none", got)
	}
}

func TestPseudoBlockImage(t *testing.T) {
	t.Parallel()

	root := mustParse(t, `<html><body><div>t</div></body></html>`)

	res, err := Layout(root, Options{
		Width: testViewport, Height: 800, Background: true,
		Sheets: []*css.Stylesheet{sheet(t, pseudoReset+
			`div::before { content: url(a.png); display: block; margin-left: 7pt; }`)},
		Images: func(string) ([]byte, error) { return tinyPNG(8, 8), nil },
	})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	var imgs []Op

	for _, paintOp := range res.Ops {
		if paintOp.Kind == OpImage {
			imgs = append(imgs, paintOp)
		}
	}

	if len(imgs) != 1 || !near(imgs[0].X, 7) || !near(imgs[0].W, 6) {
		t.Fatalf("imgs = %+v, want one 6pt image at x 7", imgs)
	}
}

func TestPseudoAbsoluteBoxKeepsItsMargins(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h"></div>`,
		`.h { position: relative; width: 200pt; height: 100pt; }
		.h::before { content: ""; position: absolute; right: 0; bottom: 0; margin: 0 4pt 3pt 0;
		width: 30pt; height: 10pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 166, 87, 30, 10)
}

func TestPseudoAbsoluteStaticPositionAddsMargins(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div class="h">text</div>`,
		`.h { position: relative; width: 200pt; }
		.h::after { content: ""; display: block; position: absolute; margin: 5pt 0 0 40pt;
		width: 10pt; height: 10pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 40, 17, 10, 10)
}

// Generated quotes paint in the same run as the text they wrap.
func TestPseudoInlineTextCoalescesWithHost(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div>say <q>quoted</q></div>`,
		`q { quotes: "<" ">"; } q::before { content: open-quote; } q::after { content: close-quote; }`)

	textOp(t, res, "<quoted>")
}
