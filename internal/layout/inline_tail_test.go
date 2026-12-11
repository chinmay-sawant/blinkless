package layout

import (
	"math/rand/v2"
	"testing"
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
