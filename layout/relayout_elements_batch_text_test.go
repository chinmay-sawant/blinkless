package layout_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// batchTextSource builds a page of more than 64 fixed blocks inside one grid.
// The block text repeats ("Item"), so an ancestor splice that cannot find a
// unique old text must fall back to the exact node text.
func batchTextSource() string {
	var b strings.Builder

	b.WriteString(`<style>
  #grid { width: 300px; }
  .row { width: 300px; height: 20px; background-color: #ffffff; }
  .row.selected { background-color: #dbeafe; }
</style>
<div id="top">Top</div><div id="grid">`)

	for i := range 80 {
		fmt.Fprintf(&b, `<div id="r%d" class="row">Item %d</div>`, i, i)
	}

	b.WriteString(`</div>`)

	return b.String()
}

// TestRelayoutElementsBatchTextMatchesFull proves a batch of several ids on a
// page past the lazy-ancestor threshold leaves every box text, ancestors
// included, exactly as a full relayout does. Two ids carry a text edit under
// the same ancestor and one carries only a class change.
func TestRelayoutElementsBatchTextMatchesFull(t *testing.T) {
	t.Parallel()

	tree, err := html.Parse([]byte(batchTextSource()))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	styled := mustApply(t, tree, 400, 600, "", "", "")
	display := layRetained(t, styled)

	if !tree.SetText("r5", "Item changed five") || !tree.SetText("r6", "Item changed six") {
		t.Fatal("SetText found no row")
	}

	tree.SetAttribute("r7", "class", "row selected")

	batched, err := layout.RelayoutElements(t.Context(), styled, display, []string{"r5", "r6", "r7"}, layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElements: %v", err)
	}

	full := layOf(t, styled)

	if len(batched.Boxes) != len(full.Boxes) {
		t.Fatalf("boxes = %d, full relayout has %d", len(batched.Boxes), len(full.Boxes))
	}

	for i := range full.Boxes {
		if batched.Boxes[i].Text != full.Boxes[i].Text {
			t.Fatalf("box %d (%q) text = %.60q, full relayout %.60q",
				i, full.Boxes[i].ID, batched.Boxes[i].Text, full.Boxes[i].Text)
		}
	}
}
