package layout

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

func TestInitialLetterSpansThreeLines(t *testing.T) {
	t.Parallel()

	cssSheet := sheet(t, `
.drop {
  initial-letter: 3;
  initial-letter-wrap: all;
  font-weight: 700;
}
p {
  margin: 0;
  font-size: 12pt;
  line-height: 16pt;
  width: 220pt;
}
`)
	root := mustParse(t, `<html><body>
<p><span class="drop">T</span>he rest of this paragraph wraps beside the drop cap across several lines so geometry can be checked.</p>
</body></html>`)
	styles := resolveStyles(root, []*css.Stylesheet{cssSheet}, "print", 500, 800)
	dropStyle := styleByClass(t, styles, "drop")

	if dropStyle.inlineText().InitialLetterSize != 3 {
		t.Fatalf("initial-letter size=%.1f, want 3", dropStyle.inlineText().InitialLetterSize)
	}

	if dropStyle.inlineText().InitialLetterSink != 3 {
		t.Fatalf("initial-letter sink=%d, want 3", dropStyle.inlineText().InitialLetterSink)
	}

	res := layoutHTML(t, `<html><body>
<p><span class="drop">T</span>he rest of this paragraph wraps beside the drop cap across several lines so geometry can be checked. More words fill a second and third line beside the letter box.</p>
</body></html>`, cssSheet)

	var letterX, letterY, letterSize float64

	var letterFound bool

	type textHit struct {
		x, y float64
		text string
	}

	hits := make([]textHit, 0, len(res.Ops))

	for _, textOp := range res.Ops {
		if textOp.Kind != OpText || textOp.Text == "" {
			continue
		}

		hits = append(hits, textHit{x: textOp.X, y: textOp.Y, text: textOp.Text})

		if textOp.Text == "T" ||
			(len(textOp.Text) >= 1 && textOp.Text[:1] == "T" && textOp.Size > 20) {
			letterX = textOp.X
			letterY = textOp.Y
			letterSize = textOp.Size
			letterFound = true
		}
	}

	if !letterFound {
		t.Fatalf("drop-cap letter not found in ops; hits=%v", hits)
	}

	if letterSize < 30 {
		t.Fatalf("drop-cap font size=%.1f; want roughly 3-line size (>30)", letterSize)
	}

	// Body text on the lines that share the drop-cap band must start to the
	// right of the letter box (float-like exclusion).
	var nextLineX float64

	var nextFound bool

	for _, hit := range hits {
		if hit.x <= letterX+2 {
			continue
		}

		// Skip the letter itself.
		if hit.text == "T" || (len(hit.text) > 0 && hit.text[0] == 'T' && hit.x == letterX) {
			continue
		}

		nextLineX = hit.x
		nextFound = true

		break
	}

	if !nextFound {
		t.Fatalf("no wrapped text beside drop cap; letter=(%.1f,%.1f size=%.1f) hits=%v",
			letterX, letterY, letterSize, hits)
	}

	if nextLineX <= letterX+2 {
		t.Fatalf("next-line x=%.1f not to the right of letter x=%.1f (exclusion missing)", nextLineX, letterX)
	}
}

func TestInitialLetterParseAlignWrap(t *testing.T) {
	t.Parallel()

	cssSheet := sheet(t, `
.a { initial-letter: 2 raise; initial-letter-align: hanging; initial-letter-wrap: all }
.b { initial-letter: normal }
`)
	root := mustParse(t, `<html><body>
<span class="a">A</span><span class="b">B</span>
</body></html>`)
	styles := resolveStyles(root, []*css.Stylesheet{cssSheet}, "print", 500, 800)

	alignStyle := styleByClass(t, styles, "a")
	if alignStyle.inlineText().InitialLetterSize != 2 || alignStyle.inlineText().InitialLetterSink != 1 {
		t.Fatalf("a size=%.1f sink=%d, want 2 / 1 (raise)", alignStyle.inlineText().InitialLetterSize, alignStyle.inlineText().InitialLetterSink)
	}

	if alignStyle.inlineText().InitialLetterAlign != "hanging" || alignStyle.inlineText().InitialLetterWrap != initialLetterWrapAll {
		t.Fatalf("a align=%q wrap=%q", alignStyle.inlineText().InitialLetterAlign, alignStyle.inlineText().InitialLetterWrap)
	}

	b := styleByClass(t, styles, "b")
	if b.inlineText().InitialLetterSize != 0 {
		t.Fatalf("b size=%.1f, want 0 (normal)", b.inlineText().InitialLetterSize)
	}
}

type initialLetterHit struct {
	x, y, size float64
	text       string
}

const dropCapBody = `he rest of this paragraph wraps beside the drop cap across several lines so geometry can be checked. More words fill a second and third line beside the letter box so wrap keywords can diverge.`

func layoutDropCap(t *testing.T, extraCSS string) *Result {
	t.Helper()

	cssSheet := sheet(t, `
.drop {
  initial-letter: 3;
  font-weight: 700;
`+extraCSS+`
}
p {
  margin: 0;
  font-size: 12pt;
  line-height: 16pt;
  width: 220pt;
}
`)

	return layoutHTML(t, `<html><body>
<p><span class="drop">T</span>`+dropCapBody+`</p>
</body></html>`, cssSheet)
}

