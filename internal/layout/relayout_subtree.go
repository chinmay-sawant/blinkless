package layout

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"weak"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/errs"
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// The subtree splice reports every case it cannot represent as an error. A
// wrong display list is worse than no display list: the host would paint
// stale pixels over a page it believes is correct.
var (
	errNoPreviousLayout    = errors.New("layout: no previous layout to patch")
	errElementNotPlaced    = errors.New("layout: element has no box")
	errNilElementNode      = errors.New("layout: nil element node")
	errSubtreeNotSplicable = errors.New("layout: element subtree cannot be spliced")
	errSubtreeResized      = errors.New("layout: element subtree changed size")
)

// documentNodeName is the name the parser gives the synthetic root node.
const documentNodeName = "#document"

// relayoutEpsilon is the tolerance of the geometry check. The subtree is laid
// out by the same code with the same inputs, so the numbers match exactly;
// the tolerance only absorbs the last bit of a float comparison.
const relayoutEpsilon = 1e-6

// RelayoutSubtree re-lays out one element's subtree inside prev and returns
// the patched result. The rest of the tree keeps its boxes and its ops.
//
// prev is patched in place. The element's operations are spliced over the
// range its box owned, the operations after that range shift by the change in
// count, the box is replaced in the tree, and the ancestor ranges are
// re-unioned over their children. Nothing else in prev is laid out again, so
// the boxes and the operations of the rest of the document are the ones the
// page already had.
//
// The returned Result carries the patched subtree on its own: its operations,
// its boxes, and the operation ranges that point into that slice. A caller
// repaints that region and leaves the rest of the page alone.
//
// The element is first laid out in the width the kept box carries, so a grid
// item is placed in its own track and a flex item in its own line. That width
// is the kept one; relayoutResizingTarget finds a width the content drives.
//
// The height is the check that catches a content change, and a size change
// widens the patch instead of refusing it: the element's parent is re-placed
// instead, repeating up the tree until an ancestor keeps its size. The one
// exception is a block size the containing block assigned: a flex container
// gives an item its used main or cross size before the item is built, and
// that size can be larger than the item's content. The kept style carries the
// assignment, so the build carries the kept height as a definite size and
// the content change check stays in force for every other element.
//
// Out-of-flow boxes need a containing block inside the subtree, or the known
// viewport for viewport-fixed boxes. Floats, anchored elements, named-flow
// regions, a document using @container rules, and a size change that reaches
// the document root are refused: no wider range can place them either.
func RelayoutSubtree(ctx context.Context, prev *Result, node *html.Node, opts Options) (*Result, error) {
	if err := relayoutGuards(ctx, prev, node, opts); err != nil {
		return nil, err
	}

	target := findRelayoutTarget(prev.boxTreeRoot(), node)
	if target == nil {
		table, ok := tableAncestorTarget(prev.boxTreeRoot(), node)
		if !ok {
			return nil, errElementNotPlaced
		}

		target = table
	} else if target.box.kind == boxKindCell {
		table, ok := tableOwnerTarget(target)
		if !ok {
			return nil, fmt.Errorf("%w: table cell with no owning table", errSubtreeNotSplicable)
		}

		target = table
	}

	built, err := relayoutBuildEscalating(ctx, prev, target, opts)
	if err != nil {
		return nil, err
	}

	start, oldCount, err := relayoutGroupWindow(prev, built.target)
	if err != nil {
		discardRelayoutEngine(built.eng)

		return nil, err
	}

	opCount := len(built.eng.ops)
	commitSubtreeSplice(prev, built.box, built.target, built.styles, start, oldCount, built.eng.ops, false, nil)
	adoptRelayoutEngine(prev, built.eng)

	return relayoutSubtreeResult(prev, built.box, start, opCount, built.styles), nil
}

// relayoutGuards rejects the inputs the splice cannot work with.
func relayoutGuards(ctx context.Context, prev *Result, node *html.Node, opts Options) error {
	if ctx == nil {
		return errs.ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("layout: context: %w", err)
	}

	if prev == nil || prev.boxTreeRoot() == nil {
		return errNoPreviousLayout
	}

	if node == nil {
		return errNilElementNode
	}

	if err := opts.validate(); err != nil {
		return err
	}

	// A @container rule depends on the used size of a container, which the
	// kept state does not carry. The subtree pass would resolve the subtree
	// against the wrong container sizes, so the splice refuses the document.
	if css.HasContainerRules(opts.Sheets) {
		return fmt.Errorf("%w: the document uses @container rules", errSubtreeNotSplicable)
	}

	return nil
}

// relayoutTarget is the element a subtree patch works on: the box that owns
// the element, the box that holds it, and the boxes above it.
type relayoutTarget struct {
	box       *box
	parent    *box
	ancestors []*box
}

// findRelayoutTarget returns the box that owns node, the box that holds it,
// and the boxes above it, or nil when the element owns no box.
func findRelayoutTarget(root *box, node *html.Node) *relayoutTarget {
	if root == nil || node == nil {
		return nil
	}

	var found *relayoutTarget

	var stack [16]*box
	ancestors := stack[:0]

	var walk func(boxNode *box, parent *box) bool

	walk = func(boxNode *box, parent *box) bool {
		if boxNode.node == node {
			chain := make([]*box, len(ancestors))
			copy(chain, ancestors)
			found = &relayoutTarget{box: boxNode, parent: parent, ancestors: chain}

			return true
		}

		ancestors = append(ancestors, boxNode)

		for _, child := range boxNode.children {
			if walk(child, boxNode) {
				return true
			}
		}

		for _, row := range boxNode.rows {
			for _, cell := range row {
				if walk(cell, boxNode) {
					return true
				}
			}
		}

		ancestors = ancestors[:len(ancestors)-1]

		return false
	}

	walk(root, nil)

	return found
}

// checkRelayoutTarget rejects the elements and subtrees the splice cannot
// place: the document root, a table box, a subtree that leaves the flow, and
// a subtree under a transformed or faded ancestor.
func checkRelayoutTarget(prev *Result, target *relayoutTarget) error {
	if err := checkRelayoutBox(target); err != nil {
		return err
	}

	if err := checkRelayoutAncestors(target); err != nil {
		return err
	}

	if err := checkRelayoutSubtree(target.box, target.box.node, prev.styles); err != nil {
		return err
	}

	return checkRelayoutAnchors(prev, target.box)
}

// checkRelayoutBox rejects the element itself: the document root carries the
// canvas fill. A table box re-runs the whole table.
func checkRelayoutBox(target *relayoutTarget) error {
	if target.parent == nil {
		return fmt.Errorf("%w: the element is the root of the document", errSubtreeNotSplicable)
	}

	name := ""
	if target.box.node != nil {
		name = target.box.node.Name
	}

	if name == documentNodeName || name == htmlRootName {
		return fmt.Errorf("%w: the element is the document root", errSubtreeNotSplicable)
	}

	if target.box.kind != boxKindBlock && target.box.kind != boxKindTable {
		return fmt.Errorf("%w: the element is not a block or table box", errSubtreeNotSplicable)
	}

	return nil
}

// tableOwnerTarget returns the owning table of a cell target: the nearest
// table in its ancestor chain, keeping the holder and the chain above it.
func tableOwnerTarget(target *relayoutTarget) (*relayoutTarget, bool) {
	if target == nil {
		return nil, false
	}

	for index := len(target.ancestors) - 1; index >= 0; index-- {
		ancestor := target.ancestors[index]
		if ancestor == nil || ancestor.kind != boxKindTable {
			continue
		}

		var parent *box

		var ancestors []*box

		if index > 0 {
			parent = target.ancestors[index-1]
			ancestors = target.ancestors[:index]
		}

		return &relayoutTarget{box: ancestor, parent: parent, ancestors: ancestors}, true
	}

	return nil, false
}

// tableAncestorTarget returns the owning table of a box-less element: it
// climbs the document parents past cells to the nearest table. Any other
// placed box stops the climb with false.
func tableAncestorTarget(root *box, node *html.Node) (*relayoutTarget, bool) {
	if root == nil || node == nil {
		return nil, false
	}

	for current := node.Parent; current != nil; current = current.Parent {
		target := findRelayoutTarget(root, current)
		if target == nil || target.box == nil {
			continue
		}

		switch target.box.kind {
		case boxKindTable:
			return target, true
		case boxKindCell:
			continue
		case boxKindBlock, boxKindReplaced:
			return nil, false
		}
	}

	return nil, false
}

// checkRelayoutAncestors rejects a subtree under an ancestor that transforms
// or fades its content: the operations of the subtree carry that transform or
// that opacity, and a subtree laid out on its own does not.
func checkRelayoutAncestors(target *relayoutTarget) error {
	for _, ancestor := range target.ancestors {
		if ancestor.style == nil {
			continue
		}

		if ancestor.style.effects().HasTransform || ancestor.style.Opacity < 1 {
			return fmt.Errorf(
				"%w: an ancestor carries a transform or an opacity",
				errSubtreeNotSplicable,
			)
		}
	}

	return nil
}

// checkRelayoutSubtree rejects a subtree that leaves the normal flow, floats,
// anchors, or feeds a named flow. Each of those places the box from state the
// kept result does not carry. An out-of-flow box is the exception when its
// containing block is inside the subtree or is the known viewport. A sticky box
// is placed in flow, and the host moves it, so only its number needs keeping
// (see relayoutKeepStickyIDs).
func checkRelayoutSubtree(root *box, rootNode *html.Node, styles map[*html.Node]*ResolvedStyle) error {
	var walk func(boxNode *box) error

	walk = func(boxNode *box) error {
		if reason := relayoutSubtreeReason(boxNode.style); reason != "" {
			viewportFixed := relayoutViewportFixed(boxNode, styles)
			if reason != relayoutOutOfFlowReason || (!viewportFixed &&
				!relayoutContainingBlockInside(boxNode.node, rootNode, styles)) {
				return fmt.Errorf("%w: %s", errSubtreeNotSplicable, reason)
			}
		}

		for _, child := range boxNode.children {
			if err := walk(child); err != nil {
				return err
			}
		}

		for _, row := range boxNode.rows {
			for _, cell := range row {
				if err := walk(cell); err != nil {
					return err
				}
			}
		}

		return nil
	}

	return walk(root)
}

// A viewport-fixed box uses the known viewport instead of its parent's
// containing block, so a standalone subtree can place it again.
func relayoutViewportFixed(root *box, styles map[*html.Node]*ResolvedStyle) bool {
	if root.style.Position != positionFixed {
		return false
	}

	if len(root.style.positioning().AnchorNames) > 0 || root.style.positioning().PositionAnchor != "" ||
		root.style.fragmentation().FlowInto != "" || root.style.fragmentation().FlowFrom != "" {
		return false
	}

	for node := root.node.Parent; node != nil; node = node.Parent {
		if style := styles[node]; style != nil && fixedContainingBlock(style) {
			return false
		}
	}

	return true
}

// relayoutOutOfFlowReason names an out-of-flow box in a subtree.
const relayoutOutOfFlowReason = "the subtree holds an out-of-flow box"

// relayoutContainingBlockInside reports whether the containing block of an
// out-of-flow box is inside the patched subtree. The block is the nearest
// ancestor that establishes a containing block, so a box under a relative
// stage inside the subtree is placed again by the subtree layout, while a box
// under a positioned ancestor above the subtree is not.
//
// The walk starts at the box's parent: a box never establishes its own
// containing block. A fixed box uses the viewport unless an ancestor inside
// the subtree establishes one through transform or containment.
func relayoutContainingBlockInside(node, rootNode *html.Node, styles map[*html.Node]*ResolvedStyle) bool {
	if node == nil || rootNode == nil {
		return false
	}

	fixed := false

	if style, ok := styles[node]; ok && style != nil {
		fixed = style.Position == positionFixed
	}

	for current := node.Parent; current != nil; current = current.Parent {
		if current.Type != html.ElementNode {
			continue
		}

		style, ok := styles[current]
		if ok && relayoutCBAncestor(style, fixed) {
			return true
		}

		if current == rootNode {
			return false
		}
	}

	return false
}

// relayoutCBAncestor reports whether one ancestor establishes the containing
// block of the out-of-flow box.
func relayoutCBAncestor(style *ResolvedStyle, fixed bool) bool {
	if style == nil {
		return false
	}

	if fixed {
		return fixedContainingBlock(style)
	}

	return establishesAbsCBPtr(style)
}

// fixedContainingBlock reports whether one ancestor establishes a containing
// block for a fixed box. Position alone does not: a fixed box against a
// relative ancestor still uses the viewport.
func fixedContainingBlock(style *ResolvedStyle) bool {
	if style.effects().HasTransform {
		return true
	}

	if containsLayout(style) {
		return true
	}

	return containsPaint(style)
}

// relayoutSubtreeReason names the flow the style leaves, or an empty string
// when the style keeps the box in the normal flow.
func relayoutSubtreeReason(style *ResolvedStyle) string {
	if style == nil {
		return ""
	}

	switch {
	case style.Float != cssDisplayNone:
		return "the subtree holds a float"
	case style.Position == positionAbsolute || style.Position == positionFixed:
		return relayoutOutOfFlowReason
	case len(style.positioning().AnchorNames) > 0 || style.positioning().PositionAnchor != "":
		return "the subtree holds an anchored element"
	case style.fragmentation().FlowInto != "" || style.fragmentation().FlowFrom != "":
		return "the subtree holds a named flow"
	}

	return ""
}

