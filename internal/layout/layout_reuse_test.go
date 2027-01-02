package layout

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// The oracle of every test in this file is a fresh layout of the same final
// document: operations, their order and IDs, and the box tree have to match.
// The counters prove which path ran, so no test depends on timing.

const reuseTolerance = 1e-6

// reuseSkippedBoxFields hold identity or per-run scratch, not layout output.
// children, node and style are compared by compareReuseBoxes itself.
var reuseSkippedBoxFields = map[string]bool{
	"node": true, "style": true, "children": true, "rows": true, "repaintBackground": true,
	"deferredChrome": true, "extraDeferredChrome": true, "preorderRank": true,
	"chromeStart": true, "chromeEnd": true, "hasChromeSpan": true,
	"reuseIdx": true, "clipCut": true, "motionParent": true,
}

// diffNear compares two values field by field with a tolerance on floats and
// returns the path of the first difference, or "".
func diffNear(path string, left, right reflect.Value, skip map[string]bool) string {
	if left.Kind() != right.Kind() {
		return path + ": kind"
	}

	switch left.Kind() {
	case reflect.Float64, reflect.Float32:
		if math.Abs(left.Float()-right.Float()) > reuseTolerance {
			return fmt.Sprintf("%s: %v != %v", path, left.Float(), right.Float())
		}
	case reflect.Pointer:
		if left.Pointer() == right.Pointer() {
			return ""
		}

		if left.IsNil() || right.IsNil() {
			return path + ": one side is nil"
		}

		return diffNear(path, left.Elem(), right.Elem(), skip)
	case reflect.Struct:
		for idx := range left.NumField() {
			name := left.Type().Field(idx).Name
			if skip[name] {
				continue
			}

			if diff := diffNear(path+"."+name, left.Field(idx), right.Field(idx), skip); diff != "" {
				return diff
			}
		}
	case reflect.Slice, reflect.Array:
		if left.Len() != right.Len() {
			return fmt.Sprintf("%s: length %d != %d", path, left.Len(), right.Len())
		}

		for idx := range left.Len() {
			if diff := diffNear(fmt.Sprintf("%s[%d]", path, idx), left.Index(idx), right.Index(idx), skip); diff != "" {
				return diff
			}
		}
	case reflect.String:
		if left.String() != right.String() {
			return fmt.Sprintf("%s: %q != %q", path, left.String(), right.String())
		}
	case reflect.Bool:
		if left.Bool() != right.Bool() {
			return fmt.Sprintf("%s: %v != %v", path, left.Bool(), right.Bool())
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if left.Int() != right.Int() {
			return fmt.Sprintf("%s: %d != %d", path, left.Int(), right.Int())
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if left.Uint() != right.Uint() {
			return fmt.Sprintf("%s: %d != %d", path, left.Uint(), right.Uint())
		}
	case reflect.Map:
		if left.Len() != right.Len() {
			return path + ": map length"
		}
	default:
		if left.IsNil() != right.IsNil() {
			return path + ": nil mismatch"
		}
	}

	return ""
}

func compareReuseOps(got, want []Op) string {
	if len(got) != len(want) {
		return fmt.Sprintf("%d operations, want %d", len(got), len(want))
	}

	for idx := range want {
		left, right := got[idx], want[idx]
		left.bindEmptyExtra()
		right.bindEmptyExtra()

		if diff := diffNear("op", reflect.ValueOf(left), reflect.ValueOf(right), nil); diff != "" {
			return fmt.Sprintf("operation %d (kind %d %q): %s", idx, right.Kind, right.Text, diff)
		}
	}

	return ""
}

func compareReuseBoxes(got, want *box) string {
	where := "box " + want.node.Name + "#" + want.node.Attribute("id")

	if got.node.Name != want.node.Name || got.node.Attribute("id") != want.node.Attribute("id") {
		return where + ": matched " + got.node.Name + "#" + got.node.Attribute("id")
	}

	left, right := *got, *want
	if left.opEnd < left.opStart && right.opEnd < right.opStart {
		// A box without operations has an empty range. Chrome merging never
		// renumbers it, so where it points says nothing in a fresh layout either.
		left.opStart, left.opEnd = right.opStart, right.opEnd
	}

	if diff := diffNear(where, reflect.ValueOf(left), reflect.ValueOf(right), reuseSkippedBoxFields); diff != "" {
		return diff
	}

	if !styleInternEqual(got.style, want.style) {
		return where + ": style differs"
	}

	if (got.repaintBackground == nil) != (want.repaintBackground == nil) {
		return where + ": background repainter"
	}

	if want.repaintBackground != nil {
		diff := compareReuseOps(got.repaintBackground(1, 2, 30, 40), want.repaintBackground(1, 2, 30, 40))
		if diff != "" {
			return where + ": repainted background: " + diff
		}
	}

	if len(got.children) != len(want.children) {
		return fmt.Sprintf("%s: %d children, want %d", where, len(got.children), len(want.children))
	}

	if len(got.rows) != len(want.rows) {
		return where + ": row count"
	}

	for idx := range want.children {
		if diff := compareReuseBoxes(got.children[idx], want.children[idx]); diff != "" {
			return diff
		}
	}

	for idx := range want.rows {
		for cell := range want.rows[idx] {
			if diff := compareReuseBoxes(got.rows[idx][cell], want.rows[idx][cell]); diff != "" {
				return "row cell " + diff
			}
		}
	}

	return ""
}

// reuseRig replays frames of one page. Each frame is parsed again, as a
// template host does, and laid out on top of the frame before it.
type reuseRig struct {
	t    *testing.T
	opts Options
	prev *Result
}

func newReuseRig(t *testing.T, cssText string) *reuseRig {
	t.Helper()

	opts := relayoutOptionsForCSS(t, cssText)
	opts.InsideBorders = true

	return &reuseRig{t: t, opts: opts}
}

// frame lays the document out with reuse, compares it with a fresh layout and
// returns what was reused.
func (r *reuseRig) frame(name, body string) ReuseCounts {
	r.t.Helper()

	got, err := WithPrevious(r.t.Context(), mustParse(r.t, body), r.opts, r.prev, prevOpsOf(r.prev))
	if err != nil {
		r.t.Fatalf("%s: WithPrevious: %v", name, err)
	}

	want, err := Layout(mustParse(r.t, body), r.opts)
	if err != nil {
		r.t.Fatalf("%s: Layout: %v", name, err)
	}

	if diff := compareReuseOps(got.Ops, want.Ops); diff != "" {
		r.t.Fatalf("%s: reused %+v: %s", name, got.ReuseCounts(), diff)
	}

	if diff := compareReuseBoxes(got.rootBox, want.rootBox); diff != "" {
		r.t.Fatalf("%s: reused %+v: %s", name, got.ReuseCounts(), diff)
	}

	if got.Height != want.Height || got.MaxContentX != want.MaxContentX || got.HasFragmentLinks != want.HasFragmentLinks {
		r.t.Fatalf("%s: canvas %v/%v, want %v/%v", name, got.Height, got.MaxContentX, want.Height, want.MaxContentX)
	}

	// The host releases the replaced layout once the new one is committed.
	r.prev.Release()
	r.prev = got

	return got.ReuseCounts()
}

func prevOpsOf(res *Result) []Op {
	if res == nil {
		return nil
	}

	return res.Ops
}

const reuseThemeCSS = `
*{box-sizing:border-box}
body{margin:0;font:14px sans-serif;background:#f4f5f7;color:#1f2430}
.dark{background:#15171c;color:#e6e8ee}
.card{display:flex;gap:14px;margin:12px 0;background:#fff;border:1px solid #dde0e6;border-radius:10px;padding:14px;
 box-shadow:0 1px 4px rgba(20,24,40,.10)}
.card:hover{background:#eef3ff}
.dark .card{background:#1f222a;border-color:#333845}
.list{width:500px;margin:0 auto}
.av{width:44px;height:44px;border-radius:22px;background:linear-gradient(135deg,#ff8a5b,#b05bff)}
.body{flex:1}.muted{color:#6b7280}
.tag{display:inline-block;padding:3px 9px;border-radius:10px;background:#e7ebf5;margin-right:6px;font-size:12px}
.top{position:sticky;top:0;height:56px;padding:16px;background:#fff;border-bottom:1px solid #dde0e6;z-index:5}
table{width:100%;border-collapse:collapse}td,th{padding:5px 10px;border-bottom:1px solid #dde0e6;text-align:left}
.grid{display:grid;grid-template-columns:repeat(3,1fr);gap:10px}
`

func reuseCards(ids ...int) string {
	var out strings.Builder

	for _, id := range ids {
		fmt.Fprintf(&out, `<div class="card" id="r%d"><div class="av"></div><div class="body"><b>Entry %d</b>`+
			`<p id="t%d">Update %d: the build finished and the checks are queued</p><span class="tag">design</span>`+
			`<span class="tag">release</span></div></div>`, id, id, id, id*7)
	}

	return out.String()
}

func reuseTheme(dark bool, inner string) string {
	class := ""
	if dark {
		class = "dark"
	}

	return `<html><body><div class="` + class + `">` + inner + `</div></body></html>`
}

// TestReuseRecolorsThemeToggle toggles a theme class on the page wrapper, back
// and forth. The wrapper's own background appears and disappears, so it is
// built; its children keep their geometry and only change color.
func TestReuseRecolorsThemeToggle(t *testing.T) {
	t.Parallel()

	shapes := map[string]string{
		"cards": `<div class="top">Status</div><div class="list">` + reuseCards(1, 2, 3, 4) + `</div>`,
		"table": `<p>Head</p><table><tr><th>A</th><th>B</th></tr><tr><td>one</td><td>two</td></tr><tr><td>three</td><td>four</td></tr></table>`,
		"grid":  `<div class="grid">` + reuseCards(1, 2, 3, 4, 5) + `</div><p class="muted">muted stays</p>`,
	}

	for name, inner := range shapes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rig := newReuseRig(t, reuseThemeCSS)
			rig.frame("first", reuseTheme(false, inner))

			for step := range 5 {
				counts := rig.frame(fmt.Sprintf("toggle %d", step), reuseTheme(step%2 == 0, inner))
				if counts.Recolored == 0 {
					t.Fatalf("toggle %d recolored nothing: %+v", step, counts)
				}
			}
		})
	}
}

