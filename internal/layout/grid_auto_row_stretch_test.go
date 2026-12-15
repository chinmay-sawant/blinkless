package layout

import "testing"

// Definite-height single-column grids stretch their auto rows to fill the
// content box under align-content normal/stretch. place-items center then
// centers the item in that stretched row both across and down.
func TestGridPlaceItemsCenterDefiniteHeight(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div id="g" style="display:grid;width:120px;height:42px;padding:3px;`+
		`border:1px solid #8899aa;box-sizing:border-box;place-items:center;">`+
		`<div id="item" style="width:38px;height:20px;">box</div>`+
		`</div></body></html>`)

	g := boxByID(t, res, "g")
	item := boxByID(t, res, "item")

	// Content box is 112x34. Item 38x20 centers at x 4+(112-38)/2=41 and
	// y 4+(34-20)/2=11 from the border box origin.
	wantX := g.x + pxToPt(41)
	wantY := g.y + pxToPt(11)

	if !near(item.x, wantX) {
		t.Errorf("place-items:center item.x = %.2fpx, want %.2fpx",
			(item.x-g.x)/ptPerCSSPx, (wantX-g.x)/ptPerCSSPx)
	}

	if !near(item.y, wantY) {
		t.Errorf("place-items:center item.y = %.2fpx, want %.2fpx",
			(item.y-g.y)/ptPerCSSPx, (wantY-g.y)/ptPerCSSPx)
	}
}

// place-self:center on the item uses the same stretched auto row and centers
// the item vertically in the 34px content box.
func TestGridPlaceSelfCenterDefiniteHeight(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div id="g" style="display:grid;width:120px;height:42px;padding:3px;`+
		`border:1px solid #8899aa;box-sizing:border-box;">`+
		`<div id="item" style="width:38px;height:20px;place-self:center;">box</div>`+
		`</div></body></html>`)

	g := boxByID(t, res, "g")
	item := boxByID(t, res, "item")

	wantX := g.x + pxToPt(41)
	wantY := g.y + pxToPt(11)

	if !near(item.x, wantX) {
		t.Errorf("place-self:center item.x = %.2fpx, want %.2fpx",
			(item.x-g.x)/ptPerCSSPx, (wantX-g.x)/ptPerCSSPx)
	}

	if !near(item.y, wantY) {
		t.Errorf("place-self:center item.y = %.2fpx, want %.2fpx",
			(item.y-g.y)/ptPerCSSPx, (wantY-g.y)/ptPerCSSPx)
	}
}

// align-items:center without justify-items:center still stretches the auto
// row to the definite height and centers the item vertically. This also
// covers the single-column fast path gate for definite heights.
func TestGridAlignItemsCenterDefiniteHeight(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div id="g" style="display:grid;width:120px;height:42px;padding:3px;`+
		`border:1px solid #8899aa;box-sizing:border-box;align-items:center;">`+
		`<div id="item" style="width:38px;height:20px;">box</div>`+
		`</div></body></html>`)

	g := boxByID(t, res, "g")
	item := boxByID(t, res, "item")

	wantY := g.y + pxToPt(11)
	if !near(item.y, wantY) {
		t.Errorf("align-items:center item.y = %.2fpx, want %.2fpx",
			(item.y-g.y)/ptPerCSSPx, (wantY-g.y)/ptPerCSSPx)
	}
}

// Two implicit auto rows share the free block space equally under the default
// align-content normal/stretch, pushing the second row down by its share.
func TestGridAutoRowsStretchShareFreeHeight(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div id="g" style="display:grid;width:120px;height:42px;padding:3px;`+
		`border:1px solid #8899aa;box-sizing:border-box;">`+
		`<div id="a" style="height:10px;"></div>`+
		`<div id="b" style="height:20px;"></div>`+
		`</div></body></html>`)

	g := boxByID(t, res, "g")
	b := boxByID(t, res, "b")

	// Content height 34, natural rows 10+20=30, free 4 splits 2 each:
	// row 1 becomes 12px, so item b starts at 4+12=16px.
	wantY := g.y + pxToPt(16)
	if !near(b.y, wantY) {
		t.Errorf("second stretched row item.y = %.2fpx, want %.2fpx",
			(b.y-g.y)/ptPerCSSPx, (wantY-g.y)/ptPerCSSPx)
	}
}
