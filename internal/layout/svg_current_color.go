package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// svgAttrValue returns node's attribute as the canvas should read it. The
// canvas knows literal colors only and paints any other as black, so a
// currentColor paint attribute becomes the element's own computed color.
func (e *engine) svgAttrValue(node *html.Node, name string) string {
	value := node.AttrExact(name)

	switch name {
	case "fill", "stroke", "stop-color", "flood-color", "lighting-color":
		if e.hasStyle(node) && strings.EqualFold(strings.TrimSpace(value), "currentcolor") {
			return cssColorHex(e.stylePtr(node).Color)
		}
	}

	return value
}