// TestReuseMovesStreamedCards drops the first card and appends one. The cards
// that stay are moved, not laid out again.
func TestReuseMovesStreamedCards(t *testing.T) {
	t.Parallel()

	rig := newReuseRig(t, reuseThemeCSS)
	page := func(first int) string {
		return reuseTheme(false, `<div class="top">Status</div><div class="list">`+
			reuseCards(first, first+1, first+2, first+3, first+4)+`</div>`)
	}
	rig.frame("first", page(0))

	for step := 1; step < 6; step++ {
		if counts := rig.frame(fmt.Sprintf("step %d", step), page(step)); counts.Moved < 2 {
			t.Fatalf("step %d moved %+v, want the kept cards", step, counts)
		}
	}
}

// reuseCase is one change whose result must match a fresh layout.
type reuseCase struct {
	name   string
	css    string
	frames []string
	// reused is the least number of reused subtrees in the last frame.
	reused int
	// kept lists IDs that must not be reused in the last frame.
	recolored int
}

func reuseAdversarialCases() []reuseCase {
	wrap := func(class, inner string) string {
		return `<html><body><div class="` + class + `">` + inner + `</div></body></html>`
	}
	list := func(items ...string) string {
		var out strings.Builder
		for _, item := range items {
			out.WriteString(`<div class="row" id="` + item + `"><p>` + item + ` text</p></div>`)
		}

		return `<html><body><div class="list">` + out.String() + `</div><p>after</p></body></html>`
	}

	return []reuseCase{
		{
			name: "zebra rows change parity", css: `.row{padding:4px}.row:nth-child(odd){background:#eee;color:#111}.row:nth-child(even){color:#933}`,
			frames: []string{list("a", "b", "c", "d"), list("b", "c", "d", "e"), list("c", "d", "e", "f")}, reused: 1,
		},
		{
			name: "zebra rows change padding", css: `.row:nth-child(odd){padding:9px;background:#eee}`,
			frames: []string{list("a", "b", "c", "d"), list("b", "c", "d", "e")},
		},
		{
			name: "first and last child margins collapse through the list", css: `.row{margin:10px 0}.row p{margin:17px 0}`,
			frames: []string{list("a", "b", "c"), list("b", "c", "d"), list("c", "b", "d"), list("d"), list("d", "a")},
		},
		{
			name: "sibling selector at the edge", css: `.row + .row{margin-top:20px;border-top:1px solid red}`,
			frames: []string{list("a", "b", "c"), list("b", "c", "d"), list("c", "d")},
		},
		{
			name: "class changes padding and color", css: `.on .p{padding:11px;color:red;background:#abc}.p{color:#222}.q{color:#444}`,
			frames: []string{
				wrap("", `<div class="p">one</div><div class="q">two</div>`), wrap("on", `<div class="p">one</div><div class="q">two</div>`),
				wrap("", `<div class="p">one</div><div class="q">two</div>`),
			}, reused: 1,
		},
		{
			name: "em chain", css: `.on{font-size:20px}.a{font-size:1.2em;padding:.5em}.b{width:10em;color:inherit}`,
			frames: []string{wrap("", `<div class="a"><div class="b">x y z</div></div>`), wrap("on", `<div class="a"><div class="b">x y z</div></div>`)},
		},
		{
			name: "currentcolor chrome", css: `.on{color:#c00}.a{border:2px solid;padding:3px}.b{background:currentColor;height:9px}.c{box-shadow:0 2px 3px currentColor;padding:2px}` +
				`.d{outline:1px solid currentColor}.e{background:linear-gradient(currentColor,#fff);height:12px}`,
			frames: []string{
				wrap("", `<div class="a">a</div><div class="b"></div><div class="c">c</div><div class="d">d</div><div class="e"></div>`),
				wrap("on", `<div class="a">a</div><div class="b"></div><div class="c">c</div><div class="d">d</div><div class="e"></div>`),
			}, recolored: 2,
		},
		{
			name: "text color consumers", css: `.on{color:#0a0}.u{text-decoration:underline}.s{text-shadow:1px 1px 2px #999}.k{-webkit-text-stroke:1px;font-size:30px}` +
				`.m{text-emphasis:dot}.t{text-decoration:line-through;text-decoration-color:red}`,
			frames: []string{
				wrap("", `<p class="u">u</p><p class="s">s</p><p class="k">k</p><p class="m">m</p><p class="t">t</p><ul><li>li</li></ul><a href="#x">l</a>`),
				wrap("on", `<p class="u">u</p><p class="s">s</p><p class="k">k</p><p class="m">m</p><p class="t">t</p><ul><li>li</li></ul><a href="#x">l</a>`),
			},
		},
		{
			name: "two runs merge into one color", css: `b{font-weight:normal;color:#123}.on b{color:#000}`,
			frames: []string{wrap("", `<p>x<b>y</b>z</p>`), wrap("on", `<p>x<b>y</b>z</p>`), wrap("", `<p>x<b>y</b>z</p>`)},
		},
		{
			name: "background appears and disappears", css: `.on .a{background:#ff0}.on .b{border-color:transparent}.b{border:3px solid #333}.a,.b{padding:5px}`,
			frames: []string{
				wrap("", `<div class="a">a</div><div class="b">b</div>`), wrap("on", `<div class="a">a</div><div class="b">b</div>`),
				wrap("", `<div class="a">a</div><div class="b">b</div>`),
			},
		},
		{
			name: "inline backgrounds and borders", css: `.on span{background:#fe0;border:1px solid red}span{border:1px solid #333;padding:2px}`,
			frames: []string{wrap("", `<p>a <span>b</span> c</p>`), wrap("on", `<p>a <span>b</span> c</p>`)},
		},
		{
			name: "alpha colors", css: `.on .a{color:rgba(0,0,0,.5);background:rgba(9,9,9,.3)}.a{background:#eee}`,
			frames: []string{wrap("", `<div class="a">a</div>`), wrap("on", `<div class="a">a</div>`), wrap("", `<div class="a">a</div>`)},
		},
		{
			name: "floats beside kept blocks", css: `.f{float:left;width:90px;height:50px;background:#ccc}.row{padding:3px}`,
			frames: []string{
				wrap("", `<div class="f"></div><div class="row"><p>one two three four five six</p></div><div class="row"><p>b</p></div>`),
				wrap("", `<div class="f" style="width:200px"></div><div class="row"><p>one two three four five six</p></div><div class="row"><p>b</p></div>`),
			},
		},
		{
			name: "out of flow and sticky children", css: `.row{position:relative;padding:4px}.row i{position:absolute;right:0;top:0}.s{position:sticky;top:0;background:#fff}`,
			frames: []string{
				wrap("", `<div class="s">s</div><div class="row" id="a"><p>a</p><i>x</i></div><div class="row" id="b"><p>b</p><i>y</i></div>`),
				wrap("", `<div class="s">s</div><p>new</p><div class="row" id="b"><p>b</p><i>y</i></div><div class="row" id="c"><p>c</p><i>z</i></div>`),
			},
		},
		{
			name: "counters and list numbers", css: `.n{counter-increment:k}.n::before{content:counter(k) ". "}`,
			frames: []string{
				wrap("", `<div class="n">a</div><div class="n">b</div><ol><li>x</li><li>y</li></ol>`),
				wrap("", `<div class="n">b</div><div class="n">c</div><ol><li>y</li><li>z</li></ol>`),
			},
		},
		{
			name: "overflow clips kept rows", css: `.list{height:60px;overflow:hidden}.row{height:25px;background:#eee}`,
			frames: []string{list("a", "b", "c", "d"), list("b", "c", "d", "e"), list("c", "d", "e", "a")}, reused: 1,
		},
		{
			name: "clip cuts the background but not the text", css: `.list{height:100px;overflow:hidden}.row{height:60px;background:#eee}.row p{margin:0}`,
			frames: []string{list("a", "b", "c", "d"), list("b", "c", "d", "e"), list("c", "d", "e", "a")}, reused: 1,
		},
		{
			name: "generated content follows an ancestor", css: `.n::before{content:"a"}.on .n::before{content:"bb";color:red}.m::after{content:"";display:block;height:4px}` +
				`.on .m::after{height:9px}`,
			frames: []string{
				wrap("", `<div class="n">x</div><div class="m">y</div><p>z</p>`), wrap("on", `<div class="n">x</div><div class="m">y</div><p>z</p>`),
			}, reused: 1,
		},
		{
			name: "parent changes its formatting context", css: `.on{display:flex}.fr{display:flow-root}.pad{padding-top:1px}.in p{margin:12px 0}`,
			frames: []string{
				wrap("", `<div class="in"><p>one</p></div><div class="in"><p>two</p></div>`), wrap("on", `<div class="in"><p>one</p></div><div class="in"><p>two</p></div>`),
				wrap("fr", `<div class="in"><p>one</p></div><div class="in"><p>two</p></div>`), wrap("pad", `<div class="in"><p>one</p></div><div class="in"><p>two</p></div>`),
			},
		},
		{
			name: "percent and container width", css: `.list{width:50%}.on .list{width:60%}.row{width:80%}`,
			frames: []string{
				wrap("", `<div class="list"><div class="row">words that wrap at some width, more words</div></div>`),
				wrap("on", `<div class="list"><div class="row">words that wrap at some width, more words</div></div>`),
			},
		},
		{
			name: "opacity transform and groups", css: `.a{opacity:.5}.b{transform:translate(3px,4px)}.c{filter:blur(2px)}.on{color:#900}.a,.b,.c{background:#ddd}`,
			frames: []string{
				wrap("", `<div class="a">a</div><div class="b">b</div><div class="c">c</div>`),
				wrap("on", `<div class="a">a</div><div class="b">b</div><div class="c">c</div>`),
			},
		},
		{
			name: "z-index wrapper around kept rows", css: `.on{position:relative;z-index:3}.row{background:#eee}`,
			frames: []string{wrap("", `<div class="row"><p>a</p></div>`), wrap("on", `<div class="row"><p>a</p></div>`), wrap("", `<div class="row"><p>a</p></div>`)},
			reused: 1,
		},
		{
			name: "controls", css: `.on{color:#06c}input{color:inherit}`,
			frames: []string{
				wrap("", `<input type="text" value="v"><input type="checkbox" checked><button>go</button><hr><progress value=".3"></progress>`),
				wrap("on", `<input type="text" value="v"><input type="checkbox" checked><button>go</button><hr><progress value=".3"></progress>`),
			},
		},
		{
			name: "flex item sizes follow siblings", css: `.f{display:flex;width:400px}.f div{flex:1 1 auto;padding:2px}.c{flex-direction:column;height:200px}`,
			frames: []string{
				wrap("", `<div class="f"><div>a</div><div>bb</div></div><div class="f c"><div>a</div><div>b</div></div>`),
				wrap("", `<div class="f"><div>a</div><div>bb longer</div></div><div class="f c"><div>a</div><div>b</div><div>c</div></div>`),
			},
		},
		{
			name: "duplicated content", css: `.row{padding:2px}`,
			frames: []string{
				wrap("", `<div class="row">same</div><div class="row">same</div><div class="row">same</div>`),
				wrap("", `<div class="row">same</div><p>x</p><div class="row">same</div>`),
			}, reused: 2,
		},
		{
			name: "collapsed table colors", css: `table{border-collapse:collapse}td{border:1px solid #999}.on td{border-color:#00f}.on tr{background:#eee}`,
			frames: []string{
				wrap("", `<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>`),
				wrap("on", `<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>`),
			},
		},
		{
			name: "visibility and display", css: `.on .a{visibility:hidden}.on .b{display:none}`,
			frames: []string{
				wrap("", `<div class="a">a</div><div class="b">b</div><div class="c">c</div>`),
				wrap("on", `<div class="a">a</div><div class="b">b</div><div class="c">c</div>`),
			}, reused: 1,
		},
	}
}

