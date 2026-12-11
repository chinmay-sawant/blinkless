package layout

// negativeAdvanceBound sums the negative parts of every item's advance. A sum
// over any run of items is at least minus this value.
func negativeAdvanceBound(items []inlineItem) float64 {
	bound := 0.0

	for i := range items {
		bound += max(0, -items[i].marginL) + max(0, -items[i].w) + max(0, -items[i].marginR)
	}

	return bound
}

// tailFits reports whether tailRemaining(items, i) is at most limit, without
// summing past the point where the answer is settled. The sum adds terms in the
// same order as tailRemaining, so a scan that runs to the end gives the same
// value. It stops early only when the partial sum, even after the most negative
// margins still ahead (negBound), is already over limit.
func tailFits(items []inlineItem, i int, limit, negBound float64) bool {
	rem := 0.0

	for j := i; j < len(items); j++ {
		item := items[j]
		if item.forceBreak {
			break
		}

		rem += item.marginL + item.w + item.marginR

		if rem-negBound > limit {
			return false
		}
	}

	return rem <= limit
}

// tailRemaining sums the advance of items[i:] up to the next hard break and
// estimates the line height of the tail.
func tailRemaining(items []inlineItem, i int) (float64, float64) {
	rem := 0.0
	estLH := 0.0

	for j := i; j < len(items); j++ {
		item := items[j]
		if item.forceBreak {
			// Hard break ends the tail we consider for a single-line clear.
			break
		}

		rem += item.marginL + item.w + item.marginR

		if estLH <= 0 && item.h > 0 {
			estLH = item.h
		}
	}

	return rem, estLH
}
