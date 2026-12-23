package layout

import (
	"bytes"
	"image"
	"math"
)

// border-radius also clips background images. A tile that reaches into a
// rounded corner is scaled up and has its pixels outside the curve cleared,
// the same way an inset(... round ...) clip-path masks it.

const (
	// Mask pixels per point of the tile, and the cap on either side.
	backgroundRadiusScale = 4
	backgroundRadiusMaxPx = 1024
)

func maskBackgroundRadii(ops []Op, sty *ResolvedStyle, posX, posY, width, height float64) {
	radii, radiiY := usedBorderRadiiXY(sty, width, height)
	if !hasRoundedRadii(radii) {
		return
	}

	shape := clipPathShape{kind: clipPathInset, rounded: true}
	for i := range radii {
		shape.cornerX[i] = clipPathLength{value: radii[i]}
		shape.cornerY[i] = clipPathLength{value: radiiY[i]}
	}

	box := clipRect{x: posX, y: posY, w: width, h: height}

	for i := range ops {
		op := &ops[i]
		if op.Kind != OpImage || len(op.Image) == 0 || op.W <= 0 || op.H <= 0 ||
			!reachesCorner(op, box, radii, radiiY) {
			continue
		}

		srcW, srcH, ok := backgroundImageDims(op)
		if !ok {
			continue
		}

		dstW := backgroundRadiusTargetPx(op.W, srcW)
		dstH := backgroundRadiusTargetPx(op.H, srcH)

		cacheKey := makeClipPathMaskCacheKeyScaled(
			op.Image, dstW, dstH, shape, op.X, op.Y, op.W, op.H, posX, posY, width, height,
		)
		if cached, hit := lookupClipPathMaskCache(cacheKey); hit {
			op.setImage(cached, dstW, dstH, "")
			op.IsJPEG = false

			continue
		}

		out, ok := upscaleNRGBAForMask(op.Image, dstW, dstH)
		if !ok {
			continue
		}

		relX := op.X - posX
		relY := op.Y - posY
		scaleX := op.W / float64(dstW)
		scaleY := op.H / float64(dstH)
		maskNRGBAWithRoundedInset(out, dstW, dstH, shape, relX, relY, scaleX, scaleY, width, height)

		encoded, err := encodeFastPNGImage(out)
		if err != nil {
			continue
		}

		masked := storeClipPathMaskCache(cacheKey, encoded)
		op.setImage(masked, dstW, dstH, "")
		op.IsJPEG = false
	}
}

func backgroundImageDims(op *Op) (int, int, bool) {
	if op.ImgW > 0 && op.ImgH > 0 {
		return op.ImgW, op.ImgH, true
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(op.Image))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return 0, 0, false
	}

	return cfg.Width, cfg.Height, true
}

func backgroundRadiusTargetPx(size float64, have int) int {
	want := int(math.Ceil(size * backgroundRadiusScale))

	return max(have, min(want, backgroundRadiusMaxPx))
}

func encodeFastPNGImage(img image.Image) ([]byte, error) {
	var out bytes.Buffer

	if err := fastPNGEncoder.Encode(&out, img); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// reachesCorner reports whether the op overlaps the rectangle of a rounded
// corner of box.
func reachesCorner(op *Op, box clipRect, radii, radiiY [4]float64) bool {
	left := [4]bool{true, false, false, true}
	top := [4]bool{true, true, false, false}

	for i := range radii {
		radX, radY := radii[i], radiiY[i]
		if radX <= 0 || radY <= 0 {
			continue
		}

		cornerX, cornerY := box.x, box.y
		if !left[i] {
			cornerX += box.w - radX
		}

		if !top[i] {
			cornerY += box.h - radY
		}

		if op.X < cornerX+radX && op.X+op.W > cornerX && op.Y < cornerY+radY && op.Y+op.H > cornerY {
			return true
		}
	}

	return false
}

// upscaleNRGBAForMask repeats pixels so the curve has enough of them to look
// smooth. Gradients render at one pixel per point, or one pixel wide.
func upscaleNRGBAForMask(data []byte, dstW, dstH int) (*image.NRGBA, bool) {
	src, err := decodeImageBytes(data)
	if err != nil {
		return nil, false
	}

	from := toNRGBA(src)
	bounds := from.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()

	if srcW < 1 || srcH < 1 {
		return nil, false
	}

	if srcW == dstW && srcH == dstH {
		out := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
		for y := range dstH {
			srcRow := from.PixOffset(bounds.Min.X, bounds.Min.Y+y)
			dstRow := out.PixOffset(0, y)
			copy(out.Pix[dstRow:dstRow+dstW*4], from.Pix[srcRow:srcRow+dstW*4])
		}

		return out, true
	}

	out := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	for y := range dstH {
		srcRow := from.PixOffset(bounds.Min.X, bounds.Min.Y+y*srcH/dstH)
		dstRow := out.PixOffset(0, y)

		for x := range dstW {
			copy(out.Pix[dstRow+x*4:dstRow+x*4+4], from.Pix[srcRow+x*srcW/dstW*4:])
		}
	}

	return out, true
}
