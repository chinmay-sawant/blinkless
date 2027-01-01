package layout_test

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

const reuseDisplayCSS = `<style>*{box-sizing:border-box}body{margin:0;background:#f4f5f7;color:#1f2430}
.dark{background:#15171c;color:#e6e8ee}.top{position:sticky;top:0;height:40px;background:#fff;z-index:5}
.card{display:flex;gap:10px;margin:12px 0;padding:10px;background:#fff;border:1px solid #dde0e6;border-radius:10px}
.dark .card{background:#1f222a;border-color:#333845}.card:hover{background:#eef3ff}.body{flex:1}
.av{width:44px;height:44px;border-radius:22px;background:linear-gradient(135deg,#ff8a5b,#b05bff)}
.tag{display:inline-block;padding:3px 9px;background:#e7ebf5}</style>`

func reuseDisplayPage(dark bool, first, count int) string {
	var out strings.Builder

	out.WriteString(`<html><head>` + reuseDisplayCSS + `</head><body><div class="`)

	if dark {
		out.WriteString("dark")
	}

	out.WriteString(`"><div class="top">Status</div><div class="list">`)

	for id := first; id < first+count; id++ {
		fmt.Fprintf(&out, `<div class="card" id="r%d"><div class="av"></div><div class="body"><b>Entry %d</b>`+
			`<p>Update %d with some text</p><span class="tag">design</span></div></div>`, id, id, id*3)
	}

	out.WriteString(`</div></div></body></html>`)

	return out.String()
}

func reuseDisplay(t *testing.T, source, hover string, previous *layout.Display) *layout.Display {
	t.Helper()

	doc, err := html.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}

	return reuseDisplayOf(t, doc, hover, previous)
}

func reuseDisplayOf(t *testing.T, doc *html.Document, hover string, previous *layout.Display) *layout.Display {
	t.Helper()

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 700, HeightPx: 500, Hover: hover})
	if err != nil {
		t.Fatal(err)
	}

	display, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{
		RetainState: true, HostRoundedBackgrounds: true, InsideBorders: true, Previous: previous,
	})
	if err != nil {
		t.Fatal(err)
	}

	return display
}

// sameDisplay compares what a host reads of two displays.
func sameDisplay(t *testing.T, name string, got, want *layout.Display) {
	t.Helper()

	if !slices.Equal(got.Order, want.Order) || !slices.Equal(got.OpOwners, want.OpOwners) {
		t.Fatalf("%s: paint order or operation owners differ", name)
	}

	if got.Width != want.Width || got.Height != want.Height || len(got.Boxes) != len(want.Boxes) || len(got.Ops) != len(want.Ops) {
		t.Fatalf("%s: canvas, box count or operation count differs", name)
	}

	for idx := range want.Boxes {
		left, right := got.Boxes[idx], want.Boxes[idx]
		if math.Abs(left.X-right.X)+math.Abs(left.Y-right.Y)+math.Abs(left.W-right.W)+math.Abs(left.H-right.H) > 1e-6 {
			t.Fatalf("%s: box %d %q is at %v,%v, want %v,%v", name, idx, right.ID, left.X, left.Y, right.X, right.Y)
		}

		left.X, left.Y, left.W, left.H = right.X, right.Y, right.W, right.H
		if left.ID != right.ID || left.Tag != right.Tag || left.ParentIndex != right.ParentIndex ||
			!reflect.DeepEqual(left.Text, right.Text) {
			t.Fatalf("%s: box %d is %s#%s, want %s#%s", name, idx, left.Tag, left.ID, right.Tag, right.ID)
		}
	}

	for idx := range want.Ops {
		left, right := got.Ops[idx], want.Ops[idx]
		if left.ID != right.ID || left.Kind != right.Kind || left.Text != right.Text ||
			left.R != right.R || left.G != right.G || left.B != right.B || left.Alpha != right.Alpha ||
			left.ZIndex != right.ZIndex || left.Positioned != right.Positioned || left.StickyID != right.StickyID ||
			math.Abs(left.X-right.X)+math.Abs(left.Y-right.Y)+math.Abs(left.W-right.W)+math.Abs(left.H-right.H) > 1e-6 {
			t.Fatalf("%s: operation %d is %+v, want %+v", name, idx, left, right)
		}
	}
}

// TestDisplayReusesPrevious drives the public option through a list change, a
// theme change and an element patch in between.
func TestDisplayReusesPrevious(t *testing.T) {
	t.Parallel()

	prev := reuseDisplay(t, reuseDisplayPage(false, 0, 8), "", nil)
	if prev.ReuseCounts() != (layout.ReuseCounts{}) {
		t.Fatalf("the first display reused %+v", prev.ReuseCounts())
	}

	frames := []struct {
		name  string
		page  string
		hover string
		check func(layout.ReuseCounts) bool
	}{
		{"same page", reuseDisplayPage(false, 0, 8), "", func(c layout.ReuseCounts) bool { return c.Reused > 0 && c.Moved == 0 }},
		{"streamed", reuseDisplayPage(false, 1, 8), "", func(c layout.ReuseCounts) bool { return c.Moved >= 6 }},
		{"dark", reuseDisplayPage(true, 1, 8), "", func(c layout.ReuseCounts) bool { return c.Recolored >= 1 }},
		{"dark and streamed with hover", reuseDisplayPage(true, 2, 8), "r4", func(c layout.ReuseCounts) bool { return c.Moved >= 6 }},
		{"light", reuseDisplayPage(false, 2, 8), "r4", func(c layout.ReuseCounts) bool { return c.Recolored >= 1 }},
	}

	for _, frame := range frames {
		next := reuseDisplay(t, frame.page, frame.hover, prev)
		sameDisplay(t, frame.name, next, reuseDisplay(t, frame.page, frame.hover, nil))

		if counts := next.ReuseCounts(); !frame.check(counts) {
			t.Fatalf("%s reused %+v", frame.name, counts)
		}

		prev.Release()
		prev = next
	}
}

// TestDisplayReuseSeesEditedTree edits the tree of the previous display in
// place, as an element patch that was then refused leaves it. The kept layout
// has to be compared with what it was made from, not with the edited tree.
func TestDisplayReuseSeesEditedTree(t *testing.T) {
	t.Parallel()

	const source = `<html><head><style>td{padding:4px;border:1px solid #ccc}</style></head><body><table>` +
		`<tr><td id="a"><b>one</b></td><td>two</td></tr><tr><td>three</td><td>four</td><td id="b">five</td></tr></table></body></html>`

	doc, err := html.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}

	prev := reuseDisplayOf(t, doc, "", nil)

	for _, edit := range []func() bool{
		func() bool { return doc.SetAttribute("a", "colspan", "2") },
		func() bool { return doc.SetText("b", "six and more") },
	} {
		if !edit() {
			t.Fatal("the edit changed nothing")
		}

		next := reuseDisplayOf(t, doc, "", prev)
		sameDisplay(t, "edited tree", next, reuseDisplayOf(t, doc, "", nil))
		prev = next
	}
}
