package layout

import "testing"

func TestAnchorFunctionInsetsPlaceTarget(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:200px;height:100px">`+
		`<div id="a" style="anchor-name:--a;margin-left:20px;width:60px;height:20px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:anchor(bottom);left:anchor(left);width:40px;height:20px">t</div>`+
		`<div id="r" style="position:absolute;position-anchor:--a;top:anchor(top);right:anchor(left);width:10px;height:10px">r</div>`+
		`</div></body></html>`)
	anchor := boxByID(t, res, "a")
	below := boxByID(t, res, "t")
	left := boxByID(t, res, "r")

	if !near(below.x, anchor.x) || !near(below.y, anchor.y+anchor.height) {
		t.Fatalf("top/left anchor: target at (%.2f, %.2f), want (%.2f, %.2f)", below.x, below.y, anchor.x, anchor.y+anchor.height)
	}

	if !near(left.x+left.w, anchor.x) || !near(left.y, anchor.y) {
		t.Fatalf("right:anchor(left): target right edge %.2f y %.2f, want %.2f %.2f", left.x+left.w, left.y, anchor.x, anchor.y)
	}
}

func TestAnchorFunctionFallbackFromPositionTry(t *testing.T) {
	t.Parallel()

	sheetCSS := sheet(t, `@position-try --below { top: anchor(bottom); left: anchor(left); }`)
	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:100px;height:80px">`+
		`<div id="a" style="anchor-name:--a;width:40px;height:20px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:anchor(top);left:anchor(right);position-try-fallbacks:--below;width:70px;height:20px">t</div>`+
		`</div></body></html>`, sheetCSS)
	anchor := boxByID(t, res, "a")
	target := boxByID(t, res, "t")

	if !near(target.x, anchor.x) || !near(target.y, anchor.y+anchor.height) {
		t.Fatalf("fallback: target at (%.2f, %.2f), want below the anchor (%.2f, %.2f)", target.x, target.y, anchor.x, anchor.y+anchor.height)
	}

	// A target that fits beside the anchor keeps the base placement.
	fits := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:200px;height:80px">`+
		`<div id="a" style="anchor-name:--a;width:40px;height:20px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:anchor(top);left:anchor(right);position-try-fallbacks:--below;width:70px;height:20px">t</div>`+
		`</div></body></html>`, sheetCSS)

	fa, ft := boxByID(t, fits, "a"), boxByID(t, fits, "t")
	if !near(ft.x, fa.x+fa.w) || !near(ft.y, fa.y) {
		t.Fatalf("base placement lost: target (%.2f, %.2f)", ft.x, ft.y)
	}
}

// Two anchors share a name: a target uses the closest one before it, not the
// last one in the document.
func TestAnchorSharedNamePrefersPrecedingAnchor(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div style="position:relative;width:200px;height:40px"><div id="a1" style="anchor-name:--s;width:40px;height:20px">x</div>`+
		`<div id="t1" style="position:absolute;position-anchor:--s;position-area:bottom;width:30px;height:10px">t</div></div>`+
		`<div style="position:relative;width:200px;height:40px"><div id="a2" style="anchor-name:--s;width:40px;height:20px">y</div></div>`+
		`</body></html>`)
	anchor := boxByID(t, res, "a1")
	target := boxByID(t, res, "t1")

	if !near(target.y, anchor.y+anchor.height) {
		t.Fatalf("target y=%.2f, want just below the first anchor (%.2f)", target.y, anchor.y+anchor.height)
	}
}

func TestAnchorSizeAndCalcInsets(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:240px;height:140px">`+
		`<div id="a" style="anchor-name:--a;margin-left:20px;margin-top:20px;width:60px;height:24px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:calc(anchor(bottom) + 8px);left:calc(anchor(left) + anchor-size(width) / 2);width:anchor-size(width);height:calc(anchor-size(height) + 12px);box-sizing:border-box;background:#1f4b99;">t</div>`+
		`<div id="b" style="position:absolute;position-anchor:--a;bottom:calc(anchor(top) + 4px);left:anchor(left);width:20px;height:10px;">b</div>`+
		`</div></body></html>`)
	anchor := boxByID(t, res, "a")
	target := boxByID(t, res, "t")
	above := boxByID(t, res, "b")

	wantX := anchor.x + anchor.w/2
	wantY := anchor.y + anchor.height + pxToPt(8)
	wantW := anchor.w
	wantH := anchor.height + pxToPt(12)

	if !near(target.x, wantX) || !near(target.y, wantY) {
		t.Fatalf("calc(anchor()+anchor-size()): pos=(%.2f, %.2f), want (%.2f, %.2f)", target.x, target.y, wantX, wantY)
	}
	if !near(target.w, wantW) || !near(target.height, wantH) {
		t.Fatalf("anchor-size() dims: size=(%.2f, %.2f), want (%.2f, %.2f)", target.w, target.height, wantW, wantH)
	}

	wantAboveY := anchor.y - pxToPt(4) - above.height
	if !near(above.y, wantAboveY) {
		t.Fatalf("bottom:calc(anchor(top)+4px): y=%.2f, want %.2f", above.y, wantAboveY)
	}
}

