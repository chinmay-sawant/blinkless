package layout

import (
	"strings"
	"testing"
)

// The space after the last word of a line hangs past the edge, so a line whose
// words fit keeps them all. Chrome 143 sets six "b00"-sized words in 186px of
// DejaVu Sans 14px (182.47px of words, 4.45px of space behind them).
func TestTrailingSpaceDoesNotWrapAWord(t *testing.T) {
	t.Parallel()

	for _, wrap := range []string{"wrap", "balance", "pretty"} {
		t.Run(wrap, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<body style="margin:0;font:14px 'DejaVu Sans'">`+
				`<div style="width:186px;text-wrap-style:`+wrap+`">`+strings.Repeat("b00 ", 12)+`</div>`)

			var counts []int

			for _, op := range res.Ops {
				if op.Kind == OpText {
					counts = append(counts, len(strings.Fields(op.Text)))
				}
			}

			if len(counts) != 2 || counts[0] != 6 || counts[1] != 6 {
				t.Fatalf("words per line = %v, want [6 6]", counts)
			}
		})
	}
}
