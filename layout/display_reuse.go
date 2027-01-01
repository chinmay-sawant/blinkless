package layout

import (
	"context"

	"github.com/chinmay-sawant/blinkless/internal/html"
	ilayout "github.com/chinmay-sawant/blinkless/internal/layout"
)

// ReuseCounts says how much of a display was copied from Options.Previous
// instead of being laid out.
type ReuseCounts struct {
	// Reused counts the copied element subtrees and Boxes the boxes in them.
	Reused, Boxes int
	// Moved and Recolored count the copied subtrees that changed position and
	// the ones that changed color.
	Moved, Recolored int
	// Cells counts the cells of rebuilt tables whose content was copied.
	Cells int
}

// ReuseCounts reports what this layout took from Options.Previous. It is zero
// for a display without retained state and for one an element patch produced.
func (d *Display) ReuseCounts() ReuseCounts {
	if d == nil {
		return ReuseCounts{}
	}

	return ReuseCounts(d.result.ReuseCounts())
}

// layoutDisplay lays a document out, on top of the previous display when the
// host named one.
func layoutDisplay(ctx context.Context, root *html.Node, opts ilayout.Options, options Options) (*ilayout.Result, error) {
	if !options.RetainState {
		return ilayout.LayoutContext(ctx, root, opts)
	}

	if prev := options.Previous; prev != nil {
		return ilayout.LayoutReusing(ctx, root, opts, prev.result, prev.Ops)
	}

	return ilayout.LayoutReusing(ctx, root, opts, nil, nil)
}