// checkRelayoutAnchors rejects a document that anchors a box outside the
// patched subtree: that box sits where its anchor sits, so a patch that
// moved the anchor would leave it stale. When the placement has already been
// checked and contains no anchored boxes, the walk is skipped in O(1).
func checkRelayoutAnchors(prev *Result, patched *box) error {
	if prev.anchorsKnown && !prev.hasAnchors {
		return nil
	}

	root := prev.boxTreeRoot()
	foundAny := false
	foundOutside := false

	var walk func(boxNode *box, insidePatched bool)

	walk = func(boxNode *box, insidePatched bool) {
		if boxNode == nil || foundOutside {
			return
		}

		inSubtree := insidePatched || boxNode == patched
		if boxNode.style != nil && boxNode.style.positioning().PositionAnchor != "" {
			foundAny = true
			if !inSubtree {
				foundOutside = true

				return
			}
		}

		for _, child := range boxNode.children {
			walk(child, inSubtree)
			if foundOutside {
				return
			}
		}

		for _, row := range boxNode.rows {
			for _, cell := range row {
				walk(cell, inSubtree)
				if foundOutside {
					return
				}
			}
		}
	}

	walk(root, false)

	if !foundOutside {
		prev.anchorsKnown = true
		prev.hasAnchors = foundAny

		return nil
	}

	prev.anchorsKnown = true
	prev.hasAnchors = true

	return fmt.Errorf("%w: an anchored box sits outside the subtree", errSubtreeNotSplicable)
}

// maxSubtreeStyleStores bounds the pooled subtree style stores: up to two
// entries per recently patched document. maxSubtreeStyleStoreChunks bounds one
// entry: four chunks hold 8+16+32+64 style cores, 60 KiB on 64-bit targets
// plus optional groups. maxSubtreeStyleStoreInternLen bounds the intern map:
// a pathological document could otherwise grow one pooled store's buckets
// without bound and the pool slot would pin them. A store past either bound
// is rejected from the pool, transferring its chunk backings to the containing
// result so they are recycled when the result finishes rather than pinned in
// the global pool or prematurely cleared while live styles still reference them;
// the next patch simply rents fresh.
const (
	maxSubtreeStyleStores         = 2
	maxSubtreeStyleStoreChunks    = 4
	maxSubtreeStyleStoreInternLen = 1024
)

// subtreeStyleDocTag identifies the document a pooled style store resolved:
// the document root and the stylesheet list. The addresses are kept as
// integers so the tag never pins the document or its sheets. A reused
// address can only waste sharing, never share wrongly, because
// styleStore.append verifies every record with styleInternEqual before it
// shares one.
//
// The root and every sheet are identified by weak pointers plus the sheet's
// rule count, never by raw addresses: a freed object's address can be reused
// by a different document (ABA), while a weak pointer to a collected object
// never compares equal to a pointer to a new one. Because the tag holds a
// slice it is compared with equal, not ==.
type subtreeStyleDocTag struct {
	root          weak.Pointer[html.Node]
	sheets        []subtreeSheetTag
	width, height float64
	media         string
}

// subtreeSheetTag identifies one stylesheet of the tagged document.
type subtreeSheetTag struct {
	sheet weak.Pointer[css.Stylesheet]
	rules int
}

// equal reports whether two tags name the same document and viewport.
func (tag subtreeStyleDocTag) equal(other subtreeStyleDocTag) bool {
	return tag.root == other.root && tag.width == other.width && tag.height == other.height &&
		tag.media == other.media && slices.Equal(tag.sheets, other.sheets)
}

// pooledSubtreeStyleStore is one retained resolution store with the document
// tag it resolved.
type pooledSubtreeStyleStore struct {
	tag   subtreeStyleDocTag
	store *styleStore
}

// subtreeStyleStorePool is a bounded process-wide free list of subtree
// resolution stores. Entries leave the pool on rent and re-enter on put, so
// one store is never resolved into from two goroutines at once.
type subtreeStyleStorePool struct {
	mu      sync.Mutex
	entries []pooledSubtreeStyleStore
}

var subtreeStyleStores = &subtreeStyleStorePool{}

// subtreeStyleDocTagOf tags the document a patch resolves. Hover state is
// deliberately not part of the tag: a state change only appends records for
// styles that differ, while identical styles keep sharing the pooled ones.
func subtreeStyleDocTagOf(prev *Result, opts Options) subtreeStyleDocTag {
	tag := subtreeStyleDocTag{}

	if prev != nil {
		if root := prev.documentRootNode(); root != nil {
			tag.root = weak.Make(root)
		}
	}

	tag.sheets = make([]subtreeSheetTag, len(opts.Sheets))
	for i, sheet := range opts.Sheets {
		if sheet != nil {
			tag.sheets[i] = subtreeSheetTag{sheet: weak.Make(sheet), rules: len(sheet.Rules)}
		}
	}

	tag.width = opts.Width
	tag.height = opts.Height
	tag.media = opts.Media

	return tag
}

// rentSubtreeStyleStore returns the pooled store that resolved tag, or a
// fresh store when no entry matches. A match keeps the entry's chunks and
// its intern map, so a repeated patch shares records instead of appending
// fresh ones; a mismatch rents empty, because another document's intern map
// must never be consulted.
func rentSubtreeStyleStore(tag subtreeStyleDocTag) *styleStore {
	subtreeStyleStores.mu.Lock()
	defer subtreeStyleStores.mu.Unlock()

	for index := range subtreeStyleStores.entries {
		if !subtreeStyleStores.entries[index].tag.equal(tag) {
			continue
		}

		store := subtreeStyleStores.entries[index].store
		subtreeStyleStores.entries = slices.Delete(subtreeStyleStores.entries, index, index+1)

		if store == nil {
			break
		}

		return store
	}

	return &styleStore{}
}

// putSubtreeStyleStore returns a store to the pool after a patch resolved
// into it. The candidate scratch is cleared so the next rent starts clean;
// the chunks and the intern map stay, because the live result still points
// into them and the next patch for the same document shares them by
// appending only, never by overwriting. A store past the chunk or intern
// bound, a store whose tag carries no document root to match cheaply, or
// a pool that is full, drops the store instead of retaining it. When dropped,
// its chunks transfer to prev so they are recycled when the result finishes
// rather than cleared immediately while live styles still reference them.
func putSubtreeStyleStore(prev *Result, tag subtreeStyleDocTag, store *styleStore) {
	if store == nil {
		return
	}

	// Without a document address the tag equality cannot identify the
	// document cheaply, so the store is not pooled. Rent keeps the existing
	// tag equality and never consults another document's intern map.
	if tag.root == (weak.Pointer[html.Node]{}) {
		dropSubtreeStyleStore(prev, store)

		return
	}

	store.candidate = ResolvedStyle{}

	if subtreeStoreRejected(store) {
		dropSubtreeStyleStore(prev, store)

		return
	}

	subtreeStyleStores.mu.Lock()
	defer subtreeStyleStores.mu.Unlock()

	for index := range subtreeStyleStores.entries {
		if subtreeStyleStores.entries[index].tag.equal(tag) {
			subtreeStyleStores.entries[index].store = store

			return
		}
	}

	if len(subtreeStyleStores.entries) >= maxSubtreeStyleStores {
		subtreeStyleStores.entries = slices.Delete(subtreeStyleStores.entries, 0, 1)
	}

	subtreeStyleStores.entries = append(subtreeStyleStores.entries, pooledSubtreeStyleStore{tag: tag, store: store})
}

// subtreeStoreRejected reports whether a store outgrew the chunk or intern
// bound the pool keeps.
func subtreeStoreRejected(store *styleStore) bool {
	if len(store.chunks) > maxSubtreeStyleStoreChunks ||
		len(store.intern) > maxSubtreeStyleStoreInternLen ||
		len(store.memo.entries) > maxSubtreeStyleStoreInternLen {
		return true
	}

	total := 0

	for _, bucket := range store.intern {
		total += len(bucket)
		if total > maxSubtreeStyleStoreInternLen {
			return true
		}
	}

	return false
}

// dropSubtreeStyleStore hands the store's chunks to prev so they recycle with
// the result, then clears the references the pool would reuse.
func dropSubtreeStyleStore(prev *Result, store *styleStore) {
	if prev == nil {
		return
	}

	prev.storeChunks = append(prev.storeChunks, store.chunks...)
	store.chunks = nil
	store.intern = nil
	store.memo = styleResolutionMemo{entries: nil, disabled: false}
}

// resolveSubtreeStylesPooled resolves the styles of node's subtree into the
// pooled store. It mirrors resolveStylesForSubtree in style_subtree.go, which
// builds a fresh styleStore per call; the walk is repeated here because the
// store must come from the pool on this file's patch path. Keep the two walks
// in sync: every element goes through subtreeNodeStyle, text nodes are
// skipped, and cancellation is polled every 64 visits.
func resolveSubtreeStylesPooled(
	ctx context.Context,
	styleCtx *styleContext,
	node *html.Node,
	parent *ResolvedStyle,
	store *styleStore,
	out map[*html.Node]*ResolvedStyle,
) error {
	if styleCtx == nil || node == nil || store == nil {
		return nil
	}

	visited := 0

	var walk func(elem *html.Node, inherited *ResolvedStyle) error

	walk = func(elem *html.Node, inherited *ResolvedStyle) error {
		visited++

		if visited&63 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("layout: style subtree: %w", err)
			}
		}

		sty := subtreeNodeStyle(elem, styleCtx, inherited, store)
		if out != nil && sty != nil {
			out[elem] = sty
		}

		for _, child := range elem.Children {
			if child.Type == html.TextNode {
				continue
			}

			if err := walk(child, sty); err != nil {
				return err
			}
		}

		return nil
	}

	return walk(node, parent)
}

// relayoutSubtreeStyles resolves the styles of the patched subtree and hands
// back the map the fresh engine reads. The subtree inherits from the style
// its parent box carries, and rem lengths resolve against the root's used
// font size, so the branch comes out with the same values a full cascade
// would give it. The pass rents a pooled styleStore for the document, so a
// repeated patch shares already interned records instead of appending fresh
// ones.
func relayoutSubtreeStyles(
	ctx context.Context, prev *Result, target *relayoutTarget, node *html.Node, opts Options,
) (map[*html.Node]*ResolvedStyle, error) {
	styleCtx := &styleContext{
		ctx:                ctx,
		sheets:             opts.Sheets,
		properties:         registeredProperties(opts.Sheets),
		media:              opts.Media,
		viewportW:          opts.Width,
		viewportH:          opts.Height,
		printLinkUnderline: opts.PrintLinkUnderline,
		state:              opts.State,
	}
	defer styleCtx.releaseMatchCache()

	parent := relayoutParentStyle(prev, target)
	remBase := relayoutRemBase(prev)

	// Rem lengths resolve against the root's used font size, the assignment
	// resolveStylesForSubtree makes for its own pass.
	if remBase > 0 {
		styleCtx.remBase = remBase
	}

	// The pooled store carries the chunks and the intern map of the last
	// patch for this document, so a repeated hover patch shares its records
	// through styleStore.append instead of appending fresh copies.
	tag := subtreeStyleDocTagOf(prev, opts)
	store := rentSubtreeStyleStore(tag)
	styleCtx.memo = store.memo
	styles := make(map[*html.Node]*ResolvedStyle)

	// A failed pass is dropped, never pooled: only a complete pass owns
	// records the next patch may share.
	if err := resolveSubtreeStylesPooled(ctx, styleCtx, node, parent, store, styles); err != nil {
		return nil, err
	}

	store.memo = styleCtx.memo

	if len(styles) == 0 {
		return nil, fmt.Errorf("%w: the subtree pass resolved no styles", errSubtreeNotSplicable)
	}

	relayoutTextStyles(styles)

	// The engine reads the styles of the ancestors when it walks up the tree
	// for the containing block of an out-of-flow child, so the kept styles of
	// the boxes above the subtree join the map.
	for _, ancestor := range target.ancestors {
		if ancestor.node == nil || ancestor.style == nil {
			continue
		}

		if _, ok := styles[ancestor.node]; !ok {
			styles[ancestor.node] = ancestor.style
		}
	}

	putSubtreeStyleStore(prev, tag, store)

	return styles, nil
}

// relayoutParentStyle returns the style the patched element inherits from. That
// is not the style of the parent box when an element without a box lies between
// the two: an inline element around a block, or display: contents.
func relayoutParentStyle(prev *Result, target *relayoutTarget) *ResolvedStyle {
	if target.parent == nil || target.parent.node == nil || target.parent.style == nil {
		return nil
	}

	if up := target.box.node.Parent; up != nil && up != target.parent.node {
		if style := prev.styles[up]; style != nil {
			return style
		}
	}

	if target.parent.node.Name == documentNodeName {
		return nil
	}

	return target.parent.style
}

// relayoutRemBase returns the used font size of the root element, the base
// rem lengths resolve against. Zero means the document has no root element,
// and the cascade then uses the initial medium size.
func relayoutRemBase(prev *Result) float64 {
	for _, boxNode := range prev.boxes {
		if boxNode == nil || boxNode.node == nil || boxNode.style == nil {
			continue
		}

		if boxNode.node.Name == htmlRootName && boxNode.style.FontSize > 0 {
			return boxNode.style.FontSize
		}
	}

	return 0
}

