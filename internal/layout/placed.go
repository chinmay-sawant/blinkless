package layout

import (
	"maps"
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// PlacedElement is one element border box in canvas points. Y grows downward
// from the top of the layout canvas. Layout fills these boxes before pagination.
type PlacedElement struct {
	Sticky              *StickyConstraint
	Fixed               bool
	ID                  string
	Tag                 string
	Action              string
	Text                string
	ParentIndex         int
	RowID               string // see cellRowID
	OperationIDs        []uint64
	Animations          []AnimationRecord
	Transitions         []TransitionRecord
	TriggerScope        string
	ViewTransitionName  string
	ViewTransitionClass string
	ViewTransitionGroup string
	ViewTransitionScope string
	// Timelines holds the named scroll and view timelines this element
	// declares. Scroll comes before view; a nil slice means no declaration.
	Timelines []TimelineDef
	// Triggers holds the scope, trigger, interest delay, and interactivity
	// values of this element.
	Triggers PlacedTriggers
	// Declared holds the stored-only properties this element declares, by
	// property name, as computed text. Nil when it declares none.
	Declared map[string]string
	// OverflowClip is the accumulated ancestor overflow padding box in
	// canvas points, empty with HasOverflowClip false when no ancestor
	// clips. A host painting this element through a transform intersects
	// the paint with it; geometry-baked clipping alone moves with the
	// matrix and cannot hold transformed paint inside the box.
	OverflowClip    [4]float64
	HasOverflowClip bool
	// Margin and Padding are the computed margin and padding in canvas points,
	// ordered top, right, bottom, left. An auto margin reads as 0.
	Margin  [4]float64
	Padding [4]float64
	// Transform carries the resolved transform metadata for this element. It is
	// the zero value when the element declares no transform.
	Transform TransformInfo
	X         float64
	Y         float64
	W         float64
	H         float64
}

// WalkPlacedOptions tunes what WalkPlacedWithOptions computes per element.
// The zero value is the lean path: geometry and ownership without text.
type WalkPlacedOptions struct {
	// IncludeText fills PlacedElement.Text with the element subtree text.
	// TextContent walks the whole subtree per element, so bulk walks that
	// only need boxes leave it off.
	IncludeText bool
	// LayoutScale is the placement scale, defaulting to one.
	LayoutScale float64
	// declared keeps the values of the styles one walk has read.
	declared map[*declaredStyle]map[string]string
}

// declaredOf returns the declared values of sty in a map of their own. Reading
// them looks at every stored property, and many boxes share one style.
func (opts WalkPlacedOptions) declaredOf(sty *ResolvedStyle) map[string]string {
	values, ok := opts.declared[sty.Declared]
	if !ok {
		values = declaredValues(sty)
		opts.declared[sty.Declared] = values
	}

	return maps.Clone(values)
}

// WalkPlaced walks laid-out element boxes in document order, invoking fn for each element.
// A nil result does nothing.
func WalkPlaced(res *Result, fn func(elem *PlacedElement)) {
	WalkPlacedWithOptions(res, WalkPlacedOptions{IncludeText: true, LayoutScale: 0, declared: nil}, fn)
}

// WalkPlacedWithOptions walks like WalkPlaced, computing only what opts
// requests. Callers that need boxes, transforms, and operation ownership
// without text use the zero value.
func WalkPlacedWithOptions(res *Result, opts WalkPlacedOptions, fn func(elem *PlacedElement)) {
	if res == nil || res.root == nil {
		return
	}

	allIDs := newPlacedIDs(res)

	opts.declared = make(map[*declaredStyle]map[string]string)

	var item PlacedElement

	viewport := svgViewport{x: 0, y: 0, w: 0, h: 0, set: false}

	scroll := placedScrollContext{parent: nil, blocked: false, scale: opts.LayoutScale}
	page := placedScroller{set: false, id: ""}

	var textIdx *placedTextIndex
	if opts.IncludeText && res.root.node != nil {
		textIdx = buildPlacedTextIndex(res.root.node)
	}

	walkPlacedFunc(res.root, res.Ops, -1, IdentityMatrix(), viewport, fn, allIDs, 0, &item, opts, scroll, page, textIdx)
}

const maxPlacedTextIndexDepth = 256

// placedTextIndex precomputes a single flat document-text buffer and per-node
// byte spans in one O(N) walk so WalkPlacedWithOptions with IncludeText does
// not repeatedly walk the entire descendant subtree for every ancestor box.
type placedTextIndex struct {
	full  string
	spans map[*html.Node][2]int
}

func buildPlacedTextIndex(root *html.Node) *placedTextIndex {
	if root == nil {
		return nil
	}

	var b strings.Builder

	spans := make(map[*html.Node][2]int)

	var walk func(n *html.Node, depth int) bool
	walk = func(n *html.Node, depth int) bool {
		if depth > maxPlacedTextIndexDepth {
			return false
		}

		switch n.Type {
		case html.TextNode:
			b.WriteString(n.Text)
		case html.ElementNode:
			start := b.Len()
			for _, c := range n.Children {
				if !walk(c, depth+1) {
					return false
				}
			}

			end := b.Len()
			if len(n.Children) > 1 || (len(n.Children) == 1 && n.Children[0].Type != html.TextNode) {
				if n.Name != "template" {
					spans[n] = [2]int{start, end}
				}
			}
		case html.CommentNode, html.DoctypeNode, html.NodeUnknown:
			return true
		}

		return true
	}

	if !walk(root, 0) {
		return nil
	}

	return &placedTextIndex{
		full:  b.String(),
		spans: spans,
	}
}

func (idx *placedTextIndex) textOf(n *html.Node) string {
	if n == nil {
		return ""
	}

	if len(n.Children) == 0 {
		if n.Type == html.TextNode {
			return n.Text
		}

		return ""
	}

	if len(n.Children) == 1 && n.Children[0].Type == html.TextNode {
		return n.Children[0].Text
	}

	if idx != nil {
		if span, ok := idx.spans[n]; ok {
			return idx.full[span[0]:span[1]]
		}
	}

	return n.TextContent()
}

func estimatePlacedOpIDs(res *Result) int {
	if len(res.boxes) > 0 {
		return estimateBoxOpIDs(res.boxes, len(res.Ops))
	}

	if res.root != nil {
		return countSubtreeOpIDs(res.root, len(res.Ops))
	}

	return len(res.Ops)
}

// estimateBoxOpIDs sums the op-ID counts of the top-level boxes.
func estimateBoxOpIDs(boxes []*box, nOps int) int {
	total := 0

	for _, boxNode := range boxes {
		if boxNode.node != nil && boxNode.node.Type == html.ElementNode &&
			boxNode.opEnd >= boxNode.opStart && boxNode.opStart >= 0 {
			end := boxNode.opEnd
			if end >= nOps {
				end = nOps - 1
			}

			if end >= boxNode.opStart {
				total += end - boxNode.opStart + 1
			}
		}
	}

	return total
}

func countSubtreeOpIDs(boxNode *box, nOps int) int {
	if boxNode == nil {
		return 0
	}

	total := 0

	if boxNode.node != nil && boxNode.node.Type == html.ElementNode &&
		boxNode.opEnd >= boxNode.opStart && boxNode.opStart >= 0 {
		end := boxNode.opEnd
		if end >= nOps {
			end = nOps - 1
		}

		if end >= boxNode.opStart {
			total += end - boxNode.opStart + 1
		}
	}

	for _, child := range boxNode.children {
		total += countSubtreeOpIDs(child, nOps)
	}

	return total
}

func walkPlacedFunc(
	boxNode *box, ops []Op, parentIndex int, parentAccum Matrix2D, viewport svgViewport,
	fn func(elem *PlacedElement), allIDs *placedIDs, index int, item *PlacedElement,
	opts WalkPlacedOptions, scroll placedScrollContext, scroller placedScroller,
	textIdx *placedTextIndex,
) int {
	if boxNode == nil {
		return index
	}

	childParent := parentIndex
	childAccum := parentAccum
	info := placedTransformInfo(boxNode, parentAccum, viewport)

	if info.HasMatrix {
		childAccum = info.World
	}

	if boxNode.node != nil && boxNode.node.Type == html.ElementNode {
		fillPlacedElement(item, boxNode, info, parentIndex, ops, allIDs, opts, scroll, scroller, textIdx)

		childParent = index
		index++

		fn(item)
	}

	// An <svg> box establishes a viewport for its subtree; the box's own
	// transform resolves against the ancestor viewport above, matching the
	// stamp walk.
	childViewport := childViewportForBox(boxNode, viewport)
	childScroll := childScrollContext(boxNode, scroll)

	for _, child := range boxNode.children {
		index = walkPlacedFunc(
			child, ops, childParent, childAccum, childViewport, fn, allIDs, index, item, opts,
			childScroll, scrollerBelow(boxNode, scroller), textIdx,
		)
	}

	return index
}

func defaultPlacedTriggers() PlacedTriggers {
	return PlacedTriggers{
		TimelineScope:    TimelineScopeDef{None: true, All: false, Names: nil},
		TimelineTriggers: nil,
		EventTriggers:    nil,
		InterestDelay:    InterestDelayDef{StartNormal: true, EndNormal: true, StartMs: 0, EndMs: 0},
		Interactivity:    overflowAuto,
	}
}

func fillPlacedMeta(
	item *PlacedElement, boxNode *box, sty *ResolvedStyle, elementID string,
	scroll placedScrollContext, scroller placedScroller,
) {
	if boxNode.sticky {
		item.Sticky = placedSticky(boxNode, scroll)
	}

	if sty.motion().Animation.Set {
		item.Animations = animationRecordsFromStyle(sty.motion().Animation)
	}

	if sty.motion().Transition.Set {
		item.Transitions = transitionRecordsFromStyle(sty.motion().Transition)
	}

	if sty.motion().ScrollTimelineName != "" || sty.motion().ViewTimelineName != "" || sty.Triggers != nil {
		item.Timelines = placedTimelineDefs(boxNode, elementID, scroller)
	}

	if sty.Triggers != nil {
		item.Triggers = placedTriggersFromStyle(sty)
	} else {
		item.Triggers = defaultPlacedTriggers()
	}
}

func fillPlacedElement(
	item *PlacedElement, boxNode *box, info TransformInfo, parentIndex int, ops []Op,
	allIDs *placedIDs, opts WalkPlacedOptions, scroll placedScrollContext, scroller placedScroller,
	textIdx *placedTextIndex,
) {
	sty := boxNode.style
	elementID := boxNode.node.AttrExact("id")

	*item = PlacedElement{
		Sticky:              nil,
		Fixed:               sty.Position == positionFixed,
		ID:                  elementID,
		Tag:                 boxNode.node.Name,
		Action:              boxNode.node.AttrExact("data-action"),
		ParentIndex:         parentIndex,
		RowID:               cellRowID(boxNode),
		OperationIDs:        allIDs.within(ops, boxNode.opStart, boxNode.opEnd),
		Animations:          nil,
		Transitions:         nil,
		TriggerScope:        sty.motion().Animation.TriggerScope,
		ViewTransitionName:  sty.motion().Animation.ViewTransitionName,
		ViewTransitionClass: sty.motion().Animation.ViewTransitionClass,
		ViewTransitionGroup: sty.motion().Animation.ViewTransitionGroup,
		ViewTransitionScope: sty.motion().Animation.ViewTransitionScope,
		Timelines:           nil,
		Triggers:            defaultPlacedTriggers(),
		OverflowClip:        elementOverflowClip(boxNode),
		HasOverflowClip:     boxNode.overflowClip != nil,
		Margin:              placedMargin(spacingStyle(boxNode), scroll.scale),
		Padding:             placedPadding(spacingStyle(boxNode), scroll.scale),
		Transform:           info,
		X:                   boxNode.x,
		Y:                   boxNode.y,
		W:                   boxNode.w,
		H:                   boxNode.height,
		Text:                "",
		Declared:            nil,
	}

	fillPlacedMeta(item, boxNode, sty, elementID, scroll, scroller)

	if sty.Declared != nil {
		item.Declared = opts.declaredOf(sty)
	}

	if opts.IncludeText {
		item.Text = textIdx.textOf(boxNode.node)
	}
}

// cellRowID returns the id of the row that holds a table cell, or of the row
// group when the row has none. Rows and row groups have no box, so a cell is
// the only box that can name them.
func cellRowID(boxNode *box) string {
	row := boxNode.node.Parent
	if boxNode.style.Display != displayTableCell || row == nil {
		return ""
	}

	if id := row.AttrExact("id"); id != "" || row.Parent == nil {
		return id
	}

	switch row.Parent.Name {
	case htmlTbody, htmlThead, htmlTfoot:
		return row.Parent.AttrExact("id")
	default:
		return ""
	}
}

// spacingStyle returns the style whose margin and padding the box was laid out
// with: the override a relayout applied, or the cascade style.
func spacingStyle(boxNode *box) *ResolvedStyle {
	if boxNode.spacing != nil {
		return boxNode.spacing
	}

	return boxNode.style
}

// placedMargin returns the computed margin of sty in canvas points, ordered top,
// right, bottom, left, at the placement scale. A zero scale means one, the same
// default the sticky constraint uses.
func placedMargin(sty *ResolvedStyle, scale float64) [4]float64 {
	if scale == 0 {
		scale = 1
	}

	return [4]float64{
		sty.MarginTop * scale, sty.MarginRight * scale,
		sty.MarginBottom * scale, sty.MarginLeft * scale,
	}
}

// placedPadding returns the computed padding of sty in canvas points, in the
// order and at the scale placedMargin uses.
func placedPadding(sty *ResolvedStyle, scale float64) [4]float64 {
	if scale == 0 {
		scale = 1
	}

	return [4]float64{
		sty.PaddingTop * scale, sty.PaddingRight * scale,
		sty.PaddingBottom * scale, sty.PaddingLeft * scale,
	}
}

// placedTransformInfo resolves the transform metadata for one box while
// computing the box bake once: Own is the single boxTransformAccum call and
// World is the parent product of it, which is the same multiplication
// boxTransformAccum performs internally. Boxes without a static transform
// skip the bake entirely and hand the parent matrix through.
func placedTransformInfo(boxNode *box, parentAccum Matrix2D, viewport svgViewport) TransformInfo {
	if boxNode == nil || boxNode.style == nil {
		return TransformInfo{}
	}

	sty := boxNode.style
	originX, originY := resolveTransformOriginWithBox(sty.effects().TransformOrigin, boxNode, sty.effects().TransformBox, viewport)

	own := IdentityMatrix()
	world := parentAccum

	if sty.effects().HasTransform {
		own = boxTransformAccum(boxNode, IdentityMatrix(), viewport)
		world = parentAccum.Mul(own)
	}

	info := TransformInfo{
		OriginX:            originX,
		OriginY:            originY,
		Box:                sty.effects().TransformBox,
		Parent:             parentAccum,
		Own:                own,
		World:              world,
		HasMatrix:          sty.effects().HasTransform,
		HasTransform3D:     sty.effects().HasTransform3D,
		Perspective:        0,
		PerspectiveOriginX: 0,
		PerspectiveOriginY: 0,
		HasPerspective:     sty.effects().HasPerspective,
		Style:              sty.effects().TransformStyle,
		Backface:           sty.effects().BackfaceVisibility,
	}

	if sty.effects().HasPerspective {
		info.Perspective = sty.effects().PerspectiveDist
		info.PerspectiveOriginX, info.PerspectiveOriginY = perspectiveCenter(boxNode)
	}

	return info
}

// PlacedElements walks the laid-out element boxes in document order.
// A nil result returns nil. Paint and pagination are not required.
func PlacedElements(res *Result) []PlacedElement {
	if res == nil || res.root == nil {
		return nil
	}

	out := make([]PlacedElement, 0, len(res.boxes))
	WalkPlaced(res, func(elem *PlacedElement) {
		out = append(out, *elem)
	})

	return out
}

const patchAncScratchCap = 16

// finalizeSubtreeBoxPatches resolves any deferred PaintOnly base index in a
// mixed batch and validates that patches can be applied in batch order.
func finalizeSubtreeBoxPatches(root *box, patches []subtreeBoxPatch) bool {
	if root == nil || len(patches) == 0 {
		return false
	}

	hasCountChange := patchesHaveCountChange(patches)

	for idx := range patches {
		if patches[idx].oldElem <= 0 || patches[idx].newElem <= 0 {
			return false
		}

		if patches[idx].baseIdx >= 0 {
			continue
		}

		if hasCountChange {
			return false
		}

		foundIdx, ok := findPlacedElementIndex(root, patches[idx].box)
		if !ok {
			return false
		}

		patches[idx].baseIdx = foundIdx
	}

	return true
}

func patchesHaveCountChange(patches []subtreeBoxPatch) bool {
	for idx := range patches {
		if patches[idx].oldElem != patches[idx].newElem {
			return true
		}
	}

	return false
}

func findPlacedElementIndex(root, target *box) (int, bool) {
	count := 0

	var walk func(node *box) bool
	walk = func(node *box) bool {
		if node == nil {
			return false
		}

		if node == target {
			return true
		}

		if node.node != nil && node.node.Type == html.ElementNode {
			count++
		}

		for _, child := range node.children {
			if walk(child) {
				return true
			}
		}

		return false
	}

	if walk(root) {
		return count, true
	}

	return -1, false
}

// PrepareSubtreeBoxSplices applies each patch's element-count delta in batch
// order through spliceFn and returns the final element box count, updating each
// patch's baseIdx to its final post-batch index. It returns false if any two
// patches overlap.
func PrepareSubtreeBoxSplices(
	batch *SubtreeBatchResult, initialCount int,
	spliceFn func(baseIdx, oldElem, newElem int),
) (int, bool) {
	if batch == nil || !batch.SameBoxes || len(batch.boxPatches) == 0 {
		return 0, false
	}

	curCount := initialCount

	for idx := range batch.boxPatches {
		patch := &batch.boxPatches[idx]
		if patch.baseIdx < 0 || patch.baseIdx+patch.oldElem > curCount {
			return 0, false
		}

		delta := patch.newElem - patch.oldElem
		if !shiftPriorSubtreePatches(batch.boxPatches[:idx], patch.baseIdx, patch.oldElem, delta) {
			return 0, false
		}

		if spliceFn != nil && delta != 0 {
			spliceFn(patch.baseIdx, patch.oldElem, patch.newElem)
		}

		curCount += delta
	}

	return curCount, true
}

func shiftPriorSubtreePatches(prior []subtreeBoxPatch, baseIdx, oldElem, delta int) bool {
	for prevIdx := range prior {
		prev := &prior[prevIdx]
		kStart := prev.baseIdx
		kEnd := prev.baseIdx + prev.newElem

		if kStart < baseIdx+oldElem && baseIdx < kEnd {
			return false
		}

		if kStart >= baseIdx+oldElem {
			prev.baseIdx += delta
		}
	}

	return true
}

// ApplySubtreeBoxPatches walks only the patched subtrees of a batch, invoking
// fn for each element box inside a patched subtree and ancFn for each unique
// ancestor box up to the document root.
func ApplySubtreeBoxPatches(
	res *Result, batch *SubtreeBatchResult, opts WalkPlacedOptions,
	boxCount int,
	parentOf func(boxIdx int) int,
	textOf func(boxIdx int) string,
	fn func(boxIdx int, elem *PlacedElement),
	ancFn func(boxIdx int, opIDs []uint64, text string, updateText bool),
) bool {
	if res == nil || res.root == nil || batch == nil || !batch.SameBoxes || len(batch.boxPatches) == 0 {
		return false
	}

	capIDs, valid := estimateSubtreePatchOpIDs(res, batch.boxPatches, boxCount)
	if !valid {
		return false
	}

	allIDs := &placedIDs{each: nil, list: make([]uint64, 0, capIDs)}

	var item PlacedElement

	ancBoxes := make(map[int]*box, patchAncScratchCap)
	ancNeedText := make(map[int]*html.Node, patchAncScratchCap)
	ancOrder := make([]int, 0, patchAncScratchCap)

	var singleOldText, singleNewText string
	singleTextSplice := len(batch.boxPatches) == 1

	for idx := range batch.boxPatches {
		patch := &batch.boxPatches[idx]
		oldText, newText, rootTextChanged, ok := walkPatchedSubtreeBoxes(
			res, patch, opts, allIDs, &item, parentOf, textOf, fn,
		)

		if !ok {
			return false
		}

		if singleTextSplice && rootTextChanged {
			singleOldText = oldText
			singleNewText = newText
		}

		if !collectPatchedAncestors(
			patch, parentOf(patch.baseIdx), boxCount, rootTextChanged,
			parentOf, ancBoxes, ancNeedText, &ancOrder,
		) {
			return false
		}
	}

	emitPatchedAncestors(res.Ops, ancOrder, ancBoxes, ancNeedText, allIDs, singleOldText, singleNewText, textOf, ancFn)

	return true
}

func emitPatchedAncestors(
	ops []Op, ancOrder []int, ancBoxes map[int]*box, ancNeedText map[int]*html.Node,
	allIDs *placedIDs, oldSubtreeText, newSubtreeText string,
	textOf func(boxIdx int) string,
	ancFn func(boxIdx int, opIDs []uint64, text string, updateText bool),
) {
	for _, ancIdx := range ancOrder {
		anc := ancBoxes[ancIdx]
		opIDs := allIDs.within(ops, anc.opStart, anc.opEnd)

		if node, need := ancNeedText[ancIdx]; need {
			var text string
			if spliced, ok := SpliceUniqueText(textOf(ancIdx), oldSubtreeText, newSubtreeText); ok {
				text = spliced
			} else {
				text = node.TextContent()
			}
			ancFn(ancIdx, opIDs, text, true)
		} else {
			ancFn(ancIdx, opIDs, "", false)
		}
	}
}

// SpliceUniqueText updates an ancestor's cached text by replacing a child's
// text, when the old child text occurs exactly once.
func SpliceUniqueText(ancOld, oldSub, newSub string) (string, bool) {
	if oldSub == "" || len(ancOld) < len(oldSub) {
		return "", false
	}
	idx := strings.Index(ancOld, oldSub)
	if idx < 0 {
		return "", false
	}
	if strings.Contains(ancOld[idx+1:], oldSub) {
		return "", false
	}
	var b strings.Builder
	b.Grow(len(ancOld) - len(oldSub) + len(newSub))
	b.WriteString(ancOld[:idx])
	b.WriteString(newSub)
	b.WriteString(ancOld[idx+len(oldSub):])

	return b.String(), true
}

func estimateSubtreePatchOpIDs(res *Result, patches []subtreeBoxPatch, boxCount int) (int, bool) {
	capIDs := 0
	seenAnc := make(map[*box]struct{}, patchAncScratchCap)

	for idx := range patches {
		patch := &patches[idx]
		if patch.baseIdx < 0 || patch.baseIdx+patch.newElem > boxCount {
			return 0, false
		}

		capIDs += countSubtreeOpIDs(patch.box, len(res.Ops))

		for _, anc := range patch.ancestors {
			if anc == nil || anc.opEnd < anc.opStart || anc.opStart < 0 {
				continue
			}

			if _, seen := seenAnc[anc]; !seen {
				seenAnc[anc] = struct{}{}
				capIDs += anc.opEnd - anc.opStart + 1
			}
		}
	}

	return capIDs, true
}

func ancestorPlacedContext(
	ancestors []*box, layoutScale float64,
) (Matrix2D, svgViewport, placedScrollContext, placedScroller) {
	parentAccum := IdentityMatrix()
	viewport := svgViewport{x: 0, y: 0, w: 0, h: 0, set: false}
	scroll := placedScrollContext{parent: nil, blocked: false, scale: layoutScale}
	scroller := placedScroller{set: false, id: ""}

	for _, anc := range ancestors {
		if anc == nil {
			continue
		}

		info := placedTransformInfo(anc, parentAccum, viewport)
		if info.HasMatrix {
			parentAccum = info.World
		}

		viewport = childViewportForBox(anc, viewport)
		scroll = childScrollContext(anc, scroll)
		scroller = scrollerBelow(anc, scroller)
	}

	return parentAccum, viewport, scroll, scroller
}

func walkPatchedSubtreeBoxes(
	res *Result, patch *subtreeBoxPatch, opts WalkPlacedOptions,
	allIDs *placedIDs, item *PlacedElement,
	parentOf func(boxIdx int) int,
	textOf func(boxIdx int) string,
	fn func(boxIdx int, elem *PlacedElement),
) (string, string, bool, bool) {
	parentAccum, viewport, scroll, scroller := ancestorPlacedContext(patch.ancestors, opts.LayoutScale)
	parentIdx := parentOf(patch.baseIdx)
	curIdx := patch.baseIdx
	var oldText, newText string
	rootTextChanged := false

	opts.declared = make(map[*declaredStyle]map[string]string)
	endIdx := walkPlacedFunc(
		patch.box, res.Ops, parentIdx, parentAccum, viewport,
		func(elem *PlacedElement) {
			if curIdx == patch.baseIdx && opts.IncludeText {
				oldText = textOf(curIdx)
				newText = elem.Text
				rootTextChanged = oldText != newText
			}

			fn(curIdx, elem)

			curIdx++
		},
		allIDs, patch.baseIdx, item, opts, scroll, scroller, nil,
	)

	return oldText, newText, rootTextChanged, endIdx == patch.baseIdx+patch.newElem
}

func collectPatchedAncestors(
	patch *subtreeBoxPatch, currAncIdx, boxCount int, rootTextChanged bool,
	parentOf func(boxIdx int) int,
	ancBoxes map[int]*box, ancNeedText map[int]*html.Node, ancOrder *[]int,
) bool {
	for idx := len(patch.ancestors) - 1; idx >= 0; idx-- {
		anc := patch.ancestors[idx]
		if anc == nil || anc.node == nil || anc.node.Type != html.ElementNode {
			continue
		}

		if currAncIdx < 0 || currAncIdx >= boxCount {
			return false
		}

		if _, seen := ancBoxes[currAncIdx]; !seen {
			ancBoxes[currAncIdx] = anc

			*ancOrder = append(*ancOrder, currAncIdx)
		}

		if rootTextChanged {
			ancNeedText[currAncIdx] = anc.node
		}

		currAncIdx = parentOf(currAncIdx)
	}

	return true
}

// elementOverflowClip reads the ancestor overflow box clipOverflowTree
// recorded, in canvas points. Zero with no clip.
func elementOverflowClip(boxNode *box) [4]float64 {
	if boxNode == nil || boxNode.overflowClip == nil {
		return [4]float64{}
	}

	c := boxNode.overflowClip

	return [4]float64{c.x, c.y, c.w, c.h}
}

var emptyOperationIDs = []uint64{}

// appendOperationIDs collects the non-zero operation IDs in range in one
// pass, handing the caller a subslice of the shared backing.
func appendOperationIDs(ops []Op, start, end int, allIDs *[]uint64) []uint64 {
	if start < 0 || end < start || start >= len(ops) {
		return emptyOperationIDs
	}

	if end >= len(ops) {
		end = len(ops) - 1
	}

	if allIDs == nil {
		return collectOperationIDs(ops, start, end)
	}

	startIdx := len(*allIDs)

	for index := start; index <= end; index++ {
		if ops[index].ID != 0 {
			*allIDs = append(*allIDs, ops[index].ID)
		}
	}

	if len(*allIDs) == startIdx {
		return emptyOperationIDs
	}

	return slices.Clip((*allIDs)[startIdx:])
}

// placedIDs hands out the operation IDs of boxes. each holds the ID of every
// operation, and a box takes its stretch of it: the boxes around an operation
// then share one entry instead of copying it once per level. It is nil when an
// operation has no ID, and for a patch, which visits a few boxes only. list
// collects the IDs then.
type placedIDs struct {
	each, list []uint64
}

func newPlacedIDs(res *Result) *placedIDs {
	each := make([]uint64, len(res.Ops))

	for idx := range res.Ops {
		if res.Ops[idx].ID == 0 {
			return &placedIDs{each: nil, list: make([]uint64, 0, max(estimatePlacedOpIDs(res), len(res.Ops)))}
		}

		each[idx] = res.Ops[idx].ID
	}

	return &placedIDs{each: each, list: nil}
}

// within returns the IDs of the operations from start to end. The slice has no
// spare capacity, so an append by the caller copies it.
func (p *placedIDs) within(ops []Op, start, end int) []uint64 {
	if p.each == nil {
		return appendOperationIDs(ops, start, end, &p.list)
	}

	if start < 0 || end < start || start >= len(p.each) {
		return emptyOperationIDs
	}

	return slices.Clip(p.each[start:min(end+1, len(p.each))])
}

// collectOperationIDs copies the non-zero operation IDs in range into a fresh
// slice.
func collectOperationIDs(ops []Op, start, end int) []uint64 {
	count := 0

	for index := start; index <= end; index++ {
		if ops[index].ID != 0 {
			count++
		}
	}

	if count == 0 {
		return emptyOperationIDs
	}

	res := make([]uint64, 0, count)

	for index := start; index <= end; index++ {
		if ops[index].ID != 0 {
			res = append(res, ops[index].ID)
		}
	}

	return res
}
