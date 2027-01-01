package layout_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// paintedFills returns the colors of the filled rectangles in paint order, by
// the letter paintFixture gives each color.
func paintedFills(display *layout.Display) string {
	var out strings.Builder

	for _, index := range display.Order {
		op := &display.Ops[index]
		if op.Kind != layout.DisplayOpFillRect || op.G != 1 {
			continue
		}

		out.WriteByte('a' + byte(op.R*255+0.5))
	}

	return out.String()
}

// paintFixture replaces {a} with a 50px box filled with the color of letter a.
func paintFixture(source string) string {
	for letter := byte('a'); letter <= 'z'; letter++ {
		source = strings.ReplaceAll(source, fmt.Sprintf("{%c}", letter),
			fmt.Sprintf(`width:50px;height:50px;background:rgb(%d,255,0);`, letter-'a'))
	}

	return `<html><head><style>body{margin:0}.r{position:relative}.p{position:absolute;left:0;top:0}` +
		`.f{position:fixed;left:0;top:0}</style></head><body>` + source + `</body></html>`
}

// TestPositionedBoxesPaintInTreeOrder covers CSS 2.1 appendix E, step 8:
// positioned boxes with z-index auto or 0 paint in tree order, whether they
// take part in the flow or not.
func TestPositionedBoxesPaintInTreeOrder(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ name, source, want string }{
		{"absolute before relative", `<div class="p" style="{a}"></div><div class="r" style="{b}"></div>`, "ab"},
		{"absolute after relative", `<div class="r" style="{a}"></div><div class="p" style="{b}"></div>`, "ab"},
		{"absolute between relatives", `<div class="r" style="{a}"></div><div class="p" style="{b}"></div><div class="r" style="{c}"></div>`, "abc"},
		{"two absolutes before one relative", `<div class="p" style="{a}"></div><div class="p" style="{b}"></div><div class="r" style="{c}"></div>`, "abc"},
		{"alternating", `<div class="p" style="{a}"></div><div class="r" style="{b}"></div><div class="p" style="{c}"></div><div class="r" style="{d}"></div>`, "abcd"},
		{"fixed before relative", `<div class="f" style="{a}"></div><div class="r" style="{b}"></div>`, "ab"},
		{"static content stays below", `<div class="p" style="{b}"></div><div style="{a}"></div><div class="r" style="{c}"></div>`, "abc"},
		{"z-index still wins", `<div class="p" style="{b}z-index:1"></div><div class="r" style="{a}"></div>`, "ab"},
		{"relative inside a later static box", `<div class="p" style="{a}"></div><div><p>text</p><div class="r" style="{b}"></div></div>`, "ab"},
		{
			"nested in the later box",
			`<div class="p" style="{a}"></div><div class="r" style="{b}"><div class="p" style="{c}"></div><div class="r" style="{d}"></div></div><div class="p" style="{e}"></div><div class="r" style="{f}"></div>`,
			"abcdef",
		},
		{
			"nested in the absolute box",
			`<div class="p" style="{a}"><div class="p" style="{b}"></div><div class="r" style="{c}"></div></div><div class="r" style="{d}"></div>`,
			"abcd",
		},
		{
			"static wrappers on both levels",
			`<div class="p" style="{a}"></div><div><div class="p" style="{b}"></div><div><div class="r" style="{c}"></div></div></div><div class="r" style="{d}"></div>`,
			"abcd",
		},
		{"flex row", `<div style="display:flex"><div class="p" style="{a}"></div><div class="r" style="{b}"></div><div style="width:9px"></div></div>`, "ab"},
		{"grid", `<div style="display:grid"><div class="p" style="{a}"></div><div class="r" style="{b}"></div></div>`, "ab"},
		{
			"absolute inside an inline",
			`<div><span><span class="p" style="display:block;{a}"></span>word</span><div class="r" style="{b}"></div></div>`,
			"ab",
		},
		{
			"before and after",
			`<style>#h::before,#h::after{content:"";display:block;position:absolute;left:0;top:0;width:50px;height:50px}` +
				`#h::before{background:rgb(0,255,0)}#h::after{background:rgb(2,255,0)}</style>` +
				`<div id="h" class="r"><div class="r" style="{b}"></div></div>`,
			"abc",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, display := layTableRetained(t, paintFixture(test.source))
			if got := paintedFills(display); got != test.want {
				t.Fatalf("paint order %q, want %q", got, test.want)
			}
		})
	}
}

