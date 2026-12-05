package layout

import "testing"

// brParagraph lays out lines separated by <br> and returns the text runs.
func brParagraph(t *testing.T, style string) []Op {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;color:#000;font-size:16px;line-height:20px;`+
		style+`">A long first line<br>short<br>mid length</p></body></html>`)

	var ops []Op

	for _, op := range opsOfKind(res, OpText) {
		if op.Text != "" {
			ops = append(ops, op)
		}
	}

	if len(ops) != 3 {
		t.Fatalf("got %d text runs, want 3 lines", len(ops))
	}

	return ops
}

// TestTextFillBreakAcrossBrLines: lines that end in <br> are fragments of one
// element like wrapped lines, so bounding-box gives them one rectangle and
// slice lays them end to end.
func TestTextFillBreakAcrossBrLines(t *testing.T) {
	t.Parallel()

	box := fillRects(t, brParagraph(t, textFillGradient+"fill-break:bounding-box"))
	if box[0] != box[1] || box[1] != box[2] {
		t.Errorf("bounding-box over br lines: %+v, want one shared rectangle", box)
	}

	slice := fillRects(t, brParagraph(t, textFillGradient+"fill-break:slice"))
	if slice[0].w != slice[1].w || slice[0].w != slice[2].w {
		t.Errorf("slice over br lines: %+v, want one strip of one width", slice)
	}

	if !(slice[1].x < slice[0].x && slice[2].x < slice[1].x) {
		t.Errorf("slice over br lines: %+v, want each later line offset further left", slice)
	}

	clone := fillRects(t, brParagraph(t, textFillGradient+"fill-break:clone"))
	if clone[0].w == clone[1].w {
		t.Errorf("clone over br lines: %+v, want each line its own width", clone)
	}
}
