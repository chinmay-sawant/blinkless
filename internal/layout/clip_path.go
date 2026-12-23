package layout

import (
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

const (
	clipPathNone     = "none"
	clipPathEvenOdd  = "evenodd"
	clipPathNonZero  = "nonzero"
	clipPathAtMarker = " at "
)

// clipPathKind is the parsed basic-shape family. Zero means no shape.
type clipPathKind uint8

const (
	clipPathInset clipPathKind = iota + 1
	clipPathCircle
	clipPathEllipse
	clipPathPolygon
)

// clipPathLength is one component of a basic shape: an absolute length in
// points, a fraction of a reference dimension, or a closest/farthest-side
// keyword.
type clipPathLength struct {
	value   float64
	percent bool
	keyword string // "closest-side" | "farthest-side" | ""
}

func (l clipPathLength) resolve(base float64) float64 {
	if l.percent {
		return l.value * base
	}

	return l.value
}

type clipPathPoint struct {
	x, y clipPathLength
}

// clipPathShape is a parsed clip-path basic shape. Lengths resolve against the
// reference box (border box) at mask time.
type clipPathShape struct {
	kind     clipPathKind
	top      clipPathLength
	right    clipPathLength
	bottom   clipPathLength
	left     clipPathLength
	radius   clipPathLength
	radiusX  clipPathLength
	radiusY  clipPathLength
	centerX  clipPathLength
	centerY  clipPathLength
	points   []clipPathPoint
	fillRule string
	// cornerX and cornerY are the inset() round radii, top-left, top-right,
	// bottom-right, bottom-left. rounded is false for square corners.
	cornerX, cornerY [4]clipPathLength
	rounded          bool
}

// applyClipPathProps owns clip-path. Supported values are stored canonically;
// unsupported or invalid values leave the previous declaration intact so the
// renderer keeps today's no-clip behavior for them.
func applyClipPathProps(
	style *ResolvedStyle, prop, value string, fsize float64, _ *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	if prop != "clip-path" {
		return false
	}

	normalized := normalizeCSSValue(value)
	if normalized == clipPathNone {
		style.editEffects().ClipPath = ""

		return true
	}

	if _, ok := parseClipPathShape(normalized, fsize); ok {
		style.editEffects().ClipPath = normalized
	}

	return true
}

// parseClipPathShape parses none | inset() | circle() | ellipse() | polygon().
// "none" and unsupported functions yield ok=false.
func parseClipPathShape(raw string, fsize float64) (clipPathShape, bool) {
	value := normalizeCSSValue(raw)
	if value == "" || value == clipPathNone {
		return clipPathShape{}, false
	}

	name, args, ok := splitShapeFunction(value)
	if !ok {
		return clipPathShape{}, false
	}

	switch name {
	case "inset":
		return parseClipPathInset(args, fsize)
	case "circle":
		return parseClipPathCircle(args, fsize)
	case "ellipse":
		return parseClipPathEllipse(args, fsize)
	case "polygon":
		return parseClipPathPolygon(args, fsize)
	default:
		return clipPathShape{}, false
	}
}

func parseClipPathInset(args string, fsize float64) (clipPathShape, bool) {
	main, round := splitViewBoxRound(args)

	fields := strings.Fields(main)
	if len(fields) < 1 || len(fields) > 4 {
		return clipPathShape{}, false
	}

	lengths := make([]clipPathLength, 4)

	for i, field := range fields {
		length, ok := parseClipPathLength(field, fsize)
		if !ok {
			return clipPathShape{}, false
		}

		lengths[i] = length
	}

	shape := clipPathShape{
		kind: clipPathInset,
	}

	switch len(fields) {
	case 1:
		shape.top, shape.right, shape.bottom, shape.left = lengths[0], lengths[0], lengths[0], lengths[0]
	case 2:
		shape.top, shape.bottom = lengths[0], lengths[0]
		shape.right, shape.left = lengths[1], lengths[1]
	case 3:
		shape.top, shape.right, shape.bottom = lengths[0], lengths[1], lengths[2]
		shape.left = lengths[1]
	default:
		shape.top, shape.right, shape.bottom, shape.left = lengths[0], lengths[1], lengths[2], lengths[3]
	}

	if round != "" {
		if !parseClipPathRound(&shape, round, fsize) {
			return clipPathShape{}, false
		}
	}

	return shape, true
}

// parseClipPathRound reads the radii after round in inset(): one to four
// horizontal radii, optionally followed by / and one to four vertical radii,
// expanded like border-radius.
func parseClipPathRound(shape *clipPathShape, round string, fsize float64) bool {
	horizontal, vertical, hasSlash := strings.Cut(round, "/")

	parse := func(text string) ([4]clipPathLength, bool) {
		var out [4]clipPathLength

		fields := strings.Fields(text)
		if len(fields) < 1 || len(fields) > 4 {
			return out, false
		}

		lengths := make([]clipPathLength, len(fields))

		for i, field := range fields {
			length, ok := parseClipPathLength(field, fsize)
			if !ok {
				return out, false
			}

			lengths[i] = length
		}

		switch len(lengths) {
		case 1:
			out = [4]clipPathLength{lengths[0], lengths[0], lengths[0], lengths[0]}
		case 2:
			out = [4]clipPathLength{lengths[0], lengths[1], lengths[0], lengths[1]}
		case 3:
			out = [4]clipPathLength{lengths[0], lengths[1], lengths[2], lengths[1]}
		default:
			out = [4]clipPathLength{lengths[0], lengths[1], lengths[2], lengths[3]}
		}

		return out, true
	}

	rx, ok := parse(horizontal)
	if !ok {
		return false
	}

	ry := rx

	if hasSlash {
		if ry, ok = parse(vertical); !ok {
			return false
		}
	}

	shape.cornerX, shape.cornerY, shape.rounded = rx, ry, true

	return true
}

func parseClipPathCircle(args string, fsize float64) (clipPathShape, bool) {
	radiusPart, position := splitClipPathAt(args)
	radius := clipPathLength{value: 0, percent: false, keyword: "closest-side"}

	if radiusPart != "" {
		if radiusPart == "closest-side" || radiusPart == "farthest-side" {
			radius = clipPathLength{value: 0, percent: false, keyword: radiusPart}
		} else {
			parsed, ok := parseClipPathLength(radiusPart, fsize)
			if !ok {
				return clipPathShape{}, false
			}

			radius = parsed
		}
	}

	centerX, centerY, ok := parseClipPathPosition(position, fsize)
	if !ok {
		return clipPathShape{}, false
	}

	return clipPathShape{
		kind: clipPathCircle, radius: radius, centerX: centerX, centerY: centerY,
	}, true
}

func parseClipPathEllipse(args string, fsize float64) (clipPathShape, bool) {
	radiiPart, position := splitClipPathAt(args)
	radiusX := clipPathLength{value: 0, percent: false, keyword: "closest-side"}
	radiusY := clipPathLength{value: 0, percent: false, keyword: "closest-side"}

	if radiiPart != "" {
		fields := strings.Fields(radiiPart)
		if len(fields) != 2 {
			return clipPathShape{}, false
		}

		parsedX, okX := parseClipPathRadius(fields[0], fsize)
		parsedY, okY := parseClipPathRadius(fields[1], fsize)

		if !okX || !okY {
			return clipPathShape{}, false
		}

		radiusX, radiusY = parsedX, parsedY
	}

	centerX, centerY, ok := parseClipPathPosition(position, fsize)
	if !ok {
		return clipPathShape{}, false
	}

	return clipPathShape{
		kind: clipPathEllipse, radiusX: radiusX, radiusY: radiusY, centerX: centerX, centerY: centerY,
	}, true
}

func parseClipPathPolygon(args string, fsize float64) (clipPathShape, bool) {
	fillRule := ""

	if idx := strings.IndexByte(args, ','); idx >= 0 {
		first := strings.TrimSpace(args[:idx])
		if first == clipPathEvenOdd || first == clipPathNonZero {
			fillRule = first
			args = strings.TrimSpace(args[idx+1:])
		}
	}

	layers := splitCommaLayers(args)
	points := make([]clipPathPoint, 0, len(layers))

	for _, part := range layers {
		fields := strings.Fields(part)
		if len(fields) != 2 {
			return clipPathShape{}, false
		}

		x, okX := parseClipPathCoord(fields[0], true, fsize)
		y, okY := parseClipPathCoord(fields[1], false, fsize)

		if !okX || !okY {
			return clipPathShape{}, false
		}

		points = append(points, clipPathPoint{x: x, y: y})
	}

	if len(points) < 3 {
		return clipPathShape{}, false
	}

	return clipPathShape{
		kind: clipPathPolygon, points: points, fillRule: fillRule,
	}, true
}

// splitClipPathAt splits "radius at position" or "at position" into its parts.
func splitClipPathAt(args string) (string, string) {
	args = strings.TrimSpace(args)
	if strings.HasPrefix(args, "at ") {
		return "", strings.TrimSpace(args[len("at "):])
	}

	if idx := strings.Index(args, clipPathAtMarker); idx >= 0 {
		return strings.TrimSpace(args[:idx]), strings.TrimSpace(args[idx+len(clipPathAtMarker):])
	}

	return args, ""
}

func parseClipPathRadius(token string, fsize float64) (clipPathLength, bool) {
	if token == "closest-side" || token == "farthest-side" {
		return clipPathLength{value: 0, percent: false, keyword: token}, true
	}

	return parseClipPathLength(token, fsize)
}

// parseClipPathPosition parses 0-2 position tokens: keywords plus lengths or
// percentages. An empty position is center.
func parseClipPathPosition(position string, fsize float64) (clipPathLength, clipPathLength, bool) {
	half := clipPathLength{value: 0.5, percent: true, keyword: ""}
	centerX, centerY := half, half
	fields := strings.Fields(position)

	if len(fields) > 2 {
		return clipPathLength{}, clipPathLength{}, false
	}

	haveX := false

	for i, field := range fields {
		switch field {
		case "left", "right":
			centerX, haveX = clipPathKeyword(field), true
		case "top", "bottom":
			centerY = clipPathKeyword(field)
		case "center":
			if !haveX {
				centerX, haveX = half, true
			} else {
				centerY = half
			}
		default:
			length, ok := parseClipPathLength(field, fsize)
			if !ok {
				return clipPathLength{}, clipPathLength{}, false
			}

			if i == 0 {
				centerX, haveX = length, true
			} else {
				centerY = length
			}
		}
	}

	return centerX, centerY, true
}

func clipPathKeyword(token string) clipPathLength {
	switch token {
	case "left", "top":
		return clipPathLength{value: 0, percent: false, keyword: ""}
	case "right", "bottom":
		return clipPathLength{value: 1, percent: true, keyword: ""}
	default:
		return clipPathLength{value: 0.5, percent: true, keyword: ""}
	}
}

func parseClipPathCoord(token string, horizontal bool, fsize float64) (clipPathLength, bool) {
	switch token {
	case "center":
		return clipPathLength{value: 0.5, percent: true, keyword: ""}, true
	case "left", "right":
		if horizontal {
			return clipPathKeyword(token), true
		}
	case "top", "bottom":
		if !horizontal {
			return clipPathKeyword(token), true
		}
	}

	return parseClipPathLength(token, fsize)
}

// parseClipPathLength parses a non-negative length or percentage.
func parseClipPathLength(token string, fsize float64) (clipPathLength, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return clipPathLength{}, false
	}

	if strings.HasSuffix(token, "%") {
		value, err := strconv.ParseFloat(strings.TrimSuffix(token, "%"), 64)
		if err != nil || value < 0 {
			return clipPathLength{}, false
		}

		return clipPathLength{value: value / 100.0, percent: true, keyword: ""}, true
	}

	value, unit, ok := css.ParseLength(token)
	if !ok || value < 0 {
		return clipPathLength{}, false
	}

	pt, converted := lengthToPt(value, unit, fsize)
	if !converted {
		return clipPathLength{}, false
	}

	return clipPathLength{value: pt, percent: false, keyword: ""}, true
}

