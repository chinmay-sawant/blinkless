package layout

import "testing"

func TestFloatWrapWithDeferAndReference(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		html string
	}{
		{
			name: "plain-float",
			html: `<div style="width:230px;height:44px;"><div style="float:left;width:66px;height:36px;margin-right:6px;font-size:8.5pt;">Float</div><span style="font-size:8.5pt;">Text wraps beside the floated box and carries on after it in this narrow cell for the float demo.</span></div>`,
		},
		{
			name: "float-defer",
			html: `<div style="width:230px;height:44px;"><div style="float:left;float-defer:defer;width:66px;height:36px;margin-right:6px;font-size:8pt;">Deferred?</div><span style="font-size:8.5pt;">Body text beside the box that carries the defer declaration for this demo cell.</span></div>`,
		},
		{
			name: "float-reference",
			html: `<div style="width:230px;height:44px;"><div style="float:left;float-reference:column;width:66px;height:36px;margin-right:6px;font-size:8pt;">Column</div><span style="font-size:8.5pt;">Text wraps beside the box that is referenced to this column for the demo.</span></div>`,
		},
	}

	floatBottomPt := pxToPt(36)
	floatRightPt := pxToPt(66 + 6)

	for _, tc := range cases {
		res := layoutHTML(t, `<!DOCTYPE html><html><body style="margin:0;font-size:9.5pt;line-height:1.35">`+tc.html+`</body></html>`)
		texts := opsOfKind(res, OpText)
		if len(texts) < 4 {
			t.Fatalf("%s: got %d text ops, want >= 4", tc.name, len(texts))
		}
		// texts[0] is the float's label; texts[1] and texts[2] must both wrap beside the float.
		for idx := 1; idx <= 2; idx++ {
			if texts[idx].X < floatRightPt-1 {
				t.Errorf("%s line %d x=%.2fpt, want >= %.2fpt (beside float)", tc.name, idx, texts[idx].X, floatRightPt)
			}
			if texts[idx].Y >= floatBottomPt {
				t.Errorf("%s line %d y=%.2fpt, want < %.2fpt (beside float, not dropped below)", tc.name, idx, texts[idx].Y, floatBottomPt)
			}
		}
		// texts[3] reclaims full width below the float.
		if texts[3].X > 1 {
			t.Errorf("%s line 3 x=%.2fpt, want ~0 (full width below float)", tc.name, texts[3].X)
		}
	}
}

func TestFloatOffsetTwoValueSyntax(t *testing.T) {
	t.Parallel()

	const doc = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="width:240px">` +
		`<div style="overflow:hidden"><div id="plain-l" style="float:left;width:44px;height:32px"></div></div>` +
		`<div style="overflow:hidden"><div id="one-l" style="float:left;float-offset:14px;width:44px;height:32px"></div></div>` +
		`<div style="overflow:hidden"><div id="two-l" style="float:left;float-offset:16px 4px;width:44px;height:32px">` +
		`<div id="nested-l" style="float:left;width:10px;height:10px"></div></div></div>` +
		`<div style="overflow:hidden"><div id="plain-r" style="float:right;width:44px;height:32px"></div></div>` +
		`<div style="overflow:hidden"><div id="two-r" style="float:right;float-offset:16px 4px;width:44px;height:32px"></div></div>` +
		`</div></body></html>`

	res := layoutHTML(t, doc)

	plainL := boxByID(t, res, "plain-l")
	oneL := boxByID(t, res, "one-l")
	twoL := boxByID(t, res, "two-l")
	nestedL := boxByID(t, res, "nested-l")
	plainR := boxByID(t, res, "plain-r")
	twoR := boxByID(t, res, "two-r")

	// Single-value fallback: x unchanged, y shifted down by 14px.
	if !near(oneL.x, plainL.x) {
		t.Errorf("one-value x = %.2fpt, want %.2fpt", oneL.x, plainL.x)
	}
	// Two-value on float:left: x shifted right by 16px, y shifted down by 4px relative to its wrapper.
	if !near(twoL.x-plainL.x, pxToPt(16)) {
		t.Errorf("two-value left dx = %.2fpx, want 16px", (twoL.x-plainL.x)/ptPerCSSPx)
	}
	// Nested float inside two-l must not inherit the 16px inline offset.
	if !near(nestedL.x, twoL.x) {
		t.Errorf("nested float x = %.2fpt, want %.2fpt (must not inherit inline float-offset)", nestedL.x, twoL.x)
	}
	// Two-value on float:right: positive inline offset shifts inward (left by 16px).
	if !near(plainR.x-twoR.x, pxToPt(16)) {
		t.Errorf("two-value right inward dx = %.2fpx, want 16px", (plainR.x-twoR.x)/ptPerCSSPx)
	}

	// Verify exact block-axis (dy) shifts in isolated wrappers.
	base := layoutHTML(t, `<!DOCTYPE html><html><body style="margin:0"><div id="f" style="float:left;width:44px;height:32px"></div></body></html>`)
	two := layoutHTML(t, `<!DOCTYPE html><html><body style="margin:0"><div id="f" style="float:left;float-offset:16px 4px;width:44px;height:32px"></div></body></html>`)
	bf := boxByID(t, base, "f")
	tf := boxByID(t, two, "f")
	if !near(tf.x-bf.x, pxToPt(16)) || !near(tf.y-bf.y, pxToPt(4)) {
		t.Errorf("float-offset: 16px 4px delta = (%.2fpx, %.2fpx), want (16px, 4px)",
			(tf.x-bf.x)/ptPerCSSPx, (tf.y-bf.y)/ptPerCSSPx)
	}
}