// relayoutTextStyles gives every text node of the subtree the style of its
// parent element, the way the document cascade does.
func relayoutTextStyles(styles map[*html.Node]*ResolvedStyle) {
	for node, style := range styles {
		if node == nil || node.Type != html.ElementNode {
			continue
		}

		for _, child := range node.Children {
			if child.Type != html.TextNode {
				continue
			}

			if _, ok := styles[child]; !ok {
				styles[child] = style
			}
		}
	}
}

// relayoutEngine builds the fresh engine that lays out the subtree. The
// operation counter continues past the operations the kept result already
// carries, so the patched operations keep their own identity.
func relayoutEngine(
	ctx context.Context, prev *Result, opts Options, styles map[*html.Node]*ResolvedStyle,
) (*engine, error) {
	faces, err := pdf.LoadDefaultFaces()
	if err != nil {
		return nil, fmt.Errorf("layout: load default faces: %w", err)
	}

	if opts.Faces != nil {
		faces = opts.Faces
	}

	font := opts.Font
	if font == nil {
		font = faces.Regular
	}

	eng := newEngine(ctx, opts, faces, font, styles, nil, nil)
	eng.isSubtree = true
	eng.inheritedFlexOverrides = prev.flexOverrides
	eng.nextOpID = seedOpIDHighWater(prev) + 1

	return eng, nil
}

// relayoutMaxOpID returns the highest operation identity the kept result
// carries.
func relayoutMaxOpID(ops []Op) uint64 {
	var maxID uint64

	for index := range ops {
		if ops[index].ID > maxID {
			maxID = ops[index].ID
		}
	}

	return maxID
}

// relayoutBuild lays the subtree out and returns its new box. The build
// starts at the place the old box held, so the operations land where the
// operations they replace stood.
func relayoutBuild(
	eng *engine, prev *Result, target *relayoutTarget, node *html.Node, opts Options,
) (*box, error) {
	// A standalone build never sees the margins its parent applies: the
	// parent puts the border box at its margin edge and sizes the next
	// sibling or the container from the margin box. A changed margin
	// therefore leaves the rebuilt box where it was while its neighbours
	// and its holder must move, so the change reports as a size change and
	// the escalation re-lays the holder out instead.
	if relayoutMarginsChanged(prev, target.box, node, eng.styles[node]) {
		return nil, fmt.Errorf(
			"%w: the element's margins changed, so its parent must place it again", errSubtreeResized,
		)
	}

	availW, posX, posY := relayoutOrigin(eng, target, opts)

	viewportFixed, err := relayoutEnterAncestorPaint(eng, prev, target)
	if err != nil {
		return nil, err
	}

	overridden, moved := eng.relayoutTopMargins(prev, node)
	if moved {
		return nil, fmt.Errorf(
			"%w: the margins passing through the element changed, so its parent must place it again", errSubtreeResized,
		)
	}

	assigned, ok := eng.relayoutParentMargins(prev, target.box, node, relayoutBlockSizeOverride(eng, target))
	if !ok {
		return nil, fmt.Errorf(
			"%w: the element became empty or stopped being empty, so its parent must place it again", errSubtreeResized,
		)
	}

	newBox := eng.buildWithStyle(node, assigned, availW, posX, posY)
	eng.popStyleOverrides(overridden)

	if eng.err != nil {
		return nil, eng.err
	}

	if newBox == nil {
		return nil, fmt.Errorf("%w: the element placed no box", errElementNotPlaced)
	}

	// The deferred backgrounds and borders of the subtree merge here. The
	// merge is scoped to the subtree's own operation window, and it remaps
	// the ranges of the boxes it placed.
	eng.finalizeChrome(newBox)

	if err := relayoutPlaceSeqs(eng, prev, target, newBox); err != nil {
		return nil, err
	}

	if viewportFixed {
		eng.markOpsFixed(0, len(eng.ops)-1)
	}

	relayoutKeepStickyIDs(eng, prev, target, newBox)
	relayoutApplyDocumentColor(eng, prev, node)
	relayoutApplyAncestorClip(eng, target, newBox)

	if eng.needsXformStamp {
		propagatePerspective(newBox)
		stampBoxTransforms(newBox, IdentityMatrix(), eng.ops, opts.Media)
	}

	if !relayoutSamePlace(newBox, target.box) && !relayoutOutOfFlowSpliceOK(target, newBox) {
		return nil, relayoutResizedError(newBox, target.box)
	}

	return newBox, nil
}

// relayoutOutOfFlowSpliceOK reports whether a moved or resized out-of-flow
// position:absolute block box can splice in place without escalating to its
// parent. Because an absolutely positioned box does not participate in normal,
// flex, or grid flow, changing its offset or size cannot move any sibling or
// change its parent's intrinsic size as long as the parent is not a scroll
// container whose scroll extent depends on it.
func relayoutOutOfFlowSpliceOK(target *relayoutTarget, newBox *box) bool {
	if target == nil || target.box == nil || newBox == nil {
		return false
	}

	if target.box.kind != boxKindBlock || newBox.kind != boxKindBlock {
		return false
	}

	if target.box.style == nil || newBox.style == nil {
		return false
	}

	if target.box.style.Position != positionAbsolute || newBox.style.Position != positionAbsolute {
		return false
	}

	if target.parent != nil && target.parent.style != nil {
		ov := target.parent.style.Overflow
		if ov == "auto" || ov == "scroll" {
			return false
		}
	}

	return true
}

// relayoutBlockSizeOverride returns the style the subtree build carries when
// the containing block assigned the element's used block size, or nil when
// the element's own style decides it.
//
// A flex container sizes its items before they are built: a column item gets
// the flex-used main size and a stretched row item gets the line's cross
// size, which the container writes into the item's style. The standalone
// build has no parent flex pass to repeat that, so the retained height is
// installed as a definite size. The override is the one the flex pass writes:
// the block size and the max block size in the box's own sizing, so a taller
// content still overflows the assigned box instead of growing it.
func relayoutBlockSizeOverride(eng *engine, target *relayoutTarget) *ResolvedStyle {
	if target == nil || target.box == nil || target.box.node == nil {
		return nil
	}

	fresh := eng.styles[target.box.node]
	if fresh == nil {
		return nil
	}

	height, ok := relayoutAssignedBlockSize(eng, target, fresh)
	if !ok {
		return nil
	}

	override := *fresh
	eng.forceFlexItemCrossSize(&override, height)

	return &override
}

// relayoutAssignedBlockSize returns the block size the containing block
// assigned the element, when the element's own cascade leaves the size auto.
//
// The kept style carries the fingerprint of that assignment: the flex pass
// writes the used border-box height into both Height and MaxHeight and
// clears both percentages, a pair the cascade does not produce on its own.
// The parent must be the formatting context that assigns it: a column flex
// container with a definite content height, or a row flex container whose
// align stretch applies to the item.
//
// A content-sized element keeps no such fingerprint, and a flex item in an
// indefinite column keeps the size its content chose, so both still fail the
// size check when their content changes.
func relayoutAssignedBlockSize(
	eng *engine, target *relayoutTarget, fresh *ResolvedStyle,
) (float64, bool) {
	if target.parent == nil || target.parent.style == nil || fresh == nil {
		return 0, false
	}

	// The element's own cascade decides the size when it names one. The
	// guard keeps its power over a class that changes that size.
	if fresh.Height >= 0 || fresh.HeightPercent >= 0 {
		return 0, false
	}

	if !relayoutFlexAssignedHeight(target.box.style) {
		return 0, false
	}

	if !relayoutFlexAssignsBlockSize(eng, target, fresh) {
		return 0, false
	}

	return target.box.height, true
}

// relayoutFlexAssignedHeight reports whether style carries the block size a
// flex container assigned an item. forceFlexItemCrossSize writes the used
// border-box height into Height and MaxHeight and clears both percentages.
func relayoutFlexAssignedHeight(style *ResolvedStyle) bool {
	if style == nil || style.Height < 0 || style.geometry().MaxHeight < 0 {
		return false
	}

	if style.HeightPercent >= 0 || style.geometry().MaxHeightPercent >= 0 {
		return false
	}

	return relayoutNear(style.Height, style.geometry().MaxHeight)
}

// relayoutFlexAssignsBlockSize reports whether the parent flex container
// assigned the item's used block size. The assignment is expressed on the
// physical block axis, so a vertical writing mode keeps the full layout.
func relayoutFlexAssignsBlockSize(
	eng *engine, target *relayoutTarget, fresh *ResolvedStyle,
) bool {
	parentStyle := target.parent.style

	if isVerticalWritingMode(parentStyle.positioning().WritingMode) || isVerticalWritingMode(fresh.positioning().WritingMode) {
		return false
	}

	if parentStyle.Display != displayFlex && parentStyle.Display != displayInlineFlex {
		return false
	}

	switch relayoutFlexDirection(parentStyle) {
	case fxRow, fxRowRev:
		// The line's cross size is the item's used block size, whatever the
		// item's content measures.
		return flexItemCrossStretchNode(target.box.node, parentStyle, fresh)
	case fxCol, fxColRev:
		// The flex main size is definite only when the container's content
		// height is and the retained line consumed it. A content-sized
		// column, or one that leaves free space, keeps every item at its
		// content height, so the check must not claim an assignment there.
		return relayoutFlexColumnFilled(eng, target.parent)
	}

	return false
}

// relayoutFlexColumnFilled reports whether the retained column consumed its
// definite content height with flex sizing. When the items leave free space,
// no grow or shrink ran and every used main size is the item's content-based
// base, so the kept height is not an assignment and the size check keeps its
// power. Wrapped lines have per-line free space the sum does not expose, so
// they keep the full layout.
func relayoutFlexColumnFilled(eng *engine, parent *box) bool {
	if parent.style.flex().FlexWrap == fxWrap || parent.style.flex().FlexWrap == fxWrapRev {
		return false
	}

	contentH := resolveFlexColumnContentHeight(parent.style, eng)
	if contentH < 0 {
		return false
	}

	used := 0.0
	items := 0

	for _, child := range parent.children {
		if child == nil || child.style == nil {
			continue
		}

		if child.style.Position == positionAbsolute || child.style.Position == positionFixed {
			continue
		}

		used += child.height + eng.scalePt(child.style.MarginTop) + eng.scalePt(child.style.MarginBottom)
		items++
	}

	if items == 0 {
		return false
	}

	rowGap, _ := eng.styleGaps(parent.style)
	used += rowGap * float64(items-1)

	return relayoutNear(used, contentH)
}

// relayoutFlexDirection returns the container's main axis, applying the
// initial row direction when the declaration is absent.
func relayoutFlexDirection(style *ResolvedStyle) string {
	if style.flex().FlexDirection == "" {
		return fxRow
	}

	return style.flex().FlexDirection
}

// relayoutOrigin returns the width the element is laid out in, the x it is
// placed at, and the y it is placed at.
//
// The element keeps the box it had, so the kept box gives the place the
// parent gave it: a grid item is placed in its own track and a flex item in
// its own line, not in the whole holding box.
//
// The engine puts the border box at the origin plus the element's left
// margin, and it takes both margins off the width it is given. The origin is
// therefore the kept origin minus the left margin, and the width is the
// kept width plus both margins.
func relayoutOrigin(eng *engine, target *relayoutTarget, opts Options) (float64, float64, float64) {
	if target != nil && target.box != nil && target.box.node != nil {
		if fresh := eng.styles[target.box.node]; fresh != nil && fresh.Position == positionAbsolute {
			return relayoutAbsOrigin(eng, target, target.box.node, opts)
		}
	}

	posY := target.box.y

	kept := target.box
	if kept.style == nil {
		return opts.Width, kept.x, posY
	}

	marginL := eng.scalePt(kept.style.MarginLeft)
	marginR := eng.scalePt(kept.style.MarginRight)

	return relayoutAvailableWidth(eng, kept, marginL, marginR), kept.x - marginL, posY
}

// relayoutAbsOrigin returns the containing block padding box (availW, cbX, cbY)
// for a standalone position:absolute subtree relayout and seeds absCBHeights so
// buildOutOfFlow resolves left/top/right/bottom identically to a full layout.
func relayoutAbsOrigin(
	eng *engine, target *relayoutTarget, node *html.Node, opts Options,
) (float64, float64, float64) {
	for i := len(target.ancestors) - 1; i >= 0; i-- {
		cb := target.ancestors[i]
		if cb == nil || cb.style == nil || !establishesAbsCBPtr(cb.style) {
			continue
		}

		b := cb.style.borders()
		bl := eng.scalePt(borderLayoutWidth(cb.style, b.BorderLeft))
		br := eng.scalePt(borderLayoutWidth(cb.style, b.BorderRight))
		bt := eng.scalePt(borderLayoutWidth(cb.style, b.BorderTop))
		bb := eng.scalePt(borderLayoutWidth(cb.style, b.BorderBottom))
		cbW := max(cb.w-bl-br, 0)
		cbH := max(cb.height-bt-bb, 0)

		if eng.absCBHeights == nil {
			eng.absCBHeights = make(map[*html.Node]float64, 1)
		}

		eng.absCBHeights[node] = cbH

		return cbW, cb.x + bl, cb.y + bt
	}

	if eng.absCBHeights == nil {
		eng.absCBHeights = make(map[*html.Node]float64, 1)
	}

	eng.absCBHeights[node] = opts.Height

	return opts.Width, 0, 0
}

