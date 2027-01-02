package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
)

// TestLargeDisplayOrdersBesideTheBoxWalk checks a page large enough to sort
// its paint order on a second goroutine against the plain derivations.
func TestLargeDisplayOrdersBesideTheBoxWalk(t *testing.T) {
	t.Parallel()

	var src strings.Builder

	src.WriteString(`<style>p{background:#eee;border:1px solid #111}.up{position:relative;z-index:2}.under{position:relative;z-index:-1}</style>`)

	for row := range 1500 {
		class := [...]string{"", "up", "under"}[row%3]
		fmt.Fprintf(&src, `<p id="r%d" class="%s">row %d</p>`, row, class, row)
	}

	doc, err := html.Parse([]byte(src.String()))
	if err != nil {
		t.Fatal(err)
	}

	_, display := layoutForPatch(t, doc)

	if len(display.Ops) < parallelOrderOps {
		t.Fatalf("the page has %d operations, want at least %d", len(display.Ops), parallelOrderOps)
	}

	_, parents := collectPlacedBoxes(display.result, display.zoom, true)
	owners, order := emitOwnersAndOrder(display.result, parents)

	if !slices.Equal(display.Order, order) {
		t.Error("the paint order differs from PaintOrder")
	}

	if !slices.Equal(display.OpOwners, owners) {
		t.Error("the owners differ from OperationOwnersFromParents")
	}

	if slices.IsSorted(order) {
		t.Error("the page has no layer that moves in the paint order")
	}

}
