package layout

import (
	"github.com/chinmay-sawant/blinkless/internal/html"
	"net/url"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/svg"
)

func maskImageEnabled(value string) bool {
	if value == "" || value == "none" {
		return false
	}

	// Fast path for the initial value: every element carries mask-image:none
	// unless the author declares otherwise, and splitting that one keyword
	// through splitParenArgs only to rediscover "none" costs a slice per
	// box (maskGroupRequested runs in pushZ and pushInlineBlend). "" and a
	// lone "none" can never enable a mask, so answer without parsing.
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return false
	}

	layers, ok := splitMaskLayerList(value)
	if !ok {
		return false
	}

	for _, layer := range layers {
		if !strings.EqualFold(strings.TrimSpace(layer), "none") {
			return true
		}
	}

	return false
}

func (e *engine) maskDescriptor(style ResolvedStyle) *MaskDescriptor {
	images, ok := splitMaskLayerList(style.effects().MaskImage)
	if !ok || len(images) == 0 {
		return nil
	}

	borders := style.borders()
	descriptor := &MaskDescriptor{
		Layers: make([]MaskLayer, 0, len(images)),
		BorderInsets: [4]float64{
			e.scalePt(borders.BorderTop.Width),
			e.scalePt(borders.BorderRight.Width),
			e.scalePt(borders.BorderBottom.Width),
			e.scalePt(borders.BorderLeft.Width),
		},
		PaddingInsets: [4]float64{
			e.scalePt(style.PaddingTop),
			e.scalePt(style.PaddingRight),
			e.scalePt(style.PaddingBottom),
			e.scalePt(style.PaddingLeft),
		},
	}

	hasResolved := false

	for index, source := range images {
		layer := MaskLayer{
			Source:       strings.TrimSpace(source),
			Mode:         maskLayerValue(style.effects().MaskMode, index, maskModeMatchSource),
			Composite:    maskLayerValue(style.effects().MaskComposite, index, maskCompositeAdd),
			Position:     maskLayerValue(style.effects().MaskPosition, index, maskInitialPosition),
			Repeat:       maskLayerValue(style.effects().MaskRepeat, index, "repeat"),
			Size:         maskLayerValue(style.effects().MaskSize, index, "auto"),
			Origin:       maskLayerValue(style.effects().MaskOrigin, index, "border-box"),
			Clip:         maskLayerValue(style.effects().MaskClip, index, "border-box"),
			ImageBytes:   nil,
			PixelWidth:   0,
			PixelHeight:  0,
			Preprocessed: false,
		}

		if chosen, ok := maskImageSetChoice(layer.Source); ok {
			layer.Source = chosen
		}

		if isGradientFunc(layer.Source) {
			e.fillMaskGradient(&layer, style)

			if layer.Mode == maskModeMatchSource {
				layer.Mode = maskModeAlpha
			}
			hasResolved = true
		} else if !strings.EqualFold(layer.Source, "none") {
			layer = e.resolveMaskLayer(layer, style.effects().MaskType)
			if len(layer.ImageBytes) == 0 {
				// Unresolved or undecodable mask image URLs (such as empty or
				// failed data: URIs) must not emit an invalid mask layer with
				// nil ImageBytes.
				continue
			}
			hasResolved = true
		}

		descriptor.Layers = append(descriptor.Layers, layer)
	}

	if !hasResolved || len(descriptor.Layers) == 0 {
		return nil
	}

	// The current paint-list subset emits the first resolved layer as the
	// group's ready-to-paint mask raster. Multi-layer composition remains
	// outside this subset.
	if len(descriptor.Layers) > 0 {
		layer := descriptor.Layers[0]
		if len(layer.ImageBytes) > 0 {
			descriptor.Raster = &MaskRaster{
				ImageBytes:  layer.ImageBytes,
				PixelWidth:  layer.PixelWidth,
				PixelHeight: layer.PixelHeight,
			}
		}
	}

	return descriptor
}

// maskGradientMinPt is the raster side used when the element has no definite
// positive length. The gradient function still ceils this to pixels and caps
// a side at 512.
const maskGradientMinPt = 1

const maskGradientAxisCount = 2

// fillMaskGradient stores one gradient mask as PNG bytes. The display list
// carries the resolved raster on its group; it is not a standalone image op.
func (e *engine) fillMaskGradient(layer *MaskLayer, style ResolvedStyle) {
	width, height := e.maskGradientPaintSize(style, layer.Size, layer.Origin)
	pngBytes, pixelW, pixelH, rendered := maskGradientPNG(
		layer.Source,
		width,
		height,
		style.Color,
	)

	if !rendered {
		return
	}

	layer.ImageBytes = pngBytes
	layer.PixelWidth = pixelW
	layer.PixelHeight = pixelH
}

