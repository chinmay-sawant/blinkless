package layout

import (
	"maps"
	"slices"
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

func lineWordCounts(res *Result) []int {
	var counts []int

	for _, op := range res.Ops {
		if op.Kind == OpText {
			counts = append(counts, len(strings.Fields(op.Text)))
		}
	}

	return counts
}

// Right-to-left words paint one op each, so words are counted per baseline.
// Chrome 143 sets six of these words in 164px of DejaVu Sans 14px (161.59px
// with five spaces, 166.04px with six).
func TestRightToLeftLineStartSpaceDoesNotWrapAWord(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0;font:14px 'DejaVu Sans'">`+
		`<div style="direction:rtl;width:164px">`+strings.Repeat("אבג ", 11)+`אבג</div>`)

	lines := map[float64]int{}

	for _, op := range res.Ops {
		if op.Kind == OpText {
			lines[op.Y] += len(strings.Fields(op.Text))
		}
	}

	if got := slices.Collect(maps.Values(lines)); !slices.Equal(got, []int{6, 6}) {
		t.Fatalf("words per line = %v, want [6 6]", got)
	}
}

// The last word's space does not count against a wrap-inside: avoid group
// either: six words (182.47px, 186.92px with the space) move to the next line
// whole, as Chrome 143 moves a white-space:nowrap span of them.
func TestTrailingSpaceDoesNotSplitAvoidGroup(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0;font:14px 'DejaVu Sans'">`+
		`<div style="width:186px">b00 <span style="wrap-inside:avoid">`+strings.Repeat("b00 ", 6)+
		`</span>b00</div>`)

	if got := lineWordCounts(res); len(got) != 3 || got[0] != 1 || got[1] != 6 || got[2] != 1 {
		t.Fatalf("words per line = %v, want [1 6 1]", got)
	}
}