// relayoutAvailableWidth returns the width the element is laid out in.
//
// The element keeps the width it had, so the width the parent gave it comes
// from the kept box. An auto width takes the kept border-box width plus the
// margins the engine takes off it, and a percentage width takes the width
// the kept content width was a percentage of.
func relayoutAvailableWidth(eng *engine, kept *box, marginL, marginR float64) float64 {
	pct := kept.style.WidthPercent
	if pct <= 0 {
		return kept.w + marginL + marginR
	}

	contentW := kept.w
	if kept.style.geometry().BoxSizing != borderBox {
		contentW -= kept.style.horizontalChrome(eng)
	}

	if contentW < 0 {
		contentW = 0
	}

	return contentW * oneHundred / pct
}

// relayoutSameBox reports whether two boxes sit at the same place with the
// same size.
func relayoutSameBox(left, right *box) bool {
	if left == nil || right == nil {
		return false
	}

	return relayoutNear(left.x, right.x) && relayoutNear(left.y, right.y) &&
		relayoutNear(left.w, right.w) && relayoutNear(left.height, right.height) &&
		sameStrut(left.escapeBottom, right.escapeBottom)
}

// relayoutSamePlace reports whether a rebuilt subtree keeps the place of the
// kept one. A table is rebuilt and spliced whole, so its columns and rows may
// move inside an unmoved border box: nothing outside the table reads them.
// The rebuild had only the kept width as its room, so a table that wants more or
// less of it now has to be placed by its parent.
func relayoutSamePlace(newBox, kept *box) bool {
	if newBox == nil || kept == nil || (newBox.kind == boxKindTable) != (kept.kind == boxKindTable) ||
		newBox.squeeze != kept.squeeze {
		return false
	}

	return relayoutSameBox(newBox, kept)
}

// relayoutResizedError says what about the rebuilt box no longer fits the place
// of the kept one.
func relayoutResizedError(newBox, kept *box) error {
	if relayoutNear(newBox.w, kept.w) && relayoutNear(newBox.height, kept.height) &&
		relayoutNear(newBox.x, kept.x) && relayoutNear(newBox.y, kept.y) {
		return fmt.Errorf(
			"%w: the border box stays, but its type, the margin that passes through its bottom edge or the width it wants changed",
			errSubtreeResized,
		)
	}

	return fmt.Errorf(
		"%w: the element is %gx%g at (%g, %g), the patch makes it %gx%g at (%g, %g)",
		errSubtreeResized,
		kept.w, kept.height, kept.x, kept.y,
		newBox.w, newBox.height, newBox.x, newBox.y,
	)
}

// relayoutNear reports whether two lengths are the same length.
func relayoutNear(left, right float64) bool {
	diff := left - right
	if diff < 0 {
		diff = -diff
	}

	return diff <= relayoutEpsilon
}

// relayoutPaintOnlyWindow reports whether a freshly built subtree can replace
// the old one by overwriting the operation window alone. The check is
// deliberately conservative: it requires the operation count, every box's
// geometry and child shape, the pagination inputs PageBreaks reads, and every
// paint-order key to stay the same. A false result only sends the splice down
// the allocating path, which is always correct.
func relayoutPaintOnlyWindow(
	prev *Result, target *relayoutTarget, newBox *box, start, oldCount int, newOps []Op, scale float64,
) bool {
	if len(newOps) != oldCount {
		return false
	}

	if !sameBoxGeometry(target.box, newBox) {
		return false
	}

	if !sameBoxPaintInputs(target.box, newBox, start) {
		return false
	}

	if !sameDescendantText(target.box, newBox) {
		return false
	}

	scroll := stickyScrollAbove(target, scale)
	if !sameStickyConstraints(target.box, newBox, scroll, scroll) {
		return false
	}

	return samePaintOnlyOpWindow(prev.Ops[start:start+oldCount], newOps)
}

// sameDescendantText reports whether every box below the two roots holds the
// same text. A paint-only patch refreshes the reused box text of the patched
// element and its ancestors only, so a changed descendant needs the splice that
// refreshes the subtree. The caller has matched the two box shapes.
func sameDescendantText(left, right *box) bool {
	if left == nil || right == nil {
		return left == right
	}

	for index := range left.children {
		before, after := left.children[index], right.children[index]
		if before != nil && after != nil && before.node != nil && after.node != nil &&
			before.node != after.node && before.node.TextContent() != after.node.TextContent() {
			return false
		}

		if !sameDescendantText(before, after) {
			return false
		}
	}

	return true
}

// sameBoxGeometry compares the placed geometry of two box subtrees: the border
// box, the margin and padding the display reports, the child count, and the
// row and cell counts. Other styles and text are not compared;
// sameBoxPaintInputs carries the inputs that can change paint order,
// ownership, or pagination without moving a box.
func sameBoxGeometry(left, right *box) bool {
	if left == nil || right == nil {
		return left == right
	}

	if !sameBoxRect(left, right) || !sameBoxSpacing(left, right) {
		return false
	}

	if len(left.children) != len(right.children) || !sameRowShapes(left, right) {
		return false
	}

	for index := range left.children {
		if !sameBoxGeometry(left.children[index], right.children[index]) {
			return false
		}
	}

	return true
}

// sameBoxRect compares the placed border box coordinates.
func sameBoxRect(left, right *box) bool {
	return relayoutNear(left.x, right.x) && relayoutNear(left.y, right.y) &&
		relayoutNear(left.w, right.w) && relayoutNear(left.height, right.height) &&
		sameStrut(left.escapeBottom, right.escapeBottom)
}

// sameBoxSpacing compares the margin and padding the public box reports. A
// margin or padding that changes without moving the border box leaves every
// operation where it was, but the reported spacing is no longer the kept one,
// so the kept display boxes cannot be reused as they are.
func sameBoxSpacing(left, right *box) bool {
	if left.style == nil || right.style == nil {
		return left.style == right.style
	}

	return spacingStyle(left) == spacingStyle(right) || !spacingDiffers(spacingStyle(left), spacingStyle(right))
}

// sameRowShapes compares the row count and each row's cell count.
func sameRowShapes(left, right *box) bool {
	if len(left.rows) != len(right.rows) {
		return false
	}

	for index := range left.rows {
		if len(left.rows[index]) != len(right.rows[index]) {
			return false
		}
	}

	return true
}

// sameBoxPaintInputs compares the subtree inputs that can change owners, paint
// order, or page breaks without changing a box's geometry: the box kind, the
// operation range of every box, the break-relevant style fields, the heading
// tag, and the table row metadata. Operation ranges are compared relative to
// shift because the fresh engine numbers its operations from zero.
func sameBoxPaintInputs(left, right *box, shift int) bool {
	if left == nil || right == nil {
		return left == right
	}

	if !sameBoxKindUntransformed(left, right) ||
		!sameBoxOpWindow(left, right, shift) ||
		!sameBreakStyle(left.style, right.style) ||
		!sameBreakNode(left.node, right.node) ||
		!sameRowBreakMetadata(left, right, shift) {
		return false
	}

	for index := range left.children {
		if !sameBoxPaintInputs(left.children[index], right.children[index], shift) {
			return false
		}
	}

	return true
}

// sameBoxKindUntransformed reports whether two boxes share a kind and neither
// carries a transform. A box with a transform (offset-path included) keeps no
// paint-only shortcut: the splice reuses the old box metadata, and the matrix
// on it would stay at the old value while the operations move.
func sameBoxKindUntransformed(left, right *box) bool {
	return left.kind == right.kind && !boxCarriesTransform(left) && !boxCarriesTransform(right)
}

// boxCarriesTransform reports whether the box has a transform of any kind.
func boxCarriesTransform(boxNode *box) bool {
	return boxNode.style != nil && (boxNode.style.effects().HasTransform || boxNode.style.effects().HasTransform3D)
}

// sameBoxOpWindow compares one box's operation range after rebasing the old
// range from the committed window to the fresh subtree's local numbering. An
// empty range on one side must be empty on the other.
func sameBoxOpWindow(left, right *box, shift int) bool {
	leftEmpty := left.opEnd < left.opStart
	rightEmpty := right.opEnd < right.opStart

	if leftEmpty || rightEmpty {
		return leftEmpty == rightEmpty
	}

	return left.opStart-shift == right.opStart && left.opEnd-shift == right.opEnd
}

// sameRowBreakMetadata compares the table row tops and heights PageBreaks
// reads, plus the operation ranges of the row's cells.
func sameRowBreakMetadata(left, right *box, shift int) bool {
	if !sameRowExtents(left, right) {
		return false
	}

	return sameRowCellOpWindows(left, right, shift)
}

// sameRowExtents compares the row tops and heights PageBreaks reads.
func sameRowExtents(left, right *box) bool {
	if len(left.rowTops) != len(right.rowTops) || len(left.rowHeights) != len(right.rowHeights) {
		return false
	}

	for index := range left.rowTops {
		if left.rowTops[index] != right.rowTops[index] ||
			left.rowHeights[index] != right.rowHeights[index] {
			return false
		}
	}

	return true
}

// sameRowCellOpWindows compares the operation ranges of every row's cells.
func sameRowCellOpWindows(left, right *box, shift int) bool {
	if len(left.rows) != len(right.rows) {
		return false
	}

	for rowIndex := range left.rows {
		if len(left.rows[rowIndex]) != len(right.rows[rowIndex]) {
			return false
		}

		for cellIndex := range left.rows[rowIndex] {
			leftCell, rightCell := left.rows[rowIndex][cellIndex], right.rows[rowIndex][cellIndex]

			if leftCell == nil || rightCell == nil {
				if leftCell != rightCell {
					return false
				}

				continue
			}

			if !sameBoxOpWindow(leftCell, rightCell, shift) {
				return false
			}
		}
	}

	return true
}

// samePaintOnlyOpWindow compares the operation window fields that decide
// pagination and paint order. A same-length window whose break fields and
// ordering keys match at every index leaves the maintained owners, order, and
// page breaks untouched. A blend group falls back because every build creates
// fresh group pointers.
func samePaintOnlyOpWindow(oldOps, newOps []Op) bool {
	if len(oldOps) != len(newOps) {
		return false
	}

	for index := range oldOps {
		if !sameBreakOp(&oldOps[index], &newOps[index]) {
			return false
		}

		if !samePaintOrderKey(&oldOps[index], &newOps[index]) {
			return false
		}
	}

	return true
}

// samePaintOrderKey compares the keys comparePaintOrder reads. The operations
// keep their indices, so equal keys at every index keep the previous order.
func samePaintOrderKey(left, right *Op) bool {
	if left.Group() != nil || right.Group() != nil {
		return false
	}

	if left.ZIndexSet != right.ZIndexSet {
		return false
	}

	if left.ZIndexSet && left.ZIndex != right.ZIndex {
		return false
	}

	if left.Positioned != right.Positioned {
		return false
	}

	return paintLayer(left) == paintLayer(right)
}

// relayoutApplyDocumentColor applies the document's color-adjust paint
// policy to the new operations. The subtree pass runs the policy with the
// subtree root, which is not the document root, so the policy is applied
// here with the root the document laid out.
func relayoutApplyDocumentColor(eng *engine, prev *Result, node *html.Node) {
	if node != nil && node.Name == htmlRootName {
		return
	}

	eng.applyColorAdjustPaintPolicy(prev.boxTreeRoot())
}

// relayoutApplyAncestorClip clips the new operations to the padding box of
// the ancestors that clip paint. The fresh engine knows the clips inside the
// subtree; the clips above it live in the kept result.
func relayoutApplyAncestorClip(eng *engine, target *relayoutTarget, newBox *box) {
	var clip *clipRect

	for _, ancestor := range target.ancestors {
		next := eng.computeBoxOverflowClip(ancestor, clip)
		clip = next
	}

	if clip == nil {
		return
	}

	recordAncestorClip(newBox, clip)

	if clip.empty() || len(eng.ops) == 0 {
		return
	}

	clipOpsRange(eng.ops, 0, len(eng.ops)-1, *clip)
}

// recordAncestorClip narrows the clip every box of a standalone build reports
// by the clip of the boxes above it.
func recordAncestorClip(boxNode *box, clip *clipRect) {
	own := *clip
	if boxNode.overflowClip != nil {
		own = intersectClip(*clip, *boxNode.overflowClip)
	}

	boxNode.overflowClip = &own

	for _, child := range boxNode.children {
		recordAncestorClip(child, clip)
	}
}

// relayoutWindow returns the operation range the element's box owned and the
// number of operations in it. An element that emitted no operation has no
// range to replace, so the place its operations would have taken is derived
// from its neighbours.
func relayoutWindow(prev *Result, target *relayoutTarget) (int, int, error) {
	boxNode := target.box

	if boxNode.opStart >= 0 && boxNode.opEnd >= boxNode.opStart && boxNode.opEnd < len(prev.Ops) {
		return boxNode.opStart, boxNode.opEnd - boxNode.opStart + 1, nil
	}

	start := relayoutInsertionIndex(prev, target)
	if start < 0 || start > len(prev.Ops) {
		return 0, 0, fmt.Errorf("%w: the element owns no operations", errSubtreeNotSplicable)
	}

	return start, 0, nil
}

// relayoutInsertionIndex returns the place the operations of an element that
// emitted none belong: in front of the next sibling that has operations, or
// behind the last operation of the box that holds it.
func relayoutInsertionIndex(prev *Result, target *relayoutTarget) int {
	parent := target.parent

	if parent != nil {
		for index, child := range parent.children {
			if child != target.box {
				continue
			}

			for _, next := range parent.children[index+1:] {
				if next.opEnd >= next.opStart && next.opStart >= 0 {
					return next.opStart
				}
			}

			break
		}
	}

	if parent != nil && parent.opEnd >= parent.opStart && parent.opEnd < len(prev.Ops) {
		return parent.opEnd + 1
	}

	return len(prev.Ops)
}

