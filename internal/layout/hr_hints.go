package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// hrHintDecls maps the legacy <hr> attributes color, noshade, size, width and
// align to declarations, the way Chrome does.
func hrHintDecls(node *html.Node) []css.Declaration {
	var decls []css.Declaration

	add := func(prop, value string) {
		decls = append(decls, css.Declaration{Prop: prop, Value: value})
	}

	// color and noshade draw a flat bar filled with the color.
	color := strings.TrimSpace(node.Attribute("color"))
	if color == "" && node.HasAttr("noshade") {
		color = "gray"
	}

	if color != "" {
		add(borderStyleKeyword, solidKeyword)
		add(borderColorKeyword, color)
		add("background-color", color)
	}

	// size is the total height in pixels, borders included.
	if size, err := strconv.Atoi(strings.TrimSpace(node.Attribute("size"))); err == nil {
		if size > 1 {
			add("height", strconv.Itoa(size-2)+"px")
		} else {
			add(propBorderBottomWidth, "0")
		}
	}

	if width, ok := htmlDimension(node.Attribute("width")); ok {
		add("width", width)
	}

	switch strings.ToLower(node.Attribute("align")) {
	case "left":
		add("margin-left", "0")
	case "right":
		add("margin-right", "0")
	}

	return decls
}
