package layout

import "testing"

// Trimming must leave the line pitch inside a block alone, with <br> between
// the lines, and only move the block's first line up.
func TestTextBoxTrimKeepsLinePitchAcrossBr(t *testing.T) {
	t.Parallel()

	baselines := func(style string) []float64 {
		res := layoutHTML(t, `<html><body><div style="font-size:16px;line-height:2;`+style+
			`">Aa<br>Bb<br>Cc</div></body></html>`)

		var ys []float64

		for _, op := range res.Ops {
			if op.Text != "" {
				ys = append(ys, op.Y)
			}
		}

		return ys
	}

	plain := baselines("")
	trimmed := baselines("text-box:trim-both cap alphabetic")

	if len(plain) != 3 || len(trimmed) != 3 {
		t.Fatalf("baselines plain %v trimmed %v, want 3 each", plain, trimmed)
	}

	for i := 1; i < 3; i++ {
		got, want := trimmed[i]-trimmed[i-1], plain[i]-plain[i-1]
		if got < want-0.01 || got > want+0.01 {
			t.Errorf("pitch %d = %g, want %g (plain %v trimmed %v)", i, got, want, plain, trimmed)
		}
	}

	if trimmed[0] >= plain[0] {
		t.Errorf("first baseline %g not trimmed from %g", trimmed[0], plain[0])
	}
}
