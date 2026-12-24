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

func maskBackgroundRadii(ops []Op, sty *ResolvedStyle, posX, posY, width, height float64, hostRounded bool) {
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

		if hostRounded {
			if opRadii, ok := hostRoundedImageRadii(op, box, radii, radiiY); ok {
				op.RadiusTopLeft = opRadii[0]
				op.RadiusTopRight = opRadii[1]
				op.RadiusBottomRight = opRadii[2]
				op.RadiusBottomLeft = opRadii[3]
				op.RadiusTopLeftY = opRadii[0]
				op.RadiusTopRightY = opRadii[1]
				op.RadiusBottomRightY = opRadii[2]
				op.RadiusBottomLeftY = opRadii[3]

				continue
			}
		}

		dstW := backgroundRadiusTargetPx(op.W)
		dstH := backgroundRadiusTargetPx(op.H)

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

// hostRoundedImageRadii returns the per-corner circular radii a GPU/host
// painter can clip directly on op without CPU PNG re-encoding. It returns
// false when corners are elliptical, op carries a non-identity transform or
// projection, or op cuts partway across a corner curve instead of sitting
// flush with the box edges that own that corner.
func hostRoundedImageRadii(op *Op, box clipRect, radii, radiiY [4]float64) ([4]float64, bool) {
	if op.XformSet || (op.opExtra != nil && op.opExtra.HasProjective) {
		return [4]float64{}, false
	}

	const eps = 1e-3
	for i := range radii {
		if math.Abs(radii[i]-radiiY[i]) > eps {
			return [4]float64{}, false
		}
	}

	x0, y0, x1, y1 := op.X, op.Y, op.X+op.W, op.Y+op.H
	bx0, by0, bx1, by1 := box.x, box.y, box.x+box.w, box.y+box.h
	if x0 < bx0-eps || y0 < by0-eps || x1 > bx1+eps || y1 > by1+eps {
		return [4]float64{}, false
	}

	flushL := math.Abs(x0-bx0) <= eps
	flushR := math.Abs(x1-bx1) <= eps
	flushT := math.Abs(y0-by0) <= eps
	flushB := math.Abs(y1-by1) <= eps

	var out [4]float64
	checkCorner := func(idx int, flush bool, cx0, cy0, cx1, cy1 float64) bool {
		r := radii[idx]
		if r <= 0 {
			return true
		}

		if flush {
			// Radius must fit inside op's own edges so the host's per-op
			// rounded clip matches the box's corner arc exactly.
			if r > op.W+eps || r > op.H+eps {
				return false
			}

			out[idx] = r

			return true
		}

		// Not flush with this corner: op must stay completely outside the
		// corner's rounded region, otherwise it slices partway across the arc.
		return !(x0 < cx1-eps && x1 > cx0+eps && y0 < cy1-eps && y1 > cy0+eps)
	}

	if !checkCorner(0, flushL && flushT, bx0, by0, bx0+radii[0], by0+radii[0]) ||
		!checkCorner(1, flushR && flushT, bx1-radii[1], by0, bx1, by0+radii[1]) ||
		!checkCorner(2, flushR && flushB, bx1-radii[2], by1-radii[2], bx1, by1) ||
		!checkCorner(3, flushL && flushB, bx0, by1-radii[3], bx0+radii[3], by1) {
		return [4]float64{}, false
	}

	return out, true
}

func backgroundRadiusTargetPx(size float64) int {
	want := max(1, int(math.Ceil(size*backgroundRadiusScale)))
	if want > backgroundRadiusMaxPx {
		return backgroundRadiusMaxPx
	}

	return want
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
