package layout

import "strings"

// AnchorVisiblePair names one absolute box whose position-visibility
// includes anchor-visible and the anchor it is placed against. Both are
// indices into PaginationMeta.Boxes (document preorder). The hide decision
// needs final page assignment, which only the paginating backend has
// (forced breaks, named pages and avoid snapping all move boxes after
// layout), so layout exports the pairs and the backend hides the target
// when its painted pages share no page with the anchor's.
type AnchorVisiblePair struct {
	Target int
	Anchor int
}

// positionVisibilityHas reports whether a stored position-visibility value
// holds the keyword.
func positionVisibilityHas(value, keyword string) bool {
	for _, tok := range strings.Fields(normalizeCSSValue(value)) {
		if tok == keyword {
			return true
		}
	}

	return false
}

// ExtractAnchorVisible lists the anchor-visible pairs of res, indexed by the
// same preorder walk ExtractPaginationMeta uses. Targets without a resolvable
// anchor are already hidden at layout time and are not listed.
func ExtractAnchorVisible(res *Result) []AnchorVisiblePair {
	if res == nil || res.root == nil {
		return nil
	}

	index := make(map[*box]int)

	var order []*box

	var walk func(b *box)
	walk = func(b *box) {
		if b == nil {
			return
		}

		index[b] = len(order)
		order = append(order, b)

		for _, child := range b.children {
			walk(child)
		}
	}
	walk(res.root)

	var (
		anchorMap map[string][]*box
		pairs     []AnchorVisiblePair
		built     bool
	)

	for _, target := range order {
		sty := target.style
		if sty == nil || target.node == nil || sty.Position != positionAbsolute ||
			!positionVisibilityHas(sty.positioning().PositionVisibility, "anchor-visible") {
			continue
		}

		if area := strings.TrimSpace(sty.positioning().PositionArea); area == "" || strings.EqualFold(area, "none") {
			continue
		}

		if !built {
			anchorMap = buildAnchorMap(res.root, res.styles)
			built = true
		}

		anchor := findTargetAnchor(target, anchorMap, res.styles)
		if anchor == nil || anchor == target {
			continue
		}

		if anchorIdx, ok := index[anchor]; ok {
			pairs = append(pairs, AnchorVisiblePair{Target: index[target], Anchor: anchorIdx})
		}
	}

	return pairs
}
