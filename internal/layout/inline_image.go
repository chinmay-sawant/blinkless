package layout

// This file owns inline replaced-content (image) emission: chrome insets,
// bitmap filters, object-fit sizing, and clip-path masking.

func (e *engine) applyInlineImageBorders(item *inlineItem, leftX, top float64) (float64, float64, float64, float64) {
	imgX, imgY, imgW, imgH := leftX, top, item.w, item.h
	if item.style == nil {
		return imgX, imgY, imgW, imgH
	}

	if item.thumbImg {
		// Collapsed figure owns L/R/T; only the image/caption separator paints.
		if inlineHasBorder(item.style) {
			e.emitThumbImageBottomSeparator(*item.style, leftX, top, item.w, item.h)
		}

		return imgX, imgY, imgW, imgH
	}

	// The item is the border box. The bitmap goes in its content box, with or
	// without a border around the padding.
	insetL := e.inlineChromeLeft(item.style)
	insetT := e.inlineChromeTop(item.style)
	insetR := e.inlineChromeRight(item.style)
	insetB := e.inlineChromeBottom(item.style)
	imgX += insetL
	imgY += insetT
	imgW -= insetL + insetR
	imgH -= insetT + insetB

	if !inlineHasBorder(item.style) {
		return imgX, imgY, imgW, imgH
	}

	for _, op := range e.borderOps(item.style, leftX, top, item.w, item.h) {
		e.add(op)
	}

	return imgX, imgY, imgW, imgH
}

// emitInlineImage places an image (or inline-block) item on the line and
// returns the updated x cursor. Replaced content never receives text
// underline decorations (that was the thumb hairline source). An inline-level
// <svg> keeps the box built during collection, and the raster op is attributed
// to that box so the element stays addressable after layout.
func (e *engine) emitInlineImage(
	boxNode *box, item *inlineItem, leftX, lineY, lineH, baseline, justifyGap float64,
	gapAfter bool, und *undRun,
) float64 {
	und.flush(e)
	e.emitInlineImageAt(boxNode, item, leftX, e.alignedInlineTop(item, lineY, lineH, baseline))

	leftX += item.w + item.marginR
	if gapAfter && isJustifyGapAfter(*item) {
		leftX += justifyGap
	}

	return leftX
}

// emitInlineImageAt paints one inline image with its border box at leftX, top.
func (e *engine) emitInlineImageAt(boxNode *box, item *inlineItem, leftX, top float64) {
	start := len(e.ops)
	imgX, imgY, imgW, imgH := e.applyInlineImageBorders(item, leftX, top)

	e.paintInlineImageItem(item, leftX, top, imgX, imgY, imgW, imgH)
	e.attributeInlineSVGBox(item, boxNode, start, leftX, top)

	if item.href != "" {
		e.add((Op{
			Kind: OpLinkURI, X: leftX, Y: top, W: item.w, H: item.h,
		}).withURI(item.href))
	}
}

// paintInlineImageItem paints one inline image bitmap: filters, object-fit
// sizing, and clip-path masking, mirroring the replaced-image paint path.
func (e *engine) paintInlineImageItem(item *inlineItem, leftX, top, imgX, imgY, imgW, imgH float64) {
	if item.imgRef == nil || item.imgRef.data == nil || imgW <= 0 || imgH <= 0 {
		return
	}

	sty := ResolvedStyle{}

	if item.style != nil {
		sty = *item.style
	}

	if item.svgBox != nil {
		imgX, imgY, imgW, imgH = svgViewportFit(item.svgBox.node, item.imgRef, imgX, imgY, imgW, imgH)
	}

	imgData, isJPEG, pixW, pixH, fitX, fitY, fitW, fitH := e.objectFitPaintForImage(
		item.imgRef, item.imgRef.data, item.imgRef.isJPEG, sty,
		imgX, imgY, imgW, imgH, leftX, top, item.w, item.h,
	)
	if fitW <= 0 || fitH <= 0 {
		return
	}

	e.add((Op{
		Kind: OpImage, X: fitX, Y: fitY, W: fitW, H: fitH, IsJPEG: isJPEG,
	}).withImage(imgData, pixW, pixH, item.alt).withImageRendering(item.imgRef.rendering(sty.images().ImageRendering)))
}
