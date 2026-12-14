package layout

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

const (
	boxSnapHalfDivisor  = 2
	boxSnapBlockStart   = "block-start"
	boxSnapBlockEnd     = "block-end"
	boxSnapCenter       = "center"
	boxSnapBaseline     = "baseline"
	boxSnapLastBaseline = "last-baseline"
	boxSnapNone         = "none"
	boxSnapCreate       = "create"
)

// Bounded consumer for box-snap (css-line-grid-1 section 3.2). Storage
// lives in declared_draft.go; this file is the layout consumer. A block
// box snaps to the baseline grid of its direct parent: take the
// unsnapped layout position, then shift the block toward block-end
// until the chosen anchor lands on a grid line. Section 3 says the
// shift affects layout, so the caller adds the shift to the flow
// advance and following boxes lay out after the shifted box.
//
// Bounded model, stated once:
//   - The grid exists only when the direct parent declares
//     line-grid:create, with pitch equal to the parent line height
//     and the first grid baseline where the parent first text
//     baseline would fall. Without a creator parent, box-snap does
//     nothing, whatever the container height. An inherited box-snap
//     does not count either: only a declaration on the child box
//     itself is read.
//   - The shift is downward only and smaller than one pitch.
//   - Anchors are border-box edges: block-start is the border top,
//     block-end the border bottom, center the border-box middle,
//     baseline the first line box baseline, last-baseline the last.
//   - Only normal block flow children reach this hook, through
//     layoutBlockChild. Flex items, grid items, table internals,
//     floats and out-of-flow boxes keep their natural position.

// boxSnapShift returns the downward shift for one laid-out block
// child, or zero when box-snap is unset, none, malformed-by-storage,
// empty, or has no creator parent to snap to. parentTop is the
// parent border-box top in layout units.
func (e *engine) boxSnapShift(
	child *html.Node, childStyle *ResolvedStyle, boxNode *box, parentTop float64,
) float64 {
	if child == nil || childStyle == nil || boxNode == nil || boxNode.height <= 0 {
		return 0
	}

	snap := childStyle.declared().BoxSnap
	if snap == "" || strings.EqualFold(snap, boxSnapNone) {
		if strings.EqualFold(childStyle.declared().LineSnap, boxSnapBaseline) {
			snap = boxSnapBaseline
		} else {
			return 0
		}
	}

	parent := child.Parent
	if parent == nil {
		return 0
	}

	parentStyle := e.stylePtr(parent)
	if parentStyle == nil || !strings.EqualFold(parentStyle.declared().LineGrid, boxSnapCreate) {
		return 0
	}

	pitch := e.scalePt(e.lineHeightOf(parentStyle))
	if pitch <= 0 {
		return 0
	}

	contentTop := parentTop +
		e.scalePt(borderLayoutWidth(parentStyle, parentStyle.borders().BorderTop)) +
		e.scalePt(parentStyle.PaddingTop)

	ascent, descent := e.inlineFontMetrics("x", parentStyle)
	extra := (pitch - ascent - descent) / boxSnapHalfDivisor

	if extra < 0 {
		extra = 0
	}

	gridBase := contentTop + ascent + extra
	target := gridBase

	var anchor float64

	switch {
	case strings.EqualFold(snap, boxSnapBlockStart):
		anchor = boxNode.y
	case strings.EqualFold(snap, boxSnapBlockEnd):
		anchor = boxNode.y + boxNode.height
	case strings.EqualFold(snap, boxSnapCenter):
		anchor = boxNode.y + boxNode.height/boxSnapHalfDivisor
		target = gridBase + (descent-ascent)/boxSnapHalfDivisor
	case strings.EqualFold(snap, boxSnapBaseline):
		if boxNode.firstBaseline <= 0 {
			return 0
		}

		anchor = boxNode.firstBaseline
	case strings.EqualFold(snap, boxSnapLastBaseline):
		anchor = e.boxSnapLastBaseline(boxNode)
		if anchor <= 0 {
			return 0
		}
	default:
		return 0
	}

	if anchor < 0 {
		return 0
	}

	rel := anchor - target
	shift := math.Ceil(rel/pitch-blockStepEpsilon)*pitch - rel

	if shift < blockStepEpsilon {
		return 0
	}

	return shift
}

// boxSnapLastBaseline returns the last line baseline inside a built
// box: the largest OpText Y in its op range. Zero when the box
// emitted no text op.
func (e *engine) boxSnapLastBaseline(boxNode *box) float64 {
	last := 0.0

	if boxNode.opEnd < boxNode.opStart {
		return 0
	}

	for k := boxNode.opStart; k <= boxNode.opEnd && k < len(e.ops); k++ {
		if e.ops[k].Kind == OpText && e.ops[k].Y > last {
			last = e.ops[k].Y
		}
	}

	return last
}
