package layout

import (
	"context"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Boxes that share a style report equal declared values in separate maps.
func TestWalkPlacedDeclaredValuesAreSeparate(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse(`<div><p style="cursor:pointer">a</p><p style="cursor:pointer">b</p><p>c</p></div>`)
	if err != nil {
		t.Fatal(err)
	}

	res, err := LayoutContext(context.Background(), doc, Options{Width: 200, Height: 200})
	if err != nil {
		t.Fatal(err)
	}

	var got []map[string]string

	WalkPlaced(res, func(elem *PlacedElement) {
		if elem.Tag == "p" {
			got = append(got, elem.Declared)
		}
	})

	if len(got) != 3 || got[0][declPropCursor] != "pointer" || got[1][declPropCursor] != "pointer" || got[2] != nil {
		t.Fatalf("declared values = %v", got)
	}

	got[0][declPropCursor] = "text"
	if got[1][declPropCursor] != "pointer" {
		t.Fatal("two boxes share one map")
	}
}
