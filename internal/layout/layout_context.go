package layout

import (
	"context"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// rasterContext is the engine context for SVG work. Public Layout stores
// context.Background when the caller did not supply one.
func (e *engine) rasterContext() context.Context {
	if e != nil && e.ctx != nil {
		return e.ctx
	}

	return context.Background()
}

// newEngine constructs the layout engine state (extracted from LayoutContext
// for clarity).
func newEngine(
	ctx context.Context, opts Options, faces *pdf.FaceSet, font *pdf.Font,
	styles map[*html.Node]*ResolvedStyle, containers map[*html.Node]sizeContainer, ops []Op,
) *engine {
	return &engine{
		opts:               opts,
		ctx:                ctx,
		font:               font,
		faces:              faces,
		registry:           opts.Registry,
		styles:             styles,
		scale:              zoomScale(opts.Zoom),
		containers:         containers,
		ops:                ops,
		gridMemoBypass:     opts.gridMemoBypass,
		flexMinBypass:      opts.flexMinBypass,
		blockIntrinsicMemo: newBlockIntrinsicMemo(),
		blockMemoBypass:    opts.blockMemoBypass,
		testCfg:            resolveTestConfig(ctx, opts),
	}
}

const minBoxesCap = 16

// finalizeResult builds the display list and Result from the constructed
// engine (extracted from LayoutContext for clarity).
func finalizeResult(eng *engine, root *html.Node, opts Options) (*Result, error) {
	eng.seedInitialContainingBlock()
	eng.numberFootnotes(root)

	boxNode := eng.build(root, opts.Width, 0, 0)
	eng.buildFootnoteBodies(boxNode, opts.Width)

	if eng.err != nil {
		return nil, eng.err
	}
	// Anchor positioning: move absolute and fixed boxes with an in-scope
	// anchor and a position-area, selecting the winning fallback by
	// position-try-order and position-visibility. Runs before chrome merge
	// so shifted boxes carry their backgrounds and borders.
	eng.resolveAnchorPositions(boxNode)
	eng.paintMathMLRadicals(boxNode)
	// Named-flow remainders with no later region are hidden before the chrome
	// merge (op indices are still valid here).
	eng.finishNamedFlows()
	// Merge deferred background/border ops before stamping sticky/fixed flags
	// and CSS transforms (those passes need final op indices).
	eng.finalizeChrome(boxNode)
	eng.applySeqOrder(boxNode)

	boxesCap := len(eng.boxChunks) * defaultBoxChunkSize
	if boxesCap < minBoxesCap {
		boxesCap = minBoxesCap
	}

	// The flattened box list is rented from the box pool at exact capacity
	// and handed to the Result, which owns it past this run. Oversized runs
	// bypass the pool inside rentBoxPtrs and allocate directly, so one huge
	// document cannot pin memory for later small ones. Result.Release hands
	// the backing back; until then it is released with the Result by the
	// garbage collector.
	rented := rentBoxPtrs(boxesCap)
	boxes := rented[:0]
	flattenBoxes(boxNode, &boxes)

	for _, c := range eng.spareChunks {
		putStyleChunk(c)
	}

	eng.spareChunks = nil

	if len(eng.overrideStyleChunks) > 0 {
		eng.styleChunks = append(eng.styleChunks, eng.overrideStyleChunks...)
		eng.overrideStyleChunks = nil
	}

	for _, c := range eng.spareBoxChunks {
		putBoxChunk(c)
	}

	eng.spareBoxChunks = nil

	res := &Result{
		Ops:            eng.ops,
		Width:          opts.Width,
		Height:         opts.Height,
		pageSnapHeight: eng.pageSnapHeight,
		root:           boxNode,
		rootBox:        boxNode,
		boxes:          boxes,
		styles:         eng.styles,
		styleChunks:    eng.styleChunks,
		boxChunks:      eng.boxChunks,
		childSlabs:     eng.childSlabs,
		storeChunks:    eng.storeChunks,
	}
	if boxNode != nil {
		res.Height = boxNode.y + boxNode.height
	}

	if res.Height < eng.height {
		res.Height = eng.height
	}
	// The canvas is final now: the canvas default fill must cover it, not the
	// root box it was emitted for (root margins and a viewport-raised canvas
	// make the two differ).
	canvasH := res.Height
	if opts.Height > canvasH {
		canvasH = opts.Height
	}

	applyCanvasBackgroundGeometry(res.Ops, res.Width, canvasH)
	// Paint-time CSS transforms/opacity: stamp composed CTMs after geometry
	// is final so transform-origin % resolves against the border box.
	// Skip the full tree walk when no element had transform/opacity.
	if eng.needsXformStamp {
		propagatePerspective(boxNode)
		stampBoxTransforms(boxNode, IdentityMatrix(), res.Ops, stampMedia(opts))
	}

	res.MaxContentX, res.HasFragmentLinks = censusOps(res.Ops, opts.Width)

	eng.finishReuse(res)

	// The run is over: drop the per-run caches the Result did not adopt.
	eng.releaseScratch()

	return res, nil
}

// stampMedia is the media the transform stamp sees. The stamp keeps hidden
// back faces only for print media; PaginatedPDF hides that exemption so
// paginating PDF output culls them like screen.
func stampMedia(opts Options) string {
	if opts.PaginatedPDF {
		return "screen"
	}

	return opts.Media
}