// contains reports whether a point in reference-box coordinates lies inside
// the shape. w and h are the reference box dimensions.
func (s clipPathShape) contains(x, y, w, h float64) bool {
	switch s.kind {
	case clipPathInset:
		if !(x >= s.left.resolve(w) && x <= w-s.right.resolve(w) &&
			y >= s.top.resolve(h) && y <= h-s.bottom.resolve(h)) {
			return false
		}

		return !s.rounded || s.insetCornerContains(x, y, w, h)
	case clipPathCircle:
		cx, cy := s.centerX.resolve(w), s.centerY.resolve(h)

		radius := resolveCircleRadius(s.radius, cx, cy, w, h)
		if radius <= 0 {
			return false
		}

		dx, dy := x-cx, y-cy

		return dx*dx+dy*dy <= radius*radius
	case clipPathEllipse:
		cx, cy := s.centerX.resolve(w), s.centerY.resolve(h)

		rx, ry := resolveEllipseRadii(s.radiusX, s.radiusY, cx, cy, w, h)
		if rx <= 0 || ry <= 0 {
			return false
		}

		dx, dy := (x-cx)/rx, (y-cy)/ry

		return dx*dx+dy*dy <= 1
	case clipPathPolygon:
		return polygonContains(s.points, s.fillRule, x, y, w, h)
	default:
		return true
	}
}