func collectDropCapHits(t *testing.T, res *Result) (initialLetterHit, []initialLetterHit) {
	t.Helper()

	var letter initialLetterHit

	body := make([]initialLetterHit, 0, len(res.Ops))

	var found bool

	for _, textOp := range res.Ops {
		if textOp.Kind != OpText || textOp.Text == "" || strings.TrimSpace(textOp.Text) == "" {
			continue
		}

		hit := initialLetterHit{x: textOp.X, y: textOp.Y, size: textOp.Size, text: textOp.Text}
		isLetter := textOp.Text == "T" || (strings.HasPrefix(textOp.Text, "T") && textOp.Size > 20)

		if isLetter && !found {
			letter = hit
			found = true

			continue
		}

		body = append(body, hit)
	}

	if !found {
		t.Fatalf("drop-cap letter T not found")
	}

	if len(body) == 0 {
		t.Fatalf("no body text beside drop cap; letter=(%.1f,%.1f size=%.1f)",
			letter.x, letter.y, letter.size)
	}

	return letter, body
}

func TestInitialLetterAlignHangingShiftsY(t *testing.T) {
	t.Parallel()

	alpha := layoutDropCap(t, "initial-letter-align: alphabetic;\n  initial-letter-wrap: none;")
	hang := layoutDropCap(t, "initial-letter-align: hanging;\n  initial-letter-wrap: none;")
	lead := layoutDropCap(t, "initial-letter-align: leading;\n  initial-letter-wrap: none;")

	alphaLetter, _ := collectDropCapHits(t, alpha)
	hangLetter, _ := collectDropCapHits(t, hang)
	leadLetter, _ := collectDropCapHits(t, lead)

	if hangLetter.y == alphaLetter.y {
		t.Fatalf("hanging letter Y=%.2f equal to alphabetic Y=%.2f; want a distinct hanging metric",
			hangLetter.y, alphaLetter.y)
	}

	if leadLetter.y == alphaLetter.y {
		t.Fatalf("leading letter Y=%.2f equal to alphabetic Y=%.2f; want a distinct leading metric",
			leadLetter.y, alphaLetter.y)
	}

	if hangLetter.y == leadLetter.y {
		t.Fatalf("hanging and leading share Y=%.2f; metrics must differ", hangLetter.y)
	}

	// Hanging raises the letter (smaller Y); leading sits lower than alphabetic.
	if hangLetter.y >= alphaLetter.y {
		t.Fatalf("hanging Y=%.2f should be above alphabetic Y=%.2f", hangLetter.y, alphaLetter.y)
	}

	if leadLetter.y <= alphaLetter.y {
		t.Fatalf("leading Y=%.2f should be below alphabetic Y=%.2f", leadLetter.y, alphaLetter.y)
	}
}

// Every initial-letter-wrap keyword excludes beside the letter without
// letting body text print on top of the letter, and the four keywords
// (none, first, all, grid) produce distinct CSS Inline 3 wrap geometry.
func TestInitialLetterWrapKeywordsDiverge(t *testing.T) {
	t.Parallel()

	noneRes := layoutDropCap(t, "margin-right: 6pt;\n  initial-letter-wrap: none;")
	firstRes := layoutDropCap(t, "margin-right: 6pt;\n  initial-letter-wrap: first;")
	allRes := layoutDropCap(t, "margin-right: 6pt;\n  initial-letter-wrap: all;")
	gridRes := layoutDropCap(t, "margin-right: 6pt;\n  initial-letter-wrap: grid;")

	noneLetter, noneBody := collectDropCapHits(t, noneRes)
	firstLetter, firstBody := collectDropCapHits(t, firstRes)
	allLetter, allBody := collectDropCapHits(t, allRes)
	gridLetter, gridBody := collectDropCapHits(t, gridRes)

	// None of the wrap modes may overlap the drop cap.
	for name, tc := range map[string]struct {
		letter initialLetterHit
		body   []initialLetterHit
	}{
		"none":  {noneLetter, noneBody},
		"first": {firstLetter, firstBody},
		"all":   {allLetter, allBody},
		"grid":  {gridLetter, gridBody},
	} {
		if tc.body[0].x <= tc.letter.x+2 {
			t.Errorf("wrap:%s first body x=%.1f is not right of letter x=%.1f", name, tc.body[0].x, tc.letter.x)
		}
	}

	// wrap:first pulls line 1 inward to the glyph ink edge (closer than none's
	// margin box), while line 2+ stays at the margin box matching none.
	if firstBody[0].x >= noneBody[0].x-1 {
		t.Errorf("wrap:first line-1 x=%.2f should tuck closer than wrap:none x=%.2f",
			firstBody[0].x, noneBody[0].x)
	}

	noneLater := laterLineX(noneBody, noneBody[0].y)
	firstLater := laterLineX(firstBody, firstBody[0].y)
	allLater := laterLineX(allBody, allBody[0].y)

	if noneLater < 0 || firstLater < 0 || allLater < 0 {
		t.Fatalf("expected wrapped later lines; none=%.2f first=%.2f all=%.2f", noneLater, firstLater, allLater)
	}

	if diff := firstLater - noneLater; diff < -0.5 || diff > 0.5 {
		t.Errorf("wrap:first later-line x=%.2f should match wrap:none margin box x=%.2f", firstLater, noneLater)
	}

	// wrap:all follows the glyph contour on every line; for capital T the
	// lower stem is much narrower than the top crossbar.
	if allLater >= noneLater-2 {
		t.Errorf("wrap:all later-line x=%.2f should hug T's stem closer than wrap:none x=%.2f",
			allLater, noneLater)
	}

	// wrap:grid rounds the rectangular exclusion up to a 1em grid multiple, so
	// it is at least as wide as none.
	if gridBody[0].x+0.01 < noneBody[0].x {
		t.Errorf("wrap:grid x=%.2f should be >= wrap:none x=%.2f", gridBody[0].x, noneBody[0].x)
	}
}

func laterLineX(hits []initialLetterHit, firstY float64) float64 {
	for _, h := range hits {
		if h.y > firstY+8 {
			return h.x
		}
	}

	return -1
}
