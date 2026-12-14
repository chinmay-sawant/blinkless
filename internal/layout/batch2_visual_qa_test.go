package layout

import (
	"math"
	"testing"
)

func TestBatch2BorderRightRadiusMixedFlush(t *testing.T) {
	t.Parallel()

	html := `<html><body style="margin:0"><div id="b" style="width:100px;height:38px;border:2px solid #1f4b99;border-right:6px solid #e4572e;border-right-radius:14px;box-sizing:border-box;">Right edge</div></body></html>`
	res := layoutHTML(t, html)
	b := boxByID(t, res, "b")
	if b == nil {
		t.Fatal("missing #b")
	}

	var pathOps []Op
	for _, op := range res.Ops {
		if op.Kind == OpPath {
			pathOps = append(pathOps, op)
		}
		if op.Kind == OpStrokeRect && op.StrokeMask == StrokeMaskRight {
			t.Errorf("unexpected unclipped StrokeMaskRight op for mixed rounded border: %+v", op)
		}
	}
	if len(pathOps) != 4 {
		t.Fatalf("got %d OpPath border ops, want 4 (one per solid side)", len(pathOps))
	}

	const eps = 0.05
	for i, op := range pathOps {
		if op.X < b.x-eps || op.Y < b.y-eps || op.X+op.W > b.x+b.w+eps || op.Y+op.H > b.y+b.height+eps {
			t.Errorf("side %d path bounds (%.2f,%.2f %.2fx%.2f) exceed border box (%.2f,%.2f %.2fx%.2f)",
				i, op.X, op.Y, op.W, op.H, b.x, b.y, b.w, b.height)
		}
	}
}

func TestBatch2ObjectFitContainInlineCentered(t *testing.T) {
	t.Parallel()

	src := tinyPNG(100, 50)
	res := layoutHTMLWithImages(t, `<html style="margin:0"><body style="margin:0">`+
		`<div id="frame" style="width:60px;height:40px;overflow:hidden;"><img src="x.png" style="width:60px;height:40px;object-fit:contain;"></div>`+
		`</body></html>`, src, "")
	frame := boxByID(t, res, "frame")
	if frame == nil {
		t.Fatal("missing #frame")
	}

	var imgOp *Op
	for i := range res.Ops {
		if res.Ops[i].Kind == OpImage {
			imgOp = &res.Ops[i]
			break
		}
	}
	if imgOp == nil {
		t.Fatal("missing OpImage")
	}

	wantW := pxToPt(60)
	wantH := pxToPt(30)
	wantY := frame.y + pxToPt(5)
	t.Logf("frame=(%.2f,%.2f %.2fx%.2f) img=(%.2f,%.2f %.2fx%.2f) wantY=%.2f",
		frame.x, frame.y, frame.w, frame.height, imgOp.X, imgOp.Y, imgOp.W, imgOp.H, wantY)
	if math.Abs(imgOp.W-wantW) > 0.5 || math.Abs(imgOp.H-wantH) > 0.5 {
		t.Errorf("contain size = %.2fx%.2f, want %.2fx%.2f", imgOp.W, imgOp.H, wantW, wantH)
	}
	if math.Abs(imgOp.Y-wantY) > 0.5 {
		t.Errorf("contain Y = %.2f (inset %.2fpx), want %.2f (inset 5px)",
			imgOp.Y, (imgOp.Y-frame.y)/ptPerCSSPx, wantY)
	}
	if math.Abs(imgOp.X-frame.x) > 0.5 {
		t.Errorf("contain X = %.2f, want %.2f", imgOp.X, frame.x)
	}
}

