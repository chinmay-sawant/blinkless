package layout

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// multicolTextOps lays out body inside a two-column box and returns the text
// ops by their trimmed text.
func multicolTextOps(t *testing.T, css, body string) map[string]Op {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0">`+
		`<div class="c" style="column-count:2;column-gap:10px;width:400px;font-size:8pt;orphans:1;widows:1">`+
		body+`</div></body></html>`, sheet(t, css))
	ops := map[string]Op{}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			ops[strings.TrimSpace(op.Text)] = op
		}
	}

	return ops
}

// sameLine requires words to read left to right on one line of one column.
// Neighbours of one style may share a text op.
func sameLine(t *testing.T, ops map[string]Op, words ...string) {
	t.Helper()

	var first, prev Op

	for idx, word := range words {
		var found *Op

		for text, op := range ops {
			if slices.Contains(strings.Fields(text), word) {
				found = &op
			}
		}

		if found == nil {
			t.Fatalf("no text %q in %v", word, ops)
		}

		if idx == 0 {
			first = *found
		} else if math.Abs(found.Y-first.Y) > 1 || found.X < prev.X || found.X-first.X > 100 {
			t.Fatalf("%q at (%v,%v) not after on the line of %q at (%v,%v)",
				word, found.X, found.Y, words[0], first.X, first.Y)
		}

		prev = *found
	}
}

// Inline children beside bare text share one anonymous block, as in normal
// block layout and Chrome.
func TestMulticolInlineRunSharesLines(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		css, body string
		line      []string
	}{
		"text and em":      {"", `a <em>b</em> c<br>d`, []string{"a", "b", "c"}},
		"elements only":    {"", `<em>a</em> <strong>b</strong>`, []string{"a", "b"}},
		"link and span":    {"", `a <a href="http://x.test">b</a> <span>c</span> <code>d</code>`, []string{"a", "b", "c", "d"}},
		"display none":     {"", `a <i style="display:none">x</i> b`, []string{"a", "b"}},
		"pseudo":           {`.c::before{content:"p "}.c::after{content:" q"}`, `a`, []string{"p", "a", "q"}},
		"relative":         {"", `a <span style="position:relative">b</span>`, []string{"a", "b"}},
		"after a block":    {"", `<p style="margin:0">x</p>a <em>b</em>`, []string{"a", "b"}},
		"float then run":   {"", `<div style="float:left;width:20px;height:5px"></div>a <em>b</em> c`, []string{"a", "b", "c"}},
		"around inl block": {"", `a <span style="display:inline-block">b</span> c`, []string{"a", "b", "c"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sameLine(t, multicolTextOps(t, tc.css, tc.body), tc.line...)
		})
	}
}

// Block, floated, out-of-flow and spanning children still end the run.
func TestMulticolInlineRunBreaks(t *testing.T) {
	t.Parallel()

	for name, child := range map[string]string{
		"block":                   `<div>m</div>`,
		"absolute":                `<span style="position:absolute">m</span>`,
		"spanner":                 `<span style="display:block;column-span:all">m</span>`,
		"inline wrapping a block": `<span><div>m</div></span>`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ops := multicolTextOps(t, "", `a `+child+` <em>b</em>`)
			a, b := ops["a"], ops["b"]

			if math.Abs(a.Y-b.Y) < 1 && b.X > a.X && b.X-a.X < 100 {
				t.Fatalf("a %v,%v and b %v,%v share a line", a.X, a.Y, b.X, b.Y)
			}
		})
	}
}

// Inline-block cards with no text between them stay whole boxes that balance
// across the columns, as in Chrome.
func TestMulticolInlineBlockCardsStayWhole(t *testing.T) {
	t.Parallel()

	ops := multicolTextOps(t, `.k{display:inline-block;width:100%;height:50px}`,
		`<div class="k">1</div> <div class="k">2</div> <div class="k">3</div> <div class="k">4</div>`)

	if ops["1"].X != ops["2"].X || ops["3"].X != ops["4"].X || ops["3"].X <= ops["1"].X ||
		math.Abs(ops["1"].Y-ops["3"].Y) > 1 {
		t.Fatalf("cards at %v", ops)
	}
}

// A bare image renders only inside an inline run.
func TestMulticolInlineRunKeepsImages(t *testing.T) {
	t.Parallel()

	root := mustParse(t, `<div id="outer"><img src="a.png"> <img src="b.png"></div>`)
	eng := gridMemoEngine(t, root, Options{Width: testViewport, Height: 800})

	if kids := multicolKids(findOuterByID(t, root), eng); len(kids) != 1 || !isAnonymousMulticolItem(kids[0]) {
		t.Fatalf("items = %d, want one anonymous block", len(kids))
	}
}

// A br breaks the line inside the run, not the run: the two lines stay
// together under the default orphans and widows, as in Chrome.
func TestMulticolInlineRunKeepsBr(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="column-count:2;width:400px">`+
		`a <em>b</em> c<br>d</div></body></html>`)

	for _, op := range res.Ops {
		if op.Kind == OpText && op.Text == "d" {
			if op.X != 0 || op.Y < 20 {
				t.Fatalf("d at (%v,%v), want under a in column 1", op.X, op.Y)
			}

			return
		}
	}

	t.Fatal("no text d")
}

// A one-line box keeps its link underline in the column of its text.
func TestMulticolOneLineUnderlineStaysInItsColumn(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0">`+
		`<div style="column-count:2;width:400px;font-size:8pt">alpha <a href="http://x.test">link</a> span</div>`+
		`</body></html>`, sheet(t, ""))

	for _, op := range res.Ops {
		if op.X > 150 {
			t.Errorf("op %v %q at x=%v, want column 1", op.Kind, op.Text, op.X)
		}
	}
}
