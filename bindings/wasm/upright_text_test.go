package main

import "testing"

// A drawing-list consumer draws each text entry as one line turned by
// rotateDeg, so an upright vertical run must arrive as one unrotated entry per
// glyph while the Latin run of the same column stays turned.
func TestDrawingListStandsVerticalCJKUpright(t *testing.T) {
	t.Parallel()

	const source = `<style>body{margin:0}</style><div style="writing-mode:vertical-rl">汉字ab</div>`

	_, list := convertSource(t, source, 320, 240)

	var texts []drawOpJSON

	for _, position := range list.Order {
		if op := list.Ops[position]; op.Kind == kindText {
			texts = append(texts, op)
		}
	}

	if len(texts) != 3 || texts[0].Text != "汉" || texts[1].Text != "字" || texts[2].Text != "ab" {
		t.Fatalf("text entries = %+v, want 汉, 字, ab", texts)
	}

	if texts[0].RotateDeg != 0 || texts[1].RotateDeg != 0 {
		t.Errorf("CJK rotateDeg = %v, %v, want 0", texts[0].RotateDeg, texts[1].RotateDeg)
	}

	if texts[1].Y <= texts[0].Y {
		t.Errorf("CJK y = %v then %v, want the second glyph lower", texts[0].Y, texts[1].Y)
	}

	if texts[2].RotateDeg == 0 {
		t.Error("Latin run lost its quarter turn")
	}
}
