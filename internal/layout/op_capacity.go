package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// minOpCapacity floors the preallocated op display list.
const minOpCapacity = 64

func estimateOpCapacity(root *html.Node) int {
	if root == nil {
		return 0
	}

	nodes := 0

	root.Walk(func(n *html.Node) {
		if n.Type == html.ElementNode {
			nodes++
		}
	})

	return estimateOpCapacityFromCount(nodes)
}

func estimateOpCapacityFromCount(nodes int) int {
	const initialOpPadding = 16

	capacity := nodes + nodes/4 + initialOpPadding
	if capacity < minOpCapacity {
		capacity = minOpCapacity
	}

	const maxCapacity = 1 << 20
	if capacity > maxCapacity {
		capacity = maxCapacity
	}

	return capacity
}
