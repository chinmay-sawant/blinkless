package layout

import (
	"math"
	"strings"
)

// borderShapeCornerSteps is how many segments trace one rounded corner.
const borderShapeCornerSteps = 12

// borderShapeBoxOutline traces the basic shapes that describe a rectangle
// (rect, xywh, and inset with a round clause) and polygon. The geometry box is
// the border box. It returns false for anything else, which the caller hands
// to the circle, ellipse and plain inset tracer.
func borderShapeBoxOutline(
	name, args string, posX, posY, width, height, fsize, scale float64,
) ([]DisplayPoint, bool) {
	if name == "polygon" {
		return borderShapePolygon(args, posX, posY, width, height, fsize, scale)
	}

	main, round := splitViewBoxRound(args)
	if name == insetKeyword && round == "" {
		return nil, false
	}

	var x0, y0, x1, y1 float64

	fields := strings.Fields(main)

	switch name {
	case insetKeyword:
		top, right, bottom, left, ok := viewBoxInsetParts(fields)
		if !ok {
			return nil, false
		}

		edges, ok := borderShapeLengths([]string{top, right, bottom, left}, []float64{height, width, height, width}, fsize, scale)
		if !ok {
			return nil, false
		}

		x0, y0, x1, y1 = posX+edges[3], posY+edges[0], posX+width-edges[1], posY+height-edges[2]
	case "rect":
		if len(fields) != 4 {
			return nil, false
		}

		autos := []float64{0, width, height, 0}
		vals := make([]float64, 4)
		basis := []float64{height, width, height, width}

		for i, token := range fields {
			if token == "auto" {
				vals[i] = autos[i]

				continue
			}

			v, ok := resolveShapeLength(token, basis[i], fsize, scale)
			if !ok {
				return nil, false
			}

			vals[i] = v
		}

		x0, y0, x1, y1 = posX+vals[3], posY+vals[0], posX+vals[1], posY+vals[2]
	case "xywh":
		if len(fields) != 4 {
			return nil, false
		}

		vals, ok := borderShapeLengths(fields, []float64{width, height, width, height}, fsize, scale)
		if !ok {
			return nil, false
		}

		x0, y0, x1, y1 = posX+vals[0], posY+vals[1], posX+vals[0]+vals[2], posY+vals[1]+vals[3]
	default:
		return nil, false
	}

	if x1 <= x0 || y1 <= y0 {
		return nil, false
	}

	radii, ok := borderShapeRadii(round, x1-x0, y1-y0, fsize, scale)
	if !ok {
		return nil, false
	}

	return roundedRectOutline(x0, y0, x1, y1, radii), true
}

// borderShapeLengths resolves tokens against matching bases.
func borderShapeLengths(tokens []string, bases []float64, fsize, scale float64) ([]float64, bool) {
	out := make([]float64, len(tokens))

	for i, token := range tokens {
		v, ok := resolveShapeLength(token, bases[i], fsize, scale)
		if !ok {
			return nil, false
		}

		out[i] = v
	}

	return out, true
}

// borderShapeRadii expands a round clause (1 to 4 lengths, top-left first)
// and scales the radii down when two neighbours would overlap.
func borderShapeRadii(round string, width, height, fsize, scale float64) ([4]float64, bool) {
	var radii [4]float64

	round = strings.TrimSpace(round)
	if round == "" {
		return radii, true
	}

	if strings.Contains(round, "/") {
		return radii, false
	}

	tokens := strings.Fields(round)

	var pick [4]int

	switch len(tokens) {
	case 1:
		pick = [4]int{0, 0, 0, 0}
	case 2:
		pick = [4]int{0, 1, 0, 1}
	case 3:
		pick = [4]int{0, 1, 2, 1}
	case 4:
		pick = [4]int{0, 1, 2, 3}
	default:
		return radii, false
	}

	for i, index := range pick {
		v, ok := resolveShapeLength(tokens[index], width, fsize, scale)
		if !ok || v < 0 {
			return radii, false
		}

		radii[i] = v
	}

	factor := 1.0

	for _, pair := range [][3]float64{
		{radii[0] + radii[1], width, 0}, {radii[3] + radii[2], width, 0},
		{radii[0] + radii[3], height, 0}, {radii[1] + radii[2], height, 0},
	} {
		if pair[0] > pair[1] && pair[1]/pair[0] < factor {
			factor = pair[1] / pair[0]
		}
	}

	for i := range radii {
		radii[i] *= factor
	}

	return radii, true
}

// roundedRectOutline traces a rectangle clockwise from the top-left corner,
// with a circular arc at each corner whose radius is above zero.
func roundedRectOutline(x0, y0, x1, y1 float64, radii [4]float64) []DisplayPoint {
	points := make([]DisplayPoint, 0, 4*(borderShapeCornerSteps+1))

	corner := func(cx, cy, radius, from float64) {
		if radius <= 0 {
			points = append(points, DisplayPoint{X: cx, Y: cy})

			return
		}

		for step := 0; step <= borderShapeCornerSteps; step++ {
			angle := from + math.Pi/2*float64(step)/borderShapeCornerSteps
			points = append(points, DisplayPoint{X: cx + radius*math.Cos(angle), Y: cy + radius*math.Sin(angle)})
		}
	}

	corner(x0+radii[0], y0+radii[0], radii[0], math.Pi)
	corner(x1-radii[1], y0+radii[1], radii[1], 3*math.Pi/2)
	corner(x1-radii[2], y1-radii[2], radii[2], 0)
	corner(x0+radii[3], y1-radii[3], radii[3], math.Pi/2)

	// A zero radius pushes the corner point itself, so fix the square corners.
	if radii[0] <= 0 {
		points[0] = DisplayPoint{X: x0, Y: y0}
	}

	return points
}

// borderShapePolygon traces polygon([fill-rule,] x y, x y, ...).
func borderShapePolygon(args string, posX, posY, width, height, fsize, scale float64) ([]DisplayPoint, bool) {
	parts := strings.Split(args, ",")

	if len(parts) > 0 {
		first := strings.ToLower(strings.TrimSpace(parts[0]))
		if first == "nonzero" || first == "evenodd" {
			parts = parts[1:]
		}
	}

	if len(parts) < 3 {
		return nil, false
	}

	points := make([]DisplayPoint, 0, len(parts))

	for _, part := range parts {
		fields := strings.Fields(part)
		if len(fields) != 2 {
			return nil, false
		}

		x, okX := resolveShapeLength(fields[0], width, fsize, scale)
		y, okY := resolveShapeLength(fields[1], height, fsize, scale)

		if !okX || !okY {
			return nil, false
		}

		points = append(points, DisplayPoint{X: posX + x, Y: posY + y})
	}

	return points, true
}
