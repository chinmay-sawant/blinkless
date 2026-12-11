package layout

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// TestTailFitsMatchesTailRemaining pins that the bounded scan answers exactly
// what summing the whole tail would, on random item lists with hard breaks and
// negative margins, for limits below, near, and above the true sum.
func TestTailFitsMatchesTailRemaining(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(7, 9)) //nolint:gosec // fixed seed: a reproducible test fixture, not a secret

	for round := range 4000 {
		items := make([]inlineItem, 1+rng.IntN(14))
		for i := range items {
			items[i] = inlineItem{
				w:          float64(rng.IntN(30)),
				marginL:    float64(rng.IntN(9) - 4),
				marginR:    float64(rng.IntN(9) - 4),
				forceBreak: rng.IntN(7) == 0,
			}
		}

		bound := negativeAdvanceBound(items)

		for i := range items {
			sum, _ := tailRemaining(items, i)

			for _, limit := range []float64{sum - 50, sum - 0.5, sum, sum + 0.5, sum + 50} {
				if got, want := tailFits(items, i, limit, bound), sum <= limit; got != want {
					t.Fatalf("round %d i=%d limit=%v sum=%v: tailFits = %v, want %v", round, i, limit, sum, got, want)
				}
			}
		}
	}
}

// TestLongParagraphBesideTallFloatIsLinear pins #10: preferFloatClearForTail
// bails early via tailFits so a long paragraph beside a tall float does not
// scan the full remaining tail on every line.
func TestLongParagraphBesideTallFloatIsLinear(t *testing.T) {
	t.Parallel()

	body := `<div style="float:left;width:80px;height:8000px"></div><p style="margin:0;width:300px;font-size:12px">` +
		strings.Repeat("word ", 6000) + `</p>`

	start := time.Now()
	res := layoutHTML(t, `<html><body style="margin:0">`+body+`</body></html>`)
	elapsed := time.Since(start)

	if elapsed > 10*time.Second {
		t.Fatalf("long paragraph beside tall float took %v, want linear time", elapsed)
	}

	finiteResult(t, res)
}

// TestInlineStreamSplitsAreLinear pins #21: splitting many overlong tokens
// with overflow-wrap:anywhere does not shift the remaining item slice in O(n^2).
func TestInlineStreamSplitsAreLinear(t *testing.T) {
	t.Parallel()

	token := strings.Repeat("abcdefghij", 4) + " "
	body := `<p style="margin:0;width:80px;font-size:12px;overflow-wrap:anywhere">` +
		strings.Repeat(token, 1500) + `</p>`

	start := time.Now()
	res := layoutHTML(t, `<html><body style="margin:0">`+body+`</body></html>`)
	elapsed := time.Since(start)

	if elapsed > 10*time.Second {
		t.Fatalf("1500 split tokens took %v, want linear time", elapsed)
	}

	finiteResult(t, res)

	lines := inlineLines(res)
	if len(lines) < 3000 {
		t.Fatalf("lines = %d, want split output across many lines", len(lines))
	}
}
