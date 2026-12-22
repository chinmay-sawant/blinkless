package layout

import (
	"fmt"
	"math"
	"slices"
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

// TestMulticolFloatKeepsOverflowLines checks that a float bundled with the
// text of a multi-column box does not switch off the overflow columns or rows,
// and that the float itself stays in the first column.
func TestMulticolFloatKeepsOverflowLines(t *testing.T) {
	t.Parallel()

	styles := []string{
		"column-count:2;column-fill:auto;height:24px",
		"columns:2;column-height:48px",
		"columns:2;column-height:28px;column-wrap:nowrap",
	}
	floats := []string{
		`<div style="float:left;width:10px;height:10px"></div>`,
		`<div style="float:left;width:10px;height:100px"></div>`,
		`<div style="float:right;width:24px;font-size:6px">Cap</div>`,
	}

	for _, style := range styles {
		for _, float := range floats {
			for _, paginated := range []bool{false, true} {
				src := `<html><body style="margin:0;font-size:12px"><div style="width:100px;` + style + `">` +
					float + overflowWords + `</div></body></html>`
				text, _, _ := overflowOps(t, src, paginated)

				for word := range strings.FieldsSeq(overflowWords) {
					if !strings.Contains(text, word) {
						t.Errorf("%s %s paginated=%v: %q not painted", style, float, paginated, word)
					}
				}

				if !strings.Contains(float, "Cap") {
					continue
				}

				res, err := Layout(mustParse(t, src), Options{Width: 500, Height: 800, PaginatedPDF: paginated})
				if err != nil {
					t.Fatalf("Layout: %v", err)
				}

				// The right float sits inside the first column (under 37.5pt).
				if op, ok := findTextOp(res, "Cap"); !ok || op.X > 37.5 || op.Y > 12 {
					t.Errorf("%s paginated=%v: float text at %.1f,%.1f ok=%v", style, paginated, op.X, op.Y, ok)
				}
			}
		}
	}
}

// TestMulticolFloatRowsGrowTableCell checks that the cell measuring pass
// reserves the wrapped rows of a text strip with a float.
func TestMulticolFloatRowsGrowTableCell(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0;font-size:12px"><table><tr><td>` +
		`<div style="width:100px;columns:2;column-height:48px">` +
		`<div style="float:left;width:10px;height:10px"></div>` + overflowWords + `</div>` +
		`</td></tr><tr><td>After</td></tr></table></body></html>`

	res, err := Layout(mustParse(t, src), Options{Width: 500, Height: 800, PaginatedPDF: true})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	after, ok := findTextOp(res, "After")
	if !ok {
		t.Fatal("second row not painted")
	}

	last, ok := findTextOp(res, "Sixteen.")
	if !ok || last.Y >= after.Y {
		t.Fatalf("last word at y=%.1f (painted=%v), next row at %.1f", last.Y, ok, after.Y)
	}
}

// TestMulticolWrappedRowsUseRowGap checks that row-gap separates wrapped rows
// of columns, for a text strip and for block children, and that nothing else
// moves.
func TestMulticolWrappedRowsUseRowGap(t *testing.T) {
	t.Parallel()

	var blocks strings.Builder
	for word := range strings.FieldsSeq(overflowWords) {
		blocks.WriteString(`<p style="margin:0">` + word + `</p>`)
	}

	afterY := func(style, body string, paginated bool) float64 {
		t.Helper()

		src := `<html><body style="margin:0;font-size:12px"><div style="width:100px;` + style + `">` +
			body + `</div><p style="margin:0">After</p></body></html>`

		res, err := Layout(mustParse(t, src), Options{Width: 500, Height: 800, PaginatedPDF: paginated})
		if err != nil {
			t.Fatalf("Layout: %v", err)
		}

		op, ok := findTextOp(res, "After")
		if !ok {
			t.Fatalf("%s: After not painted", style)
		}

		return op.Y
	}

	cases := []struct {
		style string
		gaps  float64 // row gaps of 30pt each
	}{
		{"columns:2;column-height:28px", 3},
		{"columns:2;column-fill:auto;height:auto;column-height:28px", 3},
		{"columns:2;column-height:28px;column-wrap:nowrap", 0},
		{"columns:2", 0},
	}

	for _, tc := range cases {
		for _, body := range []string{overflowWords, blocks.String()} {
			for _, paginated := range []bool{false, true} {
				for _, gap := range []string{"row-gap:40px", "gap:40px 1em"} {
					got := afterY(tc.style+";"+gap, body, paginated) - afterY(tc.style, body, paginated)
					if want := tc.gaps * 30; math.Abs(got-want) > 0.01 {
						t.Errorf("%s %s paginated=%v: moved %.2f, want %.2f", tc.style, gap, paginated, got, want)
					}
				}
			}
		}
	}
}

// TestMulticolTallFloatFragments checks that a float taller than the column
// keeps its text: it continues in further columns or rows.
func TestMulticolTallFloatFragments(t *testing.T) {
	t.Parallel()

	const floatWords = "F1 F2 F3 F4 F5 F6 F7 F8"

	styles := []string{
		"columns:2;column-height:48px",
		"columns:2;column-fill:auto;height:48px",
		"columns:3;column-height:48px;column-wrap:nowrap",
	}
	floats := []string{
		`<div style="float:left;width:30px">` + floatWords + `</div>`,
		`<div style="float:right;width:30px;font-size:7px">` + floatWords + `</div>`,
		`<div style="float:left;width:30px;padding-top:4px">` + floatWords + `</div>`,
	}

	for _, style := range styles {
		for _, float := range floats {
			for _, body := range []string{overflowWords, "x"} {
				for _, paginated := range []bool{false, true} {
					src := `<html><body style="margin:0;font-size:12px"><div style="width:200px;` + style + `">` +
						float + body + `</div></body></html>`
					text, _, _ := overflowOps(t, src, paginated)

					for word := range strings.FieldsSeq(floatWords + " " + body) {
						if !strings.Contains(text, word) {
							t.Errorf("%s %s %q paginated=%v: %q not painted", style, float, body, paginated, word)
						}
					}
				}
			}
		}
	}
}

// TestMulticolTallImageFloatIsNotCut checks that an image float taller than
// the column overflows it instead of losing its lower part.
func TestMulticolTallImageFloatIsNotCut(t *testing.T) {
	t.Parallel()

	src := `<html><body style="margin:0;font-size:12px"><div style="width:200px;columns:2;column-height:48px">` +
		`<img src="i" style="float:left;width:20px;height:100px">` + overflowWords + `</div></body></html>`

	res, err := Layout(mustParse(t, src), Options{
		Width: 500, Height: 800,
		Images: func(string) ([]byte, error) { return maskBorderTestPNG(t), nil },
	})
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}

	for _, op := range res.Ops {
		if op.Kind == OpImage {
			if math.Abs(op.H-75) > 0.01 {
				t.Fatalf("image height %.1f, want 75", op.H)
			}

			return
		}
	}

	t.Fatal("image not placed")
}