// positionedPatchSource mixes positioned boxes in and out of the flow around
// containers that gain and lose positioned content. Their fixed size keeps a
// patch inside the edited element.
const positionedPatchSource = `<div class="p" style="{a}"></div>` +
	`<div id="plain" style="height:160px"><span>plain</span></div>` +
	`<div id="one" class="r" style="height:160px"><div id="b1" class="p" style="{b}"></div><div id="c1" class="r" style="{c}"></div><div id="m1" style="{m}"></div><div id="n1" class="r" style="{n}"></div></div>` +
	`<div class="p" id="float-card" style="{d}"><div id="card" style="height:160px">card</div></div>` +
	`<div id="two" style="height:160px">two</div>` +
	`<div style="display:flex"><div class="p" style="{e}"></div><div id="item" style="width:60px;height:160px">item</div><div class="r" style="{f}"></div></div>` +
	`<div class="r" id="last" style="{g}">last</div>`

// TestRelayoutKeepsPositionedPaintOrder patches containers so that they gain,
// lose, and reorder positioned boxes, and compares every step with a full
// layout of the same document.
func TestRelayoutKeepsPositionedPaintOrder(t *testing.T) {
	t.Parallel()

	rel := func(letter string) string { return `<div class="r" style="{` + letter + `}">` + letter + `</div>` }
	abs := func(letter string) string { return `<div class="p" style="{` + letter + `}">` + letter + `</div>` }

	edits := []struct{ id, inner, child, class string }{
		{id: "plain", inner: `<span>still</span>`},
		{id: "plain", inner: rel("h")},
		{id: "plain", inner: rel("h") + rel("i") + rel("j")},
		{id: "two", inner: rel("k") + rel("l")},
		{id: "one", child: "m1", class: "p"},
		{id: "one", child: "c1", class: "p"},
		{id: "plain", inner: `text`},
		{id: "item", inner: rel("s")},
		{id: "one", child: "b1", class: "r"},
		{id: "one", child: "m1", class: "plain"},
		{id: "two", inner: rel("t") + rel("u") + rel("v")},
		{id: "one", child: "n1", class: "p"},
		{id: "one", child: "m1", class: "r"},
		{id: "last", inner: abs("w") + rel("x")},
		{id: "item", inner: `item`},
		{id: "item", inner: rel("z")},
		// A box whose absolute child was replaced takes no patch after this one.
		{id: "plain", inner: abs("o") + rel("p")},
		{id: "card", inner: abs("q") + rel("r")},
		{id: "two", inner: rel("t") + abs("a") + rel("u")},
	}

	for _, batch := range []bool{false, true} {
		t.Run(fmt.Sprintf("batch %t", batch), func(t *testing.T) {
			t.Parallel()

			tree, display := layTableRetained(t, paintFixture(positionedPatchSource))

			for step, edit := range edits {
				if edit.child != "" {
					tree.SetAttribute(edit.child, "class", edit.class)
				} else {
					setInner(t, tree, edit.id, paintFixture(edit.inner))
				}

				next, err := patchOne(t, mustApply(t, tree, 400, 300, "", "", ""), display, edit.id, batch)
				if err != nil {
					t.Fatalf("step %d, %s: %v", step, edit.id, err)
				}

				display = next
				full := layFreshDisplay(t, tree)

				if got, want := paintedFills(display), paintedFills(full); got != want {
					t.Fatalf("step %d, %s: paint order %q, want %q", step, edit.id, got, want)
				}

				comparePatchedPage(t, fmt.Sprintf("step %d, %s", step, edit.id), display, full)
			}
		})
	}
}

func setInner(t *testing.T, tree *html.Document, id, markup string) {
	t.Helper()

	markup = markup[strings.Index(markup, "<body>")+len("<body>") : strings.Index(markup, "</body>")]
	if ok, err := tree.SetInnerHTML(id, markup); err != nil || !ok {
		t.Fatalf("no element %q: %v", id, err)
	}
}
