package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// The gradient of an upright run lies over its column, and stays there when
// the run is split into one op per glyph.
func TestUprightTextGradientCoversColumn(t *testing.T) {
	t.Parallel()

	root, err := html.Parse(`<div style="writing-mode:vertical-rl;text-orientation:upright;` +
		`fill-image:linear-gradient(180deg,#f00,#00f)">Grad</div>`)
	if err != nil {
		t.Fatal(err)
	}

	res, err := Layout(root, Options{Width: 200, Height: 400, Sheets: []*css.Stylesheet{}})
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		column, ok := op.TextFillImage()
		if !ok || column.H <= column.W || column.Y != op.Y {
			t.Fatalf("column gradient = %+v (ok %v), want a tall box from the run top", column, ok)
		}

		for _, part := range ExpandUprightOp(op) {
			got, _ := part.TextFillImage()
			if got.X != column.X || got.Y != column.Y {
				t.Fatalf("glyph %q gradient at %g,%g, want %g,%g", part.Text, got.X, got.Y, column.X, column.Y)
			}
		}
	}
}