// relayoutSpliceOps replaces the operations of the old range with the new
// ones and shifts the tail. The result keeps its own operation list, so a
// display that holds the old one still reads the operations it had until the
// host copies the patch over.
func relayoutSpliceOps(prev *Result, start, oldCount int, newOps []Op) {
	ops := make([]Op, 0, len(prev.Ops)-oldCount+len(newOps))
	ops = append(ops, prev.Ops[:start]...)
	ops = append(ops, newOps...)
	ops = append(ops, prev.Ops[start+oldCount:]...)

	prev.Ops = ops
}

// relayoutSpliceOpsInPlace replaces the operations of the old range inside the
// result's own list: a splice that keeps the operation count overwrites the
// window, and one that changes the count slides the tail inside the spare
// capacity, so a batch does not copy the page-wide list once per patched
// element. A list that must grow past its capacity falls back to
// relayoutSpliceOps.
//
// Only a caller that owns prev exclusively may use it, the batch on its private
// clone. The single-element path keeps the allocating splice because the
// display the host still holds shares the result's operation backing.
func relayoutSpliceOpsInPlace(prev *Result, start, oldCount int, newOps []Op) {
	if ops, ok := spliceOpsInPlace(prev.Ops, start, oldCount, newOps); ok {
		prev.Ops = ops

		return
	}

	relayoutSpliceOps(prev, start, oldCount, newOps)
}

// spliceOpsInPlace returns ops with the window replaced inside its own backing
// and true, or nil and false when the backing would have to grow.
func spliceOpsInPlace(ops []Op, start, oldCount int, newOps []Op) ([]Op, bool) {
	if oldCount == len(newOps) {
		copy(ops[start:start+oldCount], newOps)

		return ops, true
	}

	oldLen := len(ops)

	newLen := oldLen - oldCount + len(newOps)
	if newLen > cap(ops) {
		return nil, false
	}

	ops = slices.Replace(ops, start, start+oldCount, newOps...)

	// A shrink leaves the dropped operations past the new end. Clear them so
	// their rare payloads do not stay reachable through the retained backing.
	if newLen < oldLen {
		clear(ops[newLen:oldLen])
	}

	return ops, true
}

// relayoutRebaseTree moves the operation ranges of a new box tree from the
// window the fresh engine used to the window the patched result uses.
// Table rows index the same cell boxes already visited through children.
func relayoutRebaseTree(boxNode *box, shift int) {
	if boxNode == nil {
		return
	}

	boxNode.opStart += shift
	boxNode.opEnd += shift

	for _, child := range boxNode.children {
		relayoutRebaseTree(child, shift)
	}
}

// relayoutSwapBox puts the new box where the old one stood.
func relayoutSwapBox(target *relayoutTarget, newBox *box) {
	if target.parent == nil {
		return
	}

	for index, child := range target.parent.children {
		if child == target.box {
			target.parent.children[index] = newBox

			return
		}
	}
}

// relayoutShiftRanges moves the operation ranges of the boxes outside the
// patched subtree. The ranges after the window shift by delta, and the ranges
// that cover the window grow or shrink with it.
func relayoutShiftRanges(root *box, patched *box, start, end, delta int) {
	var walk func(boxNode *box)

	walk = func(boxNode *box) {
		if boxNode == patched {
			return
		}

		shiftBoxRange(boxNode, start, end, delta)

		for _, child := range boxNode.children {
			walk(child)
		}
	}

	walk(root)
}

// shiftBoxRange moves one box's operation range over a splice: ranges after
// the replaced window shift by delta, and a range covering the window grows
// or shrinks with it. A box that starts inside the window takes the window
// start, the rule for an empty box sitting at the insertion point.
func shiftBoxRange(boxNode *box, start, end, delta int) {
	if boxNode.opEnd < boxNode.opStart || boxNode.opEnd < start {
		return
	}

	if boxNode.opStart > end {
		boxNode.opStart += delta
		boxNode.opEnd += delta

		return
	}

	if boxNode.opStart >= start {
		boxNode.opStart = start
	}

	boxNode.opEnd += delta
}

// unionChildRange widens a parent range over one child's range, the step the
// ancestor re-widening applies bottom-up.
func unionChildRange(boxNode, child *box) {
	if child.opEnd < child.opStart {
		return
	}

	if boxNode.opEnd < boxNode.opStart {
		boxNode.opStart, boxNode.opEnd = child.opStart, child.opEnd

		return
	}

	if child.opStart < boxNode.opStart {
		boxNode.opStart = child.opStart
	}

	if child.opEnd > boxNode.opEnd {
		boxNode.opEnd = child.opEnd
	}
}

// relayoutKeepBoxes rebuilds the flattened box list of the patched result.
func relayoutKeepBoxes(prev *Result) {
	boxes := make([]*box, 0)
	flattenBoxes(prev.boxTreeRoot(), &boxes)

	prev.boxes = boxes
}

// relayoutBoxListCapacity returns the length the flattened box list will have
// after one splice: the kept list, minus the boxes the old subtree contributed,
// plus the boxes the new subtree contributes.
func relayoutBoxListCapacity(prev *Result, oldBox, newBox *box) int {
	capacity := len(prev.boxes) - countBoxNodes(oldBox) + countBoxNodes(newBox)
	if capacity < 0 {
		return 0
	}

	return capacity
}

// countBoxNodes counts the boxes flattenBoxes appends for one subtree. Table
// cells hang off rows, which the flattened list does not follow, so the count
// walks children only.
func countBoxNodes(node *box) int {
	if node == nil {
		return 0
	}

	count := 1
	for _, child := range node.children {
		count += countBoxNodes(child)
	}

	return count
}

// relayoutKeepStyles writes the styles of the patched subtree into the kept
// style map, so the map and the box tree agree after the patch.
func relayoutKeepStyles(prev *Result, styles map[*html.Node]*ResolvedStyle) {
	if prev.styles == nil {
		prev.styles = make(map[*html.Node]*ResolvedStyle, len(styles))
		prev.stylesShared = false
	}

	for node, style := range styles {
		if style != nil && style.positioning().PositionAnchor != "" {
			prev.anchorsKnown = true
			prev.hasAnchors = true
		}
		if prev.stylesShared {
			if cur, ok := prev.styles[node]; ok && (cur == style || styleInternEqual(cur, style)) {
				continue
			}
			prev.styles = maps.Clone(prev.styles)
			prev.stylesShared = false
		}
		prev.styles[node] = style
	}
}

// relayoutSubtreeResult returns the patched subtree on its own: its
// operations and its boxes, with the box ranges pointing into that slice.
func relayoutSubtreeResult(
	prev *Result, newBox *box, start, count int, styles map[*html.Node]*ResolvedStyle,
) *Result {
	subRoot := rebaseBox(newBox, start)

	boxes := make([]*box, 0)
	flattenBoxes(subRoot, &boxes)

	return &Result{
		Ops:     prev.Ops[start : start+count],
		Width:   prev.Width,
		Height:  prev.Height,
		root:    subRoot,
		rootBox: subRoot,
		boxes:   boxes,
		styles:  styles,
	}
}

// rebaseBox copies one box subtree and shifts every operation range so the
// indices point into the sliced operation list of the subtree.
func rebaseBox(src *box, shift int) *box {
	if src == nil {
		return nil
	}

	clone := *src
	clone.children = nil
	clone.rows = nil
	clone.stickyPort = nil

	if src.opEnd >= src.opStart {
		clone.opStart = src.opStart - shift
		clone.opEnd = src.opEnd - shift
	}

	for _, child := range src.children {
		clone.children = append(clone.children, rebaseBox(child, shift))
	}

	for _, row := range src.rows {
		clonedRow := make([]*box, 0, len(row))

		for _, cell := range row {
			clonedRow = append(clonedRow, rebaseBox(cell, shift))
		}

		clone.rows = append(clone.rows, clonedRow)
	}

	clone.stickyPort = rebaseBox(src.stickyPort, shift)

	return &clone
}

// commitSubtreeSplice splices a freshly built subtree into prev: the new
// operations replace the old window, the new box takes the old box's place,
// and one fused walk shifts the later ranges, re-widens the ancestors, and
// rebuilds the flattened box list. The census and the operation identity
// high-water mark advance from the window alone, rescanning the page only
// when the removed window could have carried the maximum extent or the only
// fragment link. privateOps selects the in-place splice for a caller that owns
// prev exclusively, the batch on its clone. pos collects the placed position
// of the splice for the incremental owners update, or nil when the caller
// keeps no owners.
func commitSubtreeSplice(
	prev *Result, newBox *box, target *relayoutTarget,
	styles map[*html.Node]*ResolvedStyle, start, oldCount int, newOps []Op,
	privateOps bool, pos *splicePosition,
) {
	delta := len(newOps) - oldCount
	oldMax, oldFrag := censusOpsWindow(prev.Ops, start, oldCount)
	// The rebuilt list holds every kept box plus the new subtree in place of
	// the old one. The old box is still in the tree here, so both counts are
	// taken before the swap.
	boxCapacity := relayoutBoxListCapacity(prev, target.box, newBox)

	// A same-count splice keeps the identities of the operations it replaces:
	// the boxes that keep their ranges keep pointing at the same operation
	// identities, and a host matching the old display to the new one sees the
	// same operation at the same index.
	if len(newOps) == oldCount {
		relayoutKeepWindowIDs(prev.Ops[start:start+oldCount], newOps)
	}

	if privateOps {
		relayoutSpliceOpsInPlace(prev, start, oldCount, newOps)
	} else {
		relayoutSpliceOps(prev, start, oldCount, newOps)
	}

	relayoutRebaseTree(newBox, start)
	relayoutSwapBox(target, newBox)
	prev.invalidateBoxIndex()
	relayoutFuseSplice(prev, newBox, start, start+oldCount-1, delta, boxCapacity, privateOps, pos)
	relayoutKeepStyles(prev, styles)
	refreshCensusSpliced(prev, oldMax, oldFrag, start, len(newOps))
	storeOpIDHighWater(prev, newOps)
}

// commitPaintOnlySplice commits a geometry-neutral batch splice: the new
// operations overwrite the old window, the new box takes the old box's place,
// and everything else the page keeps stays as it was. The flat box list, the
// operation ranges outside the window, the owners, the paint order, and the
// page breaks are untouched, so the caller can adopt a display built from the
// previous one. The census and the identity high-water mark still advance,
// because a paint-only change can alter a fill extent or a fragment link.
func commitPaintOnlySplice(
	prev *Result, thread *boxThread, newBox *box, target *relayoutTarget,
	styles map[*html.Node]*ResolvedStyle, start, count int, newOps []Op,
) {
	oldMax, oldFrag := censusOpsWindow(prev.Ops, start, count)

	relayoutKeepWindowIDs(prev.Ops[start:start+count], newOps)
	copy(prev.Ops[start:start+count], newOps)

	relayoutRebaseTree(newBox, start)
	if prev.boxesShared {
		pathCopySwapBox(prev, target, newBox, thread)
	} else {
		relayoutSwapBox(target, newBox)
		thread.replace(target.box, newBox, target.parent)
	}
	prev.invalidateBoxIndex()
	relayoutKeepStyles(prev, styles)
	refreshCensusSpliced(prev, oldMax, oldFrag, start, len(newOps))
	storeOpIDHighWater(prev, newOps)
}

// pathCopySwapBox replaces target.box with newBox in a copy-on-write box tree
// by shallow-copying only the ancestor chain from prev.root down to
// target.parent, leaving the source Result's boxes and children slices
// untouched. It updates prev.root/rootBox, target.ancestors/parent, and thread.
func pathCopySwapBox(prev *Result, target *relayoutTarget, newBox *box, thread *boxThread) {
	ancCount := len(target.ancestors)
	if ancCount == 0 {
		prev.root = newBox
		prev.rootBox = newBox
		if thread != nil {
			thread.root = newBox
		}

		return
	}

	copies := make([]box, ancCount)
	newAncestors := make([]*box, ancCount)

	for i := ancCount - 1; i >= 0; i-- {
		oldAnc := target.ancestors[i]
		copies[i] = *oldAnc
		newAnc := &copies[i]
		newAncestors[i] = newAnc

		var oldChild, replacement *box
		if i == ancCount-1 {
			oldChild = target.box
			replacement = newBox
		} else {
			oldChild = target.ancestors[i+1]
			replacement = newAncestors[i+1]
		}

		if len(oldAnc.children) > 0 {
			children := make([]*box, len(oldAnc.children))
			copy(children, oldAnc.children)
			for idx, child := range children {
				if child == oldChild {
					children[idx] = replacement

					break
				}
			}
			newAnc.children = children
		}
	}

	prev.root = newAncestors[0]
	prev.rootBox = newAncestors[0]

	if thread != nil {
		thread.root = prev.root
		if !thread.lazy {
			for i := range ancCount {
				oldAnc := target.ancestors[i]
				newAnc := newAncestors[i]
				if oldAnc.node != nil && oldAnc.node.Type == html.ElementNode {
					if id := oldAnc.node.AttrExact("id"); id != "" && thread.byID[id] == oldAnc {
						thread.byID[id] = newAnc
					}
				}
				delete(thread.parent, oldAnc)
				if i > 0 {
					thread.parent[newAnc] = newAncestors[i-1]
				}
				for _, ch := range newAnc.children {
					if ch != nil {
						thread.parent[ch] = newAnc
					}
				}
			}
			thread.unindex(target.box)
			thread.index(newBox, newAncestors[ancCount-1])
		}
	}

	target.ancestors = newAncestors
	target.parent = newAncestors[ancCount-1]
}

