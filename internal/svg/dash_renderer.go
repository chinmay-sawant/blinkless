package svg

import (
	"image"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
)

// svgDashRenderer rasterizes like the canvas rasterizer but draws
// stroke-dasharray and stroke-dashoffset in user units, as SVG defines them.
//
// The pinned canvas rasterizer multiplies a dash array by the stroke width
// (canvas.ScaleDash) because canvas itself states dashes in stroke widths. An
// SVG stroke-width:4 with stroke-dasharray:"14 8" therefore drew 56/32 instead
// of 14/8. RenderPath divides the lengths by the stroke width first, so the
// rasterizer's multiplication lands on the written values.
type svgDashRenderer struct {
	*rasterizer.Rasterizer
}

// RenderPath restates the dash lengths in stroke widths, then draws the path.
func (r svgDashRenderer) RenderPath(path *canvas.Path, style canvas.Style, m canvas.Matrix) {
	if len(style.Dashes) > 0 && style.StrokeWidth > 0 {
		dashes := make([]float64, len(style.Dashes))
		for idx, dash := range style.Dashes {
			dashes[idx] = dash / style.StrokeWidth
		}

		style.Dashes = dashes
		style.DashOffset /= style.StrokeWidth
	}

	r.Rasterizer.RenderPath(path, style, m)
}

// drawCanvas draws c on a new image at resolution, like rasterizer.Draw, but
// with dashes in user units (see svgDashRenderer).
func drawCanvas(c *canvas.Canvas, resolution canvas.Resolution) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, int(c.W*resolution.DPMM()+0.5), int(c.H*resolution.DPMM()+0.5)))
	ras := rasterizer.FromImage(img, resolution, nil)
	c.RenderTo(svgDashRenderer{ras})
	ras.Close()

	return img
}
