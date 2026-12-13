package layout

import "testing"

func countTextOps(res *Result) int {
	n := 0

	for _, op := range res.Ops {
		if op.Kind == OpText {
			n++
		}
	}

	return n
}

// overflow-wrap:normal never breaks inside a word, so a word wider than its
// box stays one text run. anywhere and break-word still split it.
func TestOverflowWrapNormalKeepsLongWord(t *testing.T) {
	t.Parallel()

	page := func(style string) *Result {
		return layoutHTML(t, `<html><body style="margin:0;font-size:12px"><div style="width:40px;`+style+`">supercalifragilistic</div></body></html>`)
	}

	if got := countTextOps(page("overflow-wrap:normal")); got != 1 {
		t.Fatalf("normal: %d text runs, want 1", got)
	}

	if got := countTextOps(page("")); got != 1 {
		t.Fatalf("default: %d text runs, want 1", got)
	}

	for _, v := range []string{"overflow-wrap:anywhere", "overflow-wrap:break-word", "word-break:break-all"} {
		if got := countTextOps(page(v)); got < 2 {
			t.Fatalf("%s: %d text runs, want a split", v, got)
		}
	}

	url := layoutHTML(t, `<html><body style="margin:0;font-size:12px"><div style="width:60px">http://example.com/aaaa/bbbb/cccc</div></body></html>`)
	if got := countTextOps(url); got < 2 {
		t.Fatalf("url: %d runs, want a break at slashes", got)
	}
}
