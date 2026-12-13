package layout

import "testing"

// With list-style-position:inside the marker takes room on the first line, so
// the item text starts past the marker instead of printing over it. An outside
// marker leaves the text where it was.
func TestListStyleInsideMarkerPushesFirstLineText(t *testing.T) {
	t.Parallel()

	doc := func(pos string) *Result {
		return layoutHTML(t, `<html><body style="margin:0"><ul style="margin:0;padding-left:30pt;width:200pt;font-size:12pt;`+
			`list-style-position:`+pos+`"><li>Item text<br>Second line</li></ul></body></html>`)
	}

	textXs := func(res *Result) []float64 {
		var xs []float64

		for _, paintOp := range res.Ops {
			if paintOp.Kind == OpText && paintOp.Text != "" {
				xs = append(xs, paintOp.X)
			}
		}

		return xs
	}

	inside, outside := doc("inside"), doc("outside")

	bullets := opsOfKind(inside, OpBullet)
	if len(bullets) != 1 {
		t.Fatalf("inside bullets = %d, want 1", len(bullets))
	}

	insideX, outsideX := textXs(inside), textXs(outside)

	single := layoutHTML(t, `<html><body style="margin:0"><ul style="margin:0;padding-left:30pt;font-size:12pt;`+
		`list-style-position:inside"><li>Item text</li></ul></body></html>`)
	if sx, sb := textXs(single), opsOfKind(single, OpBullet); len(sx) != 1 || len(sb) != 1 || sx[0] <= sb[0].X {
		t.Errorf("single-run item text xs=%v starts on the marker %v", sx, sb)
	}

	if len(insideX) < 2 || len(outsideX) < 2 {
		t.Fatalf("want two text runs, got inside=%v outside=%v", insideX, outsideX)
	}

	markerW := bullets[0].Size * 0.3 // narrower than any bullet glyph at this size
	if insideX[0] < bullets[0].X+markerW {
		t.Errorf("first line text x=%.2f starts on the marker at x=%.2f", insideX[0], bullets[0].X)
	}

	if len(insideX) > 1 && insideX[1] != outsideX[1] {
		t.Errorf("second line x=%.2f moved; outside = %.2f", insideX[1], outsideX[1])
	}

	if outsideX[0] != outsideX[1] {
		t.Errorf("outside marker indented the first line: %v", outsideX)
	}
}

// A gradient list-style-image paints as a small image marker in place of the
// type glyph.
func TestListStyleImageGradientPaintsImageMarker(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><ul style="margin:0;font-size:12pt;`+
		`list-style-image:linear-gradient(#1f4b99,#f2b705)"><li>one</li></ul></body></html>`)

	if imgs := opsOfKind(res, OpImage); len(imgs) != 1 || imgs[0].W <= 0 {
		t.Fatalf("image markers = %v, want one sized gradient image", imgs)
	}

	if bullets := opsOfKind(res, OpBullet); len(bullets) != 0 {
		t.Errorf("type bullet painted beside the gradient marker: %d", len(bullets))
	}
}
