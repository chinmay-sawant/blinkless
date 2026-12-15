package layout

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const multicolAnonPageSnapText = "Morning light crossed the harbor wall. Boats rested near ropes, crates and old nets."

func multicolAnonPageSnapResult(t *testing.T, paginated bool) *Result {
	t.Helper()

	cssSheet := sheet(t, `
body { margin: 0 }
.spacer { height: 106pt }
.mc {
  width: 150pt;
  column-count: 2;
  column-gap: 4pt;
  font-size: 8pt;
  line-height: 10.8pt;
  min-height: 39pt;
}
`)
	res, err := Layout(mustParse(t, `<html><body><div class="spacer"></div>`+
		`<div class="mc">`+multicolAnonPageSnapText+`</div>`+
		`</body></html>`), Options{
		Width: 300, Height: 120, Sheets: []*css.Stylesheet{cssSheet},
		Background: true, PaginatedPDF: paginated,
	})
	if err != nil {
		t.Fatal(err)
	}

	return res
}

func multicolAnonPageSnapTextOps(t *testing.T, res *Result) ([]string, []float64) {
	t.Helper()

	var got []string

	var ys []float64

	for _, op := range res.Ops {
		if op.Kind != OpText || op.Text == "" {
			continue
		}

		got = append(got, op.Text)
		ys = append(ys, op.Y)
	}

	joined := strings.Join(got, " ")

	for _, word := range []string{"Morning", "harbor", "Boats", "ropes,", "crates", "nets."} {
		if !strings.Contains(joined, word) {
			t.Fatalf("missing word %q; got %q", word, joined)
		}
	}

	if len(got) < 4 {
		t.Fatalf("got %d text ops %q, want a balanced multi-line strip", len(got), got)
	}

	return got, ys
}

// TestMulticolAnonymousPageSnapKeepsAllLines covers an anonymous multicol
// text strip whose balanced columns do not fit the remaining page height in a
// paginated layout. The strip must move to the next page intact instead of
// clipping every line below the remaining page cap. Regression: prop-014
// row 174 column-gap 4px.
func TestMulticolAnonymousPageSnapKeepsAllLines(t *testing.T) {
	t.Parallel()

	const pageH = 120.0

	_, ys := multicolAnonPageSnapTextOps(t, multicolAnonPageSnapResult(t, true))

	for _, y := range ys {
		if y < pageH-1e-6 {
			t.Fatalf("text baseline y=%.2f stayed on the first page; want the strip moved past %.1f", y, pageH)
		}
	}
}

// TestMulticolAnonymousContinuousIgnoresViewportHeight covers the image path:
// a viewport height is not a page boundary on a continuous canvas, so a
// balanced anonymous multicol row near the bottom keeps its lines in place
// instead of snapping down and leaving a gap or clipping.
func TestMulticolAnonymousContinuousIgnoresViewportHeight(t *testing.T) {
	t.Parallel()

	const pageH = 120.0

	_, ys := multicolAnonPageSnapTextOps(t, multicolAnonPageSnapResult(t, false))

	if len(ys) == 0 || ys[0] >= pageH {
		t.Fatalf("continuous first baseline y=%.2f; want the strip to keep its normal position before %.1f", ys[0], pageH)
	}
}