func TestReuseAdversarial(t *testing.T) {
	t.Parallel()

	for _, test := range reuseAdversarialCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rig := newReuseRig(t, test.css)

			var counts ReuseCounts
			for idx, body := range test.frames {
				counts = rig.frame(fmt.Sprintf("frame %d", idx), body)
			}

			if counts.Reused < test.reused || counts.Recolored < test.recolored {
				t.Fatalf("last frame reused %+v, want at least %d reused and %d recolored", counts, test.reused, test.recolored)
			}
		})
	}
}

// TestReuseStateChange changes hover and focus during a list and theme change.
func TestReuseStateChange(t *testing.T) {
	t.Parallel()

	rig := newReuseRig(t, reuseThemeCSS+`.card:focus{padding:20px}.card:active{color:red}`)
	page := func(dark bool, ids ...int) string {
		return reuseTheme(dark, `<div class="list">`+reuseCards(ids...)+`</div>`)
	}

	rig.frame("first", page(false, 1, 2, 3, 4))
	rig.opts.State.Hover = "r2"
	rig.frame("hover while toggling", page(true, 1, 2, 3, 4))
	rig.opts.State.Focus = "r3"
	rig.frame("focus while streaming", page(true, 2, 3, 4, 5))
	rig.opts.State.Active, rig.opts.State.Hover = "r4", "r3"

	if counts := rig.frame("active while toggling back", page(false, 3, 4, 5, 6)); counts.Reused == 0 {
		t.Fatalf("nothing reused: %+v", counts)
	}
}

