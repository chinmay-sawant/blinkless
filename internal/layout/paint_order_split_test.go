package layout

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// TestSplitPaintOrderMatchesStableSort orders random operations, and random
// subsets of them in random order, like a stable sort does.
func TestSplitPaintOrderMatchesStableSort(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(7, 8)) //nolint:gosec // a fixed seed repeats the same operations.

	for round := range 600 {
		ops := make([]Op, 1+rng.IntN(200))
		places := 1 + round%40

		for idx := range ops {
			ops[idx].IsBackground = rng.IntN(2) == 0

			if rng.IntN(places) > 2 {
				ops[idx].ZIndexSet, ops[idx].ZIndex = true, int32(rng.IntN(places)-places/3) //nolint:gosec // small.
			}

			if rng.IntN(places) > 3 {
				ops[idx].Positioned, ops[idx].PositionedSeq = true, int32(rng.IntN(places)) //nolint:gosec // small.
			}
		}

		got := rng.Perm(len(ops))[:1+rng.IntN(len(ops))]
		if round%2 == 0 {
			slices.Sort(got)
		}

		want := slices.Clone(got)
		slices.SortStableFunc(want, func(a, b int) int { return comparePaintOrder(ops, a, b) })
		sortPaintIndices(ops, got)

		if !slices.Equal(got, want) {
			t.Fatalf("round %d\n got %v\nwant %v", round, got, want)
		}
	}
}
