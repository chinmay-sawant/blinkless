package layout

import "testing"

// TestTextBoxEdgeUsesFaceMetrics: the cap edge and the ex edge of a trimmed
// line come from the face (OS/2 cap height and x-height), not from fixed
// ratios. The trimmed box with an ex over-edge is shorter than the cap one,
// and the two heights are not in the old fixed 0.7 ratio.
func TestTextBoxEdgeUsesFaceMetrics(t *testing.T) {
	t.Parallel()

	height := func(edge string) float64 {
		doc := layoutHTML(t, `<html><body style="margin:0"><p id="p" style="margin:0;font-size:40px;`+
			`line-height:2;text-box-trim:trim-both;text-box-edge:`+edge+`">Hxg</p></body></html>`)

		return boxByID(t, doc, "p").height
	}

	capH, exH := height("cap alphabetic"), height("ex alphabetic")
	if exH >= capH-0.5 {
		t.Fatalf("ex edge height %.3f should be shorter than cap edge height %.3f", exH, capH)
	}

	if ratio := exH / capH; ratio > 0.69 && ratio < 0.71 {
		t.Errorf("ex/cap = %.3f, looks like the fixed 0.7 ratio instead of the face x-height", ratio)
	}
}