// maskGradientPaintSize is the raster size in paint points. auto, cover, and
// contain use the element's mask-origin box. One length sets the width and
// keeps the origin-box height. Two lengths set width, then height.
func (e *engine) maskGradientPaintSize(style ResolvedStyle, size, origin string) (float64, float64) {
	boxW, boxH := maskGradientOriginBox(style, origin)
	width, height := maskGradientLayerSize(size, boxW, boxH, style.FontSize)

	return e.scalePt(width), e.scalePt(height)
}

func maskGradientOriginBox(style ResolvedStyle, origin string) (float64, float64) {
	boxW, boxH := maskGradientBorderBox(style)
	borders := style.borders()
	borderH := borders.BorderLeft.Width + borders.BorderRight.Width
	borderV := borders.BorderTop.Width + borders.BorderBottom.Width

	switch strings.ToLower(strings.TrimSpace(origin)) {
	case "padding-box":
		boxW = max(maskGradientMinPt, boxW-borderH)
		boxH = max(maskGradientMinPt, boxH-borderV)
	case "content-box":
		boxW = max(maskGradientMinPt, boxW-borderH-style.PaddingLeft-style.PaddingRight)
		boxH = max(maskGradientMinPt, boxH-borderV-style.PaddingTop-style.PaddingBottom)
	}

	return boxW, boxH
}

func maskGradientBorderBox(style ResolvedStyle) (float64, float64) {
	contentBox := style.geometry().BoxSizing != borderBox
	width := maskGradientBorderSide(
		style.Width,
		style.PaddingLeft+style.PaddingRight+style.borders().BorderLeft.Width+style.borders().BorderRight.Width,
		contentBox,
	)
	height := maskGradientBorderSide(
		style.Height,
		style.PaddingTop+style.PaddingBottom+style.borders().BorderTop.Width+style.borders().BorderBottom.Width,
		contentBox,
	)

	return width, height
}

func maskGradientBorderSide(length, chrome float64, contentBox bool) float64 {
	if length <= 0 {
		return maskGradientMinPt
	}

	side := length
	if contentBox {
		side += chrome
	}

	if side <= 0 {
		return maskGradientMinPt
	}

	return side
}

func maskGradientLayerSize(size string, boxW, boxH, fontSize float64) (float64, float64) {
	parts := strings.Fields(size)
	switch len(parts) {
	case 1:
		if maskGradientSizeKeyword(parts[0]) {
			return boxW, boxH
		}

		return maskGradientLength(parts[0], boxW, fontSize), boxH
	case maskGradientAxisCount:
		return maskGradientLength(parts[0], boxW, fontSize),
			maskGradientLength(parts[1], boxH, fontSize)
	default:
		return boxW, boxH
	}
}

func maskGradientSizeKeyword(token string) bool {
	token = strings.TrimSpace(token)

	return strings.EqualFold(token, overflowAuto) ||
		strings.EqualFold(token, "cover") ||
		strings.EqualFold(token, "contain")
}

func maskGradientLength(token string, borderBox, fontSize float64) float64 {
	length, ok := lengthBox(strings.TrimSpace(token), fontSize, borderBox, overflowAuto)
	if !ok || length <= 0 {
		return borderBox
	}

	return length
}

func maskLayerValue(value string, index int, initial string) string {
	values, ok := splitMaskLayerList(value)
	if !ok || len(values) == 0 {
		return initial
	}

	return strings.TrimSpace(values[index%len(values)])
}

func (e *engine) resolveMaskLayer(layer MaskLayer, maskType string) MaskLayer {
	target := backgroundImageSrc(layer.Source)
	if target == "" {
		return layer
	}

	resourceURL, fragment, ok := splitMaskSourceURL(target)
	if !ok {
		return layer
	}

	if fragment != "" {
		return e.resolveSVGMaskLayer(layer, resourceURL, fragment, maskType)
	}

	return e.resolveRasterMaskLayer(layer, resourceURL)
}

