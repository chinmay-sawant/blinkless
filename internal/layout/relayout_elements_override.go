package layout

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// ErrPartialRelayout wraps the failure of a relayout that had already patched
// an earlier containing block. The elements of the earlier blocks hold their
// overridden sizes in the retained result; the block that failed and every
// block after it were not touched. A host adopts the patched display and reports
// the wrapped error.
var ErrPartialRelayout = errors.New("layout: an earlier containing block was already patched")

// NodeOverrides pairs one element with the layout overrides applied to its used
// style for one relayout.
type NodeOverrides struct {
	Node      *html.Node
	Overrides []StyleOverride
}

// overrideEntry is one element of a multi-element relayout with the boxes the
// grouping needs: where it sits, and which box a one-element patch would
// re-place for it.
type overrideEntry struct {
	NodeOverrides
	// depth is the number of boxes above the element, the order overrides are
	// applied in so an ancestor's override reaches a descendant before the
	// descendant's own is applied on top.
	depth int
	// targetDepth is the number of boxes above the patch target.
	targetDepth int
	target      *box
	ancestors   []*box
}

// overrideGroup is the elements one re-placed containing block covers. A
// containing block can sit inside another one's subtree; the outer block
// covers every element in it, so nested targets merge into one group.
type overrideGroup struct {
	// root is the node of the first entry whose target is the group's block,
	// used to find the block again after an earlier group moved the tree.
	root    *html.Node
	rootBox *box
	members []overrideEntry
}

// RelayoutSubtreesWithOverrides is RelayoutSubtreeWithOverrides for several
// elements at once. Every element's overrides are applied to the cascade
// together, then the containing block is placed once, so elements that share a
// block (siblings, or an element and one inside it) all keep their overridden
// size. The one-element call keeps no override between calls, which is why
// calling it once per element puts the first element back at its declared size.
//
// Elements are grouped by the containing block a one-element patch would
// re-place. A block inside another group's block joins that group, and the
// outer block is placed once for both. Blocks that do not contain each other are
// patched one after the other, which is sound because neither rebuilds the
// other's subtree.
//
// Every element's target and every override is validated before the first block
// is built, so the usual refusals (an out-of-flow subtree, an unknown property,
// an invalid value, a container-query document) leave prev untouched. A failure
// that only the build reveals, such as ErrOverrideReflow, can still come after
// an earlier block was committed. It then wraps ErrPartialRelayout so the host
// adopts the patched display instead of keeping a stale one.
//
// An element with no overrides is skipped, and an element listed twice is an
// error. prev must carry the retained layout state.
func RelayoutSubtreesWithOverrides(
	ctx context.Context, prev *Result, items []NodeOverrides, opts Options,
) error {
	items = slices.DeleteFunc(slices.Clone(items), func(item NodeOverrides) bool {
		return len(item.Overrides) == 0
	})
	if len(items) == 0 {
		return nil
	}

	seen := make(map[*html.Node]bool, len(items))

	for _, item := range items {
		if err := relayoutGuards(ctx, prev, item.Node, opts); err != nil {
			return err
		}

		if seen[item.Node] {
			return fmt.Errorf("%w: an element is listed twice", errSubtreeNotSplicable)
		}

		seen[item.Node] = true

		for _, override := range item.Overrides {
			if _, _, err := overrideDeclaration(override); err != nil {
				return err
			}
		}
	}

	groups, err := groupOverrideItems(prev, items)
	if err != nil {
		return err
	}

	for index := range groups {
		if err := relayoutOverrideGroup(ctx, prev, &groups[index], opts); err != nil {
			if index > 0 {
				return fmt.Errorf("%w: %w", ErrPartialRelayout, err)
			}

			return err
		}
	}

	return nil
}

// groupOverrideItems finds each element's patch target and merges the elements
// whose targets nest. Every group's block is checked here, so a refusal comes
// before anything is built.
func groupOverrideItems(prev *Result, items []NodeOverrides) ([]overrideGroup, error) {
	entries := make([]overrideEntry, 0, len(items))

	for _, item := range items {
		element := findRelayoutTarget(prev.boxTreeRoot(), item.Node)
		if element == nil {
			return nil, errElementNotPlaced
		}

		target, err := overridePatchTarget(element)
		if err != nil {
			return nil, err
		}

		entries = append(entries, overrideEntry{
			NodeOverrides: item,
			depth:         len(element.ancestors),
			targetDepth:   len(target.ancestors),
			target:        target.box,
			ancestors:     element.ancestors,
		})
	}

	// Outer targets first, so an element whose target nests inside an earlier
	// group's block finds that block among its ancestors.
	slices.SortStableFunc(entries, func(a, b overrideEntry) int { return a.targetDepth - b.targetDepth })

	var groups []overrideGroup

	for _, entry := range entries {
		index := slices.IndexFunc(groups, func(group overrideGroup) bool {
			return slices.Contains(entry.ancestors, group.rootBox)
		})
		if index >= 0 {
			groups[index].members = append(groups[index].members, entry)

			continue
		}

		if _, err := resolveOverrideTarget(prev, entry.Node); err != nil {
			return nil, err
		}

		groups = append(groups, overrideGroup{root: entry.Node, rootBox: entry.target, members: []overrideEntry{entry}})
	}

	return groups, nil
}

