package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// flowCols lays out body in a two-column box below a spacer (pages of 200pt,
// lines of 10pt) and returns the text ops of each "page/column" top to bottom.
func flowCols(t *testing.T, spacer int, extraCSS, body string) (map[string][]string, *Result) {
	t.Helper()

	cssSheet := sheet(t, fmt.Sprintf(`body { margin: 0 } p, h3 { margin: 0; font-size: 8pt }
.spacer { height: %dpt }
.mc { column-count: 2; column-gap: 10pt; font-size: 8pt; line-height: 10pt }
%s`, spacer, extraCSS))
	res, err := Layout(mustParse(t, `<html><body><div class="spacer"></div><div class="mc">`+
		body+`</div></body></html>`), Options{
		Width: 210, Height: fragPageH, Sheets: []*css.Stylesheet{cssSheet},
		Background: true, PaginatedPDF: true,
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

		col := 0
		if op.X > 100 {
			col = 1
		}

		key := fmt.Sprintf("%d/%d", int(op.Y/fragPageH), col)
		got[key] = append(got[key], strings.TrimSpace(op.Text))
	}

	return got, res
}

// flowParas returns paragraphs of lines words, one word per line.
func flowParas(counts ...int) string {
	var out strings.Builder

	next := 0
	for _, count := range counts {
		out.WriteString(`<p style="white-space: pre-line">`)
		for range count {
			fmt.Fprintf(&out, "w%03d\n", next)
			next++
		}
		out.WriteString("</p>")
	}

	return out.String()
}

// Paragraphs of a column box split across columns and pages.
func TestMulticolFlowSplitsParagraphs(t *testing.T) {
	t.Parallel()

	t.Run("balance", func(t *testing.T) {
		t.Parallel()
		got, _ := flowCols(t, 0, "", flowParas(6, 6, 8))
		checkFragments(t, got, 10, 10)
	})

	t.Run("mid page, several pages", func(t *testing.T) {
		t.Parallel()
		got, _ := flowCols(t, 100, "", flowParas(25, 25, 25))
		checkFragments(t, got, 10, 10, 20, 20, 8, 7)
	})

	t.Run("auto", func(t *testing.T) {
		t.Parallel()
		got, _ := flowCols(t, 100, ".mc { column-fill: auto }", flowParas(12, 20))
		checkFragments(t, got, 10, 10, 12, 0)
	})

	t.Run("orphans and widows", func(t *testing.T) {
		t.Parallel()
		// Ten lines a column: the second paragraph may not leave one line.
		got, _ := flowCols(t, 100, ".mc { column-fill: auto }", flowParas(8, 6, 4))
		checkFragments(t, got, 10, 8)
	})

	t.Run("break-inside avoid", func(t *testing.T) {
		t.Parallel()
		got, _ := flowCols(t, 100, ".mc { column-fill: auto } p + p { break-inside: avoid }", flowParas(6, 6, 2))
		checkFragments(t, got, 6, 8)
	})

	t.Run("heading keeps with next", func(t *testing.T) {
		t.Parallel()
		got, _ := flowCols(t, 100, ".mc { column-fill: auto } h3 { break-after: avoid }",
			flowParas(8)+"<h3>head</h3><p>body1<br>body2<br>body3<br>body4</p>")
		if !slices.Equal(got["0/1"], []string{"head", "body1", "body2", "body3", "body4"}) {
			t.Fatalf("heading left behind: %v", got)
		}
	})

	t.Run("margins", func(t *testing.T) {
		t.Parallel()
		_, res := flowCols(t, 0, "p { margin-bottom: 10pt }", flowParas(2, 2, 4))
		var y []float64
		for _, op := range res.Ops {
			if op.Kind == OpText && op.X < 100 {
				y = append(y, op.Y)
			}
		}
		if len(y) != 4 || y[2]-y[1] < 19.9 || y[2]-y[1] > 20.1 {
			t.Fatalf("column 1 loses the paragraph margin: %v", y)
		}
	})

	t.Run("list", func(t *testing.T) {
		t.Parallel()
		var list strings.Builder
		list.WriteString("<ul>")
		for i := range 30 {
			fmt.Fprintf(&list, "<li>w%03d</li>", i)
		}
		list.WriteString("</ul>")
		got, _ := flowCols(t, 100, "ul { margin: 0; padding: 0; list-style: none }", list.String())
		checkFragments(t, got, 10, 10, 5, 5)
	})
}

// A column box holding an image or a float starts on the current page.
func TestMulticolFlowImagesAndFloats(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"image in text": `<div style="white-space: pre-line">w000` + "\n" + `<img class="i">` + "\n" + flowParas(0) + `</div>`,
		"block image":   `<img class="i">`,
		"float":         `<div class="f"></div>`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var words strings.Builder
			for i := 1; i < 60; i++ {
				fmt.Fprintf(&words, "w%03d\n", i)
			}
			lead := body
			if name != "image in text" {
				lead = `<p>w000</p>` + body
			}
			got, _ := flowCols(t, 100,
				`.i { display: block; width: 20pt; height: 30pt }
.f { float: left; width: 20pt; height: 30pt; background: red }`,
				lead+`<p style="white-space: pre-line">`+words.String()+`</p>`)
			if len(got["0/0"]) == 0 || got["0/0"][0] != "w000" {
				t.Fatalf("box does not start on the first page: %v", got)
			}
			if len(got["0/1"]) == 0 || len(got["1/0"]) == 0 {
				t.Fatalf("box does not continue: %v", got)
			}
		})
	}
}

// Border lines on a column cut move whole: once, in the column of their box,
// with dots still the exact size a painter treats as a dot.
func TestMulticolFlowKeepsBorderLinesWhole(t *testing.T) {
	t.Parallel()

	res, err := Layout(mustParse(t, `<html><body style="margin:0"><ol style="columns:2;column-gap:24px;margin:0">`+
		strings.Repeat("<li>ab</li>", 13)+`</ol></body></html>`), Options{
		Width: 555, Height: 800, Background: true, PaginatedPDF: true,
		Sheets: []*css.Stylesheet{sheet(t, "li{padding:2px 0;border-bottom:1px dotted #999;break-inside:avoid}")},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range res.Ops {
		if op.Kind != OpLine {
			continue
		}

		if op.Y < 1 {
			t.Fatalf("line at the top of a column: x=%v y=%v", op.X, op.Y)
		}

		if _, _, lineW, _, _ := op.PaintLineGeometry(); lineW != 0 {
			t.Fatalf("dot at x=%v y=%v became a line of length %g", op.X, op.Y, lineW)
		}
	}
}

// A marker wider than the list's indent hangs left of the content edge and
// keeps its gap to the text, in every column.
func TestOutsideMarkerKeepsItsGapPastTheContentEdge(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><ol start="100" style="margin:0;padding-left:8px">`+
		`<li>ab</li></ol></body></html>`)

	for _, op := range res.Ops {
		if op.Kind == OpBullet && op.X >= 0 {
			t.Fatalf("marker %q at x=%v, want left of the content edge", op.Text, op.X)
		}
	}
}