func resolveCircleRadius(radius clipPathLength, cx, cy, w, h float64) float64 {
	switch radius.keyword {
	case "closest-side":
		return math.Min(math.Min(cx, w-cx), math.Min(cy, h-cy))
	case "farthest-side":
		return math.Max(math.Max(cx, w-cx), math.Max(cy, h-cy))
	default:
		return radius.resolve(shapeReferenceDiagonal(w, h))
	}
}

func resolveEllipseAxis(radius clipPathLength, center, span float64) float64 {
	switch radius.keyword {
	case "closest-side":
		return math.Min(center, span-center)
	case "farthest-side":
		return math.Max(center, span-center)
	default:
		return radius.resolve(span)
	}
}

func resolveEllipseRadii(rx, ry clipPathLength, cx, cy, w, h float64) (float64, float64) {
	return resolveEllipseAxis(rx, cx, w), resolveEllipseAxis(ry, cy, h)
}

func polygonContains(points []clipPathPoint, fillRule string, x, y, w, h float64) bool {
	inside := false
	winding := 0
	prev := len(points) - 1

	for i := range points {
		xi, yi := points[i].x.resolve(w), points[i].y.resolve(h)
		xj, yj := points[prev].x.resolve(w), points[prev].y.resolve(h)

		if (yi > y) != (yj > y) {
			cross := xi + (y-yi)*(xj-xi)/(yj-yi)
			if x < cross {
				inside = !inside

				if yj > yi {
					winding++
				} else {
					winding--
				}
			}
		}

		prev = i
	}

	if fillRule == clipPathEvenOdd {
		return inside
	}

	return winding != 0
}

