package layout

import (
	"context"
	"errors"
	"fmt"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/errs"
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// ContextWithStyles renders the document with a caller-provided cascade.
// styles must come from ResolveStyles over the same root and options; they are
// reused only when the sheets carry no @container rules, otherwise the full
// container remount runs and the argument is ignored. Zoom changes do not
// invalidate them because opts.Zoom only feeds engine.scale (layout.go:1174).
func ContextWithStyles(
	ctx context.Context, root *html.Node, opts Options,
	styles map[*html.Node]*ResolvedStyle,
) (*Result, error) {
	return layoutContextWithStyles(ctx, root, opts, nil, styles)
}

// layoutContextWithStyles is the shared body of LayoutContext, WithWorkspace,
// and ContextWithStyles. A non-nil styles map skips style resolution
// unless the sheets carry @container rules, in which case the map is ignored
// and containers are populated by the full remount.
func layoutContextWithStyles(
	ctx context.Context,
	root *html.Node, opts Options, workspace *Workspace,
	styles map[*html.Node]*ResolvedStyle,
) (*Result, error) {
	if root == nil {
		return nil, errors.New("layout: nil root")
	}

	if err := opts.validate(); err != nil {
		return nil, err
	}

	if ctx == nil {
		return nil, errs.ErrNilContext
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("layout: context: %w", err)
	}

	faces, err := pdf.LoadDefaultFaces()
	if err != nil {
		return nil, fmt.Errorf("layout: load default faces: %w", err)
	}

	if opts.Faces != nil {
		faces = opts.Faces
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("layout: context: %w", err)
	}

	font := opts.Font
	if font == nil {
		font = faces.Regular
	}

	var (
		containers  map[*html.Node]sizeContainer
		storeChunks [][]ResolvedStyle
		opCap       int
	)

	opts.Sheets = withUAQuotes(root, opts.Sheets)

	if styles == nil || css.HasContainerRules(opts.Sheets) {
		var elemCount int
		styles, containers, storeChunks, elemCount, err = resolveStylesForLayoutContextChunks(ctx, root, opts)
		if err != nil {
			return nil, fmt.Errorf("layout: style resolution: %w", err)
		}

		opCap = estimateOpCapacityFromCount(elemCount)
	} else {
		opCap = estimateOpCapacity(root)
	}

	// Closures keep the options past the layout, so the request must not stay.
	request := opts.reuse
	opts.reuse = nil

	if request != nil {
		// The page is about as large as before.
		opCap = max(opCap, len(request.ops)+len(request.ops)/16)
	}

	ops := workspaceOps(workspace, opCap)

	eng := newEngine(ctx, opts, faces, font, styles, containers, ops)
	eng.storeChunks = storeChunks
	eng.startReuse(root, request)

	//nolint:contextcheck // ctx is stored on the engine and read by SVG calls
	return finalizeResult(eng, root, opts)
}