// TestReuseRefusesChangedInputs covers the inputs that disable reuse as a
// whole: the options of the layout, and operations the host painted over.
func TestReuseRefusesChangedInputs(t *testing.T) {
	t.Parallel()

	body := reuseTheme(false, `<div class="list">`+reuseCards(1, 2, 3)+`</div>`)

	t.Run("options", func(t *testing.T) {
		t.Parallel()

		rig := newReuseRig(t, reuseThemeCSS)
		rig.frame("first", body)
		rig.opts.Width += 40

		if counts := rig.frame("wider", body); counts.Reused != 0 {
			t.Fatalf("a resized page reused %+v", counts)
		}

		rig.opts.Zoom = 1.5
		if counts := rig.frame("zoomed", body); counts.Reused != 0 {
			t.Fatalf("a zoomed page reused %+v", counts)
		}

		if counts := rig.frame("same again", body); counts.Reused == 0 {
			t.Fatal("an unchanged page reused nothing")
		}
	})

	t.Run("host edited operations", func(t *testing.T) {
		t.Parallel()

		rig := newReuseRig(t, reuseThemeCSS)
		rig.frame("first", body)
		rig.prev.Ops[len(rig.prev.Ops)-1].X += 3

		if counts := rig.frame("after the edit", body); counts.Reused != 0 {
			t.Fatalf("edited operations were reused: %+v", counts)
		}
	})
}

