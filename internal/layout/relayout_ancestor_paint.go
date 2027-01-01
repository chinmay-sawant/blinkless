package layout

import "fmt"

// Paint state a standalone relayout seeds before it builds a subtree, so the
// ops it splices into a full layout sort the way that layout sorted them.

// The standalone build skips the ancestors' pushZ calls. Seed their stacking
// level and positioning flag before building, so a child's own scope can still
// override them exactly as it does during a full layout.
//
// It reports whether the subtree is fixed to the viewport, and fails when the
// group of an ancestor is not in the kept operations.
func relayoutEnterAncestorPaint(eng *engine, prev *Result, target *relayoutTarget) (bool, error) {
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

		if initiatesBlendGroup(style) {
			group := ancestorGroup(prev, ancestor, eng.blendGroup)
			if group == nil {
				return false, fmt.Errorf("%w: the paint group of an ancestor is not in the page", errSubtreeNotSplicable)
			}

			eng.blendGroup, eng.blendGroupOwner = group, style
		}

		if style.Position == positionFixed && !containingBlock {
			viewportFixed = true
		}

		containingBlock = containingBlock || fixedContainingBlock(style)
	}

	// The subtree counts from here; relayoutPlaceSeqs fits its numbers in.
	eng.posSeqStart = eng.posSeqNext

	return viewportFixed, nil
}

// ancestorGroup returns the group the full layout opened for a box inside
// parent, or nil. The box range starts at the marker that opens it. The new
// operations have to carry that very group: a host paints an operation with
// another one, or none, outside the element, so a backdrop filter would blur it.
func ancestorGroup(prev *Result, boxNode *box, parent *BlendGroup) *BlendGroup {
	if boxNode.opStart < 0 || boxNode.opStart >= len(prev.Ops) {
		return nil
	}

	mark := &prev.Ops[boxNode.opStart]
	if !mark.IsGroupBegin() || mark.Group() == nil || mark.Group().Parent != parent {
		return nil
	}

	return mark.Group()
}
