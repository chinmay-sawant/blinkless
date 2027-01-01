package layout_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// stickyPatchSource covers the sticky shapes a patch can meet: a header with a
// label of its own, a sticky box inside a sticky box, a bottom-stuck bar, a
// sticky cell, and a sticky box inside a nested scroller.
var stickyPatchSource = `<html><head><style>
  body { margin: 0; font-size: 14px; }
  #head { position: sticky; top: 0; height: 40px; z-index: 5; background: #223344; border-bottom: 2px solid #ffffff; }
  #head.low { top: 24px; }
  #head.plain { position: static; }
  #label, #after, #note { height: 20px; }
  #label.tall { height: 26px; }
  #label.hot, #after.hot { background: #cc3300; }
  #side { padding: 6px; border: 1px solid #000000; }
  #pin { position: sticky; top: 10px; height: 30px; background: #eeeeee; }
  #inner { position: sticky; top: 4px; height: 16px; }
  #extra { height: 24px; }
  #extra.pinned { position: sticky; top: 50px; background: #00aa00; }
  #box { height: 90px; overflow: auto; }
  #boxhead { position: sticky; top: 0; height: 20px; background: #ddddff; }
  #foot { position: sticky; bottom: 0; height: 24px; background: #112211; }
  #wrap { height: 120px; }
  #wrap.clip { overflow: hidden; }
  #wrappin { position: sticky; top: 8px; height: 18px; background: #aabbcc; }
  th { position: sticky; top: 0; background: #bbbbbb; }
  table { table-layout: fixed; width: 300px; }
  .row { height: 22px; }
</style></head><body>` +
	`<div id="head"><div id="label">One</div><span>menu</span></div>` +
	`<div id="after">After</div>` +
	`<div id="side"><div id="pin"><div id="inner">deep</div><div id="note">note</div></div><div id="extra">extra</div>` +
	strings.Repeat(`<div class="row">side row</div>`, 6) + `</div>` +
	`<div id="box"><div id="boxhead">list</div>` + strings.Repeat(`<div class="row">item</div>`, 9) + `</div>` +
	`<div id="wrap"><div id="wrappin">wrapped</div></div>` +
	`<table id="grid"><tr><th id="th1">Name</th><th>Size</th></tr><tr><td id="td1">a</td><td>b</td></tr></table>` +
	strings.Repeat(`<div class="row">page row</div>`, 30) +
	`<div id="foot"><div id="status">ready</div></div>` +
	`</body></html>`

// stickyEdit is one DOM change followed by a patch of the element it names.
type stickyEdit struct {
	id, class, text string
}

func (edit stickyEdit) String() string {
	return fmt.Sprintf("%s class=%q text=%q", edit.id, edit.class, edit.text)
}

func (edit stickyEdit) apply(t *testing.T, tree *html.Document) {
	t.Helper()

	if edit.class != "" && !tree.SetAttribute(edit.id, "class", edit.class) {
		t.Fatalf("no element %q", edit.id)
	}

	if edit.text != "" && !tree.SetText(edit.id, edit.text) {
		t.Fatalf("no element %q", edit.id)
	}
}

// stickyEdits runs in order on one display, so every later patch starts from
// the state the earlier ones left.
var stickyEdits = []stickyEdit{
	{id: "label", text: "Two"},
	{id: "label", text: "Three"},
	{id: "label", class: "hot"},
	{id: "inner", text: "deeper"},
	{id: "note", text: "changed"},
	{id: "pin", class: "x"},
	{id: "head", class: "low"},
	{id: "head", class: "plain"},
	{id: "label", text: "while static"},
	{id: "head", class: "low again"},
	{id: "label", class: "tall"},
	{id: "boxhead", text: "list 2"},
	{id: "box", class: "y"},
	{id: "wrap", class: "clip"},
	{id: "wrappin", text: "clipped"},
	{id: "wrap", class: "open"},
	{id: "th1", text: "Nom"},
	{id: "status", text: "busy"},
	{id: "foot", text: "bare foot"},
	{id: "side", class: "z"},
	{id: "after", class: "hot"},
	{id: "label", text: "Last"},
	{id: "extra", class: "pinned"},
	{id: "extra", text: "pinned text"},
	{id: "boxhead", text: "list 3"},
	{id: "wrap", class: "clip"},
	{id: "label", text: "Done"},
	{id: "extra", class: "loose"},
	{id: "foot", class: "w"},
}

