package layout

import "testing"

// A translucent stroke color is left out of a tiled stroke-image, so the host
// that paints it beneath applies its alpha once.
func TestTextStrokeTileLeavesTranslucentColorToHost(t *testing.T) {
	t.Parallel()

	ops := textTileColorless(t, "-webkit-text-stroke-width:1px;stroke-color:rgba(0,0,255,.5);stroke-image:url(q.png);"+
		"stroke-break:clone;stroke-size:40px 40px;stroke-repeat:no-repeat;stroke-position:right bottom", textTileQuadPNG(4))
	at, _ := textTileImage(t, ops[0], true)

	if got := at(1, 1); got.A != 0 {
		t.Errorf("color baked under the tile: %v, want a transparent pixel", got)
	}
}
