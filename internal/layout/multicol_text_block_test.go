package layout

import (
	"slices"
	"testing"
)

// A lone block of text between column-span:all elements is balanced across the
// columns line by line, as Chrome does. A boxed one stays whole.
func TestMulticolBalancesLoneTextBlock(t *testing.T) {
	t.Parallel()

	const words = "Before span. Before span. Before span. Before span."

	for name, tc := range map[string]struct {
		before string
		cols   int
	}{
		"paragraph":  {`<p style="margin:0">` + words + `</p>`, 2},
		"bare text":  {words, 2},
		"inline tag": {`<p style="margin:0"><b>` + words + `</b></p>`, 2},
		"boxed":      {`<p style="margin:0;border:1px solid">` + words + `</p>`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body style="margin:0"><div style="column-count:2;column-gap:10px;`+
				`width:240px;font-size:8pt">`+tc.before+`<div style="column-span:all">SPAN</div>tail</div></body></html>`)

			var xs []float64

			for _, op := range res.Ops {
				if op.Kind == OpText && op.Text != "SPAN" && op.Text != "tail" && !slices.Contains(xs, op.X) {
					xs = append(xs, op.X)
				}
			}

			if len(xs) != tc.cols {
				t.Fatalf("text starts at x %v, want %d columns", xs, tc.cols)
			}
		})
	}
}
