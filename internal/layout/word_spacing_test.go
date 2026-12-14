package layout

import "testing"

// TestWordSpacingCarriedOnTextOp checks that word-spacing reaches the
// text op so a host painter can apply the extra advance after spaces.
func TestWordSpacingCarriedOnTextOp(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><span style="word-spacing:6px">one two</span></body></html>`)

	found := false

	for _, op := range res.Ops {
		if op.Kind == OpText && op.TextWordSpacing() > 0 {
			found = true
		}
	}

	if !found {
		t.Fatal("no text op carries word spacing")
	}
}
