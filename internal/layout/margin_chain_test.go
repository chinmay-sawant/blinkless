package layout

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// boxRect returns the left and top border edge in CSS px by element id.
func boxRect(t *testing.T, res *Result, id string) (float64, float64) {
	t.Helper()

	var walk func(*box) *box

	walk = func(cur *box) *box {
		if cur.node != nil && cur.node.Attribute("id") == id {
			return cur
		}

		for _, child := range cur.children {
			if found := walk(child); found != nil {
				return found
			}
		}

		return nil
	}

	found := walk(res.root)
	if found == nil {
		t.Fatalf("no box for #%s", id)
	}

	return found.x / pxToPt(1), found.y / pxToPt(1)
}

// The wanted values are headless Chrome 143 getBoundingClientRect tops in CSS
// px. Each case lists "id=top" pairs.
func TestMarginParityWithChrome(t *testing.T) {
	t.Parallel()

	const base = `body{margin:0;font-size:16px;line-height:20px}div,p{margin:0}p{height:20px}`

	const (
		tail  = `<p id=b>b</p>`
		child = `<p id=a style="margin-top:30px">a</p>`
		float = `<div id=f style="float:left;width:10px;height:10px"></div>`
		empty = `<div style="margin:10px 0 30px"></div>`
		first = `<p id=a>a</p>`
	)

	wrap := func(style, inner string) string {
		return `<div id=w style="` + style + `">` + inner + `</div>` + tail
	}

	cases := map[string]struct {
		css, html string
		want      map[string]float64
	}{
		"parent":       {"", wrap("", child), map[string]float64{"w": 30, "a": 30, "b": 50}},
		"parentBigger": {"", wrap("margin-top:50px", child), map[string]float64{"w": 50, "a": 50}},
		"nested":       {"", wrap("", `<div id=v>`+child+`</div>`), map[string]float64{"w": 30, "v": 30, "a": 30}},
		"afterText":    {"", "x" + wrap("", child), map[string]float64{"w": 50, "a": 50}},
		"padTop":       {"", wrap("padding-top:1px", child), map[string]float64{"w": 0, "a": 31}},
		"flowRoot":     {"", wrap("display:flow-root", child), map[string]float64{"w": 0, "a": 30}},
		"fixedHeight":  {"", wrap("height:100px", child), map[string]float64{"w": 30, "b": 130}},
		"minHeight":    {"", wrap("min-height:100px", child), map[string]float64{"w": 30, "b": 130}},
		"bodyPadded":   {"body{padding-top:1px}", wrap("", child), map[string]float64{"w": 31, "a": 31}},
		"tableCell": {
			"table{border-spacing:0}td{padding:0}",
			`<table><tr><td><div id=v>` + child + `</div></td></tr></table>`,
			map[string]float64{"v": 30, "a": 30},
		},
		"negativeMix": {
			"body{padding-top:1px}", wrap("margin-top:20px", `<p id=a style="margin-top:-10px">a</p>`),
			map[string]float64{"w": 11, "a": 11},
		},
		"negativeBoth": {
			"body{padding-top:40px}", wrap("margin-top:-5px", `<p id=a style="margin-top:-10px">a</p>`),
			map[string]float64{"w": 30, "a": 30},
		},
		"clearedChild": {
			"", `<div style="float:left;width:10px;height:50px"></div>` +
				wrap("", `<p id=a style="margin-top:30px;clear:left">a</p>`),
			map[string]float64{"w": 0, "a": 50},
		},
		"floatLast": {
			"", wrap("", `<p id=a style="margin-bottom:40px">a</p>`+float),
			map[string]float64{"f": 60, "b": 60},
		},
		"floatLastPadded": {
			"", wrap("padding-bottom:1px", `<p id=a style="margin-bottom:40px">a</p>`+float),
			map[string]float64{"f": 60, "b": 61},
		},
		"floatBetween": {
			"", `<p style="margin-bottom:40px">a</p>` + float + `<p id=b style="margin-top:10px">b</p>`,
			map[string]float64{"f": 60, "b": 60},
		},
		"floatCleared": {
			"", `<p style="margin-bottom:20px">a</p>` + float +
				`<div id=g style="float:left;width:10px;height:10px;clear:left"></div><p id=b style="margin-top:50px">b</p>`,
			map[string]float64{"f": 40, "g": 50, "b": 70},
		},
		"empty":        {"", first + `<div style="margin:10px 0 30px"></div>` + tail, map[string]float64{"b": 50}},
		"emptyBetween": {"", `<p style="margin-bottom:20px">a</p>` + empty + `<p id=b style="margin-top:25px">b</p>`, map[string]float64{"b": 50}},
		"emptyTwo":     {"", first + empty + `<div style="margin:15px 0 5px"></div>` + tail, map[string]float64{"b": 50}},
		"emptyNested": {
			"", first + `<div style="margin:10px 0"><div style="margin:30px 0"></div></div>` + tail,
			map[string]float64{"b": 50},
		},
		"emptyFirst": {
			"", wrap("", empty+`<p id=a style="margin-top:5px">a</p>`),
			map[string]float64{"w": 30, "a": 30, "b": 50},
		},
		"emptyInEmpty": {"", first + `<div id=w style="margin:5px 0">` + empty + `</div>` + tail, map[string]float64{"w": 50, "b": 50}},
		"emptyLast":    {"", wrap("", first+empty), map[string]float64{"b": 50}},
		"emptyLastPad": {"", wrap("padding-bottom:1px", first+empty), map[string]float64{"b": 51}},
		"emptyHeight":  {"", first + `<div style="margin:10px 0 30px;height:5px"></div>` + tail, map[string]float64{"b": 65}},
		"emptyBorder":  {"", first + `<div style="margin:10px 0 30px;border-top:1px solid"></div>` + tail, map[string]float64{"b": 61}},
		// The margin stays inside a box that starts a page, as in Chrome.
		"forcedBreak": {
			"", `<p>a</p><div id=w style="break-before:page">` + child + `</div>`,
			map[string]float64{"w": 20, "a": 50},
		},
		"forcedEmpty": {
			"", `<p>a</p><div id=w style="break-before:page"></div>` + child,
			map[string]float64{"w": 20, "a": 50},
		},
		"siblingNegative": {
			"", `<p style="margin-bottom:-5px">a</p><p id=b style="margin-top:-10px">b</p>`,
			map[string]float64{"b": 10},
		},
		"siblingMixed": {
			"", `<p style="margin-bottom:20px">a</p><p id=b style="margin-top:-10px">b</p>`,
			map[string]float64{"b": 30},
		},
	}

	for name, tc := range cases {
		res := layoutHTML(t, tc.html, sheet(t, base+tc.css))

		for id, want := range tc.want {
			if _, got := boxRect(t, res, id); math.Abs(got-want) > 0.5 {
				t.Errorf("%s: #%s top %.2fpx, Chrome %.0fpx", name, id, got, want)
			}
		}
	}
}

