package layout

import "testing"

// A crispEdges SVG raster is drawn at one pixel per CSS pixel, so its image
// op asks the painter for nearest-neighbour sampling; that keeps the edges
// hard at every zoom. Other SVGs and author keywords are left alone.
func TestCrispEdgesSVGImageRendering(t *testing.T) {
	t.Parallel()

	keyword := func(mode, extra string) string {
		doc := layoutHTML(t, `<html><body style="margin:0"><svg width="120" height="64" viewBox="0 0 120 64"`+
			extra+`><polygon points="8,58 112,40 30,6" style="shape-rendering:`+mode+`;fill:#1f4b99"/></svg></body></html>`)

		ops := opsOfKind(doc, OpImage)
		if len(ops) != 1 {
			t.Fatalf("want one image op, got %d", len(ops))
		}

		return ops[0].ImageRendering()
	}

	if got := keyword("crispEdges", ""); got != "pixelated" {
		t.Errorf("crispEdges svg image-rendering = %q, want pixelated", got)
	}

	if got := keyword("geometricPrecision", ""); got != imageRenderingAuto {
		t.Errorf("smooth svg image-rendering = %q, want auto", got)
	}

	if got := keyword("crispEdges", ` style="image-rendering:crisp-edges"`); got != "crisp-edges" {
		t.Errorf("author keyword = %q, want crisp-edges kept", got)
	}
}
