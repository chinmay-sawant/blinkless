package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// TestPrintBoxRepaintsBackground: a paginating host lays the background layers
// of a box out again for a taller border box, after layout has returned.
func TestPrintBoxRepaintsBackground(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse([]byte(`<div style="height:100px;background:linear-gradient(red,blue) ` +
		`no-repeat bottom / 100% 50%"></div>`))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 600, HeightPx: 533, Media: "print"})
	if err != nil {
		t.Fatal(err)
	}

	display, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{
		IncludePagination: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(display.Release)

	found := 0

	for _, box := range display.Pagination.Boxes {
		if box.RepaintBackground == nil {
			continue
		}

		found++

		ops := box.RepaintBackground(0, 0, 200, 400)
		if len(ops) != 1 || ops[0].Y != 200 || ops[0].H != 200 || ops[0].W != 200 {
			t.Fatalf("repaint = %+v, want one 200x200 op at y 200", ops)
		}
	}

	if found != 1 {
		t.Fatalf("boxes with a repainter = %d, want 1", found)
	}
}
