package layout_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// contentsRule gives the wrapper every kind of box property. None may show.
const contentsRule = `x-w { display: contents; margin: 9px; padding: 7px; border: 3px solid red; background: red;
	width: 33px; height: 44px; position: relative; left: 5px; float: left; opacity: .5; box-shadow: 0 0 4px red;
	overflow: hidden; transform: rotate(9deg); flex: 1; order: 3; z-index: 2; vertical-align: top; outline: 1px solid red }`

// paintOf lists what a page draws, op by op.
func paintOf(t *testing.T, source string) string {
	t.Helper()

	display := displayOf(t, source)

	var out strings.Builder

	for index := range display.Ops {
		op := &display.Ops[index]
		fmt.Fprintf(&out, "%d %q %.2f,%.2f %.2fx%.2f rgb %.2f,%.2f,%.2f size %.1f bold %v opacity %.2f\n",
			op.Kind, op.Text, op.X, op.Y, op.W, op.H, op.R, op.G, op.B, op.Size, op.Bold, op.Opacity())
	}

	return out.String()
}

// TestDisplayContentsPaintsLikeItsChildren compares pages that wrap elements
// in display: contents with the same pages without the wrapper. [ and ] mark
// where the wrapper opens and closes.
func TestDisplayContentsPaintsLikeItsChildren(t *testing.T) {
	t.Parallel()

	const items = `<div class="a">One</div><div class="b">Two <b>words</b></div>`

	for name, body := range map[string]string{
		"block":            `<div>[` + items + `]</div>`,
		"first margin":     `<section>[<p>A</p><p>B</p>]</section><p>C</p>`,
		"between":          `<p>A</p>[<p>B</p>]<p>C</p>`,
		"nested":           `<div>[<p>A</p>[<p>B</p>[]]]<p>C</p></div>`,
		"empty":            `<p>A</p>[]<p>B</p>`,
		"text":             `<div>before [inside <i>it</i>] after</div>`,
		"text and blocks":  `<div>before [inside <p>P</p> tail] after</div>`,
		"in a span":        `<div>a <span class="ink">[b <i>c</i> d]</span> e</div>`,
		"around a span":    `<div>a [<span class="ink">b</span>] c</div>`,
		"line break":       `<div>a [b<br>c] d</div>`,
		"white space":      `<div><span>a</span>[ ]<span>b</span></div>`,
		"flex":             `<div class="flex">[` + items + `]<div>Three</div></div>`,
		"flex column":      `<div class="flex col">[` + items + `]<div>Three</div></div>`,
		"flex wrap":        `<div class="flex wrap" style="width:120px">[` + items + `]<div>Three</div></div>`,
		"flex grow":        `<div class="flex"><div class="grow">G</div>[<div class="grow">H</div>]</div>`,
		"flex simple":      `<div class="flex col"><div class="flex">[<div class="a">One</div>]<div class="a">Two</div></div></div>`,
		"flex text":        `<div class="flex">[bare]<div>Three</div></div>`,
		"flex text joined": `<div class="flex">one [two]<div>Three</div></div>`,
		"flex inline item": `<div class="flex">[<span class="ink">S</span>]<div>Three</div></div>`,
		"flex auto margin": `<div class="flex"><div>L</div>[<div style="margin-left:auto">R</div>]</div>`,
		"flex floats":      `<div class="flex">[<div class="edge"><i style="float:left">F</i></div>]<div>T</div></div>`,
		"flex image":       `<div class="flex">[<svg width="20" height="10"><path fill="red" d="M0 0h20v10H0z"/></svg>]<div>T</div></div>`,
		"inline flex":      `<div>a <span class="iflex">[<i>b</i><i>c</i>]</span> d</div>`,
		"grid":             `<div class="grid">[` + items + `]<div>Three</div><div>Four</div></div>`,
		"grid rows":        `<div class="grid">[<div>1</div><div>2</div>][<div>3</div><div>4</div>]</div>`,
		"grid placement":   `<div class="grid">[<div style="grid-column:2">1</div>]<div style="grid-row:1;grid-column:1">2</div></div>`,
		"grid text":        `<div class="grid">[bare]<div>x</div></div>`,
		"grid z-index":     `<div class="grid">[<div class="b" style="z-index:3;grid-area:1/1">1</div>]<div class="a" style="grid-area:1/1">2</div></div>`,
		"list":             `<ul>[<li>A</li><li>B</li>]<li>C</li></ul>`,
		"ordered list":     `<ol><li>A</li>[<li>B</li>]<li>C</li></ol>`,
		"table rows":       `<table>[<tr><td>A</td><td>B</td></tr>]<tr><td>C</td><td>D</td></tr></table>`,
		"table cells":      `<table><tr>[<td>A</td>]<td>B</td></tr></table>`,
		"css table":        `<div class="table">[<div class="row">[<div class="cell">A</div>]<div class="cell">B</div></div>]</div>`,
		"absolute child":   `<div class="rel">[<div class="abs">A</div>]text</div>`,
		"absolute in flex": `<div class="rel flex">[<div class="abs">A</div>]<div>T</div></div>`,
		"float child":      `<div>[<div style="float:left" class="a">F</div>]text around it</div>`,
		"clear":            `<div><div style="float:left" class="a">F</div>[<div style="clear:left">C</div>]</div>`,
		"columns":          `<div class="cols">[<p>A</p><p>B</p>]<p>C</p><p>D</p></div>`,
		"inline block":     `<div>a [<span class="ib">b</span>] c</div>`,
		"shrink to fit":    `<div style="float:left" class="edge">[<div>wide words</div>]</div>`,
		"right to left":    `<div dir="rtl">[<div style="width:50px" class="a">A</div>]</div>`,
		"vertical":         `<div style="writing-mode:vertical-rl;height:80px">ab [cd] ef</div>`,
		"text box trim":    `<div class="trim edge">[<p>A</p>]</div>`,
		"details":          `<details open>[<summary>S</summary>]<p>P</p></details>`,
	} {
		open, closing := `<x-w>`, `</x-w>`

		page := func(open, closing string) string {
			return `<!DOCTYPE html><style>` + contentsRule + `
				.a { background: #0a0; padding: 2px } .b { background: #00a; margin: 4px } .grow { flex: 1; background: #aaa }
				.flex { display: flex; gap: 5px } .iflex { display: inline-flex; gap: 3px } .col { flex-direction: column }
				.wrap { flex-wrap: wrap } .grid { display: grid; grid-template-columns: 90px 1fr; gap: 6px }
				.ink { background: #ff0; color: #050 } .edge { border: 1px solid #000 } .rel { position: relative }
				.abs { position: absolute; left: 30px; top: 6px } .ib { display: inline-block; padding: 3px; background: #ccc }
				.table { display: table } .row { display: table-row } .cell { display: table-cell; padding: 3px }
				.cols { columns: 2 } .trim { text-box-trim: trim-both }</style>` +
				strings.NewReplacer("[", open, "]", closing).Replace(body)
		}

		if got, want := paintOf(t, page(open, closing)), paintOf(t, page("", "")); got != want {
			t.Errorf("%s: %s\n got:\n%s want:\n%s", name, body, got, want)
		}
	}
}