// reuseTable is a data grid like a log or a monitoring page shows.
func reuseTable(class string, from, to int, cell func(row, col int) string) string {
	var out strings.Builder

	fmt.Fprintf(&out, `<div class="%s"><p>Grid</p><table><tr><th>Name</th><th>A</th><th>B</th></tr>`, class)

	for row := from; row < to; row++ {
		fmt.Fprintf(&out, `<tr id="r%d">`, row)

		for col := range 3 {
			fmt.Fprintf(&out, `<td>%s</td>`, cell(row, col))
		}

		out.WriteString(`</tr>`)
	}

	return out.String() + `</table></div>`
}

// TestReuseKeepsTableCells streams rows through tables. The table is laid out
// again each time; the content of the cells that stayed is copied.
func TestReuseKeepsTableCells(t *testing.T) {
	t.Parallel()

	plain := func(row, col int) string { return fmt.Sprintf("Entry %04d", row*7+col) }
	wide := func(row, col int) string {
		if row == 22 && col == 1 {
			return "one cell that is much wider than every other cell of its column"
		}

		return plain(row, col)
	}
	rich := func(row, col int) string {
		switch col {
		case 0:
			return fmt.Sprintf(`<b>Row %d</b> with <span class="hl">a mark</span> and more words to wrap over lines`, row)
		case 1:
			return fmt.Sprintf(`<div class="in">block %d</div><div>second</div>`, row)
		default:
			return fmt.Sprintf(`text <span class="chip">chip %d</span>`, row)
		}
	}

	grid := `td,th{padding:5px 10px;border-bottom:1px solid #dde0e6;text-align:left}table{width:100%;border-collapse:collapse}`
	boxes := `td,th{padding:3px;border:1px solid #888;vertical-align:middle}table{border-spacing:4px;margin:10px 0}`
	shared := `.hl{background:#fd5}.chip{display:inline-block;padding:2px 6px;background:#def}.in{margin:3px 0}.dark{color:#eee}.dark td{border-color:#444}`

	for _, test := range []struct {
		name, css string
		cell      func(row, col int) string
		cells     int // the least that are copied when one row leaves and one comes
	}{
		{"collapsed grid", grid, plain, 27},
		{"separate borders", boxes, plain, 27},
		{"zebra rows", grid + `tr:nth-child(even){background:#eef}tr:nth-child(even) td{color:#333}`, plain, 0},
		{"zebra cells", grid + `tr:nth-child(even) td{background:#eef}`, plain, 0},
		{"zebra padding", grid + `tr:nth-child(3n) td{padding:9px}`, plain, 0},
		{"a wide cell arrives", grid, wide, 0},
		{"rich cells", boxes, rich, 9},
		{"rich collapsed cells", grid, rich, 9},
		{"fixed columns", grid + `table{table-layout:fixed}td{overflow:hidden}`, rich, 0},
		{"bottom aligned", boxes + `td{vertical-align:bottom;height:40px}`, rich, 0},
		{"row spans the edge", boxes + `table{width:60%;margin:0 auto}`, rich, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rig := newReuseRig(t, test.css+shared)
			rig.frame("first", reuseTable("", 10, 20, test.cell))

			for step := 1; step < 5; step++ {
				counts := rig.frame(fmt.Sprintf("stream %d", step), reuseTable("", 10+step, 20+step, test.cell))
				if counts.Cells < test.cells {
					t.Fatalf("step %d reused %+v, want %d cells", step, counts, test.cells)
				}
			}

			rig.frame("dark", reuseTable("dark", 14, 24, test.cell))

			if counts := rig.frame("dark stream", reuseTable("dark", 15, 25, test.cell)); counts.Cells < test.cells {
				t.Fatalf("after a theme change reused %+v, want %d cells", counts, test.cells)
			}

			rig.frame("light stream", reuseTable("", 16, 26, test.cell))
			rig.frame("moved down", `<div>above</div>`+reuseTable("", 17, 27, test.cell))
			rig.frame("nested", `<table><tr><td>`+reuseTable("", 17, 27, test.cell)+`</td><td>beside</td></tr></table>`)
			rig.frame("nested stream", `<table><tr><td>`+reuseTable("", 18, 28, test.cell)+`</td><td>beside</td></tr></table>`)
		})
	}
}

