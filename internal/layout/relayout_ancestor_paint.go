package layout

// Paint state a standalone relayout seeds before it builds a subtree, so the
// ops it splices into a full layout sort the way that layout sorted them.

// The standalone build skips the ancestors' pushZ calls. Seed their stacking
// level and positioning flag before building, so a child's own scope can still
// override them exactly as it does during a full layout.
func relayoutEnterAncestorPaint(eng *engine, target *relayoutTarget) bool {
	eng.posSeqStep = 1

	viewportFixed, containingBlock := false, false

	for _, ancestor := range target.ancestors {
		style := ancestor.style
		if style == nil {
			continue
		}

		if style.Position == positionAbsolute || style.Position == positionFixed ||
			style.Position == positionRelative || style.Position == positionSticky {
			eng.positioned = true

			if ancestor.posSeqSet && ancestor.posSeq > 0 {
				// The full layout numbered this ancestor and kept its own ops,
				// which the spliced ops sort against.
				eng.posSeq = int(ancestor.posSeq)
				eng.posSeqNext = max(eng.posSeqNext, eng.posSeq)
			} else {
				eng.posSeqNext++
				eng.posSeq = eng.posSeqNext
			}
		}

		// z-index applies where pushZ applies it: on a positioned box or a flex
		// or grid item.
		zApplies := style.Position != "" && style.Position != positionStatic || eng.parentIsFlexOrGrid(ancestor.node)
		eng.enterStackingContext(style, initiatesBlendGroup(style), zApplies)
		eng.stampPushZ(style, zApplies)

		if style.Position == positionFixed && !containingBlock {
			viewportFixed = true
		}

		containingBlock = containingBlock || fixedContainingBlock(style)
	}

	return viewportFixed
}

// relayoutSeedSubtreeSeq numbers the subtree's positioned elements from where
// the full layout did, so an unchanged subtree gets the numbers its old ops had.
func relayoutSeedSubtreeSeq(eng *engine, target *relayoutTarget) {
	if target.box.posSeqSet {
		eng.posSeqNext = int(target.box.posSeqBase)
	}
}
