package layout

import (
	"context"
	"slices"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Layout reuse is the incremental path of a full layout. A host that renders a
// template again after a data change hands in a new document that is mostly
// the old one. Laying it out from nothing repeats the placement of every
// subtree that did not change.
//
// The layout still runs from the root, and every parent that is not proven
// unchanged runs its own algorithm in full: margin collapsing, flex and grid
// sizing, table columns and collapsed borders. Only build asks, per element,
// whether the previous layout already holds this subtree. It does when all of
// these are true:
//
//   - both subtrees hold the same elements, attributes and text, in the same
//     order. class and style attributes are left out, because only the cascade
//     reads them and its result is compared next (layout_reuse_match.go);
//   - every element resolves to an equal style, or to one that differs only in
//     colors, backgrounds and shadows, which never change a size;
//   - every element is plain: in flow, unpositioned, without floats, counters,
//     generated content, images, groups, transforms or containment, so the
//     subtree neither reads nor changes the engine state around it;
//   - the element is built with the same inputs as before (reuseEnv), and
//     nothing outside the subtree changed its size or operations afterwards;
//   - the kept operations are exactly the ones the previous layout finished
//     with, and no ancestor clip cut into them.
//
// The kept operations and boxes are then copied and moved by the difference
// of the two positions. Where colors changed, the chrome of each changed box
// is painted again at the kept geometry and must differ from the kept chrome
// in color only, and text colors are mapped run by run
// (layout_reuse_copy.go). Any doubt at one element builds that element
// normally, and its children are asked in turn. The result equals a fresh
// layout down to the operation IDs.

// ReuseCounts says how much of a layout was copied from the previous one.
type ReuseCounts struct {
	// Reused counts the subtrees that were copied, Boxes the boxes in them.
	Reused, Boxes int
	// Moved and Recolored count the copied subtrees that changed position and
	// the ones that changed color.
	Moved, Recolored int
	// Cells counts the cells of rebuilt tables whose content was copied.
	Cells int
}

// reuseRequest asks one layout to record what a later one can reuse, and to
// reuse prev. ops are the operations the host kept for prev.
type reuseRequest struct {
	prev *Result
	ops  []Op
}

// WithPrevious is LayoutContext for a host that lays out successive versions
// of one page. prev is the result of the previous call, or nil, and ops are its
// operations as the host holds them now: operations the host edited in place
// disable the reuse. prev is only read, and the result never refers to it.
func WithPrevious(ctx context.Context, root *html.Node, opts Options, prev *Result, ops []Op) (*Result, error) {
	opts.reuse = &reuseRequest{prev: prev, ops: ops}

	return LayoutContext(ctx, root, opts)
}

// ReuseCounts reports what this layout copied from the previous one.
func (r *Result) ReuseCounts() ReuseCounts {
	if r == nil || r.reuse == nil {
		return ReuseCounts{}
	}

	return r.reuse.counts
}

// DropReuse forgets what a later layout could copy from r. An element patch
// calls it: the records describe the boxes and the styles of the layout, and
// comparing operations would miss a patch that kept their IDs and places.
func (r *Result) DropReuse() {
	if r != nil {
		r.reuse = nil
	}
}

// reuseOptions are the options a kept subtree depends on. Sheets and State are
// absent because the cascade is their only reader for a plain element, and
// Images because plain elements load none.
type reuseOptions struct {
	width, height, zoom, lineHeight   float64
	font                              *pdf.Font
	faces                             *pdf.FaceSet
	registry                          *pdf.Registry
	registryVersion                   uint64
	media                             string
	background, rounded, inside, filt bool
}

// reuseOptionsOf reports false for a mode reuse does not cover.
func reuseOptionsOf(opts Options) (reuseOptions, bool) {
	if opts.PaginatedPDF || opts.DebugBoxes || opts.ForcedColorsActive || opts.ViewportCull || opts.testCfg != nil {
		return reuseOptions{}, false
	}

	return reuseOptions{
		width: opts.Width, height: opts.Height, zoom: zoomScale(opts.Zoom), lineHeight: opts.NormalLineHeightRatio,
		font: opts.Font, faces: opts.Faces, registry: opts.Registry, registryVersion: opts.Registry.Version(),
		media: opts.Media, background: opts.Background, rounded: opts.HostRoundedBackgrounds,
		inside: opts.InsideBorders, filt: opts.HostFilters,
	}, true
}

// reuseEnv is the engine state around an element that its plain subtree can
// read. Stacking and paint order state is not here: the copy takes the current
// one.
type reuseEnv struct {
	availW, imgMaxW, inlineCBW float64
	flowCB                     flowCBState
	flowWritingMode            string
	transformDepth             int
	imgIndefinite              bool
	flexItem, parentFlexOrGrid bool
}

// boxReuse is what one layout records about one box it built.
type boxReuse struct {
	box *box
	env reuseEnv
	// style is the style the box was built with when it is not the cascade
	// result: a flex item with forced sizes, or a collapsed margin.
	style *ResolvedStyle
	// posX and posY are the position build was asked for, the other values the
	// geometry and operation count when it returned. A box whose parent changed
	// any of them later, other than by moving it, is not reusable.
	posX, posY                  float64
	x, y, w, h                  float64
	firstBaseline, lastBaseline float64
	ops                         int32
	// idBase is the operation ID counter before the build and ids how many it
	// gave out.
	idBase, ids uint64
	live        bool
}

// reuseState belongs to one layout. nodes, recs and the fingerprint stay with
// its Result for the next layout; the rest is dropped when the layout ends.
type reuseState struct {
	opts  reuseOptions
	nodes []reuseNode
	recs  []boxReuse
	cells []cellReuse
	// deferred has a bit per operation ID, set for the chrome layout holds back
	// until the whole tree is built. An early overflow clip does not reach it.
	deferred []uint64
	opSum    uint64
	opLen    int
	counts   ReuseCounts
	// storage is the pooled header of the lists above (layout_reuse_pool.go).
	storage *reuseStorage

	prev    *reuseState
	prevOps []Op
	// match holds the previous index of each node, or -1, and class how the
	// whole subtree compares.
	match []int32
	class []reuseClass
	// at is the element being built and next where its children are searched.
	at, next int32
	// nextCell is the same for the cells of a table, which are measured before
	// any of them is built. cellNodes holds the node of each entry of cells.
	nextCell  int32
	cellNodes []int32
	index     map[*html.Node]int32

	chrome *engine
	styles []ResolvedStyle
	over   map[reuseOverrideKey]*ResolvedStyle
	// boxes lists the subtree being copied, whose root is the node boxBase.
	boxes   []reuseBox
	boxBase int32
	// envParent is the parent reuseParentOf looked at last, with its answer.
	envParent                  *html.Node
	envFlexItem, envFlexOrGrid bool
	// columns counts the multi-column containers being built.
	columns int
}

// reuseColumns turns reuse off inside a multi-column container until the
// returned function runs. Its content is built in one place and then cut into
// columns by comparing positions, and the rounding of a move is enough to put a
// line on the other side of a cut.
func (e *engine) reuseColumns() func() {
	state := e.reuse
	if state == nil {
		return func() {}
	}

	state.columns++

	return func() { state.columns-- }
}

// startReuse prepares e to record and to reuse. It does nothing for a layout
// that did not ask, and for a mode reuse does not cover.
func (e *engine) startReuse(root *html.Node, request *reuseRequest) {
	if request == nil {
		return
	}

	opts, ok := reuseOptionsOf(e.opts)
	if !ok {
		return
	}

	// While a window is being resized, the next layout has another size again and
	// could copy nothing, so this one only remembers its own size.
	if prev := request.prev; prev != nil && prev.reuse != nil &&
		(prev.reuse.opts.width != opts.width || prev.reuse.opts.height != opts.height) {
		e.reuseResized = &reuseState{opts: opts, at: -1, opLen: -1}

		return
	}

	state := newReuseState(opts)
	state.collect(e, root)
	e.reuse = state

	prev := request.prev
	if prev == nil || prev.reuse == nil || prev.reuse.opts != opts ||
		prev.reuse.opLen != len(request.ops) || prev.reuse.opSum != sumReuseOps(request.ops) {
		return
	}

	state.prev, state.prevOps = prev.reuse, request.ops

	// The page is about as large as before. Growing step by step would copy the
	// records several times.
	state.recs = slices.Grow(state.recs, len(prev.reuse.recs)+len(prev.reuse.recs)/8)
	state.cells = slices.Grow(state.cells, len(prev.reuse.cells)+len(prev.reuse.cells)/16)
	state.cellNodes = slices.Grow(state.cellNodes, cap(state.cells))

	state.compare()
}

// finishReuse hands the records to the result.
func (e *engine) finishReuse(res *Result) {
	state := e.reuse
	if state == nil {
		res.reuse, e.reuseResized = e.reuseResized, nil

		return
	}

	// A flex or grid pass can build an item twice and keep the second box, so
	// only a record whose box is in the final tree counts.
	for _, boxNode := range res.boxes {
		if boxNode.reuseIdx > 0 {
			rec := &state.recs[boxNode.reuseIdx-1]
			rec.live = rec.box == boxNode
		} else if boxNode.reuseIdx < 0 {
			rec := &state.cells[-boxNode.reuseIdx-1]
			rec.live = rec.box == boxNode
		}
	}

	state.opLen, state.opSum = len(res.Ops), sumReuseOps(res.Ops)
	// match, class and cellNodes hold no pointers and wait for recycle.
	state.prev, state.prevOps = nil, nil
	state.chrome, state.over, state.boxes = nil, nil, nil
	state.index, state.envParent = nil, nil
	res.reuse = state
	e.reuse = nil
}

// reuseScope is one element build between openReuse and closeReuse.
type reuseScope struct {
	active     bool
	idx        int32
	at, next   int32
	env        reuseEnv
	posX, posY float64
	idBase     uint64
	ops        int
	chrome     int
	counters   [4]int
	stackCtx   int32
}

// openReuse runs at the start of build. It returns the kept box when the
// previous layout has this subtree, and otherwise starts a record of the build.
func (e *engine) openReuse(node *html.Node, availW, posX, posY float64) (reuseScope, *box) {
	state := e.reuse
	if state == nil || e.noEmit {
		return reuseScope{}, nil
	}

	idx := state.find(node)
	if idx < 0 {
		return reuseScope{}, nil
	}

	scope := reuseScope{active: true, idx: idx, at: state.at, next: state.next, posX: posX, posY: posY}

	if state.nodes[idx].plain {
		var ok bool
		if scope.env, ok = e.reuseEnvOf(node, availW); !ok {
			scope.idx = -1
		} else if kept := e.reuseSubtree(node, &scope); kept != nil {
			state.next = state.nodes[idx].end

			return reuseScope{}, kept
		}
	} else {
		scope.idx = -1
	}

	state.at, state.next = idx, idx+1
	scope.idBase, scope.ops, scope.chrome = e.nextOpID, len(e.ops), len(e.deferredChrome)
	scope.counters, scope.stackCtx = e.reuseCounters(), e.nextStackCtx

	return scope, nil
}

// closeReuse runs when build returns and records a plain box.
func (e *engine) closeReuse(scope reuseScope, boxNode *box) {
	state := e.reuse
	if !scope.active || state == nil {
		return
	}

	state.next = state.nodes[state.at].end
	state.at = scope.at

	if scope.next > state.next {
		state.next = scope.next
	}

	if boxNode == nil || scope.idx < 0 || len(e.deferredChrome) < scope.chrome ||
		scope.counters != e.reuseCounters() || scope.stackCtx != e.nextStackCtx {
		return
	}

	node := &state.nodes[scope.idx]
	if boxNode.node != node.node || boxNode.opStart != scope.ops {
		return
	}

	rec := boxReuse{
		box: boxNode, env: scope.env, posX: scope.posX, posY: scope.posY,
		x: boxNode.x, y: boxNode.y, w: boxNode.w, h: boxNode.height,
		firstBaseline: boxNode.firstBaseline, lastBaseline: boxNode.lastBaseline,
		ops:    reuseIndex(len(e.ops) - scope.ops),
		idBase: scope.idBase, ids: e.nextOpID - scope.idBase,
	}

	for idx := scope.chrome; idx < len(e.deferredChrome); idx++ {
		rec.ops += reuseIndex(len(e.deferredChrome[idx].ops))
	}

	current := e.stylePtr(node.node)
	if boxNode.style != current || current.groups != nil {
		return
	}

	if current != node.style {
		rec.style = state.keepStyle(current)
	}

	state.record(scope.idx, rec)
}

// record stores rec for the element at idx, replacing one of a build whose box
// was discarded.
func (s *reuseState) record(idx int32, rec boxReuse) {
	node := &s.nodes[idx]
	if node.rec == 0 {
		s.recs = append(s.recs, rec)
		node.rec = reuseIndex(len(s.recs))
	} else {
		s.recs[node.rec-1] = rec
	}

	rec.box.reuseIdx = node.rec
}

// reuseCounters are the engine counters a plain subtree leaves alone. A build
// that moved one is not recorded.
func (e *engine) reuseCounters() [4]int {
	flags := 0
	if e.needsXformStamp {
		flags |= 1
	}

	if e.textFillAny {
		flags |= 2
	}

	return [4]int{e.stickySeq, e.nextGroupID, e.posSeqNext, flags}
}

// reuseEnvOf reads the inputs of one build. It reports false inside an active
// float, a paint group or a multi-column container, and while an ancestor overrides
// the style of an element below node.
func (e *engine) reuseEnvOf(node *html.Node, availW float64) (reuseEnv, bool) {
	if e.reuse.columns > 0 || e.savedBFCFloats != nil || e.blendGroup != nil || e.inFlowStrip > 0 ||
		e.blendMode != "" && e.blendMode != blendNormal {
		return reuseEnv{}, false
	}

	if floats := e.bfcFloats; floats != nil &&
		(floats.hasLeft || floats.hasRight || len(floats.above) > 0 || floats.leftShape != nil || floats.rightShape != nil) {
		return reuseEnv{}, false
	}

	for idx := range e.styleOverrides {
		for up := e.styleOverrides[idx].node; up != nil && up != node; {
			if up = up.Parent; up == node {
				return reuseEnv{}, false
			}
		}
	}

	flexItem, flexOrGrid := e.reuseParentOf(node)

	return reuseEnv{
		availW: availW, imgMaxW: e.imgMaxW, inlineCBW: e.inlineCBW, flowCB: e.flowCB, flowWritingMode: e.flowWritingMode,
		transformDepth: e.transformCBDepth, imgIndefinite: e.imgCBIndefinite,
		flexItem: flexItem, parentFlexOrGrid: flexOrGrid,
	}, true
}

// reuseParentOf reports whether the box around node is a flex container, and
// whether it is a flex or grid container. The cells of a row ask in turn.
func (e *engine) reuseParentOf(node *html.Node) (bool, bool) {
	state := e.reuse
	if len(e.styleOverrides) > 0 || len(e.syntheticStyles) > 0 {
		return e.isFlexItemNode(node), e.parentIsFlexOrGrid(node)
	}

	if node.Parent == nil || state.envParent != node.Parent {
		state.envParent = node.Parent
		state.envFlexItem, state.envFlexOrGrid = e.isFlexItemNode(node), e.parentIsFlexOrGrid(node)
	}

	return state.envFlexItem, state.envFlexOrGrid
}

// reuseStyleSlab is how many private style copies one allocation holds.
const reuseStyleSlab = 32

// keepStyle copies a style out of the engine's pooled storage.
func (s *reuseState) keepStyle(style *ResolvedStyle) *ResolvedStyle {
	if len(s.styles) == cap(s.styles) {
		s.styles = make([]ResolvedStyle, 0, reuseStyleSlab)
	}

	s.styles = append(s.styles, *style)

	return &s.styles[len(s.styles)-1]
}

// reuseIndex narrows an index or a count of the nodes, boxes or operations of
// one page.
func reuseIndex(value int) int32 {
	return int32(value) //nolint:gosec // a page holds far fewer than 1<<31 of any of these
}