// maskClipPathOps masks every image op in ops to shape. The shape resolves
// against the reference box; each op's image maps onto its drawn rect.
func maskClipPathOps(ops []Op, shape clipPathShape, refX, refY, refW, refH float64) {
	for i := range ops {
		op := &ops[i]
		if op.Kind != OpImage || len(op.Image) == 0 || op.W <= 0 || op.H <= 0 {
			continue
		}

		masked := maskImageWithClipPath(
			op.Image, shape, op.X, op.Y, op.W, op.H, refX, refY, refW, refH,
		)
		if masked == nil {
			continue
		}

		op.setImage(masked, op.ImgW, op.ImgH, op.Alt)
		op.IsJPEG = false
	}
}

// maskImageWithClipPath returns PNG bytes with alpha zeroed outside shape.
// nil means the mask could not be applied; callers keep the original bytes.
func maskImageWithClipPath(
	data []byte, shape clipPathShape, drawnX, drawnY, drawnW, drawnH, refX, refY, refW, refH float64,
) []byte {
	if len(data) == 0 || drawnW <= 0 || drawnH <= 0 || refW <= 0 || refH <= 0 || shape.kind == 0 {
		return nil
	}

	cacheKey := makeClipPathMaskCacheKey(
		data, shape, drawnX, drawnY, drawnW, drawnH, refX, refY, refW, refH,
	)
	if cached, ok := lookupClipPathMaskCache(cacheKey); ok {
		return cached
	}

	src, err := decodeImageBytes(data)
	if err != nil {
		return nil
	}

	nrgba := toNRGBA(src)
	bounds := nrgba.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	if w <= 0 || h <= 0 {
		return nil
	}

	relX := drawnX - refX
	relY := drawnY - refY
	scaleX := drawnW / float64(w)
	scaleY := drawnH / float64(h)

	if shape.kind == clipPathInset {
		if shape.rounded {
			maskNRGBAWithRoundedInset(nrgba, w, h, shape, relX, relY, scaleX, scaleY, refW, refH)
		} else {
			maskNRGBAWithInset(nrgba, w, h, shape, relX, relY, scaleX, scaleY, refW, refH)
		}
	} else {
		maskNRGBAWithShape(nrgba, w, h, shape, relX, relY, scaleX, scaleY, refW, refH)
	}

	out, err := encodePNGImage(nrgba)
	if err != nil {
		return nil
	}

	return storeClipPathMaskCache(cacheKey, out)
}

