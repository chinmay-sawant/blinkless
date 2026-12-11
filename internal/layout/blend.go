package layout

import (
	"strings"
)

const (
	blendNormal     = "normal"
	blendMultiply   = "multiply"
	blendScreen     = "screen"
	blendOverlay    = "overlay"
	blendDarken     = "darken"
	blendLighten    = "lighten"
	blendColorDodge = "color-dodge"
	blendColorBurn  = "color-burn"
	blendHardLight  = "hard-light"
	blendSoftLight  = "soft-light"
	blendDifference = "difference"
	blendExclusion  = "exclusion"
	blendHue        = "hue"
	blendSaturation = "saturation"
	blendColor      = "color"
	blendLuminosity = "luminosity"
)

var supportedBlendModes = map[string]struct{}{
	blendNormal:     {},
	blendMultiply:   {},
	blendScreen:     {},
	blendOverlay:    {},
	blendDarken:     {},
	blendLighten:    {},
	blendColorDodge: {},
	blendColorBurn:  {},
	blendHardLight:  {},
	blendSoftLight:  {},
	blendDifference: {},
	blendExclusion:  {},
	blendHue:        {},
	blendSaturation: {},
	blendColor:      {},
	blendLuminosity: {},
}

func normalizeBlendMode(value string) (string, bool) {
	mode := strings.ToLower(strings.TrimSpace(value))
	if _, ok := supportedBlendModes[mode]; !ok {
		return "", false
	}

	return mode, true
}

func backgroundBlendModeForLayer(value string, layerIndex int) string {
	if value == "" {
		return blendNormal
	}
	parts := splitCommaLayers(value)
	if len(parts) == 0 {
		return blendNormal
	}
	if layerIndex < 0 {
		layerIndex = 0
	}
	// CSS Backgrounds repeats the list to match layer count (cycling).
	partsIndex := layerIndex % len(parts)
	mode, ok := normalizeBlendMode(parts[partsIndex])
	if !ok {
		return blendNormal
	}

	return mode
}
