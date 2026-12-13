package layout

import "testing"

func TestBlockStepInsertAndSizeLonghands(t *testing.T) {
	t.Parallel()

	const doc = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="width:200px">` +
		`<div id="margin-box" style="height:40px;block-step:16px;block-step-insert:margin-box;background:#dbeafe">insert</div>` +
		`<div id="after-margin" style="height:10px"></div>` +
		`<div id="padding-box" style="height:40px;block-step:16px;block-step-insert:padding-box;background:#dbeafe">insert</div>` +
		`<div id="size-16" style="height:40px;block-step:16px;block-step-insert:padding-box;block-step-size:16px;background:#dbeafe">16</div>` +
		`<div id="size-32" style="height:40px;block-step:16px;block-step-insert:padding-box;block-step-size:32px;background:#dbeafe">32</div>` +
		`<div id="longhand-only" style="height:40px;block-step-size:32px;block-step-insert:padding-box;background:#dbeafe">lh</div>` +
		`<div id="round-down" style="height:40px;block-step:16px;block-step-insert:padding-box;block-step-round:down;background:#dbeafe">down</div>` +
		`</div></body></html>`

	res := layoutHTML(t, doc)

	// margin-box keeps its 40px border box, but advances the next sibling by 48px total.
	marginBox := boxByID(t, res, "margin-box")
	afterMargin := boxByID(t, res, "after-margin")
	if !near(marginBox.height, pxToPt(40)) {
		t.Errorf("margin-box height = %.2fpx, want 40px", marginBox.height/ptPerCSSPx)
	}
	if !near(afterMargin.y, pxToPt(48)) {
		t.Errorf("after-margin y = %.2fpx, want 48px", afterMargin.y/ptPerCSSPx)
	}

	// padding-box grows the border box to 48px.
	paddingBox := boxByID(t, res, "padding-box")
	if !near(paddingBox.height, pxToPt(48)) {
		t.Errorf("padding-box height = %.2fpx, want 48px", paddingBox.height/ptPerCSSPx)
	}

	// block-step-size: 32px overrides block-step: 16px -> 64px vs 48px.
	size16 := boxByID(t, res, "size-16")
	size32 := boxByID(t, res, "size-32")
	if !near(size16.height, pxToPt(48)) {
		t.Errorf("size-16 height = %.2fpx, want 48px", size16.height/ptPerCSSPx)
	}
	if !near(size32.height, pxToPt(64)) {
		t.Errorf("size-32 height = %.2fpx, want 64px", size32.height/ptPerCSSPx)
	}

	// Standalone longhands without shorthand also apply.
	longhandOnly := boxByID(t, res, "longhand-only")
	if !near(longhandOnly.height, pxToPt(64)) {
		t.Errorf("longhand-only height = %.2fpx, want 64px", longhandOnly.height/ptPerCSSPx)
	}

	// block-step-round: down shrinks 40px to 32px.
	roundDown := boxByID(t, res, "round-down")
	if !near(roundDown.height, pxToPt(32)) {
		t.Errorf("round-down height = %.2fpx, want 32px", roundDown.height/ptPerCSSPx)
	}
}