// TestDisplayContentsInheritance checks what the element still gives to its
// text and children: inherited properties and generated content.
func TestDisplayContentsInheritance(t *testing.T) {
	t.Parallel()

	for contents, plain := range map[string]string{
		`<div><x-w style="color:#a00;font-size:20px">text</x-w></div>`:                  `<div><span style="color:#a00;font-size:20px">text</span></div>`,
		`<div class="flex"><x-w style="color:#a00"><p>P</p></x-w></div>`:                `<div class="flex"><p style="color:#a00">P</p></div>`,
		`<div class="flex"><x-w class="gen"><i>i</i></x-w></div>`:                       `<div class="flex"><i>&lt;</i><i>i</i><i>&gt;</i></div>`,
		`<div><x-w class="gen">t</x-w></div>`:                                           `<div><i>&lt;</i>t<i>&gt;</i></div>`,
		`<div class="count"><x-w><p>a</p></x-w><x-w><p>b</p></x-w></div>`:               `<div class="count2"><p>a</p><p>b</p></div>`,
		`<p>A</p><img class="c" src="x" width="9" height="9"><input class="c"><p>B</p>`: `<p>A</p><p>B</p>`,
		`<p>A</p><x-w style="display:none"><p>N</p></x-w><p>B</p>`:                      `<p>A</p><p>B</p>`,
	} {
		const style = `<!DOCTYPE html><style>` + contentsRule + ` .flex { display: flex; gap: 5px } .c { display: contents }
			.gen::before { content: "<"; font-style: italic } .gen::after { content: ">"; font-style: italic }
			.count, .count2 { counter-reset: n } .count2 p { counter-increment: n }
			.count2 p::before { content: counter(n) } .count x-w { counter-increment: n } .count p::before { content: counter(n) }</style>`

		if got, want := paintOf(t, style+contents), paintOf(t, style+plain); got != want {
			t.Errorf("%s\n got:\n%s want:\n%s", contents, got, want)
		}
	}
}

// TestDisplayContentsInContainerQuery checks a page that has its first
// display: contents only in the second style pass, the one with container sizes.
func TestDisplayContentsInContainerQuery(t *testing.T) {
	t.Parallel()

	const style = `<!DOCTYPE html><style>.q { container-type: inline-size } .flex { display: flex; gap: 5px }
		@container (min-width: 100px) { x-w { display: contents } }</style>`

	got := paintOf(t, style+`<div class="q"><div class="flex"><x-w><p>A</p><p>B</p></x-w><p>C</p></div></div>`)
	want := paintOf(t, style+`<div class="q"><div class="flex"><p>A</p><p>B</p><p>C</p></div></div>`)

	if got != want {
		t.Errorf("got:\n%s want:\n%s", got, want)
	}
}

// TestDisplayContentsLink checks that text in a link without a box still
// belongs to the link.
func TestDisplayContentsLink(t *testing.T) {
	t.Parallel()

	display := displayOf(t, `<!DOCTYPE html><div style="display:flex"><a href="/x" style="display:contents">go on</a></div><div><a href="/x" style="display:contents">go <b>on</b></a></div>`)

	var linked, text float64

	for index := range display.Ops {
		if op := &display.Ops[index]; op.LinkURI() == "/x" {
			linked += op.W
		} else if op.Kind == layout.DisplayOpText {
			text += op.W
		}
	}

	if text == 0 || math.Abs(linked-text) > 0.01 {
		t.Errorf("the link covers %.2fpt of %.2fpt of text", linked, text)
	}
}