// Left edges from Chrome 143 in a 600px (450pt) viewport.
func TestTableHorizontalMargins(t *testing.T) {
	t.Parallel()

	const base = `body{margin:0}table{border-spacing:0}td{padding:0}`

	cell := func(style, text string) string {
		return `<table id=t style="` + style + `"><tr><td>` + text + `</td></tr></table>`
	}
	width := testViewport / pxToPt(1)
	cases := map[string]struct {
		html        string
		left, width float64
	}{
		"left":       {cell("margin-left:40px;width:200px", "a"), 40, 200},
		"rightFill":  {cell("margin-right:40px", strings.Repeat("word ", 200)), 0, width - 40},
		"leftFill":   {cell("margin-left:40px", strings.Repeat("word ", 200)), 40, width - 40},
		"percent":    {cell("margin-left:40px;width:100%", "a"), 40, width},
		"centered":   {cell("margin:0 auto;width:200px", "a"), (width - 200) / 2, 200},
		"centerPct":  {cell("margin:0 auto;width:50%", "a"), width / 4, width / 2},
		"autoLeft":   {cell("margin-left:auto;width:200px", "a"), width - 200, 200},
		"inFloat":    {cell("float:left;margin-left:40px;width:100px", "a"), 40, 100},
		"absolute":   {cell("position:absolute;margin-left:40px;width:100px", "a"), 40, 100},
		"flexItem":   {`<div style="display:flex">` + cell("margin-left:40px;width:100px", "a") + `</div>`, 40, 100},
		"captionTop": {`<table id=t style="margin:0 auto;width:200px"><caption>c</caption><tr><td>a</td></tr></table>`, (width - 200) / 2, 200},
	}

	for name, tc := range cases {
		res := layoutHTML(t, tc.html, sheet(t, base))
		left, _ := boxRect(t, res, "t")

		var tableW float64

		for _, cur := range res.boxes {
			if cur.node != nil && cur.node.Attribute("id") == "t" {
				tableW = cur.w / pxToPt(1)
			}
		}

		if math.Abs(left-tc.left) > 0.5 || (tableW != 0 && math.Abs(tableW-tc.width) > 0.5) {
			t.Errorf("%s: table at %.2fpx width %.2f, want %.0fpx width %.0f", name, left, tableW, tc.left, tc.width)
		}
	}
}

// Changing a margin that passes through a patched box moves the box, and
// viewport culling places it where a full layout does.
func TestPassedTopMarginRelayoutAndCull(t *testing.T) {
	t.Parallel()

	root := mustParse(t, `<html><body><p>a</p><div id="wrap"><p id="inner">b</p></div><p>c</p></body></html>`)
	opts := relayoutOptionsForCSS(t, relayoutFixtureCSS+`#inner{margin:30px 0 0}.mark{margin-top:80px !important}`)

	prev, err := Layout(root, opts)
	if err != nil {
		t.Fatal(err)
	}

	wrap := relayoutNodeByID(t, root, "wrap")
	relayoutNodeByID(t, root, "inner").Attrs["class"] = "mark"

	if _, err := RelayoutSubtree(t.Context(), prev, wrap, opts); !errors.Is(err, errSubtreeResized) {
		t.Errorf("relayout after a passed margin changed: %v, want errSubtreeResized", err)
	}

	const src = `<body style="margin:0"><div style="height:2000px"></div>` +
		`<div style="height:50px"><p style="margin:30px 0 0">x</p></div><p id=b>b</p></body>`

	full := layoutHTML(t, src)

	culled, err := Layout(mustParse(t, src), Options{
		Width: testViewport, Height: 800, ViewportCull: true, CullTopPt: 0, CullBottomPt: 100,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, want := boxRect(t, full, "b")
	if _, got := boxRect(t, culled, "b"); math.Abs(got-want) > 0.01 {
		t.Errorf("culled layout places b at %.2fpx, full at %.2fpx", got, want)
	}

}
