package layout

import (
	"math"
	"strings"
	"testing"
)

// TestStackedFloatsKeepTheirLines: lines beside a float end at that float, also
// when a later float of its side goes below it before the text is laid out.
func TestStackedFloatsKeepTheirLines(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	text := strings.Repeat("some words ", 120)

	// The floats a and b are 100px tall. from and to are the room for lines
	// beside each in the 400px of the block.
	for _, tc := range []struct {
		name, css              string
		fromA, toA, fromB, toB float64
	}{
		{"cleared right, narrower below", `.a { float: right; width: 200px; } .b { float: right; clear: right; width: 100px; }`, 0, 200, 0, 300},
		{"cleared right, wider below", `.a { float: right; width: 100px; } .b { float: right; clear: right; width: 200px; }`, 0, 300, 0, 200},
		{"cleared left, narrower below", `.a { float: left; width: 200px; } .b { float: left; clear: left; width: 100px; }`, 200, 400, 100, 400},
		{"cleared left, wider below", `.a { float: left; width: 100px; } .b { float: left; clear: left; width: 200px; }`, 100, 400, 200, 400},
		{"clear both across sides", `.a { float: left; width: 150px; } .b { float: right; clear: both; width: 100px; }`, 150, 400, 0, 300},
		{"margin", `.a { float: right; width: 200px; margin-left: 20px; } .b { float: right; clear: right; width: 100px; }`, 0, 180, 0, 300},
		{"no room, narrower below", `.a { float: right; width: 260px; } .b { float: right; width: 150px; }`, 0, 140, 0, 250},
		{"no room, wider below", `.a { float: left; width: 150px; } .b { float: left; width: 260px; }`, 150, 400, 260, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><div class="a"></div><div class="b"></div><p>`+text+`</p></body></html>`,
				sheet(t, `body { margin: 0; width: 400px; font: 10px/10px serif; } p { margin: 0; } div { height: 100px; } `+tc.css))

			// The first ten lines are beside a, the next ten beside b.
			type span struct{ from, to float64 }
			spans := [2]span{{math.Inf(1), 0}, {math.Inf(1), 0}}

			for _, op := range opsOfKind(res, OpText) {
				line := int(op.Y / pt / 10)
				if line >= 20 || strings.TrimSpace(op.Text) == "" {
					continue
				}

				s := &spans[line/10]
				s.from, s.to = min(s.from, op.X/pt), max(s.to, (op.X+op.W)/pt)
			}

			for i, want := range [2]span{{tc.fromA, tc.toA}, {tc.fromB, tc.toB}} {
				// The longest line ends within a word of the edge.
				if got := spans[i]; !near(got.from, want.from) || got.to > want.to+3 || got.to < want.to-25 {
					t.Errorf("float %d: lines from %.1f to %.1f, want %.0f to %.0f", i+1, got.from, got.to, want.from, want.to)
				}
			}
		})
	}
}

// TestLineAcrossStackedFloats: a line that starts beside a narrow float and
// reaches down into a wider one is as short as the wider one asks.
func TestLineAcrossStackedFloats(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	res := layoutHTML(t, `<html><body><div class="a"></div><div class="b"></div><p>`+strings.Repeat("some words ", 60)+`</p></body></html>`,
		sheet(t, `body { margin: 0; width: 400px; font: 10px/20px serif; } p { margin: 0; } div { float: right; clear: right; height: 50px; }
			.a { width: 100px; } .b { width: 200px; }`))

	for _, op := range opsOfKind(res, OpText) {
		if line := int(op.Y / pt / 20); line == 2 && (op.X+op.W)/pt > 203 {
			t.Errorf("the third line ends at %.1f, over the second float", (op.X+op.W)/pt)
		}
	}
}
