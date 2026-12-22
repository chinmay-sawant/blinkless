package css

import (
	"context"
	"fmt"
	"slices"

	icss "github.com/chinmay-sawant/blinkless/internal/css"
)

// Relayout restyles doc for a new viewport and pointer state without
// reparsing the HTML or the stylesheet text. It shares doc's tree, which must
// not change between Apply and Relayout, and reuses its parsed sheets and
// font registry. Only the viewport-dependent collection gating for <link
// media> and @import media runs again. The cascade itself still runs in
// layout, because @media rules, vw/vh lengths, and percentages resolve
// against the viewport stored here.
//
// Use the result for the next layout and hit test. A source or theme change
// needs a fresh Apply, because Relayout keeps doc's tree and extra sheets. A
// nil doc returns ErrNilDocument and a non-positive size returns ErrBadSize.
func Relayout(
	ctx context.Context, doc *Document,
	width, height int, focus, hover, active string,
) (*Document, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("css: context: %w", err)
	}

	if doc == nil {
		return nil, ErrNilDocument
	}

	if width <= 0 || height <= 0 {
		return nil, ErrBadSize
	}

	if doc.root == nil {
		return nil, errUnreadable
	}

	media, kind, err := mediaType(doc.media)
	if err != nil {
		return nil, err
	}

	// State-only change (focus, hover, active) at the same viewport, or a
	// viewport-only resize when the tree has no <link media> or @import media
	// gating, over an untouched tree: the collected sheets and font registry
	// stay valid. This skips the loader, the DOM walk, and media re-gating.
	sameViewport := doc.widthPx == width && doc.heightPx == height
	vwPt, vhPt := 0.0, 0.0
	if sameViewport {
		vwPt, vhPt = doc.viewportWidthPt, doc.viewportHeightPt
	}
	if doc.version == doc.root.SheetVersion() &&
		(sameViewport || (doc.cache != nil && !doc.cache.HasViewportGating())) {
		sheets := doc.sheets
		if !sameViewport {
			sheets = slices.Clone(doc.sheets)
		}

		return &Document{
			root:             doc.root,
			sheets:           sheets,
			registry:         doc.registry,
			media:            kind,
			widthPx:          width,
			heightPx:         height,
			viewportWidthPt:  vwPt,
			viewportHeightPt: vhPt,
			state:            icss.MatchState{Focus: focus, Hover: hover, Active: active},
			extra:            doc.extra,
			cache:            doc.cache,
			version:          doc.version,
			states:           doc.states,

			restrictNetwork: doc.restrictNetwork,
			log:             doc.log,
			baseURL:         doc.baseURL,
			fetch:           doc.fetch,
			fontPaths:       doc.fontPaths,
		}, nil
	}

	opts := Options{
		WidthPx:  width,
		HeightPx: height,
		Media:    kind,
		Extra:    doc.extra,
		Focus:    focus,
		Hover:    hover,
		Active:   active,

		RestrictNetwork: doc.restrictNetwork,
		Log:             doc.log,
		BaseURL:         doc.baseURL,
		Fetch:           doc.fetch,
		FontPaths:       doc.fontPaths,
	}

	sheets, registry, err := collect(ctx, doc.root, opts, kind, media, doc.cache, doc)
	if err != nil {
		return nil, err
	}

	return &Document{
		root:     doc.root,
		sheets:   sheets,
		registry: registry,
		media:    kind,
		widthPx:  width,
		heightPx: height,
		state:    icss.MatchState{Focus: focus, Hover: hover, Active: active},
		extra:    doc.extra,
		cache:    doc.cache,
		version:  doc.root.SheetVersion(),
		states:   statesFor(sheets, doc),

		restrictNetwork: doc.restrictNetwork,
		log:             doc.log,
		baseURL:         doc.baseURL,
		fetch:           doc.fetch,
		fontPaths:       doc.fontPaths,
	}, nil
}

// statesFor reuses prev's state-pseudo memo when the collected sheets are the
// same objects, so a viewport relayout that changed nothing keeps the scan.
func statesFor(sheets []*icss.Stylesheet, prev *Document) *statePseudoMemo {
	if prev.states != nil && sameSheets(sheets, prev.sheets) {
		return prev.states
	}

	return new(statePseudoMemo)
}