// materializeForBatch materializes a shared copy-on-write box graph into
// private pooled box chunks before a full (non-paint-only) splice that mutates
// operation ranges across the tree, remapping target, thread, and recorded
// boxPatches onto the newly cloned boxes.
func materializeForBatch(prev *Result, target *relayoutTarget, thread *boxThread, out *SubtreeBatchResult) {
	if !prev.boxesShared {
		return
	}

	seen := getCloneBoxMap(len(prev.boxes))
	defer putCloneBoxMap(seen)

	arena := boxArena{chunks: nil, childSlab: make([]*box, 0, len(prev.boxes))}
	prev.root = cloneBoxGraph(prev.root, seen, &arena)
	prev.rootBox = prev.root
	prev.boxChunks = append(prev.boxChunks, arena.chunks...)

	flat := rentBoxPtrs(len(prev.boxes))[:0]
	flattenBoxes(prev.root, &flat)
	prev.boxes = flat
	prev.boxesShared = false

	if target != nil {
		if mapped := seen[target.box]; mapped != nil {
			target.box = mapped
		}
		if mapped := seen[target.parent]; mapped != nil {
			target.parent = mapped
		}
		for i, anc := range target.ancestors {
			if mapped := seen[anc]; mapped != nil {
				target.ancestors[i] = mapped
			}
		}
	}

	if out != nil && out.SameBoxes {
		for i := range out.boxPatches {
			p := &out.boxPatches[i]
			mappedBox := seen[p.box]
			if mappedBox == nil {
				out.SameBoxes = false
				out.boxPatches = nil

				break
			}
			p.box = mappedBox
			for j, anc := range p.ancestors {
				mappedAnc := seen[anc]
				if mappedAnc == nil {
					out.SameBoxes = false
					out.boxPatches = nil

					break
				}
				p.ancestors[j] = mappedAnc
			}
			if !out.SameBoxes {
				break
			}
		}
	}

	if thread != nil {
		thread.root = prev.root
		if !thread.lazy {
			clear(thread.byID)
			clear(thread.parent)
			thread.index(prev.root, nil)
		}
	}
}

// relayoutKeepWindowIDs copies the operation identities of a same-count window
// onto its replacement. A change that keeps the operation count repaints the
// window in place semantically; the boxes that keep their operation ranges keep
// pointing at the same identities, so Display.Box.OperationIDs stays accurate
// without a box rebuild, and the previous display's operations and the patched
// ones match by identity for a host's transition capture.
func relayoutKeepWindowIDs(oldOps, newOps []Op) {
	for index := range newOps {
		newOps[index].ID = oldOps[index].ID
	}
}

// splicePosition collects the placed position of one splice while the fused
// walk runs: base is the placed index the new box holds, seed is the placed
// index of the deepest element ancestor the owners walk can see, and
// foundBase is false when the new box sits under a table row, where the
// owners walk never visits. The walk counts element boxes on the children
// track only, the same order WalkPlaced and OperationOwners use.
type splicePosition struct {
	base, seed      int
	foundBase       bool
	externalOverlap bool
	count           int
	chain           []*box
}

// noteSplicePosition records one visited box for the splice position: an
// element on the target's ancestor chain refreshes the seed, and the element
// count is the placed index the next element box would hold.
func noteSplicePosition(pos *splicePosition, node *box) {
	if pos == nil {
		return
	}

	if node.node == nil || node.node.Type != html.ElementNode {
		return
	}

	for _, ancestor := range pos.chain {
		if ancestor == node {
			pos.seed = pos.count

			break
		}
	}

	pos.count++
}

// relayoutFuseSplice commits one splice in a single walk over the box tree:
// it shifts the ranges after the replaced window, re-widens every ancestor
// over the window, rebuilds the flattened box list, and records the placed
// position of the splice for the incremental owners update. boxCapacity is the
// length the rebuilt list will have, so the walk does not grow it from zero.
// Table cells are visited through children, just like the owner and placed walks.
func relayoutFuseSplice(
	prev *Result, patched *box, start, end, delta, boxCapacity int, privateOps bool, pos *splicePosition,
) {
	var boxes []*box
	if privateOps {
		boxes = rentBoxPtrs(boxCapacity)[:0]
	} else {
		boxes = make([]*box, 0, boxCapacity)
	}

	var fuse func(node *box)

	fuse = func(node *box) {
		if node == nil {
			return
		}

		if node == patched {
			if pos != nil {
				pos.base, pos.foundBase = pos.count, true
			}

			unionPatchedSubtree(node)
			flattenBoxes(node, &boxes)

			return
		}

		noteSpliceOverlap(pos, node, start, end)
		shiftBoxRange(node, start, end, delta)
		noteSplicePosition(pos, node)
		boxes = append(boxes, node)

		for _, child := range node.children {
			fuse(child)
			unionChildRange(node, child)
		}
	}

	fuse(prev.boxTreeRoot())

	if privateOps && prev.boxes != nil {
		returnBoxPtrs(prev.boxes)
	}

	prev.boxes = boxes
}

func noteSpliceOverlap(pos *splicePosition, node *box, start, end int) {
	if pos == nil || pos.externalOverlap || node == nil {
		return
	}

	if node.opEnd < node.opStart || node.opEnd < start || node.opStart > end {
		return
	}

	for _, ancestor := range pos.chain {
		if ancestor == node {
			return
		}
	}

	pos.externalOverlap = true
}

// unionPatchedSubtree re-widens the committed subtree over its own children,
// the part of the ancestor re-widening the fused walk skips with the patched
// box itself.
func unionPatchedSubtree(node *box) {
	for _, child := range node.children {
		unionPatchedSubtree(child)
		unionChildRange(node, child)
	}
}

// censusOpsWindow summarizes one operation window the way censusOps does:
// the right edge of fill, stroke, image, and path operations, and whether
// any link operation targets a same-document fragment.
func censusOpsWindow(ops []Op, start, count int) (float64, bool) {
	if start < 0 {
		count += start
		start = 0
	}

	end := start + count
	if end > len(ops) {
		end = len(ops)
	}

	var maxExtent float64

	hasFrag := false

	for index := start; index < end; index++ {
		switch ops[index].Kind {
		case OpFillRect, OpStrokeRect, OpImage, OpPath:
			if extent := ops[index].X + ops[index].W; extent > maxExtent {
				maxExtent = extent
			}
		case OpLinkURI:
			if !hasFrag && strings.HasPrefix(ops[index].URI, "#") {
				hasFrag = true
			}
		case OpLine, OpGridRun, OpText, OpBullet, OpUnknown, opKindNoop:
			continue
		}
	}

	return maxExtent, hasFrag
}

// refreshCensusSpliced advances the page census over one committed splice.
// The new window maximum wins outright; otherwise the old maximum stands
// unless the removed window held it, which a rescan settles. Fragment links
// stand unless the removed window held the only one, which a rescan settles.
// A non-positive maximum means unknown, and the page is rescanned.
func refreshCensusSpliced(prev *Result, oldMax float64, oldFrag bool, start, newCount int) {
	oldPageMax, oldPageFrag := prev.MaxContentX, prev.HasFragmentLinks

	if oldPageMax <= 0 {
		prev.MaxContentX, prev.HasFragmentLinks = censusOps(prev.Ops, prev.Width)

		return
	}

	newMax, newFrag := censusOpsWindow(prev.Ops, start, newCount)

	maxX := oldPageMax

	switch {
	case newMax >= oldPageMax:
		maxX = newMax
	case oldMax >= oldPageMax:
		maxX, _ = censusOps(prev.Ops, prev.Width)
	}

	frag := oldPageFrag

	switch {
	case !oldPageFrag:
		frag = newFrag
	case oldFrag && !newFrag:
		_, frag = censusOps(prev.Ops, prev.Width)
	}

	if maxX < prev.Width {
		maxX = prev.Width
	}

	prev.MaxContentX, prev.HasFragmentLinks = maxX, frag
}

// seedOpIDHighWater returns the operation identity the next splice builds
// from: the stored high-water mark, or a full scan for a placement built
// before the mark existed.
func seedOpIDHighWater(prev *Result) uint64 {
	if prev.nextOpID != 0 {
		return prev.nextOpID
	}

	return relayoutMaxOpID(prev.Ops)
}

// storeOpIDHighWater advances the high-water mark over the operations one
// splice committed. Identities only grow, so the window maximum suffices and
// no later splice rescans the page. A splice that keeps operation identities
// can commit a window maximum below the page maximum, and a placement built
// before the mark existed carries no stored value, so the first commit over
// such a placement seeds the mark from the page once.
func storeOpIDHighWater(prev *Result, newOps []Op) {
	if prev.nextOpID == 0 {
		prev.nextOpID = relayoutMaxOpID(prev.Ops)
	}

	if maxID := maxOpIDInWindow(newOps); maxID > prev.nextOpID {
		prev.nextOpID = maxID
	}
}

// maxOpIDInWindow returns the highest operation identity in a committed
// window.
func maxOpIDInWindow(newOps []Op) uint64 {
	var maxID uint64

	for index := range newOps {
		if newOps[index].ID > maxID {
			maxID = newOps[index].ID
		}
	}

	return maxID
}

// spliceDamage unions the bounds of the operations in one window as
// x, y, w, h. An empty window or one with no painted extent reports false.
// Hosts repaint the union of the old and the new damage of a splice.
func spliceDamage(ops []Op, start, count int) ([4]float64, bool) {
	if start < 0 {
		count += start
		start = 0
	}

	end := start + count
	if end > len(ops) {
		end = len(ops)
	}

	var bounds [4]float64

	found := false

	for index := start; index < end; index++ {
		paintOp := &ops[index]

		if paintOp.W <= 0 && paintOp.H <= 0 {
			continue
		}

		if !found {
			bounds = [4]float64{paintOp.X, paintOp.Y, paintOp.W, paintOp.H}
			found = true

			continue
		}

		unionOpBounds(&bounds, paintOp)
	}

	return bounds, found
}

// unionOpBounds grows bounds to include one operation's painted box.
func unionOpBounds(bounds *[4]float64, paintOp *Op) {
	left, top := paintOp.X, paintOp.Y
	right, bottom := paintOp.X+paintOp.W, paintOp.Y+paintOp.H

	if left < bounds[0] {
		bounds[2] += bounds[0] - left
		bounds[0] = left
	}

	if top < bounds[1] {
		bounds[3] += bounds[1] - top
		bounds[1] = top
	}

	if right > bounds[0]+bounds[2] {
		bounds[2] = right - bounds[0]
	}

	if bottom > bounds[1]+bounds[3] {
		bounds[3] = bottom - bounds[1]
	}
}

// boxThread threads element ids to their boxes and each box to its parent,
// so a batch resolves every id in place instead of rewalking the tree per
// id. Refreshing the committed subtree keeps every other pointer valid.
type boxThread struct {
	root   *box
	lazy   bool
	byID   map[string]*box
	parent map[*box]*box
}

const (
	boxThreadIDInitCap        = 64
	boxThreadParentInitCap    = 256
	maxPooledBoxThreadEntries = 16384
	boxThreadLazyMaxIDs       = 16
)

var boxThreadPool = sync.Pool{
	New: func() any {
		return &boxThread{
			byID:   make(map[string]*box, boxThreadIDInitCap),
			parent: make(map[*box]*box, boxThreadParentInitCap),
		}
	},
}

func getBoxThread(root *box, idCount int) *boxThread {
	if idCount <= boxThreadLazyMaxIDs {
		return &boxThread{root: root, lazy: true}
	}

	thread, ok := boxThreadPool.Get().(*boxThread)
	if !ok || thread == nil {
		thread = &boxThread{
			byID:   make(map[string]*box, boxThreadIDInitCap),
			parent: make(map[*box]*box, boxThreadParentInitCap),
		}
	}

	thread.root = root
	thread.lazy = false
	clear(thread.byID)
	clear(thread.parent)
	thread.index(root, nil)

	return thread
}

func putBoxThread(thread *boxThread) {
	if thread == nil || thread.lazy || len(thread.parent) > maxPooledBoxThreadEntries || len(thread.byID) > maxPooledBoxThreadEntries {
		return
	}

	thread.root = nil
	clear(thread.byID)
	clear(thread.parent)
	boxThreadPool.Put(thread)
}

// index hangs a subtree off its holder, recording every element id and
// parent pointer under it.
func (thread *boxThread) index(node, holder *box) {
	if node == nil {
		return
	}

	if holder != nil {
		thread.parent[node] = holder
	}

	if node.node != nil && node.node.Type == html.ElementNode {
		if id := node.node.AttrExact("id"); id != "" {
			if _, taken := thread.byID[id]; !taken {
				thread.byID[id] = node
			}
		}
	}

	for _, child := range node.children {
		thread.index(child, node)
	}

	for _, row := range node.rows {
		for _, cell := range row {
			thread.index(cell, node)
		}
	}
}