func insetSubpixelCount(p0, p1, lo, hi float64) int {
	count := 0
	if p0 >= lo && p0 <= hi {
		count++
	}

	if p1 >= lo && p1 <= hi {
		count++
	}

	return count
}

func maskNRGBAWithInset(
	nrgba *image.NRGBA, w, h int, shape clipPathShape,
	relX, relY, scaleX, scaleY, refW, refH float64,
) {
	minX := shape.left.resolve(refW)
	maxX := refW - shape.right.resolve(refW)
	minY := shape.top.resolve(refH)
	maxY := refH - shape.bottom.resolve(refH)

	for y := range h {
		rowOff := y * nrgba.Stride
		yCount := insetSubpixelCount(
			relY+(float64(y)+0.25)*scaleY,
			relY+(float64(y)+0.75)*scaleY,
			minY, maxY,
		)

		for x := range w {
			alphaIdx := rowOff + x*4 + 3
			alpha := nrgba.Pix[alphaIdx]

			if alpha == 0 {
				continue
			}

			if yCount == 0 {
				nrgba.Pix[alphaIdx] = 0

				continue
			}

			xCount := insetSubpixelCount(
				relX+(float64(x)+0.25)*scaleX,
				relX+(float64(x)+0.75)*scaleX,
				minX, maxX,
			)

			coverage := xCount * yCount
			if coverage == 4 {
				continue
			}

			nrgba.Pix[alphaIdx] = uint8(float64(alpha) * float64(coverage) / 4)
		}
	}
}

type roundedInsetGeometry struct {
	left, right, top, bottom float64
	rx, ry                   [4]float64
	cx, cy                   [4]float64
}

