package layout

import (
	"fmt"
	"strings"
	"testing"
)

// textYs returns the baseline Y of every text op, keyed by its text.
func textYs(res *Result) map[string][]float64 {
	ys := map[string][]float64{}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			word := strings.TrimSpace(op.Text)
			ys[word] = append(ys[word], op.Y)
		}
	}

	return ys
}

// assertTopToBottom fails unless every word is painted exactly once and each
// sits below the one before it.
func assertTopToBottom(t *testing.T, res *Result, words ...string) {
	t.Helper()

	ys := textYs(res)
	last := -1.0

	for _, word := range words {
		if len(ys[word]) != 1 {
			t.Fatalf("%q painted %d times, want once (ops: %v)", word, len(ys[word]), ys)
		}

		if ys[word][0] <= last {
			t.Fatalf("%q at y=%.2f is not below the previous row at y=%.2f", word, ys[word][0], last)
		}

		last = ys[word][0]
	}
}

func TestTableFooterGroupRendersAfterBody(t *testing.T) {
	t.Parallel()

	const (
		head = `<thead><tr><th>Head</th></tr></thead>`
		body = `<tbody><tr><td>One</td></tr><tr><td>Two</td></tr></tbody>`
		foot = `<tfoot><tr><td>Total</td></tr></tfoot>`
	)

	cases := map[string]string{
		"tfoot after tbody":  `<table>` + head + body + foot + `</table>`,
		"tfoot before tbody": `<table>` + head + foot + body + `</table>`,
		"tfoot before thead": `<table>` + foot + head + body + `</table>`,
		"thead after tbody":  `<table>` + body + head + foot + `</table>`,
		"css footer group on tbody": `<table><tbody style="display:table-footer-group">` +
			`<tr><td>Total</td></tr></tbody><tbody><tr><td>Head</td></tr>` +
			`<tr><td>One</td></tr><tr><td>Two</td></tr></tbody></table>`,
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertTopToBottom(t, layoutHTML(t, src), "Head", "One", "Two", "Total")
		})
	}
}

// Only the first footer group is the footer; later ones are ordinary row
// groups (CSS 2.1 section 17.2).
func TestTableSecondFooterGroupStaysInPlace(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<table><tfoot><tr><td>Total</td></tr></tfoot>`+
		`<tbody><tr><td>One</td></tr></tbody>`+
		`<tfoot><tr><td>Extra</td></tr></tfoot></table>`)

	assertTopToBottom(t, res, "One", "Extra", "Total")
}

// A body rowspan must not reach into the footer rows that now follow it.
func TestTableBodyRowspanStopsBeforeFooter(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<table><tfoot><tr><td>Total</td><td>Sum</td></tr></tfoot>`+
		`<tbody><tr><td rowspan="9">Span</td><td>One</td></tr><tr><td>Two</td></tr></tbody></table>`)

	table := tablesOf(res)[0]
	if got := table.rows[0][0].rowSpan; got != 2 {
		t.Fatalf("body rowspan = %d, want 2", got)
	}

	ys := textYs(res)
	if len(ys["Total"]) != 1 || len(ys["Two"]) != 1 || ys["Total"][0] <= ys["Two"][0] {
		t.Fatalf("footer is not below the last body row: %v", ys)
	}

	if first, foot := table.rows[0][0], table.rows[2][0]; foot.x != first.x {
		t.Fatalf("footer first cell x=%.2f, want column 0 at x=%.2f", foot.x, first.x)
	}
}

// Footer <th> rows must never be picked up as a repeating header.
func TestTableFooterTHIsNotAHeader(t *testing.T) {
	t.Parallel()

	const foot = `<tfoot><tr><th>Total</th></tr></tfoot>`

	cases := map[string]struct {
		src  string
		want int
	}{
		"footer only":            {`<table>` + foot + `</table>`, 0},
		"empty thead":            {`<table><thead><tr></tr></thead>` + foot + `</table>`, 0},
		"all th body and footer": {`<table><tbody><tr><th>One</th></tr></tbody>` + foot + `</table>`, 1},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			table := tablesOf(layoutHTML(t, tc.src))[0]
			if table.headerRows != tc.want {
				t.Fatalf("headerRows = %d, want %d", table.headerRows, tc.want)
			}
		})
	}
}

func TestTableFooterAppearsOnceAtEndOfLongTable(t *testing.T) {
	t.Parallel()

	var src strings.Builder

	src.WriteString(`<table><thead><tr><th>Head</th></tr></thead>` +
		`<tfoot><tr><td>Total</td></tr></tfoot><tbody>`)

	words := []string{"Head"}

	for i := range 150 {
		word := fmt.Sprintf("Row%d", i)
		words = append(words, word)

		src.WriteString(`<tr><td>` + word + `</td></tr>`)
	}

	src.WriteString(`</tbody></table>`)

	res := layoutHTML(t, src.String())
	assertTopToBottom(t, res, append(words, "Total")...)

	if y := textYs(res)["Total"][0]; y <= auditPageContentH {
		t.Fatalf("footer y=%.2f, table no longer spans more than one page", y)
	}
}
