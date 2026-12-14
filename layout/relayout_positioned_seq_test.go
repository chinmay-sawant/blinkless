package layout_test

import (
	"fmt"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// positionedSidebarSource has a positioned element before a fixed sidebar, so
// the sidebar is the second positioned element of the full layout. Its rows are
// static children that paint inside the sidebar's positioned band.
const positionedSidebarSource = `<style>
.dot{position:relative;width:10px;height:10px}
.s{position:fixed;left:0;top:0;width:200px;height:120px;z-index:30;padding:8px;background:#111}
.r{display:block;height:24px;color:#ccc}
.r:hover{background:#333}
</style><div class="dot"></div>
<div class="s"><div id="a" class="r">Overview</div><div id="b" class="r">Logs</div></div>`

// paintOrderSignature lists the painted ops in paint order, so two displays
// can be compared by what covers what instead of by op index.
func paintOrderSignature(d *layout.Display) []string {
	out := make([]string, 0, len(d.Order))

	for _, index := range d.Order {
		op := d.Ops[index]
		if op.IsGroupBegin() || op.IsGroupEnd() || op.Kind == layout.DisplayOpNoop {
			continue
		}

		out = append(out, fmt.Sprintf("%d|%.0f|%.0f|%.0f|%.0f|%s", op.Kind, op.X, op.Y, op.W, op.H, op.Text))
	}

	return out
}

// TestRelayoutElementsKeepsPositionedPaintOrder patches one row of a fixed
// sidebar after a hover. The patch is spliced into the full layout's ops, so
// the row's ops must keep the positioned sequence number the sidebar has in
// that layout. A patch that numbers its positioned ancestors from one gives
// the row a lower number than the sidebar's own background, and the row then
// paints underneath it.
func TestRelayoutElementsKeepsPositionedPaintOrder(t *testing.T) {
	t.Parallel()

	resting := applyAt(t, positionedSidebarSource, 320, 200, "", "", "")
	hovered := restyleHover(t, resting, "b")

	patched, err := layout.RelayoutElements(
		t.Context(), hovered, layRetained(t, resting), []string{"b"}, layout.Options{RetainState: true})
	if err != nil {
		t.Fatalf("patch refused: %v", err)
	}

	got, want := paintOrderSignature(patched), paintOrderSignature(layRetained(t, hovered))
	if len(got) != len(want) {
		t.Fatalf("patched display paints %d ops, a full layout paints %d", len(got), len(want))
	}

	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("paint order differs at %d:\n patched %s\n full    %s\n patched order: %v\n full order:    %v", i, got[i], want[i], got, want)
		}
	}
}
