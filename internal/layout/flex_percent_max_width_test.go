package layout

import "testing"

// TestFlexPercentMaxWidthResolvesOnce: a row item narrower than its
// percentage max-width keeps its content width. The percentage must not be
// taken a second time from that width.
func TestFlexPercentMaxWidthResolvesOnce(t *testing.T) {
	t.Parallel()

	width := func(css string) float64 {
		res := layoutHTML(t, `<html><body style="margin:0"><div style="display:flex;width:400px;height:22px">`+
			`<div id="b" style="min-width:0;overflow:hidden;white-space:nowrap;`+css+`">zsh</div>`+
			`</div></body></html>`)

		return boxByID(t, res, "b").w
	}

	if got, want := width("max-width:70%"), width(""); !near(got, want) {
		t.Errorf("width %.2f, want the content width %.2f", got, want)
	}
}
