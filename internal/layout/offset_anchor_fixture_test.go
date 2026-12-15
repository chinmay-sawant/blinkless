package layout

import (
	"bytes"
	"image/png"
	"math"
	"testing"
)

// TestOffsetAnchorStageReferencePathMidpoint pins the prop-034 row 425 stage
// geometry: the dashed reference SVG is a 1:1 pixel map of the stage padding
// box, so its visible 50% point equals the CSS offset-path midpoint. A
// top-left anchor box has its top-left corner at that point and a bottom-right
// anchor box has its bottom-right corner there.
func TestOffsetAnchorStageReferencePathMidpoint(t *testing.T) {
	t.Parallel()

	stage := func(id, anchor string) string {
		return `<div style="flex:1"><div id="` + id + `" style="box-sizing:border-box;width:100px;height:46px;position:relative;border:1px solid #b8c0cc;overflow:hidden;background:#e8eef8;">` +
			`<svg width="98" height="44" viewBox="0 0 98 44" style="position:absolute;left:0;top:0;">` +
			`<path d="M9 22 H89" stroke="#1f4b99" stroke-width="2" stroke-dasharray="5 3" stroke-dashoffset="2.5" fill="none"/></svg>` +
			`<div id="` + id + `-dot" style="position:absolute;left:0;top:13px;width:32px;height:18px;background:#e4572e;color:#fff;font-size:7.5pt;text-align:center;line-height:18px;border-radius:3px;` +
			`offset:path('M 9 22 L 89 22');offset-distance:50%;offset-anchor:` + anchor + `;offset-rotate:0deg;">Go</div>` +
			`</div></div>`
	}

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div style="display:flex;gap:6px;width:225px;">`+
		stage("top-left", "top left")+stage("bottom-right", "bottom right")+
		`</div></body></html>`)

	cases := []struct {
		stageID string
		corner  func(x, y, w, h float64) (float64, float64)
	}{
		{"top-left", func(x, y, _, _ float64) (float64, float64) { return x, y }},
		{"bottom-right", func(x, y, w, h float64) (float64, float64) { return x + w, y + h }},
	}

	for _, tc := range cases {
		stageBox := boxByID(t, res, tc.stageID)
		dotBox := boxByID(t, res, tc.stageID+"-dot")

		// Stage padding origin is one 1px border inside the border box.
		// The SVG path runs M9 22 H89 in a 98x44 viewBox (1 user unit = 1px),
		// so its 50% point sits at x=49px, y=22px from that origin.
		wantX := stageBox.x + pxToPt(1) + pxToPt(49)
		wantY := stageBox.y + pxToPt(1) + pxToPt(22)

		svgOp, ok := firstStageImageOp(res, stageBox)
		if !ok {
			t.Fatalf("%s stage has no SVG raster op", tc.stageID)
		}
		if !near(svgOp.X, stageBox.x+pxToPt(1)) || !near(svgOp.Y, stageBox.y+pxToPt(1)) ||
			!near(svgOp.W, pxToPt(98)) || !near(svgOp.H, pxToPt(44)) {
			t.Errorf("%s SVG rect = (%.2f,%.2f %.2fx%.2f), want (%.2f,%.2f 98x44px)",
				tc.stageID, svgOp.X, svgOp.Y, svgOp.W, svgOp.H,
				stageBox.x+pxToPt(1), stageBox.y+pxToPt(1))
		}

		visMidX, visMidY := visiblePathMidpoint(t, svgOp)
		// Raster edge antialiasing moves the pixel bbox by up to half a raster
		// pixel (0.125pt at 4x).
		const rasterTolerance = 0.5
		if math.Abs(visMidX-wantX) > rasterTolerance || math.Abs(visMidY-wantY) > rasterTolerance {
			t.Errorf("%s dashed path visible midpoint = (%.2f,%.2f), want (%.2f,%.2f)",
				tc.stageID, visMidX, visMidY, wantX, wantY)
		}

		fillOp, ok := firstBoxFillOp(res, dotBox)
		if !ok {
			t.Fatalf("%s dot box has no fill op", tc.stageID)
		}

		x, y := fillOp.X, fillOp.Y
		if fillOp.XformSet {
			x, y = fillOp.Transform().Apply(fillOp.X, fillOp.Y)
		}
		ax, ay := tc.corner(x, y, fillOp.W, fillOp.H)
		if !near(ax, wantX) || !near(ay, wantY) {
			t.Errorf("%s anchor corner = (%.2f,%.2f), want path midpoint (%.2f,%.2f)",
				tc.stageID, ax, ay, wantX, wantY)
		}
	}
}

func firstStageImageOp(res *Result, stageBox *box) (Op, bool) {
	end := stageBox.opEnd
	if end >= len(res.Ops) {
		end = len(res.Ops) - 1
	}

	for i := stageBox.opStart; i <= end; i++ {
		if i >= 0 && res.Ops[i].Kind == OpImage {
			return res.Ops[i], true
		}
	}

	return Op{}, false
}

func firstBoxFillOp(res *Result, boxNode *box) (Op, bool) {
	end := boxNode.opEnd
	if end >= len(res.Ops) {
		end = len(res.Ops) - 1
	}

	for i := boxNode.opStart; i <= end && i >= 0; i++ {
		if res.Ops[i].Kind == OpFillRect {
			return res.Ops[i], true
		}
	}

	return Op{}, false
}

// visiblePathMidpoint maps the non-transparent pixels of an SVG raster op
// back into canvas points and returns the midpoint of their bounding box.
func visiblePathMidpoint(t *testing.T, op Op) (float64, float64) {
	t.Helper()

	data, _, _ := op.ImageBytes()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode SVG raster: %v", err)
	}

	bd := img.Bounds()
	minX, minY, maxX, maxY := bd.Max.X, bd.Max.Y, -1, -1

	for y := bd.Min.Y; y < bd.Max.Y; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}

			minX = min(minX, x)
			minY = min(minY, y)
			maxX = max(maxX, x)
			maxY = max(maxY, y)
		}
	}

	if maxX < 0 || maxY < 0 || op.ImgW <= 0 || op.ImgH <= 0 {
		t.Fatal("SVG raster has no visible pixels")
	}

	mapX := func(px float64) float64 { return op.X + px*op.W/float64(op.ImgW) }
	mapY := func(py float64) float64 { return op.Y + py*op.H/float64(op.ImgH) }

	midX := (mapX(float64(minX)) + mapX(float64(maxX))) / 2
	midY := (mapY(float64(minY)) + mapY(float64(maxY))) / 2

	if math.IsNaN(midX) || math.IsNaN(midY) {
		t.Fatal("SVG visible midpoint is NaN")
	}

	return midX, midY
}