// reuseRandomDoc builds a random document whose items come from a small pool,
// so successive documents share many subtrees.
func reuseRandomDoc(rng *rand.Rand) string {
	classes := []string{"", "card", "row", "pad", "muted", "tag", "inv", "cur", "clip", "flt", "rel", "stick", "grid", "flex", "cent", "under"}
	pick := func() string { return classes[rng.Intn(len(classes))] }

	var item func(depth int) string

	item = func(depth int) string {
		words := strings.Repeat("word ", 1+rng.Intn(3)*rng.Intn(9))

		switch kind := rng.Intn(9); {
		case kind < 3 || depth == 0:
			return fmt.Sprintf(`<div class="%s">%s<b class="%s">bold</b> tail</div>`, pick(), words, pick())
		case kind == 3:
			return fmt.Sprintf(`<p class="%s">%s<span class="%s">in</span></p>`, pick(), words, pick())
		case kind == 4:
			return fmt.Sprintf(`<table class="%s"><tr><th>h</th><th>%s</th></tr><tr class="%s"><td class="%s">%s</td><td>%s</td></tr></table>`,
				pick(), words, pick(), pick(), item(0), words)
		case kind == 5:
			return fmt.Sprintf(`<ul><li>%s</li><li class="%s">x</li></ul>`, words, pick())
		default:
			var inner strings.Builder
			for range 1 + rng.Intn(3) {
				inner.WriteString(item(depth - 1))
			}

			return fmt.Sprintf(`<div class="%s %s">%s</div>`, pick(), pick(), inner.String())
		}
	}

	return item(2)
}

