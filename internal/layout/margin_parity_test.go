package layout

import (
	"math"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// marginParityCSS is shared by the tests in this file. The wanted rectangles
// are headless Chrome getBoundingClientRect values in CSS px on a 600px wide
// viewport.
const marginParityCSS = `body{margin:0;font-size:16px;line-height:20px}div,p{margin:0}p{height:20px}` +
	`table{border-spacing:0}td{padding:0}`

// marginParityCase names the boxes to check by id; a NaN value is not checked.
type marginParityCase struct {
	html string
	want map[string][4]float64 // x, y, width, height
}

func checkMarginParity(t *testing.T, cases map[string]marginParityCase) {
	t.Helper()

	for name, tc := range cases {
		parsed, err := css.Parse(marginParityCSS)
		if err != nil {
			t.Fatal(err)
		}

		res, err := Layout(mustParse(t, "<!DOCTYPE html><html><body>"+tc.html+"</body></html>"),
			Options{Width: 450, Height: 600, Sheets: []*css.Stylesheet{parsed}, Background: true})
		if err != nil {
			t.Fatal(err)
		}

		got := map[string][4]float64{}

		var walk func(b *box)

		walk = func(b *box) {
			if b.node != nil && b.node.Attribute("id") != "" {
				px := pxToPt(1)
				got[b.node.Attribute("id")] = [4]float64{b.x / px, b.y / px, b.w / px, b.height / px}
			}

			for _, child := range b.children {
				walk(child)
			}
		}
		walk(res.root)

		for id, want := range tc.want {
			for i, value := range want {
				if !math.IsNaN(value) && math.Abs(got[id][i]-value) > 0.6 {
					t.Errorf("%s: #%s = %.1f, want %v", name, id, got[id], want)

					break
				}
			}
		}
	}
}

func TestGridItemMargins(t *testing.T) {
	t.Parallel()

	const next = `<p id=b>b</p>`

	grid := func(style, items string) string {
		return `<div id=w style="display:grid;width:300px;` + style + `">` + items + `</div>` + next
	}
	nan := math.NaN()

	checkMarginParity(t, map[string]marginParityCase{
		"top": {grid("", `<p id=a style="margin-top:30px">a</p>`), map[string][4]float64{
			"w": {0, 0, 300, 50}, "a": {0, 30, 300, 20}, "b": {0, 50, 600, 20},
		}},
		"twoColumnsAllSides": {
			grid("grid-template-columns:100px 100px",
				`<div id=a style="margin:10px 5px 7px 20px;height:20px"></div><div style="height:20px"></div>`),
			map[string][4]float64{"w": {0, 0, 300, 37}, "a": {20, 10, 75, 20}, "b": {0, 37, 600, 20}},
		},
		"stretchToFixedRows": {
			grid("grid-template-rows:60px 60px",
				`<div id=a style="margin:10px 5px 7px 20px"></div><div id=c style="margin:4px"></div>`),
			map[string][4]float64{"a": {20, 10, 275, 43}, "c": {4, 64, 292, 52}},
		},
		"autoCenters": {
			grid("", `<div id=a style="margin:0 auto;width:50px;height:20px"></div>`),
			map[string][4]float64{"a": {125, 0, 50, 20}},
		},
		"autoPushes": {
			grid("", `<div id=a style="margin-left:auto;width:50px;height:20px"></div>`),
			map[string][4]float64{"a": {250, 0, 50, 20}},
		},
		"endAligned": {
			grid("justify-items:end;align-items:end;grid-template-rows:80px",
				`<div id=a style="margin:10px 5px 7px 20px;width:50px;height:20px"></div>`),
			map[string][4]float64{"a": {245, 53, 50, 20}},
		},
		"autoColumnWidth": {
			grid("justify-items:start", `<div id=a style="margin-left:20px">word</div>`),
			map[string][4]float64{"a": {20, 0, nan, 20}},
		},
		"rowsAndAutoBothAxes": {
			grid("grid-template-columns:1fr 1fr",
				`<div id=a style="margin:10px 0 5px;height:20px"></div><div style="height:50px"></div>`+
					`<div id=e style="margin:auto;width:20px;height:10px"></div><div style="height:40px"></div>`),
			map[string][4]float64{"w": {0, 0, 300, 90}, "a": {0, 10, 150, 20}, "e": {65, 65, 20, 10}},
		},
		"alignEndKeepsMargin": {
			grid("grid-template-columns:1fr 1fr;align-items:end",
				`<div id=a style="height:20px;margin-bottom:5px"></div><div style="height:50px"></div>`),
			map[string][4]float64{"a": {0, 25, 150, 20}},
		},
	})
}

// A nested block's, list's or table's horizontal margins, padding and borders
// widen the cell, float or inline-block that shrinks to fit it.
func TestIntrinsicWidthNestedMargins(t *testing.T) {
	t.Parallel()

	const (
		ink  = `<span style="display:inline-block;width:100px;height:10px"></span>`
		pair = `<div style="margin:0 20px;padding:0 3px">` + ink + `</div><div style="margin:0 5px">` + ink + `</div>`
	)

	cell := func(content string) string {
		return `<table id=t><tr><td>` + content + `</td></tr></table>`
	}
	nan := math.NaN()
	wide := func(width float64) map[string][4]float64 {
		return map[string][4]float64{"t": {0, 0, width, nan}}
	}

	checkMarginParity(t, map[string]marginParityCase{
		"cellBlock":   {cell(`<div style="margin:0 20px">` + ink + `</div>`), wide(140)},
		"cellTwoDeep": {cell(`<div style="margin:0 20px"><div style="margin:0 10px">` + ink + `</div></div>`), wide(160)},
		"cellTable":   {cell(`<table style="margin:0 20px"><tr><td>` + ink + `</td></tr></table>`), wide(140)},
		"cellEmpty":   {cell(`<div style="margin:0 20px;height:10px"></div>`), wide(40)},
		"cellList":    {cell(`<ul style="margin:0;padding-left:40px"><li>` + ink + `</li></ul>`), wide(140)},
		"inlineBlock": {
			`<div id=t style="display:inline-block">` + pair + `</div>`, wide(146),
		},
		"float": {`<div id=t style="float:left">` + pair + `</div>`, wide(146)},
	})
}

// A float's margin box is what is placed: its own top margin moves it down,
// and its top and bottom margins count for later floats and content.
func TestFloatVerticalMargins(t *testing.T) {
	t.Parallel()

	float := func(id, style string) string {
		return `<div id=` + id + ` style="float:left;width:50px;height:20px;` + style + `"></div>`
	}
	root := func(content string) string { return `<div id=w style="display:flow-root">` + content + `</div>` }
	nan := math.NaN()

	checkMarginParity(t, map[string]marginParityCase{
		"top": {float("f", "margin-top:30px"), map[string][4]float64{"f": {0, 30, 50, 20}}},
		"allSides": {
			root(`<div id=f style="float:right;width:50px;height:20px;margin:30px 5px 8px 3px"></div>`),
			map[string][4]float64{"w": {0, 0, 600, 58}, "f": {545, 30, 50, 20}},
		},
		"sideBySide": {
			float("f", "margin-top:10px") + float("g", "margin-top:5px"),
			map[string][4]float64{"f": {0, 10, 50, 20}, "g": {50, 5, 50, 20}},
		},
		"stacked": {
			`<div style="width:80px">` + root(float("f", "margin:10px 0")+float("g", "margin-top:5px")) + `</div>`,
			map[string][4]float64{"w": {0, 0, 80, 65}, "g": {0, 45, 50, 20}},
		},
		"negative": {
			`<p>b</p>` + float("f", "margin-top:-10px"), map[string][4]float64{"f": {0, 10, 50, 20}},
		},
		"clear": {
			float("g", "") + float("f", "clear:left;margin-top:7px"), map[string][4]float64{"f": {0, 27, 50, 20}},
		},
		"afterText": {
			`<div style="width:200px">text text` + float("f", "margin-top:30px") + `</div>`,
			map[string][4]float64{"f": {nan, 30, 50, 20}},
		},
	})
}

// A float that follows inline content sits on the current line when it fits,
// and the content on both sides of it wraps around it.
func TestFloatAfterInlineContent(t *testing.T) {
	t.Parallel()

	const (
		ink  = `<span style="display:inline-block;width:40px;height:10px"></span>`
		next = `<p id=b>b</p>`
	)

	line := func(float, after string) string {
		return `<div id=w style="width:200px">` + ink + float + after + `</div>` + next
	}
	float := func(side string) string {
		return `<div id=f style="float:` + side + `;width:50px;height:30px"></div>`
	}

	checkMarginParity(t, map[string]marginParityCase{
		"right": {line(float("right"), ""), map[string][4]float64{"f": {150, 0, 50, 30}, "w": {0, 0, 200, 20}}},
		"left":  {line(float("left"), ""), map[string][4]float64{"f": {0, 0, 50, 30}}},
		"textBothSides": {
			line(float("right"), ink), map[string][4]float64{"f": {150, 0, 50, 30}, "b": {0, 20, 600, 20}},
		},
		"noRoom": {
			`<div style="width:80px">text text<div id=f style="float:left;width:70px;height:20px"></div></div>`,
			map[string][4]float64{"f": {0, 20, 70, 20}},
		},
	})
}

// Auto margins of a box pinned on both sides share the free space.
func TestAbsoluteAutoMargins(t *testing.T) {
	t.Parallel()

	abs := func(style string) string {
		return `<div style="position:relative;width:300px;height:100px">` +
			`<div id=a style="position:absolute;` + style + `"></div></div>`
	}
	at := func(x, y, width, height float64) map[string][4]float64 {
		return map[string][4]float64{"a": {x, y, width, height}}
	}

	checkMarginParity(t, map[string]marginParityCase{
		"center":     {abs("left:0;right:0;margin:0 auto;width:100px;height:10px"), at(100, 0, 100, 10)},
		"leftOnly":   {abs("left:10px;right:20px;margin-left:auto;width:100px;height:10px"), at(180, 0, 100, 10)},
		"maxWidth":   {abs("left:0;right:0;margin:0 auto;max-width:100px;height:10px"), at(100, 0, 100, 10)},
		"tooWide":    {abs("left:0;right:0;margin:0 auto;width:400px;height:10px"), at(0, 0, 400, 10)},
		"vertical":   {abs("top:0;bottom:0;margin:auto 0;width:100px;height:10px"), at(0, 45, 100, 10)},
		"tooTall":    {abs("top:0;bottom:0;margin:auto 0;width:10px;height:200px"), at(0, -50, 10, 200)},
		"stretched":  {abs("inset:10px;margin:auto"), at(10, 10, 280, 80)},
		"percentage": {abs("left:0;right:0;margin:0 auto;width:50%;height:10px"), at(75, 0, 150, 10)},
	})
}

// overflow: clip is not a formatting context, so margins pass through and
// floats stick out. hidden, scroll and auto still keep them.
func TestOverflowClipMarginsPassThrough(t *testing.T) {
	t.Parallel()

	const (
		top  = `<p style="margin-top:30px">a</p>`
		next = `<p id=b>b</p>`
	)

	wrap := func(style, content string) string {
		return `<div id=w style="` + style + `">` + content + `</div>` + next
	}
	at := func(y, height float64) map[string][4]float64 {
		return map[string][4]float64{"w": {0, y, 600, height}}
	}

	checkMarginParity(t, map[string]marginParityCase{
		"x":      {wrap("overflow-x:clip", top), at(30, 20)},
		"y":      {wrap("overflow-y:clip", top), at(30, 20)},
		"both":   {wrap("overflow:clip", top), at(30, 20)},
		"bottom": {wrap("overflow-x:clip", `<p style="margin-bottom:30px">a</p>`), at(0, 20)},
		"float":  {wrap("overflow-x:clip", `<div style="float:left;width:10px;height:50px"></div>`), at(0, 0)},
		"mixed":  {wrap("overflow-x:hidden;overflow-y:clip", top), at(0, 50)},
		"yOnly":  {wrap("overflow-y:hidden", top), at(0, 50)},
	})
}

// Empty inline elements and the white space around them make no line box.
func TestEmptyInlineMakesNoLine(t *testing.T) {
	t.Parallel()

	const next = `<p id=b>b</p>`

	checkMarginParity(t, map[string]marginParityCase{
		"spaces": {
			`<div id=w> <span></span> </div>` + next,
			map[string][4]float64{"w": {0, 0, 600, 0}, "b": {0, 0, 600, 20}},
		},
		"nested": {
			`<div id=w> <span> <b></b> </span> </div>` + next,
			map[string][4]float64{"w": {0, 0, 600, 0}, "b": {0, 0, 600, 20}},
		},
		"selfCollapsing": {
			`<p>a</p><div style="margin:30px 0"> <span></span> </div><p id=c style="margin-top:10px">c</p>`,
			map[string][4]float64{"c": {0, 50, 600, 20}},
		},
	})
}

// A cleared box after an adjoining float sits at the float's bottom even when
// its margin reaches further, and the margin does not move the parent.
func TestClearanceAfterAdjoiningFloat(t *testing.T) {
	t.Parallel()

	const (
		float = `<div style="float:left;width:10px;height:10px"></div>`
		box   = `<div id=a style="margin-top:30px;clear:left;height:20px"></div>`
		next  = `<p id=b>b</p>`
	)

	at := func(y float64) map[string][4]float64 { return map[string][4]float64{"a": {0, y, 600, 20}} }

	checkMarginParity(t, map[string]marginParityCase{
		"inCollapsingParent": {float + `<div id=w>` + box + `</div>` + next, map[string][4]float64{
			"w": {0, 0, 600, 30}, "a": {0, 10, 600, 20}, "b": {0, 30, 600, 20},
		}},
		"floatInParent": {`<div>` + float + box + `</div>` + next, at(10)},
		"sibling":       {float + box + next, at(10)},
		"paddedParent":  {`<div style="padding-top:1px">` + float + box + `</div>`, at(31)},
		"afterContent":  {`<p>a</p>` + float + box, at(50)},
	})
}

// Any number of adjoining margins collapse to the largest positive one plus
// the most negative one, taken over the whole set and not pair by pair.
func TestMixedSignMarginSets(t *testing.T) {
	t.Parallel()

	box := func(id, style, content string) string {
		return `<div id=` + id + ` style="` + style + `">` + content + `</div>`
	}
	ink := func(id, style string) string { return box(id, "height:10px;"+style, "") }
	last := ink("c", "margin-top:5px")
	at := func(y float64) map[string][4]float64 { return map[string][4]float64{"c": {0, y, 600, 10}} }

	checkMarginParity(t, map[string]marginParityCase{
		"escapedThenSibling": {
			box("w", "margin-bottom:-15px", ink("x", "margin-bottom:20px")) + ink("c", "margin-top:10px"), at(15),
		},
		"emptyBlocks": {
			ink("x", "margin-bottom:20px") + box("e", "margin:-15px 0 -5px", "") + box("g", "margin:8px 0 10px", "") + last,
			at(15),
		},
		"twoLevels": {
			box("w", "margin-bottom:10px", box("v", "margin-bottom:-15px", ink("x", "margin-bottom:20px"))) + last, at(15),
		},
	})
}
