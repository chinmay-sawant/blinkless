package layout

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// A patch builds an element at the width its box had. That is the width the
// full layout gives it again, unless the content decides the width: a flex item
// without a size, an inline-block, a float, or an item of an auto grid track.
// New text in such a box, or in any box inside it, needs the container that
// sizes it to lay out again. The checks below find that container.

// relayoutSpillTolerance is how far text may pass the edge of its box before it
// counts as wider than the box, in points.
const relayoutSpillTolerance = 0.01

// relayoutResizingTarget returns the patch range that settles the widths the
// content of target decides, or nil when the kept widths stand.
func relayoutResizingTarget(
	prev *Result, target *relayoutTarget, eng *engine, newBox *box,
) (*relayoutTarget, error) {
	if newBox.style.Position == positionAbsolute || newBox.style.Position == positionFixed {
		return nil, nil //nolint:nilnil // an out-of-flow box was built at its own new width
	}

	extent := relayoutTextExtent(prev, target, eng, newBox)
	if !extent.changed {
		return nil, nil //nolint:nilnil // the same lines take the same width
	}

	chain := slices.Concat(target.ancestors, []*box{target.box})
	sized := -1

	if extent.taller && len(chain) > 1 && stretchedInOpenRow(eng, target) {
		sized = len(chain) - 1
	}

	for index := len(chain) - 1; index > 0; index-- {
		style := relayoutOwnStyle(prev, eng, target.box.node, chain[index].node)
		if style == nil {
			continue
		}

		if chain[index].kind == boxKindCell {
			// The columns of the table follow its cells.
			for index > 0 && chain[index].kind != boxKindTable {
				index--
			}

			if table := relayoutOwnStyle(prev, eng, target.box.node, chain[index].node); index == 0 || table == nil {
				return nil, fmt.Errorf("%w: the content sizes a cell outside a table", errSubtreeResized)
			} else if table.fragmentation().TableLayout == positionFixed {
				continue
			}

			sized = index + 1

			continue
		}

		if style.Position == positionFixed {
			return nil, fmt.Errorf("%w: the content sizes a fixed box", errSubtreeResized)
		}

		if style.Position == positionAbsolute {
			// It takes no part in the sizes around it, and its own build
			// resolves its width.
			if index < len(chain)-1 && !fixedWidth(style) {
				return sizingTargetAt(chain, index), nil
			}

			break
		}

		if fixedWidth(style) {
			break
		}

		if !atMinimumWidth(eng, chain[index], style, extent.spills) && contentSizedWidth(style, relayoutOwnStyle(prev, eng, target.box.node, chain[index-1].node), extent.spills) {
			sized = index
		}
	}

	if sized < 0 {
		return nil, nil //nolint:nilnil // nothing around the element follows its content
	}

	wider := sizingTargetAt(chain, sized-1)
	if wider.box.node == nil {
		return nil, fmt.Errorf("%w: the content sizes a box without an element", errSubtreeResized)
	}

	// A range that is most of the page costs as much as a full layout, which
	// can copy what did not change.
	if count := wider.box.opEnd - wider.box.opStart; count > relayoutLargeRange && count > len(prev.Ops)/2 {
		return nil, errRelayoutRangeTooLarge
	}

	return wider, nil
}

// errRelayoutRangeTooLarge ends the patch. Other refusals widen it instead,
// which for this one would make the range larger still.
var errRelayoutRangeTooLarge = fmt.Errorf("%w: the content sizes a box that holds most of the page", errSubtreeResized)

// relayoutLargeRange is the number of operations below which a patch range is
// never too large.
const relayoutLargeRange = 256

func sizingTargetAt(chain []*box, index int) *relayoutTarget {
	target := &relayoutTarget{box: chain[index], ancestors: chain[:index:index]}
	if index > 0 {
		target.parent = chain[index-1]
	}

	return target
}

// relayoutOwnStyle returns the style the cascade gave node. The engine holds the
// fresh style of the patched subtree. For the boxes around it the engine holds
// the kept style, which can carry a size a flex container assigned.
func relayoutOwnStyle(prev *Result, eng *engine, target, node *html.Node) *ResolvedStyle {
	if node != nil && node != target && prev.styles[node] != nil {
		return prev.styles[node]
	}

	return eng.styles[node]
}

// stretchedInOpenRow reports whether target is a stretched item of a flex row
// without a height of its own. The tallest item then decides the height of the
// row, and a build with the kept height does not show that it changed.
func stretchedInOpenRow(eng *engine, target *relayoutTarget) bool {
	if target.parent == nil || target.parent.style == nil || relayoutBlockSizeOverride(eng, target) == nil {
		return false
	}

	return !strings.HasPrefix(relayoutFlexDirection(target.parent.style), fxCol) &&
		resolveContentHeight(target.parent.style, eng) < 0
}

// relayoutExtent compares the lines of a new build with the kept ones.
type relayoutExtent struct {
	changed bool // some line takes another place
	taller  bool // the content ends at another height
	spills  bool // a line passes the edge of its box
}

