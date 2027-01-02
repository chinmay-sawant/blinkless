package layout_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// opGroup is what a host reads from the group of one operation. Groups are
// numbered in paint order, so two displays compare without their pointers.
type opGroup struct {
	number, parent         int
	begin, end             bool
	mode, backdrop, filter string
}

func opGroups(display *layout.Display) []opGroup {
	numbers := map[*layout.DisplayGroup]int{nil: 0}
	out := make([]opGroup, 0, len(display.Order))

	for _, index := range display.Order {
		paintOp := &display.Ops[index]
		group := paintOp.Group()

		if _, ok := numbers[group]; !ok {
			numbers[group] = len(numbers)
		}

		entry := opGroup{number: numbers[group], begin: paintOp.IsGroupBegin(), end: paintOp.IsGroupEnd()}
		if group != nil {
			entry.parent = numbers[group.Parent]
			entry.mode, entry.backdrop, entry.filter = group.Mode, group.BackdropFilter, group.Filter
		}

		out = append(out, entry)
	}

	return out
}

// A patch below an element that paints as a group keeps its operations in that
// group. Outside it they paint under the group, and a backdrop filter blurs
// them.
func TestRelayoutKeepsAncestorGroup(t *testing.T) {
	t.Parallel()

	const page = `<html><head><style>
.pane{%s;padding:20px}.card{padding:10px;background:rgba(20,20,50,.45);box-shadow:0 10px 30px rgba(0,0,0,.35)}
.hot{background:rgba(90,90,170,.6)}.own{isolation:isolate}
</style></head><body><p id="before">before</p><div class="pane" id="pane"><h1 id="title">Title</h1>
<div class="inner" style="mix-blend-mode:multiply"><div class="card" id="nested">nested</div></div>
<div class="card" id="one">one</div><div class="card" id="two">two</div></div><p id="after">after</p></body></html>`

	edits := []struct{ id, class, text string }{
		{id: "one", class: "card hot"}, {id: "one", class: "card"}, {id: "two", class: "card hot"},
		{id: "title", text: "Other"}, {id: "nested", class: "card hot"}, {id: "nested", text: "changed"},
		{id: "two", class: "card own"}, {id: "two", class: "card"}, {id: "after", text: "last"},
	}

	for _, style := range []string{
		"color:red", "backdrop-filter:blur(16px)", "filter:blur(2px)", "isolation:isolate",
		"mix-blend-mode:screen", "backdrop-filter:blur(4px);position:relative;z-index:3",
		"mask-image:linear-gradient(#000,transparent)", "clip-path:circle(40px)",
	} {
		t.Run(style, func(t *testing.T) {
			t.Parallel()

			tree, err := html.Parse(fmt.Appendf(nil, page, style))
			if err != nil {
				t.Fatal(err)
			}

			lay := func() *layout.Display { return layRetained(t, mustApply(t, tree, 800, 600, "", "", "")) }

			display, patched := lay(), 0

			for _, edit := range edits {
				if edit.class != "" {
					tree.SetAttribute(edit.id, "class", edit.class)
				}

				if edit.text != "" {
					tree.SetText(edit.id, edit.text)
				}

				want := lay()

				next, err := layout.RelayoutElements(
					t.Context(), mustApply(t, tree, 800, 600, "", "", ""), display, []string{edit.id}, layout.Options{})
				if err != nil {
					t.Logf("%+v: %v", edit, err)

					display = lay()

					continue
				}

				patched++
				display = next

				if !slices.Equal(opGroups(next), opGroups(want)) {
					t.Fatalf("%+v: groups in paint order\n got %+v\nwant %+v", edit, opGroups(next), opGroups(want))
				}

				comparePatchedPage(t, edit.id, next, want)
			}

			t.Logf("%d of %d edits patched", patched, len(edits))

			if patched == 0 {
				t.Fatal("no edit was patched")
			}
		})
	}
}