func TestAnchorInsetFlipTactics(t *testing.T) {
	t.Parallel()

	// flip-block: target placed below anchor overflows bottom of 50px box, flips above.
	resBlock := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:120px;height:60px;padding-top:32px;box-sizing:border-box;">`+
		`<div id="a" style="anchor-name:--a;width:40px;height:20px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:anchor(bottom);left:anchor(left);position-try-fallbacks:flip-block;width:40px;height:20px">t</div>`+
		`</div></body></html>`)
	ab, tb := boxByID(t, resBlock, "a"), boxByID(t, resBlock, "t")
	if !near(tb.y+tb.height, ab.y) {
		t.Fatalf("flip-block: target bottom %.2f, want anchor top %.2f", tb.y+tb.height, ab.y)
	}

	// flip-inline: target placed to right of anchor overflows right of 80px box, flips to left.
	resInline := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:80px;height:60px;padding-left:36px;box-sizing:border-box;">`+
		`<div id="a" style="anchor-name:--a;width:30px;height:20px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:anchor(top);left:anchor(right);position-try-fallbacks:flip-inline;width:30px;height:20px">t</div>`+
		`</div></body></html>`)
	ai, ti := boxByID(t, resInline, "a"), boxByID(t, resInline, "t")
	if !near(ti.x+ti.w, ai.x) {
		t.Fatalf("flip-inline: target right %.2f, want anchor left %.2f", ti.x+ti.w, ai.x)
	}

	// flip-start: left:anchor(right) + top:anchor(top) swaps to top:anchor(bottom) + left:anchor(left).
	resStart := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:80px;height:80px;">`+
		`<div id="a" style="anchor-name:--a;width:50px;height:20px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:anchor(top);left:anchor(right);position-try-fallbacks:flip-start;width:50px;height:20px">t</div>`+
		`</div></body></html>`)
	as, ts := boxByID(t, resStart, "a"), boxByID(t, resStart, "t")
	if !near(ts.x, as.x) || !near(ts.y, as.y+as.height) {
		t.Fatalf("flip-start: target (%.2f, %.2f), want below anchor (%.2f, %.2f)", ts.x, ts.y, as.x, as.y+as.height)
	}
}

func TestAnchorInsetPositionTryOrder(t *testing.T) {
	t.Parallel()

	// Both candidates fit, but --wide leaves more width (full box from anchor left)
	// than the base placement (narrow strip to right of anchor). With
	// position-try-order: most-width, --wide wins.
	sheetCSS := sheet(t, `@position-try --wide { top: anchor(bottom); left: anchor(left); }`)
	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0"><div style="position:relative;width:160px;height:100px;">`+
		`<div id="a" style="anchor-name:--a;width:100px;height:20px">x</div>`+
		`<div id="t" style="position:absolute;position-anchor:--a;top:anchor(top);left:anchor(right);position-try-fallbacks:--wide;position-try-order:most-width;width:40px;height:20px">t</div>`+
		`</div></body></html>`, sheetCSS)
	a, tgt := boxByID(t, res, "a"), boxByID(t, res, "t")
	if !near(tgt.x, a.x) || !near(tgt.y, a.y+a.height) {
		t.Fatalf("most-width: target (%.2f, %.2f), want --wide below anchor (%.2f, %.2f)", tgt.x, tgt.y, a.x, a.y+a.height)
	}
}
