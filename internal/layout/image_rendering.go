package layout

import "strings"

// image-rendering (CSS Images, SVG 1.1 keywords) hints how an image is
// resampled: auto | optimizeQuality | optimizeSpeed | pixelated | crisp-edges.
//
// The engine does not resample: the page is a drawing list. The keyword is
// stored on the image's resolved style and carried on the OpImage extra, so a
// host that replays the list can pick its own filter. pixelated and
// crisp-edges ask for nearest-neighbor scaling and optimizeSpeed allows it.
// The property inherits.

const (
	imageRenderingProp    = "image-rendering"
	imageRenderingAuto    = "auto"
	imageRenderingQuality = "optimizeQuality"
	imageRenderingSpeed   = "optimizeSpeed"
	// imageRenderingSpeedKeyword is the lowercase token the switch matches.
	imageRenderingSpeedKeyword = "optimizespeed"
	imageRenderingPixelated    = "pixelated"
	imageRenderingCrisp        = "crisp-edges"
)

// applyImageRenderingProps owns image-rendering. Registered in styleGroups
// (style_cascade.go). A token outside the keywords is refused, so the
// previous value stays.
func applyImageRenderingProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext, _ *ResolvedStyle, _ bool,
) bool {
	if prop != imageRenderingProp {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case "auto":
		style.editImages().ImageRendering = imageRenderingAuto
	case "optimizequality":
		style.editImages().ImageRendering = imageRenderingQuality
	case imageRenderingSpeedKeyword:
		style.editImages().ImageRendering = imageRenderingSpeed
	case imageRenderingPixelated:
		style.editImages().ImageRendering = imageRenderingPixelated
	case imageRenderingCrisp:
		style.editImages().ImageRendering = imageRenderingCrisp
	}

	return true
}

// inheritExtraProps copies inherited properties the full inherit mask cannot
// hold: image-rendering and the text-stroke trio.
func inheritExtraProps(dst, parent *ResolvedStyle, raw map[string]string) {
	if _, ok := raw[imageRenderingProp]; !ok {
		dst.editImages().ImageRendering = parent.images().ImageRendering
	}

	inheritTextStroke(dst, parent, raw)
	inheritTextFillColor(dst, parent, raw)

	if _, ok := raw[webkitTextFillColorProp]; !ok {
		copyTextFillColor(dst, parent)
	}
	inheritTriggerProps(dst, parent, raw)
	inheritDeclaredProps(dst, parent, raw)
}

// withImageRendering records the image-rendering keyword on an image op.
// auto is the default and is not stored.
func (op Op) withImageRendering(keyword string) Op {
	if keyword == "" || keyword == imageRenderingAuto {
		return op
	}

	extra := op.detachedExtraCopy()
	extra.ImageRendering = keyword
	op.opExtra = extra

	return op
}

// ImageRendering returns the image-rendering keyword of an image op:
// "auto", "optimizeQuality", "optimizeSpeed", "pixelated" or "crisp-edges".
func (op Op) ImageRendering() string {
	if op.opExtra == nil || op.opExtra.ImageRendering == "" {
		return imageRenderingAuto
	}

	return op.opExtra.ImageRendering
}