func (e *engine) resolveSVGMaskLayer(layer MaskLayer, resourceURL, fragment, maskType string) MaskLayer {
	if resourceURL == "" {
		resourceURL = "#" + fragment
	}

	var sourceData []byte

	if resourceURL == "#"+fragment {
		sourceData = e.inlineSVGMaskSource(fragment)
	} else if ref := e.resolveImage(resourceURL); ref != nil {
		sourceData = ref.sourceData
	}

	if len(sourceData) == 0 {
		return layer
	}

	// A specified mask-type replaces match-source. An empty field leaves
	// match-source, so the SVG mask element still decides. An explicit
	// mask-mode is already on layer.Mode and wins.
	mode := layer.Mode
	if mode == maskModeMatchSource {
		specified := strings.ToLower(strings.TrimSpace(maskType))
		if specified == maskModeAlpha || specified == maskModeLuminance {
			mode = specified
		}
	}

	maskBytes, width, height, err := svg.RasterizeMaskContext(
		e.rasterContext(), sourceData, fragment, 0, 0, mode,
	)
	if err != nil {
		return layer
	}

	layer.ImageBytes = maskBytes
	layer.PixelWidth = width
	layer.PixelHeight = height
	layer.Preprocessed = true

	return layer
}

func (e *engine) resolveRasterMaskLayer(layer MaskLayer, resourceURL string) MaskLayer {
	ref := e.resolveImage(resourceURL)
	if ref == nil || len(ref.data) == 0 || ref.w <= 0 || ref.h <= 0 {
		return layer
	}

	layer.ImageBytes = ref.data
	layer.PixelWidth = ref.w
	layer.PixelHeight = ref.h

	if layer.Mode == maskModeMatchSource {
		// CSS image sources use their alpha channel for match-source.
		layer.Mode = maskModeAlpha
	}

	return layer
}

func splitMaskSourceURL(target string) (string, string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(target))
	if err != nil {
		return "", "", false
	}

	fragment := parsed.Fragment
	parsed.Fragment = ""

	return parsed.String(), fragment, true
}

// refreshMaskGradients re-renders the gradient layers of a popped group at the
// box size the layout finally gave it. The descriptor is built before an
// auto-width box has a width, so a gradient whose size follows the box would
// otherwise be a one-point-wide raster that paints a single solid color.
func (e *engine) refreshMaskGradients(group *BlendGroup, boxNode *box) {
	if group == nil || group.Mask == nil || boxNode == nil || boxNode.style == nil ||
		boxNode.w <= 0 || boxNode.height <= 0 {
		return
	}

	style := *boxNode.style
	borders := style.borders()

	for i := range group.Mask.Layers {
		layer := &group.Mask.Layers[i]
		if !isGradientFunc(layer.Source) {
			continue
		}

		boxW, boxH := boxNode.w, boxNode.height

		switch strings.ToLower(strings.TrimSpace(layer.Origin)) {
		case "padding-box":
			boxW -= borders.BorderLeft.Width + borders.BorderRight.Width
			boxH -= borders.BorderTop.Width + borders.BorderBottom.Width
		case "content-box":
			boxW -= borders.BorderLeft.Width + borders.BorderRight.Width + style.PaddingLeft + style.PaddingRight
			boxH -= borders.BorderTop.Width + borders.BorderBottom.Width + style.PaddingTop + style.PaddingBottom
		}

		width, height := maskGradientLayerSize(layer.Size, max(maskGradientMinPt, boxW), max(maskGradientMinPt, boxH), style.FontSize)

		data, pixelW, pixelH, ok := maskGradientPNG(layer.Source, width, height, style.Color)
		if !ok {
			continue
		}

		layer.ImageBytes, layer.PixelWidth, layer.PixelHeight = data, pixelW, pixelH

		if i == 0 && group.Mask.Raster != nil {
			group.Mask.Raster = &MaskRaster{ImageBytes: data, PixelWidth: pixelW, PixelHeight: pixelH}
		}
	}
}

// inlineSVGMaskSource returns the serialized inline <svg> that holds the
// <mask id="fragment"> of this document, or nil when no such mask exists. A
// same-document url(#id) names an element of the page, not a file, so the
// resolver has nothing to fetch; the page's own SVG is the source.
func (e *engine) inlineSVGMaskSource(fragment string) []byte {
	// Detached nodes (generated content, clones) can sit in the style map, so
	// each distinct root is searched, not only the first one found.
	var maskNode *html.Node

	seen := map[*html.Node]bool{}

	for node := range e.styles {
		root := node
		for root.Parent != nil {
			root = root.Parent
		}

		if seen[root] {
			continue
		}

		seen[root] = true

		if found := findNodeByID(root, fragment); found != nil && strings.EqualFold(found.Name, "mask") {
			maskNode = found

			break
		}
	}

	if maskNode == nil {
		return nil
	}

	svgNode := maskNode.Parent
	for svgNode != nil && !strings.EqualFold(svgNode.Name, cssTagSVG) {
		svgNode = svgNode.Parent
	}

	if svgNode == nil {
		return nil
	}

	return e.serializeInlineSVG(svgNode)
}