func TestBatch2OverflowBlockHiddenClips(t *testing.T) {
	t.Parallel()

	html := `<html><head><style>*{box-sizing:border-box;} body{font-size:9.5pt;line-height:1.35;margin:0;} .pair{display:flex;gap:6px;width:225px;} .pair>div{flex:1;} .m88tall{background:#e4572e;color:#fff;border-radius:3px;padding:5px 7px;font-size:8.5pt;line-height:1.3;}</style></head><body>` +
		`<div class="pair" style="padding-bottom:22px;">` +
		`<div><div id="hid" class="m88tall" style="height:36px;overflow-block:hidden;background:#dbeafe;color:#12263f;border:1px solid #1f4b99;line-height:1.25;">Block overflow hidden clips lines below this edge.</div></div>` +
		`<div><div id="vis" class="m88tall" style="height:36px;overflow-block:visible;background:#dbeafe;color:#12263f;border:1px solid #1f4b99;line-height:1.25;">Block overflow hidden clips lines below this edge.</div></div>` +
		`</div></body></html>`
	res := layoutHTML(t, html)
	hid := boxByID(t, res, "hid")
	vis := boxByID(t, res, "vis")
	if hid == nil || vis == nil {
		t.Fatal("missing #hid or #vis")
	}

	var hidLines, visLines int
	for _, op := range res.Ops[hid.opStart : hid.opEnd+1] {
		if op.Kind == OpText {
			hidLines++
			cx, cy, cw, ch, hasClip := op.OverflowClip()
			t.Logf("hid text %q y=%.2f h=%.2f desc=%.2f clip=%v (%.2f,%.2f %.2fx%.2f) box=(%.2f..%.2f)",
				op.Text, op.Y, op.H, op.InkDescent, hasClip, cx, cy, cw, ch, hid.y, hid.y+hid.height)
			if op.Y > hid.y+hid.height+0.5 && !hasClip {
				t.Errorf("hid text %q at y=%.2f spills below box bottom %.2f without clip", op.Text, op.Y, hid.y+hid.height)
			}
		}
	}
	for _, op := range res.Ops[vis.opStart : vis.opEnd+1] {
		if op.Kind == OpText {
			visLines++
			t.Logf("vis text %q y=%.2f", op.Text, op.Y)
		}
	}
	t.Logf("hidLines=%d visLines=%d", hidLines, visLines)
}

func TestBatch2PlaceContentCenterGridHorizontalAndVertical(t *testing.T) {
	t.Parallel()

	html := `<html><body style="margin:0">` +
		`<div id="g" style="display:grid;width:120px;height:42px;padding:3px;border:1px solid #8899aa;box-sizing:border-box;grid-template-columns:50px;place-content:center;">` +
		`<div id="item" style="width:38px;height:20px;">box</div>` +
		`</div></body></html>`
	res := layoutHTML(t, html)
	g := boxByID(t, res, "g")
	item := boxByID(t, res, "item")
	if g == nil || item == nil {
		t.Fatal("missing #g or #item")
	}

	// Content width is 120 - 2 - 6 = 112px (84pt). Track is 50px (37.5pt).
	// Centered track starts at contentX + (112-50)/2 = 4 + 31 = 35px (26.25pt).
	wantX := g.x + pxToPt(4+31)
	if math.Abs(item.x-wantX) > 0.5 {
		t.Errorf("place-content:center item.x = %.2fpt (%.2fpx), want %.2fpt (%.2fpx)",
			item.x, item.x/ptPerCSSPx, wantX, wantX/ptPerCSSPx)
	}
	// Content height is 42 - 2 - 6 = 34px. Item is 20px -> centered top is 4 + 7 = 11px.
	wantY := g.y + pxToPt(4+7)
	if math.Abs(item.y-wantY) > 0.5 {
		t.Errorf("place-content:center item.y = %.2fpt (%.2fpx), want %.2fpt (%.2fpx)",
			item.y, item.y/ptPerCSSPx, wantY, wantY/ptPerCSSPx)
	}
}

func TestBatch2TextGroupAlignCenterShiftsAsGroup(t *testing.T) {
	t.Parallel()

	html := `<html><body style="margin:0">` +
		`<div id="g" style="width:200px;font-size:9pt;line-height:13px;text-group-align:center;">Short<br>A longer middle line<br>Mid</div>` +
		`</body></html>`
	res := layoutHTML(t, html)
	g := boxByID(t, res, "g")
	if g == nil {
		t.Fatal("missing #g")
	}

	var xs []float64
	for _, op := range res.Ops[g.opStart : g.opEnd+1] {
		if op.Kind == OpText && op.Text != "" {
			xs = append(xs, op.X)
		}
	}
	if len(xs) != 3 {
		t.Fatalf("got %d text ops, want 3", len(xs))
	}
	if xs[0] <= g.x+2 {
		t.Errorf("group did not shift right: x0=%.2f g.x=%.2f", xs[0], g.x)
	}
	if math.Abs(xs[0]-xs[1]) > 0.5 || math.Abs(xs[1]-xs[2]) > 0.5 {
		t.Errorf("lines should share one left edge as a centered group, got xs=%v", xs)
	}
}

