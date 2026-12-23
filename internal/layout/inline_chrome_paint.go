package layout

// Paint of one inline fragment's background and border box.

func (e *engine) paintInlineChrome(item *inlineItem, leftX, baseline, ascent, descent, contentWidth float64) {
	style := item.style
	top := e.inlineChromeTop(style)
	bottom := e.inlineChromeBottom(style)
	boxY, boxH := e.inlineSizingFill(item, baseline, ascent, descent, top, bottom)
	chromeL, chromeR := e.itemChromeLR(item)
	boxW := contentWidth + chromeL + chromeR

	if boxW <= 0 || boxH <= 0 {
		return
	}

	if style.BGColor[3] > 0 && e.backgroundPaintEnabled(style) {
		radii, radiiY := usedBorderRadiiXY(style, boxW, boxH)
		radii, radiiY = cutCornerRadii(radii, radiiY, item.noLeft, item.noRight)
		fill := Op{
			Kind: OpFillRect, X: leftX, Y: boxY, W: boxW, H: boxH,
			R: style.BGColor[0], G: style.BGColor[1], B: style.BGColor[2], Alpha: style.BGColor[3],
			Radius: uniformRadius(radii), RadiusTopLeft: radii[0], RadiusTopRight: radii[1],
			RadiusBottomRight: radii[2], RadiusBottomLeft: radii[3],
		}
		stampOneOpRadiiY(&fill, radiiY)
		e.add(fill)
	}

	if style.background().BackgroundImage != "" {
		for _, op := range e.appendBackgroundImage(nil, style, leftX, boxY, boxW, boxH) {
			e.add(op)
		}
	}

	if !inlineHasBorder(style) {
		return
	}

	radii, radiiY := usedBorderRadiiXY(style, boxW, boxH)
	radii, radiiY = cutCornerRadii(radii, radiiY, item.noLeft, item.noRight)
	radius := uniformRadius(radii)

	if hasRoundedRadii(radii) && uniformRoundedBorder(style) {
		b := style.borders().BorderTop
		stroke := Op{
			Kind: OpStrokeRect, X: leftX, Y: boxY, W: boxW, H: boxH,
			R: b.Color[0], G: b.Color[1], B: b.Color[2], Width: e.scalePt(borderPaint(b)), Radius: radius,
			RadiusTopLeft: radii[0], RadiusTopRight: radii[1], RadiusBottomRight: radii[2], RadiusBottomLeft: radii[3],
			StrokeMask: cutStrokeMask(item.noLeft, item.noRight),
		}
		stampOneOpRadiiY(&stroke, radiiY)

		if e.opts.InsideBorders {
			insetStroke(&stroke)
		}

		e.add(stroke.withBorderAlpha(b))

		return
	}

	for _, op := range e.appendBorderOpsSides(nil, style, leftX, boxY, boxW, boxH, true, !item.noRight, true, !item.noLeft) {
		e.add(op)
	}
}

func inlineHasBorder(st *ResolvedStyle) bool {
	return inlineBorderVisible(st.borders().BorderTop) || inlineBorderVisible(st.borders().BorderRight) ||
		inlineBorderVisible(st.borders().BorderBottom) || inlineBorderVisible(st.borders().BorderLeft)
}

func inlineBorderVisible(side border) bool {
	return side.Width > 0 && side.Style != cssDisplayNone && !side.Transparent
}