// unindex drops every pointer into a detached subtree. An id entry moves
// only when it points into the subtree, so a repeated id owned elsewhere
// keeps its box.
func (thread *boxThread) unindex(node *box) {
	if node == nil {
		return
	}

	if node.node != nil && node.node.Type == html.ElementNode {
		if id := node.node.AttrExact("id"); id != "" {
			if thread.byID[id] == node {
				delete(thread.byID, id)
			}
		}
	}

	delete(thread.parent, node)

	for _, child := range node.children {
		thread.unindex(child)
	}

	for _, row := range node.rows {
		for _, cell := range row {
			thread.unindex(cell)
		}
	}
}

// replace swaps the indexed subtree: the old box leaves the thread and the
// new box takes its place under the same holder.
func (thread *boxThread) replace(oldBox, newBox, holder *box) {
	if thread.lazy {
		return
	}
	thread.unindex(oldBox)
	thread.index(newBox, holder)
}

// lookup returns the relayout target for one id: the box, its holder, and
// the boxes above it from the root down. It reports false when the id owns
// no box.
func (thread *boxThread) lookup(elementID string) (*relayoutTarget, bool) {
	if thread.lazy {
		return findLazyBoxTarget(thread.root, elementID)
	}

	boxNode, ok := thread.byID[elementID]
	if !ok || boxNode == nil {
		return nil, false
	}

	var ancestors []*box

	for current, ok := thread.parent[boxNode]; ok; current, ok = thread.parent[current] {
		ancestors = append(ancestors, current)
	}

	for i, j := 0, len(ancestors)-1; i < j; i, j = i+1, j-1 {
		ancestors[i], ancestors[j] = ancestors[j], ancestors[i]
	}

	var holder *box

	if len(ancestors) > 0 {
		holder = ancestors[len(ancestors)-1]
	}

	return &relayoutTarget{box: boxNode, parent: holder, ancestors: ancestors}, true
}

func findLazyBoxTarget(root *box, elementID string) (*relayoutTarget, bool) {
	var buf [16]*box
	found, stack, ok := walkLazyBoxTarget(root, elementID, buf[:0])
	if !ok {
		return nil, false
	}

	ancestors := make([]*box, len(stack))
	copy(ancestors, stack)

	var holder *box
	if len(ancestors) > 0 {
		holder = ancestors[len(ancestors)-1]
	}

	return &relayoutTarget{box: found, parent: holder, ancestors: ancestors}, true
}

func walkLazyBoxTarget(node *box, elementID string, stack []*box) (*box, []*box, bool) {
	if node == nil {
		return nil, stack, false
	}

	if node.node != nil && node.node.Type == html.ElementNode && node.node.AttrExact("id") == elementID {
		return node, stack, true
	}

	stack = append(stack, node)
	for _, child := range node.children {
		if found, nextStack, ok := walkLazyBoxTarget(child, elementID, stack); ok {
			return found, nextStack, true
		}
	}
	for _, row := range node.rows {
		for _, cell := range row {
			if found, nextStack, ok := walkLazyBoxTarget(cell, elementID, stack); ok {
				return found, nextStack, true
			}
		}
	}

	return nil, stack[:len(stack)-1], false
}

// batchNodeForID resolves one batch id to its element node: the threaded box
// node when the element owns a box, else the document tree node. It returns
// nil when no element carries the id.
func batchNodeForID(thread *boxThread, prev *Result, elementID string) *html.Node {
	if target, ok := thread.lookup(elementID); ok && target.box != nil && target.box.node != nil {
		return target.box.node
	}

	return findNodeByID(prev.documentRootNode(), elementID)
}

// subtreeHasTextNode reports whether the subtree holds any text node. The
// font fast path needs it: without text no shaping runs.
func subtreeHasTextNode(node *html.Node) bool {
	if node == nil {
		return false
	}

	for _, child := range node.Children {
		if child.Type == html.TextNode && child.Text != "" {
			return true
		}

		if subtreeHasTextNode(child) {
			return true
		}
	}

	return false
}

// countElementBoxes counts the element boxes in a subtree over children
// only, the coverage the placed and owners walks use.
func countElementBoxes(root *box) int {
	if root == nil {
		return 0
	}

	count := 0

	if root.node != nil && root.node.Type == html.ElementNode {
		count = 1
	}

	for _, child := range root.children {
		count += countElementBoxes(child)
	}

	return count
}

// SpliceWindow describes one committed result-only splice: the operation
// window it replaced and the damage it paints. Damage is op-window-only:
// the union of the removed operations' bounds and of the committed ones,
// never a box or page scan. A host repaints the union of the two.
type SpliceWindow struct {
	Start, OldCount, NewCount  int
	OldDamage, NewDamage       [4]float64
	HasOldDamage, HasNewDamage bool
	// PaintOnly reports that the splice kept its operation count and every
	// pagination, owner, and paint-order input, so it overwrote the window in
	// place instead of rebuilding the box list, the ranges, the owners, and
	// the order.
	PaintOnly bool
}

// PaintOnlyText carries the refreshed box text of one paint-only id: the
// element's own subtree text first, then each element ancestor's text from the
// nearest upward. The host applies it to Display.Boxes by walking ParentIndex,
// so a text edit reaches the boxes of the element and of its ancestors
// without rebuilding the whole box list.
type PaintOnlyText struct {
	ID            string
	Texts         []string
	AncestorNodes []*html.Node
}

type subtreeBoxPatch struct {
	baseIdx   int
	oldElem   int
	newElem   int
	box       *box
	ancestors []*box
}

// SubtreeBatchResult is the outcome of RelayoutSubtrees: the owners and the
// paint order maintained incrementally across every splice, one window
// descriptor per committed id, and the count of patched subtrees that shape
// no text.
type SubtreeBatchResult struct {
	Owners, Order []int
	Windows       []SpliceWindow
	Textless      int
	// Restyled counts the ids the paint restyle patched without running the
	// engine: their only change was a background color the retained boxes
	// already placed.
	Restyled int
	// PaintOnly reports that every window was committed in place, so the
	// result's box list, operation ranges, owners, order, and page breaks are
	// the previous ones. The host can build the patched display by reusing
	// prev's boxes, breaks, keyframes, and size.
	PaintOnly bool
	// SameBoxes reports that every splice preserved the element box tree shape
	// and non-ancestor operation ownership, so a non-paint-only batch can
	// copy prev.Boxes and refresh only the patched subtrees and their
	// ancestors instead of running a full document WalkPlacedWithOptions.
	SameBoxes  bool
	boxPatches []subtreeBoxPatch
	// Texts carries the refreshed box text of each paint-only id, in batch
	// order. It is empty when the batch fell back to a full splice.
	Texts []PaintOnlyText
}

// ErrBatchUnknownID means a batch id names no element of the document. The
// public batch maps it onto its own no-element error.
var ErrBatchUnknownID = errors.New("layout: batch element id is unknown")

// RelayoutSubtrees re-lays out several element subtrees inside prev in one
// call, threading one placement through every id. Each splice is result-only:
// it mutates the placement and maintains the working owners and order, and
// no display is built until the caller builds one from the patched result.
//
// owners and order are the working slices the batch maintains in place; the
// caller passes disposable copies (usually of a display's slices) and adopts
// the returned ones. baseOpts carries the viewport, media, and zoom every
// splice shares; the font is loaded once and installed per element only when
// its subtree shapes text.
//
// A missing or refused id aborts the whole batch with the same error a
// single RelayoutSubtree call would return for it, and prev keeps the state
// its last committed splice left: the caller works on a private clone and
// drops it, so the input display is untouched. The ids run sequentially:
// each splice mutates the placement the next splice reads.
type batchPaintTarget struct {
	id        string
	node      *html.Node
	ancestors []*box
}

type batchSpliceState struct {
	orderingCounted bool
	relevant        int
	grouped         int
	ownersShared    bool
	orderShared     bool
	paintTargets    []batchPaintTarget
}

func RelayoutSubtrees(
	ctx context.Context, prev *Result, elementIDs []string,
	baseOpts Options, owners, order []int,
) (*SubtreeBatchResult, error) {
	if len(elementIDs) == 0 {
		return &SubtreeBatchResult{Owners: owners, Order: order}, nil
	}

	if prev == nil || prev.boxTreeRoot() == nil {
		return nil, errNoPreviousLayout
	}

	thread := getBoxThread(prev.boxTreeRoot(), len(elementIDs))
	defer putBoxThread(thread)

	out := &SubtreeBatchResult{
		Owners:     owners,
		Order:      order,
		Windows:    make([]SpliceWindow, 0, len(elementIDs)),
		Textless:   0,
		Restyled:   0,
		Texts:      nil,
		PaintOnly:  true,
		SameBoxes:  true,
		boxPatches: make([]subtreeBoxPatch, 0, len(elementIDs)),
	}

	state := &batchSpliceState{
		ownersShared: true,
		orderShared:  true,
		paintTargets: make([]batchPaintTarget, 0, len(elementIDs)),
	}

	spliced := make(map[*html.Node]struct{}, len(elementIDs))

	for _, elementID := range elementIDs {
		if err := relayoutSpliceOne(ctx, prev, thread, elementID, elementIDs, baseOpts, out, state, spliced); err != nil {
			return nil, err
		}
	}

	if out.PaintOnly {
		out.Texts = paintOnlyTexts(thread, prev, elementIDs, state.paintTargets)
	} else if out.SameBoxes {
		out.SameBoxes = finalizeSubtreeBoxPatches(prev.boxTreeRoot(), out.boxPatches)
		if !out.SameBoxes {
			out.boxPatches = nil
		}
	}

	return out, nil
}

// commitPaintOnlyWindow commits a geometry-neutral batch splice and records
// the window it replaced, keeping the previous box list and paint metadata.
func commitPaintOnlyWindow(
	prev *Result, thread *boxThread, target *relayoutTarget, newBox *box,
	styles map[*html.Node]*ResolvedStyle, start, oldCount int, newOps []Op,
	oldDamage [4]float64, hasOld bool, out *SubtreeBatchResult,
) {
	commitPaintOnlySplice(prev, thread, newBox, target, styles, start, oldCount, newOps)

	if out.SameBoxes {
		if target.box != nil && target.box.node != nil && target.box.node.Type == html.ElementNode &&
			newBox != nil && newBox.node == target.box.node {
			cnt := countElementBoxes(newBox)
			out.boxPatches = append(out.boxPatches, subtreeBoxPatch{
				baseIdx:   -1,
				oldElem:   cnt,
				newElem:   cnt,
				box:       newBox,
				ancestors: target.ancestors,
			})
		} else {
			out.SameBoxes = false
			out.boxPatches = nil
		}
	}

	newDamage, hasNew := spliceDamage(prev.Ops, start, oldCount)
	out.Windows = append(out.Windows, SpliceWindow{
		Start:        start,
		OldCount:     oldCount,
		NewCount:     oldCount,
		OldDamage:    oldDamage,
		NewDamage:    newDamage,
		HasOldDamage: hasOld,
		HasNewDamage: hasNew,
		PaintOnly:    true,
	})
}

// relayoutSpliceOne re-lays out one batch id inside prev and commits the
// splice, maintaining the working owners and order and recording the window
// it replaced. Errors match the single-splice call: an unknown id is
// ErrBatchUnknownID, and every other failure is wrapped the way the public
// element patch wraps the engine error.
func relayoutAlreadySpliced(node *html.Node, spliced map[*html.Node]struct{}) bool {
	if len(spliced) == 0 {
		return false
	}

	for cur := node; cur != nil; cur = cur.Parent {
		if _, ok := spliced[cur]; ok {
			return true
		}
	}

	return false
}

func relayoutSpliceOne(
	ctx context.Context, prev *Result, thread *boxThread, elementID string, elementIDs []string,
	baseOpts Options, out *SubtreeBatchResult, state *batchSpliceState,
	spliced map[*html.Node]struct{},
) error {
	if elementID == "" {
		return ErrBatchUnknownID
	}

	lookedUp, foundBox := thread.lookup(elementID)
	var node *html.Node
	if foundBox && lookedUp.box != nil && lookedUp.box.node != nil {
		node = lookedUp.box.node
	} else {
		node = findNodeByID(prev.documentRootNode(), elementID)
	}
	if node == nil {
		return ErrBatchUnknownID
	}

	if relayoutAlreadySpliced(node, spliced) {
		return nil
	}

	opts, err := spliceBatchOptions(node, baseOpts, out)
	if err != nil {
		return err
	}

	if err := relayoutGuards(ctx, prev, node, opts); err != nil {
		return relayoutSpliceError(err)
	}

	target, err := resolveSpliceBatchTarget(prev, lookedUp, foundBox, node)
	if err != nil {
		return err
	}

	// A pure left/top translation of an out-of-flow position:absolute box
	// shifts its retained ops and box geometry in place without resolving
	// descendant styles or re-running layout.
	if tryAbsTranslate(ctx, prev, thread, target, node, opts, out, elementIDs, elementID) {
		out.Restyled++

		return nil
	}

	// A size-changing id widens to the nearest ancestor that keeps its size,
	// the same escalation the single-element call runs, so a batch carrying
	// one resized element still commits instead of aborting.
	// A restyle that only moves background colors skips the build: the fill
	// is rewritten in place and the retained styles follow.
	resolved, done := tryPaintRestyle(ctx, prev, thread, target, node, opts, out)
	if done {
		out.Restyled++
		if out.PaintOnly && foundBox && target.box != nil && target.box.node == node {
			state.paintTargets = append(state.paintTargets, batchPaintTarget{
				id: elementID, node: node, ancestors: target.ancestors,
			})
		}

		return nil
	}

	built, err := relayoutBuildEscalatingWith(ctx, prev, target, opts, resolved)
	if err != nil {
		return relayoutSpliceError(err)
	}

	target, styles, eng, newBox := built.target, built.styles, built.eng, built.box

	start, oldCount, err := relayoutGroupWindow(prev, target)
	if err != nil {
		discardRelayoutEngine(eng)

		return relayoutSpliceError(err)
	}

	oldDamage, hasOld := spliceDamage(prev.Ops, start, oldCount)

	// A geometry- and pagination-neutral patch overwrites its operation
	// window in place: the box list, the ranges, the owners, and the order all
	// stay put, so the host can build the display by reusing the previous one.
	if relayoutPaintOnlyWindow(prev, target, newBox, start, oldCount, eng.ops, eng.scale) {
		commitPaintOnlyWindow(prev, thread, target, newBox, styles, start, oldCount, eng.ops, oldDamage, hasOld, out)
		if out.PaintOnly && foundBox && newBox != nil && newBox.node == node {
			state.paintTargets = append(state.paintTargets, batchPaintTarget{
				id: elementID, node: node, ancestors: target.ancestors,
			})
		}
		if target.box != nil && target.box.node != nil && len(target.box.children) > 8 {
			spliced[target.box.node] = struct{}{}
		}
		adoptRelayoutEngine(prev, eng)

		return nil
	}

	commitBatchSubtree(prev, thread, target, built, start, oldCount, oldDamage, hasOld, out, state)
	if target.box != nil && target.box.node != nil && len(target.box.children) > 8 {
		spliced[target.box.node] = struct{}{}
	}
	adoptRelayoutEngine(prev, eng)

	return nil
}

