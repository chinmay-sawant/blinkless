package layout

import (
	"strconv"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Chrome's native range, progress and meter colors.
var (
	controlTrackFill   = [3]float64{239.0 / 255, 239.0 / 255, 239.0 / 255}
	controlTrackBorder = [3]float64{178.0 / 255, 178.0 / 255, 178.0 / 255}
	controlValueBlue   = [3]float64{0, 117.0 / 255, 1}
	controlMeterGreen  = [3]float64{16.0 / 255, 124.0 / 255, 16.0 / 255}
)

// controlTrackHeightPx is the Chrome slider groove height.
const controlTrackHeightPx = 8

// nativeTrack reports a progress or meter that keeps its native face. An
// authored background or border replaces it, as in Chrome.
func nativeTrack(style *ResolvedStyle) bool {
	borders := style.borders()

	return !style.appearanceNone() && style.BGColor[3] == 0 &&
		borders.BorderTop.Width == 0 && borders.BorderBottom.Width == 0 &&
		borders.BorderLeft.Width == 0 && borders.BorderRight.Width == 0
}

// paintControlTrack paints the rounded groove behind a value bar.
func (e *engine) paintControlTrack(posX, posY, width, height float64) {
	track := Op{
		Kind: OpFillRect, X: posX, Y: posY, W: width, H: height,
		R: controlTrackFill[0], G: controlTrackFill[1], B: controlTrackFill[2], Alpha: 1,
		Radius: height / two,
	}
	e.add(track)

	track.Kind = OpStrokeRect
	track.R, track.G, track.B = controlTrackBorder[0], controlTrackBorder[1], controlTrackBorder[2]
	track.Width = e.scalePt(pxToPt(1))
	e.add(track)
}

// valueRatio places the value attribute between low and high, clamped to 0..1.
func valueRatio(node *html.Node, low, high, fallback float64) float64 {
	if high <= low {
		return 0
	}

	value := widgetNumber(node.Attribute("value"), fallback)

	return min(max((value-low)/(high-low), 0), 1)
}

// paintValueWidget paints a progress or meter: the native groove when the
// author styled none, then the value bar.
func (e *engine) paintValueWidget(node *html.Node, style ResolvedStyle, leftX, topY, width, height float64) {
	minValue, maxValue := 0.0, widgetNumber(node.Attribute("max"), 1)
	if node.Name == htmlMeter {
		minValue = widgetNumber(node.Attribute("min"), 0)
	}

	if node.Name != htmlMeter && maxValue <= 0 {
		maxValue = 1
	}

	if maxValue <= minValue {
		return
	}

	ratio := valueRatio(node, minValue, maxValue, minValue)

	contentX, contentW := e.contentBox(leftX, width, &style)
	contentY := topY + e.scalePt(style.borders().BorderTop.Width) + e.scalePt(style.PaddingTop)

	contentH := height - e.scalePt(style.borders().BorderTop.Width+style.borders().BorderBottom.Width) -
		e.scalePt(style.PaddingTop+style.PaddingBottom)
	if contentW <= 0 || contentH <= 0 {
		return
	}

	// CSS accent-color wins over the native default. Custom properties
	// participate only after they resolve into it; inherited document tokens
	// are not scanned here.
	color := widgetValueColor(node.Name, style)

	indicatorRatio := 0.3
	indicatorH := e.scalePt(style.FontSize) * indicatorRatio
	native := nativeTrack(&style)

	if native {
		indicatorH = contentH / two
	}

	if indicatorH <= 0 || indicatorH > contentH {
		indicatorH = contentH
	}

	indicatorY := contentY + (contentH-indicatorH)/two
	radius := usedBorderRadius(style, contentW*ratio, indicatorH)

	if native {
		e.paintControlTrack(contentX, indicatorY, contentW, indicatorH)
		radius = min(indicatorH, contentW*ratio) / two
	}

	if ratio <= 0 {
		return
	}

	e.add(Op{
		Kind: OpFillRect, X: contentX, Y: indicatorY, W: contentW * ratio, H: indicatorH,
		R: color[0], G: color[1], B: color[2], Alpha: 1,
		Radius: radius,
	})
}

func widgetValueColor(tag string, style ResolvedStyle) [3]float64 {
	if style.content().AccentColorSet {
		return style.content().AccentColor
	}

	switch tag {
	case htmlMeter:
		return controlMeterGreen
	case htmlInput:
		return [3]float64{0, 0.46, 1}
	}

	return controlValueBlue
}

func widgetNumber(raw string, fallback float64) float64 {
	if value, err := strconv.ParseFloat(raw, 64); err == nil {
		return value
	}

	return fallback
}
