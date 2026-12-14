package layout

import "testing"

func TestInlineBlockPositionRelativePreservesOffset(t *testing.T) {
	t.Parallel()

	doc := func(extra string) *Result {
		return layoutHTML(t, `<html><body style="margin:0;font-size:12pt">`+
			`before<span id="ib" style="display:inline-block;width:24px;height:14px;background:#1f4b99;`+extra+`">X</span>after`+
			`</body></html>`)
	}

	stat := doc("")
	rel := doc("position:relative;left:14px;top:6px;")

	statIB := boxByID(t, stat, "ib")
	relIB := boxByID(t, rel, "ib")

	wantDX := pxToPt(14)
	wantDY := pxToPt(6)

	if !near(relIB.x-statIB.x, wantDX) {
		t.Errorf("inline-block relative x shift = %.4fpt, want %.4fpt", relIB.x-statIB.x, wantDX)
	}

	if !near(relIB.y-statIB.y, wantDY) {
		t.Errorf("inline-block relative y shift = %.4fpt, want %.4fpt", relIB.y-statIB.y, wantDY)
	}

	_, statText, ok := textOpIndex(stat, "X")
	if !ok {
		t.Fatal("static inline-block text X missing")
	}

	_, relText, ok := textOpIndex(rel, "X")
	if !ok {
		t.Fatal("relative inline-block text X missing")
	}

	if !near(relText.X-statText.X, wantDX) || !near(relText.Y-statText.Y, wantDY) {
		t.Errorf("inline-block text op shift = (%.4f, %.4f), want (%.4f, %.4f)",
			relText.X-statText.X, relText.Y-statText.Y, wantDX, wantDY)
	}

	_, statAfter, ok := textOpIndex(stat, "after")
	if !ok {
		t.Fatal("static trailing text missing")
	}

	_, relAfter, ok := textOpIndex(rel, "after")
	if !ok {
		t.Fatal("relative trailing text missing")
	}

	if !near(relAfter.X, statAfter.X) {
		t.Errorf("relative inline-block shifted following flow text X from %.4f to %.4f", statAfter.X, relAfter.X)
	}
}
