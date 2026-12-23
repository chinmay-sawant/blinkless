package layout

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// heightCols lays out a two-column box and returns each column's words top to
// bottom, keyed "page/column", with the text ops' result. Lines are 10pt and
// a continuous canvas is one page.
func heightCols(t *testing.T, spacer int, boxCSS, body string, paginated bool) (map[string][]string, *Result) {
	t.Helper()

	cssSheet := sheet(t, fmt.Sprintf(`body { margin: 0 } p { margin: 0; orphans: 1; widows: 1 }
.spacer { height: %dpt }
.mc { column-count: 2; column-gap: 10pt; font-size: 8pt; line-height: 10pt; %s }`, spacer, boxCSS))
	res, err := Layout(mustParse(t, `<html><body><div class="spacer"></div><div class="mc">`+
		body+`</div></body></html>`), Options{
		Width: 210, Height: fragPageH, Sheets: []*css.Stylesheet{cssSheet},
		Background: true, PaginatedPDF: paginated,
	})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][]string{}
	ops := slices.Clone(res.Ops)
	slices.SortStableFunc(ops, func(a, b Op) int { return int(a.Y - b.Y) })

	for _, op := range ops {
		if op.Kind != OpText {
			continue
		}

		page := 0
		if paginated {
			page = int(op.Y / fragPageH)
		}

		// Columns are 100pt wide and 10pt apart.
		key := fmt.Sprintf("%d/%d", page, int(op.X/110))
		got[key] = append(got[key], strings.TrimSpace(op.Text))
	}

	return got, res
}

// checkColumnCounts compares the number of lines in each column.
func checkColumnCounts(t *testing.T, got map[string][]string, want map[string]int) {
	t.Helper()

	counts := map[string]int{}
	for key, words := range got {
		counts[key] = len(words)
	}

	if fmt.Sprint(counts) != fmt.Sprint(want) {
		t.Fatalf("lines per column = %v, want %v (%v)", counts, want, got)
	}
}

// Paragraphs split across the columns of a continuous canvas, as for images.
func TestMulticolFlowSplitsParagraphsWithoutPages(t *testing.T) {
	t.Parallel()

	got, _ := heightCols(t, 0, "", flowParas(3, 8, 3), false)
	checkColumnCounts(t, got, map[string]int{"0/0": 7, "0/1": 7})
}

// A column box of definite height splits its paragraphs, and sends what does
// not fit into columns past the last one, on a canvas and on pages alike.
func TestMulticolFlowDefiniteHeight(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, style string
		paras       []int
		want        map[string]int
	}{
		{"balance", "height: 100pt", []int{3, 8, 3}, map[string]int{"0/0": 7, "0/1": 7}},
		{"auto", "height: 100pt; column-fill: auto", []int{3, 8, 3}, map[string]int{"0/0": 10, "0/1": 4}},
		{"overflow", "height: 50pt", []int{4, 8, 4}, map[string]int{"0/0": 5, "0/1": 5, "0/2": 5, "0/3": 1}},
		{"one paragraph", "height: 50pt", []int{14}, map[string]int{"0/0": 5, "0/1": 5, "0/2": 4}},
	}

	for _, tc := range cases {
		for _, paginated := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s paginated=%v", tc.name, paginated), func(t *testing.T) {
				t.Parallel()
				got, _ := heightCols(t, 0, tc.style, flowParas(tc.paras...), paginated)
				checkColumnCounts(t, got, tc.want)
			})
		}
	}
}

// A definite height taller than the page fragments, and only the columns that
// use it up overflow sideways. Rules reach the end of the height.
func TestMulticolFlowDefiniteHeightAcrossPages(t *testing.T) {
	t.Parallel()

	got, _ := heightCols(t, 100, "height: 150pt", flowParas(20, 30), true)
	checkColumnCounts(t, got, map[string]int{
		"0/0": 10, "0/1": 10,
		"1/0": 5, "1/1": 5, "1/2": 5, "1/3": 5, "1/4": 5, "1/5": 5,
	})

	_, res := heightCols(t, 0, "height: 120pt; column-rule: 1pt solid red", flowParas(3, 3), true)

	var rules []float64

	for _, op := range res.Ops {
		if op.Kind == OpLine {
			rules = append(rules, op.H)
		}
	}

	if len(rules) != 1 || rules[0] < 119.9 || rules[0] > 120.1 {
		t.Fatalf("column rules = %v, want one of the box height", rules)
	}
}

