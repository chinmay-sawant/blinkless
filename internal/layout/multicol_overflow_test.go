package layout

import (
	"fmt"
	"strings"
	"testing"
)

const overflowWords = "One. Two. Three. Four. Five. Six. Seven. Eight. Nine. Ten. Eleven. Twelve. " +
	"Thirteen. Fourteen. Fifteen. Sixteen."

// overflowOps lays out html and returns the painted text, its rightmost x and
// its lowest baseline.
func overflowOps(t *testing.T, src string, paginated bool) (string, float64, float64) {
	t.Helper()

	res, err := Layout(mustParse(t, src), Options{Width: 500, Height: 800, PaginatedPDF: paginated})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	var text strings.Builder

	maxX, maxY := 0.0, 0.0

	for _, op := range res.Ops {
		if op.Kind != OpText || op.Text == "" {
			continue
		}

		text.WriteString(op.Text)
		text.WriteByte(' ')

		maxX, maxY = max(maxX, op.X), max(maxY, op.Y)
	}

	return text.String(), maxX, maxY
}

// TestMulticolOverflowKeepsContent checks that text past the last column is
// painted: beside it when the height is constrained without wrapping, and in
// further rows when column-height wraps.
func TestMulticolOverflowKeepsContent(t *testing.T) {
	t.Parallel()

	var blocks strings.Builder
	for word := range strings.FieldsSeq(overflowWords) {
		blocks.WriteString(`<p style="margin:0">` + word + `</p>`)
	}

	cases := []struct {
		name, style, body string
		inline            bool
	}{
		{"definite height text", "column-count:2;column-fill:auto;height:24px", overflowWords, true},
		{"definite height blocks", "column-count:2;column-fill:auto;height:24px", blocks.String(), true},
		{"column-height text", "columns:2;column-height:48px", overflowWords, false},
		{"column-height blocks", "columns:2;column-height:48px", blocks.String(), false},
		{"nowrap text", "columns:2;column-height:28px;column-wrap:nowrap", overflowWords, true},
		{"nowrap blocks", "columns:2;column-height:28px;column-wrap:nowrap;column-fill:auto", blocks.String(), true},
		{"nowrap balanced blocks", "columns:2;column-height:28px;column-wrap:nowrap", blocks.String(), true},
	}

	for _, tc := range cases {
		for _, paginated := range []bool{false, true} {
			src := `<html><body style="margin:0;font-size:12px"><div style="width:100px;` + tc.style + `">` +
				tc.body + `</div></body></html>`
			text, maxX, maxY := overflowOps(t, src, paginated)

			for word := range strings.FieldsSeq(overflowWords) {
				if !strings.Contains(text, word) {
					t.Errorf("%s paginated=%v: %q not painted", tc.name, paginated, word)
				}
			}

			// 100px is 75pt wide: overflow columns sit past it, rows do not.
			if (maxX > 75) != tc.inline {
				t.Errorf("%s paginated=%v: max x %.1f, inline overflow=%v", tc.name, paginated, maxX, tc.inline)
			}

			// An inline row stays near its column height (at most 36pt).
			if tc.inline && maxY > 40 {
				t.Errorf("%s paginated=%v: max baseline %.1f, want one row", tc.name, paginated, maxY)
			}
		}
	}
}

// TestMulticolRowsGrowTableCell checks that the cell measuring pass, which
// emits no ops, still reserves the wrapped rows.
func TestMulticolRowsGrowTableCell(t *testing.T) {
	t.Parallel()

	// The filler rows put the box at many offsets, some just above an 800pt
	// page boundary where the space left is smaller than column-height.
	first := ""

	for rows := 0; rows < 90; rows++ {
		src := `<html><body style="margin:0;font-size:12px"><table>` +
			strings.Repeat(`<tr><td>x</td></tr>`, rows) + `<tr><td>` +
			`<div style="width:100px;columns:2;column-height:48px">` + overflowWords + `</div>` +
			`</td></tr><tr><td>After</td></tr></table></body></html>`

		res, err := Layout(mustParse(t, src), Options{Width: 500, Height: 800, PaginatedPDF: true})
		if err != nil {
			t.Fatalf("Layout: %v", err)
		}

		after, ok := findTextOp(res, "After")
		if !ok {
			t.Fatal("second row not painted")
		}

		start, ok := findTextOp(res, "One.")
		if !ok {
			t.Fatal("multicol text not painted")
		}

		var shape strings.Builder

		for _, op := range res.Ops {
			if op.Kind == OpText && op.Text != "x" && op.Text != "After" {
				fmt.Fprintf(&shape, "%s@%.0f,%.0f ", op.Text, op.X-start.X, op.Y-start.Y)
			}
		}

		if first == "" {
			first = shape.String()
		} else if shape.String() != first {
			t.Fatalf("after %d rows the columns wrap differently:\n%s\nwant\n%s", rows, shape.String(), first)
		}

		for _, op := range res.Ops {
			if op.Kind == OpText && op.Text != "After" && op.Y >= after.Y {
				t.Fatalf("after %d rows: %q at y=%.1f reaches the next row at %.1f", rows, op.Text, op.Y, after.Y)
			}
		}
	}
}
