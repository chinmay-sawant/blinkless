package layout

import (
	"image"
	"math"
)

// pixelRect converts a rectangle in the CSS pixels of ref to the pixels of its
// payload. They differ for an SVG, whose raster is denser than its size.
func (ref *imageRef) pixelRect(rect image.Rectangle) image.Rectangle {
	width, height, _, ok := imageDims(ref.data)
	if !ok || ref.w <= 0 || ref.h <= 0 || width == ref.w && height == ref.h {
		return rect
	}

	scaleX, scaleY := float64(width)/float64(ref.w), float64(height)/float64(ref.h)

	return image.Rect(
		int(math.Round(float64(rect.Min.X)*scaleX)), int(math.Round(float64(rect.Min.Y)*scaleY)),
		int(math.Round(float64(rect.Max.X)*scaleX)), int(math.Round(float64(rect.Max.Y)*scaleY)),
	)
}
