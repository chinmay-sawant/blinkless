package layout

import "strings"

const (
	backgroundRepeatShorthandTwoValues = 2
	backgroundRepeatRepeat             = "repeat"
	backgroundRepeatNoRepeat           = "no-repeat"
	backgroundRepeatXKeyword           = "repeat-x"
	backgroundRepeatYKeyword           = "repeat-y"
)

// backgroundRepeatAxes resolves the independent horizontal and vertical
// repeat values of one layer. An axis longhand starts the other axis at its CSS initial
// value, repeat, before applying the explicit axis value.
func backgroundRepeatAxes(sty *ResolvedStyle, layer int) (string, string) {
	repeatX, repeatY := backgroundRepeatBase(sty, layer)
	repeatX = overrideBackgroundRepeat(repeatX, backgroundSizeForLayer(sty.background().BackgroundRepeatX, layer))
	repeatY = overrideBackgroundRepeat(repeatY, backgroundSizeForLayer(sty.background().BackgroundRepeatY, layer))

	return applyLogicalBackgroundRepeat(sty, repeatX, repeatY)
}

func backgroundRepeatBase(sty *ResolvedStyle, layer int) (string, string) {
	repeatX, repeatY := parseBackgroundRepeatShorthand(
		backgroundSizeForLayer(sty.background().BackgroundRepeat, layer))

	if sty.background().BackgroundRepeat == "" && hasBackgroundRepeatAxisLonghand(sty) {
		return backgroundRepeatRepeat, backgroundRepeatRepeat
	}

	return repeatX, repeatY
}

func hasBackgroundRepeatAxisLonghand(sty *ResolvedStyle) bool {
	return sty.background().BackgroundRepeatX != "" || sty.background().BackgroundRepeatY != "" ||
		sty.background().BackgroundRepeatBlock != "" || sty.background().BackgroundRepeatInline != ""
}

func overrideBackgroundRepeat(current, value string) string {
	if normalized := normalizeBackgroundRepeatValue(value); normalized != "" {
		return normalized
	}

	return current
}

func applyLogicalBackgroundRepeat(sty *ResolvedStyle, repeatX, repeatY string) (string, string) {
	block := normalizeBackgroundRepeatValue(sty.background().BackgroundRepeatBlock)
	inline := normalizeBackgroundRepeatValue(sty.background().BackgroundRepeatInline)

	if backgroundRepeatIsVerticalWritingMode(sty.positioning().WritingMode) {
		return overrideBackgroundRepeat(repeatX, block), overrideBackgroundRepeat(repeatY, inline)
	}

	return overrideBackgroundRepeat(repeatX, inline), overrideBackgroundRepeat(repeatY, block)
}

func backgroundRepeatIsVerticalWritingMode(writingMode string) bool {
	return writingMode == writingModeVerticalRL || writingMode == writingModeVerticalLR
}

func parseBackgroundRepeatShorthand(value string) (string, string) {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(value)))
	if len(parts) == 0 {
		return backgroundRepeatRepeat, backgroundRepeatRepeat
	}

	if len(parts) >= backgroundRepeatShorthandTwoValues {
		return normalizedRepeatOrDefault(parts[0]), normalizedRepeatOrDefault(parts[1])
	}

	switch parts[0] {
	case backgroundRepeatXKeyword:
		return backgroundRepeatRepeat, backgroundRepeatNoRepeat
	case backgroundRepeatYKeyword:
		return backgroundRepeatNoRepeat, backgroundRepeatRepeat
	case "repeat-block":
		return backgroundRepeatNoRepeat, backgroundRepeatRepeat
	case "repeat-inline":
		return backgroundRepeatRepeat, backgroundRepeatNoRepeat
	default:
		value := normalizedRepeatOrDefault(parts[0])

		return value, value
	}
}

func normalizeBackgroundRepeatValue(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}

	return normalizedRepeatOrDefault(value)
}

func normalizedRepeatOrDefault(value string) string {
	switch value {
	case backgroundRepeatRepeat, backgroundRepeatNoRepeat, "space", borderRepeatRound:
		return value
	default:
		return backgroundRepeatRepeat
	}
}

func setBackgroundRepeatShorthand(style *ResolvedStyle, value string) {
	background := style.editBackground()
	background.BackgroundRepeat = strings.TrimSpace(value)
	layers := splitCommaLayers(value)
	xs, ys := make([]string, len(layers)), make([]string, len(layers))

	for idx, layer := range layers {
		xs[idx], ys[idx] = parseBackgroundRepeatShorthand(layer)
	}

	background.BackgroundRepeatX, background.BackgroundRepeatY = strings.Join(xs, ", "), strings.Join(ys, ", ")
	background.BackgroundRepeatBlock = ""
	background.BackgroundRepeatInline = ""
}

// setBackgroundPosition stores background-position as per-axis lists with one
// entry per layer. An invalid layer drops the whole declaration.
func setBackgroundPosition(style *ResolvedStyle, value string) {
	layers := splitCommaLayers(value)
	xs, ys := make([]string, len(layers)), make([]string, len(layers))

	for idx, layer := range layers {
		x, y, ok := ParseBackgroundPosition(layer)
		if !ok {
			return
		}

		xs[idx], ys[idx] = x, y
	}

	if len(layers) > 0 {
		background := style.editBackground()
		background.BackgroundPosX, background.BackgroundPosY = strings.Join(xs, ", "), strings.Join(ys, ", ")
	}
}
