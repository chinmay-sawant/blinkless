package layout

import (
	"context"
	"errors"
	"fmt"

	"github.com/chinmay-sawant/blinkless/internal/errs"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// ResolveStyles runs the same cascade LayoutContext uses. Convert uses it
// once so independent blocks share interned style pointers.
func ResolveStyles(ctx context.Context, root *html.Node, opts Options) (map[*html.Node]*ResolvedStyle, error) {
	if root == nil {
		return nil, errors.New("layout: nil root")
	}

	if err := opts.validate(); err != nil {
		return nil, err
	}

	if ctx == nil {
		return nil, errs.ErrNilContext
	}

	styles, _, err := resolveStylesForLayoutContext(ctx, root, opts)
	if err != nil {
		return nil, fmt.Errorf("layout: style resolution: %w", err)
	}

	return styles, nil
}
