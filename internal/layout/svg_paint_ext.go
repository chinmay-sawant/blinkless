package layout

import (
	"bytes"
	"fmt"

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
// fill and stroke attributes the rasterizer reads:
//
//	fill-image / stroke-image  the first paint (a color, none, or url(#id))
//	fill-color / stroke-color  the first color
//
// An image paint wins over a color, as the spec layers the image over the
// color. An ordinary fill or stroke (stylesheet, inline style or XML
// attribute) wins over both, so a page that sets either keeps its look. The
// rasterizer has one paint per face: the layer lists, box, repeat, size,
// position, break, alignment and dash adjust values are exported on
// Box.Declared only. It runs before writeSVGPresentationAttrs and marks the
// attribute it writes so that function does not write it a second time.
func (e *engine) writeSVGPaintExtAttrs(
	buf *bytes.Buffer, node *html.Node, written *svgWrittenSet, decls *svgStyleDecls,
) {
	if node == nil || !e.hasStyle(node) || !svgPaintExtTarget(node.Name) {
		return
	}

	st := e.stylePtr(node)
	declared := st.declared()

	write := func(attr, image, color string, ordinary bool) {
		if ordinary || written.has(attr) || decls.prop(attr) != "" {
			return
		}

		value := svgPaintAttr(svgPaintFirst(image))
		if value == "" {
			value = svgPaintAttr(svgPaintFirst(color))
		}

		if value == "" {
			return
		}

		fmt.Fprintf(buf, ` %s="%s"`, attr, escapeXML(value))
		written.mark(attr)
	}

	write("fill", declared.FillImage, declared.FillColor, st.svg().FillSet)
	write("stroke", declared.StrokeImage, declared.StrokeColor, st.svg().StrokeSet)
}
