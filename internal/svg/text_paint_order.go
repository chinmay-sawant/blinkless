package svg

import (
	"strings"
)

// paint-order for SVG text. A <text> element is outlined into one group of
// paths that all share the element's fill and stroke, and the canvas paints a
// path's fill first and its stroke on top. When the text asks for the stroke
// to come first and has both a visible fill and a visible stroke, the group is
// written twice: a stroke-only copy, then a fill-only copy on top. Markers do
// not exist on text. A tspan with its own fill or stroke keeps its own paint
// in both copies, which is the pinned limit of this emulation.

// textStrokeFirst reports whether the text element paints its stroke before
// its fill and has both to paint.
func textStrokeFirst(attrs map[string]string) bool {
	style := styleDeclarations(attrs["style"])

	raw := style["paint-order"]
	if raw == "" {
		raw = attrs["paint-order"]
	}

	if raw == "" {
		return false
	}

	fill := textPaintValue(attrs, style, paintExtFill, "black")
	stroke := textPaintValue(attrs, style, paintExtStroke, "none")

	if strings.EqualFold(fill, "none") || stroke == "" || strings.EqualFold(stroke, "none") {
		return false
	}

	order := effectivePaintOrder(raw)
	fillAt, strokeAt := 0, 0

	for idx, part := range order {
		switch part {
		case emulateFillPart:
			fillAt = idx
		case emulateStrokePart:
			strokeAt = idx
		}
	}

	return strokeAt < fillAt
}

// textPaintValue reads one paint, the style declaration before the attribute.
func textPaintValue(attrs map[string]string, style map[string]string, name, fallback string) string {
	if value := style[name]; value != "" {
		return value
	}

	if value := attrs[name]; value != "" {
		return value
	}

	return fallback
}

// textPartAttrs copies attrs for one painted part: the named paint is set to
// none in both the attribute and the inline style, and paint-order is dropped.
func textPartAttrs(attrs map[string]string, hide string) map[string]string {
	out := make(map[string]string, len(attrs)+1)

	for key, value := range attrs {
		switch strings.ToLower(key) {
		case "paint-order":
			continue
		case "style":
			kept := make([]string, 0, 4)

			for name, val := range styleDeclarations(value) {
				if name != hide && name != "paint-order" {
					kept = append(kept, name+":"+val)
				}
			}

			value = strings.Join(kept, ";")
			if value == "" {
				continue
			}
		}

		out[key] = value
	}

	out[hide] = "none"

	return out
}

// textPaintOrderGroups writes the body twice, stroke part first.
func textPaintOrderGroups(attrs map[string]string, body string) string {
	strokePart := `<g` + groupAttributes(textPartAttrs(attrs, paintExtFill)) + `>` + body + `</g>`
	fillPart := `<g` + groupAttributes(textPartAttrs(attrs, paintExtStroke)) + `>` + body + `</g>`

	return strokePart + fillPart
}
