package layout

import "testing"

func TestTextDecorationSkipBoxWithBorderedSpan(t *testing.T) {
	t.Parallel()

	render := func(skipBox string) *Result {
		doc := `<html style="margin:0"><body style="margin:0"><div style="font-size:11pt;line-height:28px">` +
			`<span style="text-decoration-line:underline;text-decoration-skip-box:` + skipBox + `;">Skip ` +
			`<span style="padding:0 10px;border:1px solid #1f4b99;background:#fff;">box</span></span>` +
			`</div></body></html>`
		return layoutHTML(t, doc)
	}

	noneOps := underlineOps(render("none"))
	allOps := underlineOps(render("all"))

	if len(noneOps) == 0 || len(allOps) == 0 {
		t.Fatalf("expected underline ops for both none (%d) and all (%d)", len(noneOps), len(allOps))
	}

	// The rightmost underline op belongs to the bordered "box" span.
	// With skip-box:none it covers padding+border (~16.5pt wider than skip-box:all).
	noneLast := noneOps[len(noneOps)-1]
	allLast := allOps[len(allOps)-1]
	diff := noneLast.W - allLast.W
	if diff < pxToPt(18) {
		t.Fatalf("bordered span underline width: none=%.2fpt, all=%.2fpt (diff=%.2fpt); want none wider by >= 18px (padding+border)",
			noneLast.W, allLast.W, diff)
	}
}
