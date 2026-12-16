package layout

import (
	"testing"
)

// TestIframeFrameSizingContentWidth60px proves frame-sizing: content-width
// sizes an opted-in iframe to its embedded document's 60px content plus the
// frame border, while auto keeps the 100px max-width frame.
func TestIframeFrameSizingContentWidth60px(t *testing.T) {
	t.Parallel()

	const embedded = "<meta name=\"responsive-embedded-sizing\"><body style=\"margin:0\">" +
		"<div style=\"width:60px;background:#dbeafe\">60px</div>"

	const frameStyle = "width:auto;max-width:100px;height:36px;border:1px solid #1f4b99;background:#eef2f8;"

	res := layoutHTML(t, `<html><body>
<iframe id="auto" srcdoc='`+embedded+`' style="`+frameStyle+`frame-sizing:auto"></iframe>
<iframe id="content" srcdoc='`+embedded+`' style="`+frameStyle+`frame-sizing:content-width"></iframe>
<iframe id="unopted" srcdoc='<body style="margin:0"><div style="width:60px">60px</div>' style="`+frameStyle+`frame-sizing:content-width"></iframe>
</body></html>`)

	auto := boxByID(t, res, "auto")
	content := boxByID(t, res, "content")
	unopted := boxByID(t, res, "unopted")

	wantAuto := pxToPt(100) + 2*pxToPt(1)
	wantContent := pxToPt(60) + 2*pxToPt(1)
	wantHeight := pxToPt(36) + 2*pxToPt(1)

	if !near(auto.w, wantAuto) {
		t.Errorf("auto width = %.3fpt (%.2fpx), want %.3fpt (100px plus border)", auto.w, auto.w/ptPerCSSPx, wantAuto)
	}

	if !near(content.w, wantContent) {
		t.Errorf("content-width width = %.3fpt (%.2fpx), want %.3fpt (60px plus border)", content.w, content.w/ptPerCSSPx, wantContent)
	}

	if !near(unopted.w, wantAuto) {
		t.Errorf("non-opted content-width width = %.3fpt, want auto %.3fpt", unopted.w, wantAuto)
	}

	if !near(auto.height, wantHeight) || !near(content.height, wantHeight) {
		t.Errorf("iframe heights auto=%.3f content=%.3f, want %.3f", auto.height, content.height, wantHeight)
	}
}
