package layout

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"math"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// A CSS gradient given to fill-image or stroke-image (linear-gradient(),
// radial-gradient() and their repeating forms are not mapped, see below) is
// turned into an SVG gradient element the rasterizer can paint. The element
// is emitted once inside a <defs> at the start of the owning <svg>, and the
// shape gets a url(#id) paint that points at it. The id is a hash of the
// gradient text and the element color, so two shapes with the same value share
// one element and a re-serialization yields the same bytes.
//
// The gradient is laid out in objectBoundingBox units, so it spans the shape's
// own box. A CSS angle maps to a vector through the box center. On a box that
// is not square the SVG vector skews with the box, where CSS keeps the line
// perpendicular to the angle, so only the four axis directions and the
// diagonal corner keywords match CSS exactly. A radial gradient is drawn as
// a circle in box units (an ellipse on the shape). Stops given as lengths
// need the line length, which a box unit does not have, so such a gradient is
// left unpainted.

// svgCSSGradientID returns the element id for one gradient paint, or "" when
// value is not a gradient this mapping handles.
func svgCSSGradientID(value string, current [3]float64) string {
	if _, ok := svgCSSGradientXML("x", value, current); !ok {
		return ""
	}

	hash := fnv.New32a()
	_, _ = fmt.Fprintf(hash, "%s|%v", value, current)

	return "blgrad-" + strconv.FormatUint(uint64(hash.Sum32()), 36)
}

// svgCSSGradientXML renders the gradient as an SVG element with the given id.
func svgCSSGradientXML(id, value string, current [3]float64) (string, bool) {
	value = strings.TrimSpace(value)

	if lin, ok := parseLinearGradient(value, current); ok && !lin.repeating {
		return svgLinearGradientXML(id, lin)
	}

	if rad, ok := parseRadialGradient(value, current); ok && !rad.repeating {
		return svgRadialGradientXML(id, rad)
	}

	return "", false
}

func svgLinearGradientXML(id string, lin *linearGradientSpec) (string, bool) {
	stops, ok := svgGradientStopsXML(lin.stops)
	if !ok {
		return "", false
	}

	rad := lin.angleDeg * math.Pi / 180
	dx, dy := math.Sin(rad)/2, -math.Cos(rad)/2

	return fmt.Sprintf(
		`<linearGradient id="%s" x1="%s" y1="%s" x2="%s" y2="%s">%s</linearGradient>`,
		id, svgPct(0.5-dx), svgPct(0.5-dy), svgPct(0.5+dx), svgPct(0.5+dy), stops,
	), true
}

func svgRadialGradientXML(id string, rad *radialGradientSpec) (string, bool) {
	stops, ok := svgGradientStopsXML(rad.stops)
	if !ok {
		return "", false
	}

	cx, cy := rad.cx, rad.cy

	var radius float64

	switch rad.extent {
	case shapeClosestSideKeyword:
		radius = math.Min(math.Min(cx, 1-cx), math.Min(cy, 1-cy))
	case shapeFarthestSideKeyword:
		radius = math.Max(math.Max(cx, 1-cx), math.Max(cy, 1-cy))
	case "closest-corner":
		radius = math.Hypot(math.Min(cx, 1-cx), math.Min(cy, 1-cy))
	default:
		radius = math.Hypot(math.Max(cx, 1-cx), math.Max(cy, 1-cy))
	}

	if radius <= 0 {
		return "", false
	}

	return fmt.Sprintf(
		`<radialGradient id="%s" cx="%s" cy="%s" r="%s">%s</radialGradient>`,
		id, svgPct(cx), svgPct(cy), svgPct(radius), stops,
	), true
}

// svgGradientStopsXML writes the stop elements. It reports false when a stop is
// positioned by a length.
func svgGradientStopsXML(raw []gradientStop) (string, bool) {
	for _, stop := range raw {
		if stop.isLen {
			return "", false
		}
	}

	var out strings.Builder

	for _, stop := range finalizeGradientStops(raw, 0) {
		fmt.Fprintf(&out, `<stop offset="%s" stop-color="#%02x%02x%02x"`,
			svgNum(stop.pos), svgByte(stop.r), svgByte(stop.g), svgByte(stop.b))

		if stop.a < 1 {
			fmt.Fprintf(&out, ` stop-opacity="%s"`, svgNum(stop.a))
		}

		out.WriteString("/>")
	}

	return out.String(), true
}

func svgByte(v float64) int {
	return int(math.Round(math.Max(0, math.Min(1, v)) * 255))
}

// svgPct writes a box fraction as a percentage: the rasterizer scales a
// gradient coordinate by the shape's box only when it carries a % suffix.
func svgPct(v float64) string {
	return strconv.FormatFloat(v*100, 'f', 2, 64) + "%"
}

func svgNum(v float64) string {
	return strconv.FormatFloat(v, 'f', 4, 64)
}

// svgCSSGradientPaint resolves a fill-image or stroke-image first item to a
// url(#id) paint when it is a mappable CSS gradient.
func svgCSSGradientPaint(item string, current [3]float64) (string, bool) {
	if !isGradientFunc(item) {
		return "", false
	}

	id := svgCSSGradientID(item, current)
	if id == "" {
		return "", false
	}

	return "url(#" + id + ")", true
}

// writeSVGCSSGradientDefs writes a <defs> with every CSS gradient paint used by
// the descendants of an <svg> element, before its children.
func (e *engine) writeSVGCSSGradientDefs(b *bytes.Buffer, root *html.Node) {
	seen := map[string]bool{}
	start := b.Len()

	var walk func(node *html.Node)

	walk = func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}

		if e.hasStyle(node) && svgPaintExtTarget(node.Name) {
			st := e.stylePtr(node)
			declared := st.declared()

			for _, image := range []string{declared.FillImage, declared.StrokeImage} {
				item := svgPaintFirst(image)
				if !isGradientFunc(item) {
					continue
				}

				id := svgCSSGradientID(item, st.Color)
				if id == "" || seen[id] {
					continue
				}

				seen[id] = true

				if xml, ok := svgCSSGradientXML(id, item, st.Color); ok {
					if b.Len() == start {
						b.WriteString("<defs>")
					}

					b.WriteString(xml)
				}
			}
		}

		for _, child := range node.Children {
			walk(child)
		}
	}

	for _, child := range root.Children {
		walk(child)
	}

	if b.Len() != start {
		b.WriteString("</defs>")
	}
}
