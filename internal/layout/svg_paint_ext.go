package layout

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// svgPaintExtTarget reports whether name can carry a fill or stroke paint.
func svgPaintExtTarget(name string) bool {
	switch name {
	case "g", cssTagSVG, "use", "a", "switch":
		return true
	}

	return svgMarkedShape(name) || svgTextContentElement(name)
}

// writeSVGPaintExtAttrs maps the Fill and Stroke 3 paint longhands onto the
// attributes the rasterizer reads:
//
//	fill-image / stroke-image  the first paint (a color, none, or url(#id))
//	fill-color / stroke-color  the first color
//
// An image paint wins over a color, as the spec layers the image over the
// color. An ordinary fill or stroke (stylesheet, inline style or XML
// attribute) wins over both, so a page that sets either keeps its look. The
// rasterizer has one paint per face, so only the first layer of a list
// paints. It runs before writeSVGPresentationAttrs and marks the attribute it
// writes so that function does not write it a second time.
//
// The longhands that shape a paint are written next to it as attributes of the
// same name, for internal/svg to paint (paint_ext_emulate.go there):
//
//	stroke-alignment                 center, inner or outer
//	stroke-dash-justify              stretch or compress, dashes or gaps
//	stroke-dash-corner               a length
//	fill-/stroke- origin, position, repeat, size
//	                                 tile a url(#id) gradient paint
//
// fill-break and stroke-break say how a gradient paint spreads over the
// fragments of one broken element. A shape is one fragment, so they are
// written for text elements only, where a <text> with several text chunks has
// fragments to place the paint across (internal/svg/text_outline_break.go). On
// a shape they stay on Box.Declared only.
func (e *engine) writeSVGPaintExtAttrs(
	buf *bytes.Buffer, node *html.Node, written *svgWrittenSet, decls *svgStyleDecls,
) {
	if node == nil || !e.hasStyle(node) || !svgPaintExtTarget(node.Name) {
		return
	}

	st := e.stylePtr(node)
	declared := st.declared()

	write := func(attr, image, color string, ordinary bool, cascaded float64) {
		if ordinary || written.has(attr) || decls.prop(attr) != "" {
			return
		}

		// A standalone stroke-image or fill-image XML attribute names the same
		// paint as the CSS longhand when the stylesheet declares none.
		if image == "" {
			image = node.Attribute(attr + "-image")
		}

		value, alpha := svgPaintAttrAlpha(svgPaintFirst(image))
		if gradient, ok := svgCSSGradientPaint(svgPaintFirst(image), st.Color); ok {
			value, alpha = gradient, 1
		}

		if value == "" {
			value, alpha = svgPaintAttrAlpha(svgPaintFirst(color))
		}

		if value == "" {
			return
		}

		fmt.Fprintf(buf, ` %s="%s"`, attr, escapeXML(value))
		written.mark(attr)

		// The alpha of a color becomes the opacity attribute. An opacity the
		// element sets itself multiplies with it. An opacity written as an XML
		// attribute or an inline style stays as authored.
		opacityAttr := attr + "-opacity"
		if alpha >= 1 || written.has(opacityAttr) || decls.prop(opacityAttr) != "" {
			return
		}

		if cascaded >= 0 && cascaded < 1 {
			alpha *= cascaded
		}

		fmt.Fprintf(buf, ` %s="%s"`, opacityAttr, strconv.FormatFloat(alpha, 'g', 6, 64))
		written.mark(opacityAttr)
	}

	write("fill", declared.FillImage, declared.FillColor, st.svg().FillSet, st.svg().FillOpacity)
	write("stroke", declared.StrokeImage, declared.StrokeColor, st.svg().StrokeSet, st.svg().StrokeOpacity)

	// An inline style paint server, fill:url(#g) or stroke:url(#g), is not a
	// color the cascade reads, so it is carried over from the style attribute.
	for _, attr := range [2]string{"fill", "stroke"} {
		if written.has(attr) {
			continue
		}

		if ref := svgInlineURLPaint(decls.prop(attr)); ref != "" {
			fmt.Fprintf(buf, ` %s="%s"`, attr, escapeXML(ref))
			written.mark(attr)
		}
	}

	if svgMarkedShape(node.Name) {
		writeSVGPaintExtShaping(buf, declared, written)
	}

	if svgTextContentElement(node.Name) {
		for _, item := range []struct{ attr, value string }{
			{"fill-break", declared.FillBreak}, {"stroke-break", declared.StrokeBreak},
		} {
			if item.value != "" && !written.has(item.attr) {
				fmt.Fprintf(buf, ` %s="%s"`, item.attr, escapeXML(item.value))
				written.mark(item.attr)
			}
		}
	}
}

// writeSVGPaintExtShaping writes the alignment, dash fitting and tiling
// longhands of one shape as attributes. The cascaded value already holds the
// inline style, so only an XML attribute of the same name on the element stays
// as authored.
func writeSVGPaintExtShaping(buf *bytes.Buffer, declared *declaredStyle, written *svgWrittenSet) {
	put := func(attr, value string) {
		if value == "" || value == "none" || written.has(attr) {
			return
		}

		fmt.Fprintf(buf, ` %s="%s"`, attr, escapeXML(value))
		written.mark(attr)
	}

	align := declared.StrokeAlignment

	switch declared.StrokeAlign {
	case "inset":
		align = "inner"
	case "outset":
		align = "outer"
	case "center":
		align = ""
	}

	if align == "inner" || align == "outer" {
		put("stroke-alignment", align)
	}

	put("stroke-dash-justify", firstNonEmpty(declared.StrokeDashJustify, declared.StrokeDashAdjust))
	put("stroke-dash-corner", firstNonEmpty(declared.StrokeDashCorner, declared.StrokeDashCorner2))

	for _, item := range []struct{ attr, value string }{
		{"fill-origin", declared.FillOrigin}, {"fill-position", declared.FillPosition},
		{"fill-repeat", declared.FillRepeat}, {"fill-size", declared.FillSize},
		{"stroke-origin", declared.StrokeOrigin}, {"stroke-position", declared.StrokePosition},
		{"stroke-repeat", declared.StrokeRepeat}, {"stroke-size", declared.StrokeSize},
	} {
		put(item.attr, svgPaintFirst(item.value))
	}
}

// firstNonEmpty returns the first argument that is not "".
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}

// svgInlineURLPaint returns the url(#id) part of an inline style paint, with
// any fallback color dropped, or "" when the value is not a local reference.
func svgInlineURLPaint(value string) string {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "url(#") {
		return ""
	}

	end := strings.IndexByte(value, ')')
	if end < 0 {
		return ""
	}

	return value[:end+1]
}
