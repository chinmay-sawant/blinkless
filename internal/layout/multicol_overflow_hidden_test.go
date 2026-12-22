package layout

import "testing"

// TestMulticolOverflowHiddenKeepsColumns checks that the anonymous box around a
// multicol's direct text does not take over the container's overflow, which
// clipped every column after the first away.
func TestMulticolOverflowHiddenKeepsColumns(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><div id="m">alpha bravo charlie delta echo foxtrot golf hotel india juliett kilo lima</div></body></html>`,
		sheet(t, `body{margin:0} #m{column-count:2;column-gap:14px;width:200px;height:88px;font-size:8pt;overflow:hidden}`))

	text := ""
	rightColumn := false

	for _, op := range res.Ops {
		if op.Kind == OpText {
			text += op.Text + " "
			rightColumn = rightColumn || op.X > 75
		}
	}

	if !rightColumn {
		t.Errorf("no text in the second column, painted %q", text)
	}
}