// relayoutOverrideGroup builds one containing block with every member's
// overridden style installed, then splices it into prev.
func relayoutOverrideGroup(ctx context.Context, prev *Result, group *overrideGroup, opts Options) error {
	target, err := resolveOverrideTarget(prev, group.root)
	if err != nil {
		return err
	}

	// An ancestor's override must reach a descendant's style before the
	// descendant's own override is applied on top of it.
	slices.SortStableFunc(group.members, func(a, b overrideEntry) int { return a.depth - b.depth })

	styles, restore, overridden, err := overrideGroupStyles(ctx, prev, target, group.members, opts)
	if err != nil {
		return err
	}

	newBox, newOps, err := buildOverrideTarget(ctx, prev, target, styles, overridden, opts)
	if err != nil {
		return err
	}

	for _, member := range group.members {
		if findBoxByNode(newBox, member.Node) == nil {
			return errElementNotPlaced
		}
	}

	restoreOverrideStyles(styles, restore)
	restoreOverrideBoxStyles(newBox, restore)

	start, oldCount, err := relayoutGroupWindow(prev, target)
	if err != nil {
		return err
	}

	oldMax, oldFrag := censusOpsWindow(prev.Ops, start, oldCount)

	commitOverridePatch(prev, target, newBox, newOps, styles, start, oldCount, oldMax, oldFrag)

	keepOverrideBase(prev, target.box.node, relayoutParentStyle(prev, target), opts, styles)

	return nil
}

// overrideGroupStyles resolves the target's subtree and applies every member's
// overrides to a clone of its style, in ancestor-first order. It returns the pass
// style map, the base styles the call must put back, and the clones the engine
// reads while it builds the target.
func overrideGroupStyles(
	ctx context.Context,
	prev *Result,
	target *relayoutTarget,
	members []overrideEntry,
	opts Options,
) (map[*html.Node]*ResolvedStyle, map[*html.Node]*ResolvedStyle, []styleOverride, error) {
	styleCtx := relayoutOverrideStyleContext(ctx, prev, opts)
	parent := relayoutParentStyle(prev, target)

	styles := takeOverrideBase(prev, target.box.node, parent, opts)
	if styles == nil {
		var err error

		styles, err = resolveOverrideStyles(styleCtx, target.box.node, parent)
		if err != nil {
			return nil, nil, nil, err
		}
	}

	restore := make(map[*html.Node]*ResolvedStyle, len(members))
	clones := make(map[*html.Node]*ResolvedStyle, len(members))
	overridden := make([]styleOverride, 0, len(members))

	for _, member := range members {
		// An ancestor member's pass resolved this node again against its own
		// override, so styles holds the style to override, not the cascade's.
		base := styles[member.Node]
		if base == nil {
			return nil, nil, nil, fmt.Errorf("%w: the element has no resolved style", errSubtreeNotSplicable)
		}

		clone := *base
		clone.CustomProps = maps.Clone(base.CustomProps)

		if err := applyOverrides(&clone, overrideParentStyle(styles, clones, target, member.Node), member.Overrides, styleCtx); err != nil {
			return nil, nil, nil, err
		}

		if _, seen := restore[member.Node]; !seen {
			restore[member.Node] = base
		}

		if err := inheritOverriddenStyle(styleCtx, member.Node, &clone, styles, restore); err != nil {
			return nil, nil, nil, err
		}

		clones[member.Node] = &clone
		overridden = append(overridden, styleOverride{node: member.Node, style: &clone})
	}

	return styles, restore, overridden, nil
}

// overrideParentStyle is the style a member's relative lengths resolve against:
// its DOM parent, as overridden when the parent is a member too, else the block
// the patch re-places.
func overrideParentStyle(
	styles, clones map[*html.Node]*ResolvedStyle, target *relayoutTarget, node *html.Node,
) *ResolvedStyle {
	if node.Parent != nil {
		if clone := clones[node.Parent]; clone != nil {
			return clone
		}

		if style := styles[node.Parent]; style != nil {
			return style
		}
	}

	return styles[target.box.node]
}
