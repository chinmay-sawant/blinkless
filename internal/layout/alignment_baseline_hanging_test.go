package layout

import "testing"

func TestAlignmentBaselineHangingInlineChild(t *testing.T) {
	t.Parallel()

	findTextY := func(t *testing.T, res *Result, text string) float64 {
		t.Helper()
		for _, op := range opsOfKind(res, OpText) {
			if op.Text == text {
				return op.Y
			}
		}
		t.Fatalf("text %q not found in ops", text)
		return 0
	}

	// Larger inline child (22px in 14px parent): hanging baseline is higher on the
	// child than on the parent, so the child shifts DOWN (larger Y) to hang from
	// the parent's hanging baseline instead of rising above neighboring A.
	larger := layoutHTML(t, `<!DOCTYPE html><html><body style="margin:0">`+
		`<div style="font-size:14px;line-height:30px">A<span style="font-size:22px;alignment-baseline:hanging">mid</span>B</div>`+
		`</body></html>`)
	aLarger := findTextY(t, larger, "A")
	midLarger := findTextY(t, larger, "mid")
	if midLarger <= aLarger+1 {
		t.Errorf("larger child (22px in 14px): mid.Y=%.2f should be below A.Y=%.2f to hang from parent hanging baseline", midLarger, aLarger)
	}

	// Smaller inline child (8px in 14px parent): hanging baseline is lower on the
	// child than on the parent, so the child shifts UP (smaller Y) to hang from
	// the parent's hanging baseline near the top of A.
	smaller := layoutHTML(t, `<!DOCTYPE html><html><body style="margin:0">`+
		`<div style="font-size:14px;line-height:30px">A<span style="font-size:8px;alignment-baseline:hanging">mid</span>B</div>`+
		`</body></html>`)
	aSmaller := findTextY(t, smaller, "A")
	midSmaller := findTextY(t, smaller, "mid")
	if midSmaller >= aSmaller-1 {
		t.Errorf("smaller child (8px in 14px): mid.Y=%.2f should be above A.Y=%.2f to hang from parent hanging baseline", midSmaller, aSmaller)
	}

	// Same-size inline child (14px in 14px parent): hanging baselines already match,
	// so mid sits at the same baseline as A.
	same := layoutHTML(t, `<!DOCTYPE html><html><body style="margin:0">`+
		`<div style="font-size:14px;line-height:30px">A<span style="font-size:14px;alignment-baseline:hanging">mid</span>B</div>`+
		`</body></html>`)
	aSame := findTextY(t, same, "A")
	midSame := findTextY(t, same, "mid")
	if !near(midSame, aSame) {
		t.Errorf("same-size child (14px in 14px): mid.Y=%.2f, want %.2f (matching A)", midSame, aSame)
	}
}