// TestMulticolTallFloatChromeFragments checks that the background and border
// of a float with text that is taller than the column are cut into the same
// columns as its text.
func TestMulticolTallFloatChromeFragments(t *testing.T) {
	t.Parallel()

	const floatStyle = "float:left;width:30px;background:#f00;border:4px solid #00f"

	for _, radius := range []string{"", ";border-radius:6px"} {
		for _, paginated := range []bool{false, true} {
			src := `<html><body style="margin:0;font-size:12px"><div style="width:200px;columns:3;column-height:48px">` +
				`<div style="` + floatStyle + radius + `">F1 F2 F3 F4 F5 F6 F7 F8</div>x</div></body></html>`

			res, err := Layout(mustParse(t, src), Options{Width: 500, Height: 800, PaginatedPDF: paginated, Background: true})
			if err != nil {
				t.Fatalf("Layout: %v", err)
			}

			columns := map[int]bool{}

			for _, op := range res.Ops {
				if op.Kind != OpFillRect || op.R != 1 || op.G != 0 {
					continue
				}

				// 48px is 36pt: no fragment may be taller than its column.
				if op.H > 36.01 {
					t.Errorf("radius=%q paginated=%v: background %.1f high at %.1f,%.1f",
						radius, paginated, op.H, op.X, op.Y)
				}

				columns[int(math.Round(op.X*100))*1000+int(op.Y/36)] = true
			}

			// Eight lines of float text need three columns or more.
			if len(columns) < 3 {
				t.Errorf("radius=%q paginated=%v: background in %d columns", radius, paginated, len(columns))
			}

			// Every line of the float's text sits on its background.
			for _, text := range res.Ops {
				if text.Kind != OpText || !strings.HasPrefix(text.Text, "F") {
					continue
				}

				if !slices.ContainsFunc(res.Ops, func(op Op) bool {
					return op.Kind == OpFillRect && op.R == 1 && op.G == 0 &&
						text.X >= op.X && text.X < op.X+op.W && text.Y > op.Y && text.Y <= op.Y+op.H+0.01
				}) {
					t.Errorf("radius=%q paginated=%v: %q at %.1f,%.1f has no background",
						radius, paginated, text.Text, text.X, text.Y)
				}
			}
		}
	}
}