func TestBatch2TextOrientationUprightAdvanceNoOverlap(t *testing.T) {
	t.Parallel()

	html := `<html><body style="margin:0">` +
		`<div id="u" style="width:34px;height:44px;font-size:8pt;"><span style="writing-mode:vertical-rl;text-orientation:upright;">UP</span></div>` +
		`</body></html>`
	res := layoutHTML(t, html)
	u := boxByID(t, res, "u")
	if u == nil {
		t.Fatal("missing #u")
	}

	var ys []float64
	for _, op := range res.Ops[u.opStart : u.opEnd+1] {
		if op.Kind == OpText && (op.Text == "U" || op.Text == "P") {
			ys = append(ys, op.Y)
		}
	}
	if len(ys) != 2 {
		t.Fatalf("got %d upright glyph ops, want 2", len(ys))
	}
	dy := ys[1] - ys[0]
	if dy < 8.0 {
		t.Errorf("upright vertical advance dy=%.2fpt < 8.0pt (font-size), glyphs collide", dy)
	}
}

func TestBatch2MulticolWidowsSplitDistinct(t *testing.T) {
	t.Parallel()

	mk := func(widows string) *Result {
		return layoutHTML(t, `<html><body style="margin:0">`+
			`<div id="mc" style="width:120px;column-count:2;column-gap:8px;column-fill:auto;height:48px;border:1px solid #b8c0cc;padding:4px;box-sizing:border-box;font-size:7pt;white-space:nowrap;widows:`+widows+`;">`+
			`<div id="i1" style="height:12px;line-height:12px;">1. Alpha</div>`+
			`<div id="i2" style="height:12px;line-height:12px;">2. Beta</div>`+
			`<div id="i3" style="height:12px;line-height:12px;">3. Gamma</div>`+
			`<div id="i4" style="height:12px;line-height:12px;">4. Delta</div>`+
			`<div id="i5" style="height:12px;line-height:12px;">5. Epsilon</div>`+
			`</div></body></html>`)
	}

	r1 := mk("1")
	r3 := mk("3")
	i1w1, i3w1 := boxByID(t, r1, "i1"), boxByID(t, r1, "i3")
	i1w3, i3w3 := boxByID(t, r3, "i1"), boxByID(t, r3, "i3")
	if math.Abs(i3w1.x-i1w1.x) > 1.0 {
		t.Errorf("widows:1 should keep item 3 in column 1: i1.x=%.2f i3.x=%.2f", i1w1.x, i3w1.x)
	}
	if i3w3.x <= i1w3.x+10.0 {
		t.Errorf("widows:3 should push item 3 into column 2: i1.x=%.2f i3.x=%.2f", i1w3.x, i3w3.x)
	}
}

func TestBatch2ZoomScalesFontSize(t *testing.T) {
	t.Parallel()

	html := `<html><body style="margin:0;font-size:11pt;">` +
		`<div id="pct"><span style="zoom:150%;">ZoomedPct</span></div>` +
		`<div id="fac"><span style="zoom:1.5;">ZoomedFac</span></div>` +
		`<div id="nor">Normal</div>` +
		`</body></html>`
	res := layoutHTML(t, html)

	findSize := func(want string) float64 {
		for _, op := range res.Ops {
			if op.Kind == OpText && op.Text == want {
				return op.Size
			}
		}
		t.Fatalf("missing text op %q", want)
		return 0
	}

	szPct := findSize("ZoomedPct")
	szFac := findSize("ZoomedFac")
	szNor := findSize("Normal")
	if math.Abs(szPct-szNor*1.5) > 0.2 {
		t.Errorf("zoom:150%% font size = %.2fpt, want %.2fpt (1.5x of %.2fpt)", szPct, szNor*1.5, szNor)
	}
	if math.Abs(szFac-szNor*1.5) > 0.2 {
		t.Errorf("zoom:1.5 font size = %.2fpt, want %.2fpt (1.5x of %.2fpt)", szFac, szNor*1.5, szNor)
	}
}
