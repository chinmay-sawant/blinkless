package layout

import "testing"

// TestRubyMergePropDemoPairSeparateVsMerge pins the prop-040 row 505 demo:
// one <ruby> holds two base/annotation pairs whose annotations have different
// widths (a narrow base with a wide annotation, then a wide base with a tiny
// annotation), and ruby-merge is inherited from the wrapper. Under separate
// with ruby-overhang: spaces each column takes its widest member, so the group
// is wide and a trailing marker sits right. Under merge the annotations
// concatenate into one shared run, the group narrows to the wider summed run,
// and the marker moves left.
func TestRubyMergePropDemoPairSeparateVsMerge(t *testing.T) {
	t.Parallel()

	const inner = `<ruby>i<rt>wider</rt>WWW<rt>!</rt></ruby>` +
		`<span style="color:#e4572e;font-weight:700">|</span>`

	separate := layoutHTML(t, `<html><body style="margin:0">`+
		`<div style="font-size:12pt;ruby-overhang:spaces;ruby-merge:separate">`+
		inner+`</div></body></html>`)
	merged := layoutHTML(t, `<html><body style="margin:0">`+
		`<div style="font-size:12pt;ruby-overhang:spaces;ruby-merge:merge">`+
		inner+`</div></body></html>`)

	sepMark, mergedMark := rubyLayoutTextOp(t, separate, "|"), rubyLayoutTextOp(t, merged, "|")
	if !(sepMark.X > mergedMark.X+5) {
		t.Errorf("separate marker X %.4fpt should sit at least 5pt right of merged marker X %.4fpt",
			sepMark.X, mergedMark.X)
	}

	sepWider := rubyLayoutTextOp(t, separate, "wider")
	mergedWider := rubyLayoutTextOp(t, merged, "wider")
	sepBang := rubyLayoutTextOp(t, separate, "!")
	mergedBang := rubyLayoutTextOp(t, merged, "!")

	if !near(mergedBang.X, mergedWider.X+mergedWider.W) {
		t.Errorf("merged annotations: '!' X %.4fpt, want %.4fpt (concatenated after 'wider')",
			mergedBang.X, mergedWider.X+mergedWider.W)
	}

	if !(sepBang.X > sepWider.X+sepWider.W+1) {
		t.Errorf("separate annotations: '!' X %.4fpt should sit right of 'wider' end %.4fpt with a gap",
			sepBang.X, sepWider.X+sepWider.W)
	}

	if !(mergedWider.X > sepWider.X+1) {
		t.Errorf("merged annotation run X %.4fpt should be centered right of separate start X %.4fpt",
			mergedWider.X, sepWider.X)
	}
}