func resolveRoundedInset(shape clipPathShape, refW, refH float64) roundedInsetGeometry {
	left := shape.left.resolve(refW)
	right := refW - shape.right.resolve(refW)
	top := shape.top.resolve(refH)
	bottom := refH - shape.bottom.resolve(refH)
	boxW, boxH := right-left, bottom-top

	var rx, ry [4]float64
	for i := range rx {
		rx[i], ry[i] = shape.cornerX[i].resolve(refW), shape.cornerY[i].resolve(refH)
	}

	scale := 1.0
	for _, sum := range [4][2]float64{
		{rx[0] + rx[1], boxW}, {rx[3] + rx[2], boxW}, {ry[0] + ry[3], boxH}, {ry[1] + ry[2], boxH},
	} {
		if sum[0] > sum[1] && sum[0] > 0 {
			scale = math.Min(scale, sum[1]/sum[0])
		}
	}

	geom := roundedInsetGeometry{left: left, right: right, top: top, bottom: bottom}
	corners := [4][2]float64{{left, top}, {right, top}, {right, bottom}, {left, bottom}}

	for i, corner := range corners {
		radX, radY := rx[i]*scale, ry[i]*scale
		geom.rx[i], geom.ry[i] = radX, radY

		if i == 0 || i == 3 {
			geom.cx[i] = corner[0] + radX
		} else {
			geom.cx[i] = corner[0] - radX
		}

		if i < 2 {
			geom.cy[i] = corner[1] + radY
		} else {
			geom.cy[i] = corner[1] - radY
		}
	}

	return geom
}

func (g *roundedInsetGeometry) contains(x, y float64) bool {
	if x < g.left || x > g.right || y < g.top || y > g.bottom {
		return false
	}

	if g.rx[0] > 0 && g.ry[0] > 0 && x < g.cx[0] && y < g.cy[0] {
		dx, dy := (x-g.cx[0])/g.rx[0], (y-g.cy[0])/g.ry[0]
		return dx*dx+dy*dy <= 1
	}

	if g.rx[1] > 0 && g.ry[1] > 0 && x > g.cx[1] && y < g.cy[1] {
		dx, dy := (x-g.cx[1])/g.rx[1], (y-g.cy[1])/g.ry[1]
		return dx*dx+dy*dy <= 1
	}

	if g.rx[2] > 0 && g.ry[2] > 0 && x > g.cx[2] && y > g.cy[2] {
		dx, dy := (x-g.cx[2])/g.rx[2], (y-g.cy[2])/g.ry[2]
		return dx*dx+dy*dy <= 1
	}

	if g.rx[3] > 0 && g.ry[3] > 0 && x < g.cx[3] && y > g.cy[3] {
		dx, dy := (x-g.cx[3])/g.rx[3], (y-g.cy[3])/g.ry[3]
		return dx*dx+dy*dy <= 1
	}

	return true
}

func (g *roundedInsetGeometry) maskPixel(
	pix []byte, rowOff, x int, relX, scaleX, py0, py1 float64,
) {
	alphaIdx := rowOff + x*4 + 3
	alpha := pix[alphaIdx]
	if alpha == 0 {
		return
	}

	px0 := relX + (float64(x)+0.25)*scaleX
	px1 := relX + (float64(x)+0.75)*scaleX

	coverage := 0
	if g.contains(px0, py0) {
		coverage++
	}
	if g.contains(px1, py0) {
		coverage++
	}
	if g.contains(px0, py1) {
		coverage++
	}
	if g.contains(px1, py1) {
		coverage++
	}

	if coverage == 4 {
		return
	}

	pix[alphaIdx] = uint8(float64(alpha) * float64(coverage) / 4)
}