func relayoutTextExtent(prev *Result, target *relayoutTarget, eng *engine, newBox *box) relayoutExtent {
	start, count, err := relayoutWindow(prev, target)
	if err != nil || eng.opts.CullBottomPt > 0 {
		return relayoutExtent{changed: true, taller: true, spills: true}
	}

	kept := contentOps(prev.Ops[start:start+count], target.box)
	next := contentOps(eng.ops, newBox)
	keptBottom, keptSpills := contentEdges(kept, target.box)
	nextBottom, nextSpills := contentEdges(next, newBox)

	return relayoutExtent{
		changed: !slices.EqualFunc(kept, next, sameOpPlace),
		taller:  math.Abs(keptBottom-nextBottom) > relayoutSpillTolerance,
		spills:  keptSpills || nextSpills,
	}
}

func sameOpPlace(left, right *Op) bool {
	return left.Kind == right.Kind && math.Abs(left.X-right.X) <= relayoutSpillTolerance &&
		math.Abs(left.Y-right.Y) <= relayoutSpillTolerance && math.Abs(left.W-right.W) <= relayoutSpillTolerance &&
		math.Abs(left.H-right.H) <= relayoutSpillTolerance
}

// contentOps returns the operations of boxNode that are not its own background
// or border, whose place follows the box and not the content.
func contentOps(ops []Op, boxNode *box) []*Op {
	out := make([]*Op, 0, len(ops))

	for index := range ops {
		paintOp := &ops[index]

		own := paintOp.Kind != OpText && paintOp.Kind != OpImage && (paintOp.X <= boxNode.x+relayoutSpillTolerance ||
			paintOp.X+paintOp.W >= boxNode.x+boxNode.w-relayoutSpillTolerance) &&
			(paintOp.Y <= boxNode.y+relayoutSpillTolerance ||
				paintOp.Y+paintOp.H >= boxNode.y+boxNode.height-relayoutSpillTolerance)
		if !own {
			out = append(out, paintOp)
		}
	}

	return out
}

// contentEdges returns where the content of boxNode ends and whether an
// operation passes its right edge.
func contentEdges(ops []*Op, boxNode *box) (float64, bool) {
	bottom, right, spills := boxNode.y, boxNode.x+boxNode.w+relayoutSpillTolerance, false

	for _, paintOp := range ops {
		spills = spills || paintOp.X+paintOp.W > right
		bottom = max(bottom, paintOp.Y+paintOp.H)
	}

	for _, child := range boxNode.children {
		if child != nil {
			bottom = max(bottom, child.y+child.height)
		}
	}

	return bottom, spills
}

// fixedWidth reports whether style has a width that no content changes.
func fixedWidth(style *ResolvedStyle) bool {
	return style.Width >= 0 && !isIntrinsicWidth(style.Width)
}

// atMinimumWidth reports whether a box is as narrow as its min-width, which its
// content then does not change until it is wider than the box. Text controls are
// such boxes.
func atMinimumWidth(eng *engine, boxNode *box, style *ResolvedStyle, spills bool) bool {
	floor := eng.scalePt(style.geometry().MinWidth)
	if spills || floor <= 0 {
		return false
	}

	if style.geometry().BoxSizing != borderBox {
		floor += style.horizontalChrome(eng)
	}

	return relayoutNear(boxNode.w, floor)
}

// contentSizedWidth reports whether the content of a box decides its width.
// spills says that the content is wider than the box, which also lifts the
// automatic minimum of a box that shares the free space.
func contentSizedWidth(style, parent *ResolvedStyle, spills bool) bool {
	if isIntrinsicWidth(style.Width) {
		return true
	}

	if style.WidthPercent >= 0 {
		return false
	}

	if style.Float == floatLeft || style.Float == floatRight || strings.HasPrefix(style.Display, "inline-") {
		return true
	}

	if parent == nil {
		return false
	}

	switch parent.Display {
	case displayFlex, displayInlineFlex:
		flex := style.flex()
		if strings.HasPrefix(relayoutFlexDirection(parent), fxCol) {
			return !flexItemColumnCrossStretch(parent, style)
		}

		shared := flex.FlexBasis >= 0 || flex.FlexBasisPercent >= 0

		return !shared || spills
	case displayGrid, displayInlineGrid:
		return spills || justifySelfUsesFitContentPtr(style) ||
			isPlaceAlignmentKeyword(parent.flex().JustifyItems) || autoGridTracks(parent.grid())
	}

	return false
}

// autoGridTracks reports whether a column of the grid takes its size from the
// items. A grid without a template has one column that fills it.
func autoGridTracks(grid *styleGrid) bool {
	tracks := strings.NewReplacer("auto-fill", "", "auto-fit", "").Replace(grid.GridTemplateColumns)

	return strings.Contains(tracks, overflowAuto) || strings.Contains(tracks, "-content") ||
		strings.Contains(grid.GridAutoFlow, fxCol)
}