const reuseRandomCSS = reuseThemeCSS + `
.row{padding:5px;border-bottom:1px solid #ccc}.row:nth-child(even){background:#f0f0f0}.pad{padding:7px 3px;margin:9px 0}
.dark .row{border-color:#555;background:#222}.dark .inv{color:#111;background:#eee}.cur{border:1px solid currentColor;margin:5px}
.clip{overflow:hidden;height:40px}.flt{float:left;width:80px}.rel{position:relative;left:3px}.stick{position:sticky;top:4px}
.flex{display:flex}.cent{text-align:center}.dark .pad{outline:1px solid #f0f}.under{text-decoration:underline}
.dark .tag{background:#334}.row:hover{background:#ffa}.wide .row{padding:6px}
`

// TestReuseRandomAgainstFreshLayout edits random documents at random and
// compares every frame with a fresh layout.
func TestReuseRandomAgainstFreshLayout(t *testing.T) {
	t.Parallel()

	const seeds, steps = 120, 14

	total := ReuseCounts{}

	for seed := range int64(seeds) {
		rng := rand.New(rand.NewSource(seed)) //nolint:gosec // a seeded sequence, not a secret
		rig := newReuseRig(t, reuseRandomCSS)
		next := 0

		var items []string

		add := func(at int) {
			next++
			doc := fmt.Sprintf(`<section id="i%d">%s</section>`, next, reuseRandomDoc(rng))
			items = append(items[:at:at], append([]string{doc}, items[at:]...)...)
		}

		for range 5 {
			add(len(items))
		}

		dark, wide := false, false

		for step := range steps {
			switch rng.Intn(7) {
			case 0:
				dark = !dark
			case 1:
				items = items[1:]
				add(len(items))
			case 2:
				add(rng.Intn(len(items) + 1))
			case 3:
				if len(items) > 2 {
					at := rng.Intn(len(items))
					items = append(items[:at:at], items[at+1:]...)
				}
			case 4:
				rng.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
			case 5:
				rig.opts.State.Hover = fmt.Sprintf("i%d", rng.Intn(next+1))
				dark = !dark
			case 6:
				wide = !wide
			}

			class := ""
			if dark {
				class += " dark"
			}

			if wide {
				class += " wide"
			}

			counts := rig.frame(fmt.Sprintf("seed %d step %d", seed, step),
				`<html><body><div class="`+class+`">`+strings.Join(items, "\n")+`</div></body></html>`)
			total.Reused += counts.Reused
			total.Moved += counts.Moved
			total.Recolored += counts.Recolored
			total.Boxes += counts.Boxes
		}
	}

	if total.Reused == 0 || total.Moved == 0 || total.Recolored == 0 {
		t.Fatalf("the random run did not exercise every path: %+v", total)
	}

	t.Logf("random run reused %+v", total)
}

