package layout

import "testing"

// TestCSSTableFromDivsGetsTableLayout checks that a display:table host made of
// div rows lays its cells side by side, and that a host with stray content
// keeps block layout so nothing is dropped.
func TestCSSTableFromDivsGetsTableLayout(t *testing.T) {
	t.Parallel()

	const head = `<html><body>`

	cssSheet := sheet(t, `.t{display:table}.r{display:table-row}`+
		`.c{display:table-cell}.g{display:table-row-group}`)

	for _, rows := range []string{
		`<div class="r"><div class="c">Left</div><div class="c">Right</div></div>`,
		`<div class="g"><div class="r"><div class="c">Left</div><div class="c">Right</div></div></div>`,
	} {
		res := layoutHTML(t, head+`<div class="t">`+rows+`</div></body></html>`, cssSheet)
		left, _ := findTextOp(res, "Left")
		right, _ := findTextOp(res, "Right")

		if !near(left.Y, right.Y) || right.X <= left.X {
			t.Errorf("%s: cells not side by side: left=(%.1f,%.1f) right=(%.1f,%.1f)",
				rows, left.X, left.Y, right.X, right.Y)
		}
	}

	res := layoutHTML(t, head+`<div class="t"><div class="r"><div class="c">Left</div></div>`+
		`<p>Stray</p></div></body></html>`, cssSheet)
	for _, word := range []string{"Left", "Stray"} {
		if _, ok := findTextOp(res, word); !ok {
			t.Errorf("%q not painted", word)
		}
	}
}

// Adjacent display:table-cell boxes outside a row share one anonymous table
// and row, so they sit side by side; a lone one shrinks to its content.
func TestStrayTableCellsShareRow(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0"><div><div class="c">one</div> <div class="c">two</div></div>`+
		`<div><div class="c">alone</div></div></body>`, sheet(t, `.c { display: table-cell; margin: 20pt; }`))

	var cells []*box

	for _, b := range res.boxes {
		if b.kind == boxKindCell {
			cells = append(cells, b)
		}
	}

	if len(cells) != 3 {
		t.Fatalf("cells = %d, want 3", len(cells))
	}

	if cells[0].y != cells[1].y || !withinPt(cells[0].x+cells[0].w, cells[1].x) || cells[0].x != 0 {
		t.Fatalf("first two cells at (%.1f,%.1f) and (%.1f,%.1f), want one row without margins",
			cells[0].x, cells[0].y, cells[1].x, cells[1].y)
	}

	if cells[2].x != 0 || cells[2].w > 100 {
		t.Fatalf("lone cell x=%.1f w=%.1f, want it shrunk to its content", cells[2].x, cells[2].w)
	}
}