func maskNRGBAWithRoundedInset(
	nrgba *image.NRGBA, w, h int, shape clipPathShape,
	relX, relY, scaleX, scaleY, refW, refH float64,
) {
	geom := resolveRoundedInset(shape, refW, refH)

	for y := range h {
		rowOff := y * nrgba.Stride
		py0 := relY + (float64(y)+0.25)*scaleY
		py1 := relY + (float64(y)+0.75)*scaleY

		if py1 < geom.top || py0 > geom.bottom {
			for x := range w {
				nrgba.Pix[rowOff+x*4+3] = 0
			}

			continue
		}

		if py0 < geom.top || py1 > geom.bottom {
			for x := range w {
				geom.maskPixel(nrgba.Pix, rowOff, x, relX, scaleX, py0, py1)
			}

			continue
		}

		safeLeft := geom.left
		if geom.rx[0] > 0 && geom.ry[0] > 0 && py0 < geom.cy[0] && geom.cx[0] > safeLeft {
			safeLeft = geom.cx[0]
		}
		if geom.rx[3] > 0 && geom.ry[3] > 0 && py1 > geom.cy[3] && geom.cx[3] > safeLeft {
			safeLeft = geom.cx[3]
		}

		safeRight := geom.right
		if geom.rx[1] > 0 && geom.ry[1] > 0 && py0 < geom.cy[1] && geom.cx[1] < safeRight {
			safeRight = geom.cx[1]
		}
		if geom.rx[2] > 0 && geom.ry[2] > 0 && py1 > geom.cy[2] && geom.cx[2] < safeRight {
			safeRight = geom.cx[2]
		}

		// Add a 1-pixel safety margin around the interior skip range so float
		// rounding at corner boundaries always goes through the exact check.
		safeX0 := int(math.Ceil((safeLeft-relX)/scaleX-0.25)) + 1
		safeX1 := int(math.Floor((safeRight-relX)/scaleX - 0.75))

		if safeX0 < 0 {
			safeX0 = 0
		}
		if safeX0 > w {
			safeX0 = w
		}
		if safeX1 < safeX0 {
			safeX1 = safeX0
		}
		if safeX1 > w {
			safeX1 = w
		}

		for x := range safeX0 {
			geom.maskPixel(nrgba.Pix, rowOff, x, relX, scaleX, py0, py1)
		}

		for x := safeX1; x < w; x++ {
			geom.maskPixel(nrgba.Pix, rowOff, x, relX, scaleX, py0, py1)
		}
	}
}

func maskNRGBAWithShape(
	nrgba *image.NRGBA, w, h int, shape clipPathShape,
	relX, relY, scaleX, scaleY, refW, refH float64,
) {
	for y := range h {
		rowOff := y * nrgba.Stride

		for x := range w {
			alphaIdx := rowOff + x*4 + 3
			alpha := nrgba.Pix[alphaIdx]

			if alpha == 0 {
				continue
			}

			coverage := 0

			for subY := range 2 {
				py := relY + (float64(y)+(float64(subY)+0.5)/2)*scaleY

				for subX := range 2 {
					px := relX + (float64(x)+(float64(subX)+0.5)/2)*scaleX
					if shape.contains(px, py, refW, refH) {
						coverage++
					}
				}
			}

			nrgba.Pix[alphaIdx] = uint8(float64(alpha) * float64(coverage) / 4)
		}
	}
}

// clipPathMaskSource names the one mask layer a clip-path group carries. The
// layer is rasterized at the element's final box size in popZ.
const clipPathMaskSource = "clip-path"

// clipPathMaskMaxPx bounds one side of the clip-path mask raster.
const clipPathMaskMaxPx = 1024

// clipPathGroupRequested reports whether a box's clip-path needs a compositing
// group, so the shape clips everything the element paints (solid background,
// borders, text and children), not only its raster layers. An element that
// also declares mask-image or mask-border keeps the raster-only behavior.
func clipPathGroupRequested(style *ResolvedStyle) bool {
	if style == nil || style.effects().ClipPath == "" || maskGroupRequested(style) {
		return false
	}

	_, ok := parseClipPathShape(style.effects().ClipPath, style.FontSize)

	return ok
}

// clipPathMaskDescriptor is the placeholder mask of a clip-path group. The
// raster is filled in popZ, when the border box size is known.
func clipPathMaskDescriptor() *MaskDescriptor {
	return &MaskDescriptor{Layers: []MaskLayer{{
		Source:    "none",
		Mode:      maskModeAlpha,
		Composite: maskCompositeAdd,
		Position:  maskInitialPosition,
		Repeat:    "no-repeat",
		Size:      "100% 100%",
		Origin:    "border-box",
		Clip:      "border-box",
	}}}
}

