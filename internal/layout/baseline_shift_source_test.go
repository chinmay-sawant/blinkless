package layout

import "testing"

func textOpY(t *testing.T, res *Result, text string) float64 {
	t.Helper()

	for _, op := range opsOfKind(res, OpText) {
		if op.Text == text {
			return op.Y
		}
	}

	t.Fatalf("no text op %q", text)

	return 0
}

// baseline-shift lifts an inline box above the line baseline.
func TestBaselineShiftRaisesInlineText(t *testing.T) {
	t.Parallel()

	plain := textOpY(t, layoutHTML(t, `<html><body style="margin:0;font-size:16px">A<span>up</span>B</body></html>`), "up")
	shifted := textOpY(t, layoutHTML(t, `<html><body style="margin:0;font-size:16px">A<span style="baseline-shift:8px">up</span>B</body></html>`), "up")

	if plain-shifted < 4 {
		t.Fatalf("baseline-shift:8px moved the run %.2fpt up, want a clear rise (plain %.2f shifted %.2f)", plain-shifted, plain, shifted)
	}
}

// baseline-source:last aligns a flex item by its last line, so a two-line
// item drops its first line above the row baseline.
func TestBaselineSourceLastAlignsFlexItemOnLastLine(t *testing.T) {
	t.Parallel()

	doc := func(source string) *Result {
		return layoutHTML(t, `<html><body style="margin:0;font-size:16px"><div style="display:flex;align-items:baseline">`+
			`<span>Ag</span><span style="line-height:20px;baseline-source:`+source+`">Qq<br>Rr</span></div></body></html>`)
	}

	first, last := doc("first"), doc("last")

	if got, want := textOpY(t, first, "Ag"), textOpY(t, first, "Qq"); got != want {
		t.Errorf("baseline-source:first: Ag at %.2f, first line at %.2f, want equal", got, want)
	}

	if got, want := textOpY(t, last, "Ag"), textOpY(t, last, "Rr"); got != want {
		t.Errorf("baseline-source:last: Ag at %.2f, last line at %.2f, want equal", got, want)
	}
}
