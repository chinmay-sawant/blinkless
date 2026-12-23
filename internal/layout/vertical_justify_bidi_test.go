package layout

import (
	"strings"
	"testing"
)

// justify stretches the word gaps of every column but the last.
func TestVerticalJustifyAlongColumn(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		decl := "height:150px;writing-mode:" + mode + ";"
		at := func(align string) []Op { return verticalTextOps(t, decl+align, "aa bb cc dddddddd") }
		start, justified := at("text-align:start"), at("text-align:justify")
		last := justified[len(justified)-1]

		// The first column holds "aa bb cc"; its last word moves down.
		if len(justified) < 4 || justified[2].Y <= start[len(start)-2].Y || !near(last.Y, 0) {
			t.Errorf("%s: start %+v\njustified %+v", mode, joinedOpText(start), joinedOpText(justified))
		}

		all := at("text-align:justify;text-align-last:center")
		if got := all[len(all)-1]; got.Y <= 0 {
			t.Errorf("%s: last column not centered: %v", mode, got.Y)
		}
	}
}

// Hebrew and overrides share one column, reordered, and follow text-align.
func TestVerticalBidiColumnAlign(t *testing.T) {
	t.Parallel()

	for _, decl := range []string{"direction:rtl;", "direction:rtl;unicode-bidi:bidi-override;"} {
		for _, mode := range []string{"vertical-rl", "vertical-lr"} {
			at := func(align string) Op {
				ops := verticalTextOps(t, decl+"height:400px;writing-mode:"+mode+";text-align:"+align, "שלום עולם")
				if got := joinedOpText(ops); !strings.HasPrefix(got, "עולם") {
					t.Errorf("%s%s: order %q", decl, mode, got)
				}

				return ops[0]
			}
			left, center, right := at("left"), at("center"), at("right")

			// Line-left is the top of the column, line-right the foot.
			if !near(left.Y, 0) || !near(center.Y, right.Y/two) || right.Y <= center.Y ||
				!near(left.X, right.X) {
				t.Errorf("%s%s: left %v center %v right %v", decl, mode, left.Y, center.Y, right.Y)
			}
		}
	}
}

func joinedOpText(ops []Op) string {
	var out strings.Builder
	for _, op := range ops {
		out.WriteString(op.Text)
	}

	return out.String()
}
