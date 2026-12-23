package layout

import "testing"

func TestPlaceholderRules(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><input placeholder="Name"><input class="w" placeholder="Alias">`+
		`<textarea placeholder="Note"></textarea><input value="typed" placeholder="x"></body></html>`,
		sheet(t, `input::placeholder, textarea::placeholder { color: #ff0000; font-size: 20px }
.w::-webkit-input-placeholder { color: #0000ff }`))

	for _, name := range []string{"Name", "Note"} {
		op := textOpWith(res, name)
		if op == nil || !near(op.R, 1) || !near(op.G, 0) || !near(op.Size, pxToPt(20)) {
			t.Fatalf("%q: %+v", name, op)
		}
	}

	if op := textOpWith(res, "Alias"); op == nil || !near(op.B, 1) || !near(op.R, 0) {
		t.Fatalf("alias: %+v", op)
	}

	if op := textOpWith(res, "typed"); op == nil || !near(op.R, 0) || !near(op.Size, formControlFontSizePt) {
		t.Fatalf("value took the placeholder style: %+v", op)
	}
}

func TestListBoxScrollbarThumbOnlyOnOverflow(t *testing.T) {
	t.Parallel()

	thumbs := func(options string) int {
		res := layoutHTML(t, `<html><body><select size="4">`+options+`</select></body></html>`, sheet(t, ``))
		count := 0

		for _, op := range res.Ops {
			if op.Kind == OpFillRect && op.Radius > 0 && near(op.W, pxToPt(scrollThumbPx)) {
				count++
			}
		}

		return count
	}

	few := `<option>a</option><option>b</option>`
	if got := thumbs(few); got != 0 {
		t.Fatalf("thumbs without overflow: %d", got)
	}

	if got := thumbs(few + few + few + few); got != 1 {
		t.Fatalf("thumbs with overflow: %d", got)
	}
}

func TestEmptySelectLinesUpWithAFullOne(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><p>a <select></select> <select><option>x</option></select></p></body></html>`,
		sheet(t, ``))

	var tops []float64

	for _, op := range res.Ops {
		if op.Kind == OpFillRect {
			tops = append(tops, op.Y)
		}
	}

	if len(tops) != 2 || !near(tops[0], tops[1]) {
		t.Fatalf("select tops %v", tops)
	}
}
