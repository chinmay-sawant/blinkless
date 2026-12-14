package layout

import (
	"testing"
)

func TestMarkerSideMatchSelfVsMatchParent(t *testing.T) {
	t.Parallel()

	src := `<!doctype html><html><body style="margin:0;padding:0;font-size:12px;">
		<ul id="self" style="direction:ltr;marker-side:match-self;width:120px;padding:0 20px;margin:0;">
			<li style="direction:rtl;">Item</li>
		</ul>
		<ul id="parent" style="direction:ltr;marker-side:match-parent;width:120px;padding:0 20px;margin:0;">
			<li style="direction:rtl;">Item</li>
		</ul>
	</body></html>`

	res := layoutHTML(t, src)
	bullets := opsOfKind(res, OpBullet)
	if len(bullets) != 2 {
		t.Fatalf("expected 2 list markers, got %d", len(bullets))
	}

	// First list has match-self on an RTL <li>: marker sits on the right side.
	// Second list has match-parent on an RTL <li> inside an LTR <ul>: marker sits on the left side.
	selfX := bullets[0].X
	parentX := bullets[1].X
	if selfX <= parentX+50 {
		t.Fatalf("expected match-self RTL marker (X=%.2f) to be far to the right of match-parent LTR marker (X=%.2f)", selfX, parentX)
	}
}

func TestMinIntrinsicSizingZeroIfScrollAndExtrinsic(t *testing.T) {
	t.Parallel()

	src := `<!doctype html><html><body style="margin:0;padding:0;font-size:12px;">
		<div id="legacy" style="width:min-content;overflow:auto;padding:4px;border:1px solid #000;background:#112233;min-intrinsic-sizing:legacy;">Superlongword</div>
		<div id="scroll" style="width:min-content;overflow:auto;padding:4px;border:1px solid #000;background:#445566;min-intrinsic-sizing:zero-if-scroll;">Superlongword</div>
		<div style="display:flex;width:40px;">
			<div id="flegacy" style="width:120px;flex-shrink:1;background:#778899;min-intrinsic-sizing:legacy;">Superlongword</div>
		</div>
		<div style="display:flex;width:40px;">
			<div id="fextrinsic" style="width:120px;flex-shrink:1;background:#aabbcc;min-intrinsic-sizing:zero-if-extrinsic;">Superlongword</div>
		</div>
	</body></html>`

	res := layoutHTML(t, src)
	rectWidth := func(r, g, b float64) float64 {
		for _, op := range res.Ops {
			if op.Kind == OpFillRect && absDiff(op.R, r) < 0.02 && absDiff(op.G, g) < 0.02 && absDiff(op.B, b) < 0.02 {
				return op.W
			}
		}
		return -1
	}

	legacyW := rectWidth(0x11/255.0, 0x22/255.0, 0x33/255.0)
	scrollW := rectWidth(0x44/255.0, 0x55/255.0, 0x66/255.0)
	if legacyW <= 0 || scrollW <= 0 {
		t.Fatalf("missing background rects: legacy=%.2f scroll=%.2f", legacyW, scrollW)
	}
	if scrollW >= legacyW-20 {
		t.Fatalf("expected zero-if-scroll width (%.2f) to be much narrower than legacy width (%.2f)", scrollW, legacyW)
	}

	flexLegacyW := rectWidth(0x77/255.0, 0x88/255.0, 0x99/255.0)
	flexExtrinsicW := rectWidth(0xaa/255.0, 0xbb/255.0, 0xcc/255.0)
	if flexLegacyW <= 0 || flexExtrinsicW <= 0 {
		t.Fatalf("missing flex rects: legacy=%.2f extrinsic=%.2f", flexLegacyW, flexExtrinsicW)
	}
	if flexExtrinsicW >= flexLegacyW-10 {
		t.Fatalf("expected zero-if-extrinsic flex item (%.2f) to shrink below legacy flex item (%.2f)", flexExtrinsicW, flexLegacyW)
	}
}

func absDiff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}