// max-height alone caps the columns as Chrome does: more lines than fit go
// into further columns, and a box that does not reach it keeps its own height.
func TestMulticolFlowMaxHeight(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, style string
		lines       int
		want        map[string]int
	}{
		{"overflow", "max-height: 30pt", 10, map[string]int{"0/0": 3, "0/1": 3, "0/2": 3, "0/3": 1}},
		{"auto", "max-height: 30pt; column-fill: auto", 4, map[string]int{"0/0": 3, "0/1": 1}},
		{"border-box", "max-height: 40pt; padding: 5pt 0; box-sizing: border-box", 8, map[string]int{"0/0": 3, "0/1": 3, "0/2": 2}},
		{"under", "max-height: 80pt", 4, map[string]int{"0/0": 2, "0/1": 2}},
	}

	for _, tc := range cases {
		for _, paginated := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s paginated=%v", tc.name, paginated), func(t *testing.T) {
				t.Parallel()
				got, _ := heightCols(t, 0, tc.style, flowParas(tc.lines), paginated)
				checkColumnCounts(t, got, tc.want)
			})
		}
	}

	_, res := heightCols(t, 0, "max-height: 80pt; column-fill: auto; column-rule: 1pt solid red", flowParas(3), true)
	for _, op := range res.Ops {
		if op.Kind == OpLine && op.H > 30.1 {
			t.Fatalf("column rule = %v, want the content height", op.H)
		}
	}
}

// column-fill: auto with no height keeps a lone paragraph in the first column
// of an image, as Chrome 143 does.
func TestMulticolFlowAutoFillLoneParagraph(t *testing.T) {
	t.Parallel()

	got, _ := heightCols(t, 0, "column-fill: auto", flowParas(6), false)
	checkColumnCounts(t, got, map[string]int{"0/0": 6})
}

// With column-fill: auto a paragraph whose orphans fit splits and breaks
// widows rather than move whole, unless an earlier line break satisfies both.
func TestMulticolFlowAutoFillSplitsWidows(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		lines, height int
		want          map[string]int
	}{
		"2+1": {3, 30, map[string]int{"0/0": 3, "0/1": 1}},
		"2+2": {4, 40, map[string]int{"0/0": 3, "0/1": 2}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			box := fmt.Sprintf("height: %dpt; column-fill: auto", tc.height)
			para := `<p style="white-space: pre-line; orphans: 2; widows: 2">` +
				strings.Repeat("g\n", tc.lines) + `</p>`
			got, _ := heightCols(t, 0, box, flowParas(1)+para, true)
			checkColumnCounts(t, got, tc.want)
		})
	}
}

// column-height and column-wrap rows split paragraphs (Multicol 2; Chrome 143
// does not support either). Only the last row balances.
func TestMulticolFlowRows(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, style string
		want        map[string]int
		lastRowY    float64
	}{
		{"balance", "column-height: 30pt", map[string]int{"0/0": 8, "0/1": 7}, 60},
		{"row gap", "column-height: 30pt; row-gap: 5pt", map[string]int{"0/0": 8, "0/1": 7}, 70},
		{"auto", "column-height: 30pt; column-fill: auto", map[string]int{"0/0": 9, "0/1": 6}, 60},
		{"wrap", "height: 30pt; column-wrap: wrap", map[string]int{"0/0": 8, "0/1": 7}, 60},
		{
			"nowrap", "column-height: 30pt; column-wrap: nowrap",
			map[string]int{"0/0": 3, "0/1": 3, "0/2": 3, "0/3": 3, "0/4": 3}, 0,
		},
	}

	for _, tc := range cases {
		for _, paginated := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s paginated=%v", tc.name, paginated), func(t *testing.T) {
				t.Parallel()
				got, res := heightCols(t, 0, tc.style, flowParas(4, 8, 3), paginated)
				checkColumnCounts(t, got, tc.want)

				top, lastRow := math.Inf(1), 0.0

				for _, op := range res.Ops {
					if op.Kind == OpText {
						top = min(top, op.Y)
						if strings.TrimSpace(op.Text) == "w012" {
							lastRow = op.Y
						}
					}
				}

				if tc.lastRowY > 0 && math.Abs(lastRow-top-tc.lastRowY) > 0.5 {
					t.Fatalf("third row starts %v below the first, want %v", lastRow-top, tc.lastRowY)
				}
			})
		}
	}
}

// Balancing breaks orphans and widows rather than make the columns taller, as
// Chrome does, but never a break-inside: avoid.
func TestMulticolFlowBalanceRelaxesWidows(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		rules string
		want  map[string]int
	}{
		"widows": {"widows: 2; orphans: 2", map[string]int{"0/0": 2, "0/1": 1}},
		"avoid":  {"break-inside: avoid", map[string]int{"0/0": 3}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := `<p style="white-space: pre-line; ` + tc.rules + `">w0` + "\n" + `w1` + "\n" + `w2</p>`
			got, _ := heightCols(t, 0, "height: 100pt", body, false)
			checkColumnCounts(t, got, tc.want)
		})
	}
}

// A line whose line box fits the page stays in the column on that page, as in
// Chrome, though its baseline plus line height passes the page edge.
func TestColumnKeepsLineBoxAtPageFoot(t *testing.T) {
	t.Parallel()

	rows := int(fragPageH / 10)
	body := strings.Repeat("<p>x</p>", rows*4)
	got, _ := heightCols(t, 0, fmt.Sprintf("height: %dpt; column-fill: auto", rows*20), body, true)

	if n := len(got["0/0"]); n != rows {
		t.Fatalf("first column holds %d lines on page 1, want %d", n, rows)
	}
}