// TestRelayoutStickyMatchesFullLayout patches elements on, inside, and around
// sticky boxes and compares every patched page with a fresh layout of the same
// document, at rest and at several scroll offsets.
func TestRelayoutStickyMatchesFullLayout(t *testing.T) {
	t.Parallel()

	patchers := map[string]func(*testing.T, *html.Document, *layout.Display, string) (*layout.Display, error){
		"batch": func(t *testing.T, tree *html.Document, prev *layout.Display, id string) (*layout.Display, error) {
			t.Helper()

			return layout.RelayoutElements(
				t.Context(), mustApply(t, tree, 400, 300, "", "", ""), prev, []string{id}, layout.Options{})
		},
		"single": func(t *testing.T, tree *html.Document, prev *layout.Display, id string) (*layout.Display, error) {
			t.Helper()

			patch, err := layout.RelayoutElement(
				t.Context(), mustApply(t, tree, 400, 300, "", "", ""), prev, id, layout.Options{})
			if err != nil {
				return nil, err
			}

			return patch.Display, nil
		},
	}

	for name, patch := range patchers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tree, err := html.Parse([]byte(stickyPatchSource))
			if err != nil {
				t.Fatal(err)
			}

			display := layRetained(t, mustApply(t, tree, 400, 300, "", "", ""))

			for _, edit := range stickyEdits {
				edit.apply(t, tree)

				display, err = patch(t, tree, display, edit.id)
				if err != nil {
					t.Fatalf("%v: %v", edit, err)
				}

				full := layRetained(t, mustApply(t, tree, 400, 300, "", "", ""))
				comparePatchedPage(t, edit.String(), display, full)

				for _, scroll := range []float64{1, 37, 180, 460, 2000} {
					comparePatchedPage(t, fmt.Sprintf("%v scrolled to %g", edit, scroll),
						layout.StickyView(display, 0, scroll, 400, 300),
						layout.StickyView(full, 0, scroll, 400, 300))
				}
			}
		})
	}
}

// TestRelayoutStickyBatchKeepsIDsApart patches two sticky subtrees in one call
// and adds a sticky box to each, so the ids the batch hands out must not meet.
func TestRelayoutStickyBatchKeepsIDsApart(t *testing.T) {
	t.Parallel()

	tree, err := html.Parse([]byte(`<html><head><style>
  body { margin: 0; }
  .host { height: 80px; } .pin { position: sticky; top: 0; height: 20px; background: #223344; }
  .later { height: 20px; background: #445566; } .later.on { position: sticky; top: 30px; }
</style></head><body>` +
		`<div id="a" class="host"><div class="pin">a</div><div id="a2" class="later">a2</div></div>` +
		`<div id="b" class="host"><div class="pin">b</div><div id="b2" class="later">b2</div></div>` +
		`<div class="pin">c</div>` + strings.Repeat(`<p>row</p>`, 20) + `</body></html>`))
	if err != nil {
		t.Fatal(err)
	}

	display := layRetained(t, mustApply(t, tree, 400, 300, "", "", ""))

	tree.SetAttribute("a2", "class", "later on")
	tree.SetAttribute("b2", "class", "later on")

	styled := mustApply(t, tree, 400, 300, "", "", "")

	got, err := layout.RelayoutElements(t.Context(), styled, display, []string{"a", "b2"}, layout.Options{})
	if err != nil {
		t.Fatal(err)
	}

	comparePatchedPage(t, "batch", got, layRetained(t, styled))
}
