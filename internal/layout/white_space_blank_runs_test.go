package layout

import (
	"strings"
	"testing"
)

// TestPreKeepsBlankRunsBetweenInlineBoxes: under pre and pre-wrap a run that
// is only spaces is content. Dropping it pulls the rest of the line left.
func TestPreKeepsBlankRunsBetweenInlineBoxes(t *testing.T) {
	t.Parallel()

	// Liberation Mono advances 1229 units of 2048, at 16px in points.
	const advance = 12 * 1229.0 / 2048

	for _, mode := range []string{"pre", "pre-wrap"} {
		page := func(line string) *Result {
			return layoutHTML(t, `<html><body style="margin:0"><div style="font-family:monospace;white-space:`+
				mode+`">`+line+`</div></body></html>`)
		}

		// xAt is the painted x of the X, wherever its run begins.
		xAt := func(line string) float64 {
			res := page(line)
			for _, op := range res.Ops {
				if at := strings.IndexRune(op.Text, 'X'); op.Kind == OpText && at >= 0 {
					return op.X + float64(at)*advance
				}
			}

			t.Fatalf("%s %q: no X painted", mode, line)

			return 0
		}

		for _, tc := range []struct {
			line    string
			columns float64
		}{
			// A blank run before a bracket or closing punctuation, and one
			// after a space, are the ones collapsing text would drop.
			{`<span>a</span><span> </span><span>[X</span>`, 3},
			{`<span>a</span> <span style="text-decoration:underline">)X</span>`, 3},
			{`<span>a </span><span> </span><span>X</span>`, 3},
			{"<span>a</span><span>\t</span><span>[X</span>", 0},
		} {
			columns := tc.columns
			if columns == 0 {
				// A tab's width depends on where its run starts, so ask only
				// that it takes room.
				if got := xAt(tc.line); got < xAt("X")+2.5*advance {
					t.Errorf("%s %q: the tab was dropped, X at %.2f", mode, tc.line, got)
				}

				continue
			}

			if got, want := xAt(tc.line), xAt("X")+columns*advance; !near(got, want) {
				t.Errorf("%s %q: X at %.2f, want column %v at %.2f", mode, tc.line, got, tc.columns, want)
			}
		}
	}
}