// refreshClipPathMask draws the clip shape as an alpha mask over the border box
// of the element that opened group. When the shape cannot be rasterized the
// layer stays "none" and the group clips nothing.
func (e *engine) refreshClipPathMask(group *BlendGroup, boxNode *box) {
	if group == nil || group.Mask == nil || boxNode == nil || boxNode.style == nil ||
		len(group.Mask.Layers) != 1 || boxNode.w <= 0 || boxNode.height <= 0 {
		return
	}

	shape, ok := parseClipPathShape(boxNode.style.effects().ClipPath, boxNode.style.FontSize)
	if !ok {
		return
	}

	// One mask pixel per CSS pixel (maskImageWithClipPath already 2x2
	// supersamples each pixel); a point is 4/3 CSS px.
	const pxPerPt = 96.0 / 72.0

	pxW := min(max(int(boxNode.w*pxPerPt+0.5), 1), clipPathMaskMaxPx)
	pxH := min(max(int(boxNode.height*pxPerPt+0.5), 1), clipPathMaskMaxPx)

	opaque := image.NewNRGBA(image.Rect(0, 0, pxW, pxH))
	for i := 3; i < len(opaque.Pix); i += 4 {
		opaque.Pix[i] = 0xff
	}

	data, err := encodePNGImage(opaque)
	if err != nil {
		return
	}

	shape = withClipRule(shape, boxNode.style.svg().ClipRule)

	masked := maskImageWithClipPath(data, shape, 0, 0, boxNode.w, boxNode.height, 0, 0, boxNode.w, boxNode.height)
	if masked == nil {
		return
	}

	layer := &group.Mask.Layers[0]
	layer.Source = clipPathMaskSource
	layer.ImageBytes, layer.PixelWidth, layer.PixelHeight = masked, pxW, pxH
	group.Mask.Raster = &MaskRaster{ImageBytes: masked, PixelWidth: pxW, PixelHeight: pxH}
}

// insetCornerContains reports whether a point already inside the inset
// rectangle is also inside its rounded corners. Radii that would overlap are
// scaled down together, as border-radius does.
func (s clipPathShape) insetCornerContains(x, y, w, h float64) bool {
	left, right := s.left.resolve(w), w-s.right.resolve(w)
	top, bottom := s.top.resolve(h), h-s.bottom.resolve(h)
	boxW, boxH := right-left, bottom-top

	var rx, ry [4]float64

	for i := range rx {
		rx[i], ry[i] = s.cornerX[i].resolve(w), s.cornerY[i].resolve(h)
	}

	scale := 1.0

	for _, sum := range [4][2]float64{
		{rx[0] + rx[1], boxW}, {rx[3] + rx[2], boxW}, {ry[0] + ry[3], boxH}, {ry[1] + ry[2], boxH},
	} {
		if sum[0] > sum[1] && sum[0] > 0 {
			scale = math.Min(scale, sum[1]/sum[0])
		}
	}

	// Corner centers in order: top-left, top-right, bottom-right, bottom-left.
	for i, corner := range [4][2]float64{{left, top}, {right, top}, {right, bottom}, {left, bottom}} {
		radX, radY := rx[i]*scale, ry[i]*scale
		if radX <= 0 || radY <= 0 {
			continue
		}

		centerX, centerY := corner[0], corner[1]

		var inCornerX, inCornerY bool

		if i == 0 || i == 3 {
			centerX += radX
			inCornerX = x < centerX
		} else {
			centerX -= radX
			inCornerX = x > centerX
		}

		if i < 2 {
			centerY += radY
			inCornerY = y < centerY
		} else {
			centerY -= radY
			inCornerY = y > centerY
		}

		if inCornerX && inCornerY {
			dx, dy := (x-centerX)/radX, (y-centerY)/radY

			return dx*dx+dy*dy <= 1
		}
	}

	return true
}

// svgClipPathValueValid reports whether a clip-path declaration value parses:
// none, a url() reference, or a basic shape.
func svgClipPathValueValid(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	if lower == "none" || (strings.HasPrefix(lower, "url(") && strings.HasSuffix(lower, ")")) {
		return true
	}

	_, ok := parseClipPathShape(value, 16)

	return ok
}
