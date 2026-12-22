package layout

import (
	"math"
	"testing"
)

// highlightFor returns the fill lying under the text op, if any.
func highlightFor(res *Result, text Op) (Op, bool) {
	for _, op := range res.Ops {
		if op.Kind != OpFillRect {
			continue
		}

		if text.RotateDeg == 0 {
			if op.X <= text.X+0.01 && op.X+op.W >= text.X+text.W-0.01 {
				return op, true
			}

			continue
		}

		if math.Abs(op.Y-text.Y) < 0.01 && math.Abs(op.H-text.W) < 0.01 && op.X < text.X && op.X+op.W > text.X {
			return op, true
		}
	}

	return Op{}, false
}

// Chrome highlights <mark> in yellow, and paints inline backgrounds in
// vertical writing modes too.
func TestInlineHighlightsPaint(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		body   string
		yellow bool
	}{
		"horizontal mark": {`<p><mark>WORDS</mark></p>`, true},
		"vertical mark":   {`<div style="writing-mode:vertical-rl;height:200pt">aaa <mark>WORDS</mark> bbb</div>`, true},
		"vertical span": {
			`<div style="writing-mode:vertical-lr;height:200pt">aaa <span style="background:#00f">WORDS</span></div>`,
			false,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body>`+tc.body+`</body></html>`)

			for _, op := range res.Ops {
				if op.Kind != OpText || op.Text != "WORDS" {
					continue
				}

				fill, ok := highlightFor(res, op)
				if !ok {
					t.Fatalf("no highlight under %+v", op)
				}

				if tc.yellow && (fill.R != 1 || fill.G != 1 || fill.B != 0) {
					t.Fatalf("highlight color = %v %v %v, want yellow", fill.R, fill.G, fill.B)
				}

				return
			}

			t.Fatal("WORDS was not painted on its own")
		})
	}
}
