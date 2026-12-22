package layout

import (
	"slices"
	"strings"
	"testing"
)

// A vertical table cell sizes its row from its columns and its CSS height, as
// a vertical block does, so nothing after the table lies over its text.
func TestVerticalTableCellSizesItsRow(t *testing.T) {
	t.Parallel()

	long := strings.TrimSpace(strings.Repeat(verticalWords+" ", 4))
	cases := []struct {
		name, style, body string
		minRow            float64 // row height the CSS asks for, in points
	}{
		{"no height", "", verticalWords, 0},
		{"wraps at the page", "", long, 0},
		{"height", "height:900px", long, 675},
		{"height longer than the text", "height:400px", "alpha", 300},
		{"height wraps columns", "height:200px", long, 150},
		{"child block takes the cell height", "height:200px", "<p style=\"margin:0\">" + long + "</p>", 150},
		{"inline child", "", "alpha <b>bravo charlie delta</b> echo", 0},
		{"positioned span", "", "<span style=\"position:relative\">" + verticalWords + "</span>", 0},
	}

	for _, mode := range []string{writingModeVerticalRL, writingModeVerticalLR} {
		for _, tc := range cases {
			t.Run(mode+" "+tc.name, func(t *testing.T) {
				t.Parallel()

				res := layoutHTMLWithHeight(t, `<html><body style="margin:0"><table style="border-collapse:collapse">`+
					`<tr><td id="v" style="writing-mode:`+mode+`;`+tc.style+`">`+tc.body+`</td><td>side</td></tr></table>`+
					`<p>AFTER</p></body></html>`, 800)

				box := boxByID(t, res, "v")
				after := slices.IndexFunc(res.Ops, func(op Op) bool { return op.Text == "AFTER" })
				bottom := 0.0

				for _, op := range res.Ops {
					if op.Kind == OpText && op.RotateDeg == -90 {
						bottom = max(bottom, op.Y+op.W)
					}
				}

				if bottom > box.y+box.height+0.01 {
					t.Errorf("text reaches %.2f, row ends at %.2f", bottom, box.y+box.height)
				}

				if box.height < tc.minRow-0.01 {
					t.Errorf("row height %.2f, want at least %.2f", box.height, tc.minRow)
				}

				if res.Ops[after].Y-res.Ops[after].H < box.y+box.height-0.01 {
					t.Errorf("AFTER at %.2f overlaps the row ending at %.2f", res.Ops[after].Y, box.y+box.height)
				}

				// A definite height is also the column length.
				if strings.Contains(tc.style, "200px") && bottom > box.y+150+2 {
					t.Errorf("column reaches %.2f, want it to wrap at 150pt", bottom)
				}
			})
		}
	}
}

// A cell spanning rows grows them to hold its columns.
func TestVerticalRowSpanCellSizesItsRows(t *testing.T) {
	t.Parallel()

	res := layoutHTMLWithHeight(t, `<html><body style="margin:0"><table style="border-collapse:collapse">`+
		`<tr><td id="v" rowspan="2" style="writing-mode:vertical-rl;height:400px">alpha</td><td>one</td></tr>`+
		`<tr><td>two</td></tr></table></body></html>`, 800)

	if box := boxByID(t, res, "v"); box.height < 300-0.01 {
		t.Fatalf("spanned height %.2f, want 300", box.height)
	}
}