// commitBatchSubtree commits one full (non paint-only) batch splice: it keeps
// the owners and the paint order current and records the replaced window.
func commitBatchSubtree(
	prev *Result, thread *boxThread, target *relayoutTarget, built *relayoutBuiltTarget,
	start, oldCount int, oldDamage [4]float64, hasOld bool,
	out *SubtreeBatchResult, state *batchSpliceState,
) {
	out.PaintOnly = false

	if prev.boxesShared {
		materializeForBatch(prev, target, thread, out)
	}

	if !state.orderingCounted {
		state.relevant, state.grouped = countOrderingRelevant(prev.Ops)
		state.orderingCounted = true
	}

	if state.ownersShared {
		out.Owners = append([]int(nil), out.Owners...)
		state.ownersShared = false
	}

	if state.orderShared {
		out.Order = append([]int(nil), out.Order...)
		state.orderShared = false
	}

	oldRel, oldGrp := countOrderingRelevant(prev.Ops[start : start+oldCount])
	oldElem := countElementBoxes(target.box)
	newElem := countElementBoxes(built.box)
	shapeOK := sameBoxesPatchable(out.SameBoxes, target.box, built.box, oldElem, newElem)
	pos := &splicePosition{base: 0, seed: -1, foundBase: false, externalOverlap: false, count: 0, chain: target.ancestors}

	// The batch owns its private clone, so it splices into the clone's own
	// operation list instead of copying the page-wide slice once per id.
	commitSubtreeSplice(prev, built.box, target, built.styles, start, oldCount, built.eng.ops, true, pos)
	thread.replace(target.box, built.box, target.parent)

	recordBatchBoxPatch(out, shapeOK, pos, oldElem, newElem, built.box, target.ancestors)

	newRel, newGrp := countOrderingRelevant(built.eng.ops)
	state.relevant += newRel - oldRel
	state.grouped += newGrp - oldGrp

	if pos.foundBase {
		out.Owners = spliceOwnerWindow(
			out.Owners, start, oldCount, len(built.eng.ops), pos.seed, pos.base, oldElem, built.box,
		)
	} else {
		out.Owners = fullOwnersFor(prev)
	}

	neutral := spliceOrderNeutral(oldRel, newRel, state.grouped)
	out.Order = splicePaintOrder(prev.Ops, out.Order, start, oldCount, len(built.eng.ops), neutral)

	newDamage, hasNew := spliceDamage(prev.Ops, start, len(built.eng.ops))
	out.Windows = append(out.Windows, SpliceWindow{
		Start:        start,
		OldCount:     oldCount,
		NewCount:     len(built.eng.ops),
		OldDamage:    oldDamage,
		NewDamage:    newDamage,
		HasOldDamage: hasOld,
		HasNewDamage: hasNew,
	})
}

func sameBoxesPatchable(enabled bool, oldBox, newBox *box, oldElem, newElem int) bool {
	return enabled && oldBox != nil && oldBox.node != nil &&
		oldBox.node.Type == html.ElementNode && newBox != nil &&
		newBox.node == oldBox.node && oldElem > 0 && newElem > 0
}

func recordBatchBoxPatch(
	out *SubtreeBatchResult, shapeOK bool, pos *splicePosition,
	oldElem, newElem int, newBox *box, ancestors []*box,
) {
	if shapeOK && pos.foundBase && !pos.externalOverlap {
		out.boxPatches = append(out.boxPatches, subtreeBoxPatch{
			baseIdx:   pos.base,
			oldElem:   oldElem,
			newElem:   newElem,
			box:       newBox,
			ancestors: ancestors,
		})

		return
	}

	out.SameBoxes = false
	out.boxPatches = nil
}

// spliceOrderNeutral reports whether a splice leaves no ordering-relevant
// operation on either side, so the paint order stays flat.
func spliceOrderNeutral(oldRelevant, newRelevant, grouped int) bool {
	return oldRelevant == 0 && newRelevant == 0 && grouped == 0
}

// spliceBatchOptions installs the default font only when the subtree shapes
// text, so a text-free id keeps the lean walk.
func spliceBatchOptions(node *html.Node, baseOpts Options, out *SubtreeBatchResult) (Options, error) {
	if !subtreeHasTextNode(node) {
		baseOpts.Font = nil
		out.Textless++

		return baseOpts, nil
	}

	if baseOpts.Font != nil {
		return baseOpts, nil
	}

	loaded, err := pdf.DefaultFont()
	if err != nil {
		return baseOpts, fmt.Errorf("layout: default font: %w", err)
	}

	baseOpts.Font = loaded

	return baseOpts, nil
}

// inlineAncestorBlockTarget returns the nearest placed block box holding an
// inline element (such as a leaf <span>) that has no block box of its own.
func inlineAncestorBlockTarget(prev *Result, node *html.Node) (*relayoutTarget, bool) {
	if prev == nil || node == nil {
		return nil, false
	}

	st := prev.styles[node]
	if st == nil || st.Display == cssDisplayNone {
		return nil, false
	}

	root := prev.boxTreeRoot()
	for cur := node.Parent; cur != nil; cur = cur.Parent {
		target := findRelayoutTarget(root, cur)
		if target == nil || target.box == nil {
			continue
		}

		if target.box.kind == boxKindBlock {
			return target, true
		}

		return nil, false
	}

	return nil, false
}

// resolveSpliceBatchTarget resolves an already looked-up batch target, falling
// back to the owning table or inline block ancestor for a box-less element or
// table cell.
func resolveSpliceBatchTarget(
	prev *Result, target *relayoutTarget, ok bool, node *html.Node,
) (*relayoutTarget, error) {
	switch {
	case !ok:
		if table, found := tableAncestorTarget(prev.boxTreeRoot(), node); found {
			return table, nil
		}

		if block, found := inlineAncestorBlockTarget(prev, node); found {
			return block, nil
		}

		return nil, relayoutSpliceError(errElementNotPlaced)
	case target.box == nil || target.box.node != node:
		return nil, relayoutSpliceError(errElementNotPlaced)
	case target.box.kind == boxKindCell:
		table, found := tableOwnerTarget(target)
		if !found {
			return nil, relayoutSpliceError(fmt.Errorf("%w: table cell with no owning table", errSubtreeNotSplicable))
		}

		return table, nil
	}

	return target, nil
}

// relayoutSpliceError wraps one batch splice failure the way the public
// element patch wraps the engine error, so a refused batch id reports the
// same error the single call would.
func relayoutSpliceError(err error) error {
	return fmt.Errorf("layout: relayout element: %w", err)
}

// fullOwnersFor derives the owners from scratch, the fallback when the
// spliced subtree sits under a table row where the owners walk never visits.
// The lean walk skips text: only parent links feed the derivation.
func fullOwnersFor(prev *Result) []int {
	var placed []PlacedElement

	WalkPlacedWithOptions(prev, WalkPlacedOptions{IncludeText: false, LayoutScale: 0}, func(elem *PlacedElement) {
		placed = append(placed, *elem)
	})

	return OperationOwnersPlaced(prev, placed)
}

// paintOnlyTexts collects the refreshed subtree text of every paint-only id
// from the committed box tree: the element's own text first, then each element
// ancestor's text from the nearest upward. The display applies it to the boxes
// it reuses by walking ParentIndex, so a text edit refreshes the element and
// its ancestors without a full placed walk. Ancestor texts are cached by node,
// because a batch of rows shares the same table, body, and document nodes.
func paintOnlyTexts(
	thread *boxThread, prev *Result, elementIDs []string, recorded []batchPaintTarget,
) []PaintOnlyText {
	if len(elementIDs) == 1 && len(prev.boxes) > 64 && len(recorded) == 1 && recorded[0].id == elementIDs[0] {
		rec := recorded[0]
		ancNodes := make([]*html.Node, 0, len(rec.ancestors))
		for index := len(rec.ancestors) - 1; index >= 0; index-- {
			ancestor := rec.ancestors[index]
			if ancestor == nil || ancestor.node == nil || ancestor.node.Type != html.ElementNode {
				continue
			}
			ancNodes = append(ancNodes, ancestor.node)
		}

		return []PaintOnlyText{{
			ID:            rec.id,
			Texts:         []string{rec.node.TextContent()},
			AncestorNodes: ancNodes,
		}}
	}

	cache := make(map[*html.Node]string)
	texts := make([]PaintOnlyText, 0, len(elementIDs))

	var byID map[string]batchPaintTarget
	if len(recorded) == len(elementIDs) {
		byID = make(map[string]batchPaintTarget, len(recorded))
		for _, rec := range recorded {
			byID[rec.id] = rec
		}
	}

	for _, elementID := range elementIDs {
		var boxNode *html.Node
		var ancestors []*box

		if rec, ok := byID[elementID]; ok {
			boxNode = rec.node
			ancestors = rec.ancestors
		} else {
			target, ok := thread.lookup(elementID)
			if !ok {
				ancestor, ok := paintOnlyAncestorTarget(thread, prev, elementID)
				if !ok {
					continue
				}

				target = ancestor
			}

			if target.box == nil || target.box.node == nil {
				continue
			}

			boxNode = target.box.node
			ancestors = target.ancestors
		}

		if len(prev.boxes) > 64 { // ancestors splice lazily in applyPaintOnlyBoxTexts
			ancNodes := make([]*html.Node, 0, len(ancestors))
			for index := len(ancestors) - 1; index >= 0; index-- {
				ancestor := ancestors[index]
				if ancestor == nil || ancestor.node == nil || ancestor.node.Type != html.ElementNode {
					continue
				}
				ancNodes = append(ancNodes, ancestor.node)
			}
			texts = append(texts, PaintOnlyText{
				ID:            elementID,
				Texts:         []string{boxNode.TextContent()},
				AncestorNodes: ancNodes,
			})

			continue
		}

		chain := make([]string, 0, len(ancestors)+1)
		chain = append(chain, cachedNodeText(cache, boxNode))

		for index := len(ancestors) - 1; index >= 0; index-- {
			ancestor := ancestors[index]
			if ancestor == nil || ancestor.node == nil || ancestor.node.Type != html.ElementNode {
				continue
			}

			chain = append(chain, cachedNodeText(cache, ancestor.node))
		}

		texts = append(texts, PaintOnlyText{ID: elementID, Texts: chain})
	}

	return texts
}

// paintOnlyAncestorTarget returns the nearest ancestor with an addressed box
// for a box-less id: it resolves the id to its document node and climbs to
// the nearest ancestor whose id addresses a box in the thread.
func paintOnlyAncestorTarget(thread *boxThread, prev *Result, elementID string) (*relayoutTarget, bool) {
	if thread == nil || prev == nil || elementID == "" {
		return nil, false
	}

	node := findNodeByID(prev.documentRootNode(), elementID)
	if node == nil {
		return nil, false
	}

	for current := node.Parent; current != nil; current = current.Parent {
		if current.Type != html.ElementNode {
			continue
		}

		id := current.Attribute("id")
		if id == "" {
			continue
		}

		if target, ok := threadAddressableTarget(thread, id); ok {
			return target, true
		}
	}

	return nil, false
}

// threadAddressableTarget resolves id to a target whose box owns a node.
func threadAddressableTarget(thread *boxThread, id string) (*relayoutTarget, bool) {
	target, ok := thread.lookup(id)
	if !ok || target.box == nil || target.box.node == nil {
		return nil, false
	}

	return target, true
}

// cachedNodeText returns one node's subtree text, computing it once per node.
func cachedNodeText(cache map[*html.Node]string, node *html.Node) string {
	if text, ok := cache[node]; ok {
		return text
	}

	text := node.TextContent()
	cache[node] = text

	return text
}