// TestReuseKeepsPreviousResult proves a reusing layout only reads the layout
// it copies from: the host may still be drawing it.
func TestReuseKeepsPreviousResult(t *testing.T) {
	t.Parallel()

	opts := relayoutOptionsForCSS(t, reuseThemeCSS)
	light := reuseTheme(false, `<div class="list">`+reuseCards(1, 2, 3)+`</div><table><tr><td>a</td><td>b</td></tr></table>`)
	dark := reuseTheme(true, `<p>moves</p><div class="list">`+reuseCards(2, 3)+`</div><table><tr><td>a</td><td>b</td></tr></table>`)

	first, err := WithPrevious(t.Context(), mustParse(t, light), opts, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = WithPrevious(t.Context(), mustParse(t, dark), opts, first, first.Ops); err != nil {
		t.Fatal(err)
	}

	want, err := Layout(mustParse(t, light), opts)
	if err != nil {
		t.Fatal(err)
	}

	if diff := compareReuseOps(first.Ops, want.Ops); diff != "" {
		t.Fatal(diff)
	}

	if diff := compareReuseBoxes(first.rootBox, want.rootBox); diff != "" {
		t.Fatal(diff)
	}
}

// A layout in another size copies nothing and records nothing. The next one in
// that size records, and the one after it copies.
func TestReuseAfterResize(t *testing.T) {
	t.Parallel()

	page := `<html><body><div><p>one</p><p>two</p></div><div><p>three</p></div></body></html>`

	var prev *Result

	for step, want := range []struct {
		width  float64
		copied bool
	}{{400, false}, {400, true}, {300, false}, {200, false}, {200, false}, {200, true}} {
		opts := relayoutOptionsForCSS(t, "")
		opts.Width = want.width

		next, err := WithPrevious(t.Context(), mustParse(t, page), opts, prev, prevOpsOf(prev))
		if err != nil {
			t.Fatal(err)
		}

		if got := next.ReuseCounts().Reused > 0; got != want.copied {
			t.Errorf("step %d at %g: copied %v, want %v", step, want.width, got, want.copied)
		}

		prev = next
	}
}
