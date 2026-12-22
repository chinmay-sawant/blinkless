package layout

import (
	"strings"
	"testing"
)

// TestMulticolMeasureLeavesNoFloat checks that sizing a table cell that holds
// columns with a float paints the float once, inside the table.
func TestMulticolMeasureLeavesNoFloat(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0;font-size:12px"><p style="margin:0;height:60px">title</p>` +
		`<table><tr><td style="width:220px"><div style="column-count:2">` +
		`<div style="float:left;width:44px;height:28px;background:#3a7d44"></div>` +
		strings.Repeat("word ", 20) + `</div></td></tr></table></body></html>`

	for _, paginated := range []bool{false, true} {
		res, err := Layout(mustParse(t, src), Options{Width: 500, Height: 800, PaginatedPDF: paginated, Background: true})
		if err != nil {
			t.Fatalf("Layout: %v", err)
		}

		fills := 0

		for _, op := range res.Ops {
			if op.Kind != OpFillRect || op.W > 50 {
				continue
			}

			fills++

			if op.Y < 40 {
				t.Errorf("paginated=%v: float painted at y %.1f, above the table", paginated, op.Y)
			}
		}

		if fills != 1 {
			t.Errorf("paginated=%v: float painted %d times, want 1", paginated, fills)
		}
	}
}
