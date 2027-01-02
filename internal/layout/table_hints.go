package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// The HTML width, height and valign attributes of table elements are
// presentational hints: they enter the cascade below every author rule.

// tableHintDecls returns the declarations node's attributes stand for.
func tableHintDecls(node *html.Node) []css.Declaration {
	var decls []css.Declaration

	add := func(attr string) {
		if value, ok := htmlDimension(node.Attribute(attr)); ok {
			decls = append(decls, css.Declaration{Prop: attr, Value: value})
		}
	}

	valign := func() {
		switch value := strings.ToLower(strings.TrimSpace(node.Attribute("valign"))); value {
		case cssVerticalAlignTop, cssVerticalAlignMiddle, cssVerticalAlignBottom, baselineName:
			decls = append(decls, css.Declaration{Prop: "vertical-align", Value: value})
		}
	}

	if dir := strings.ToLower(node.Attribute("dir")); dir == cssDirectionLTR || dir == cssDirectionRTL {
		decls = append(decls, css.Declaration{Prop: "direction", Value: dir})
	}

	switch node.Name {
	case "hr":
		decls = append(decls, hrHintDecls(node)...)
	case "bdo":
		// The HTML rendering rules make bdo an override; dir above picks its side.
		decls = append(decls, css.Declaration{Prop: propUnicodeBidi, Value: unicodeBidiIsolateOverride})
	case "table":
		add("width")
		add("height")
	case "td", "th":
		add("width")
		add("height")
		valign()
	case "tr":
		add("height")
		valign()
	case "thead", "tbody", "tfoot":
		valign()
	case "ol", "ul", "li":
		if typ := listTypeHint(node); typ != "" {
			decls = append(decls, css.Declaration{Prop: listStyleTypeProperty, Value: typ})
		}
	}

	return decls
}

// tableHintKey tells the style memo apart elements that differ only in these
// attributes.
func tableHintKey(node *html.Node) string {
	var key strings.Builder

	for _, decl := range tableHintDecls(node) {
		key.WriteString(decl.Prop + ":" + decl.Value + ";")
	}

	return key.String()
}

// htmlDimension reads an HTML dimension value: a number, in pixels unless a
// percent sign follows it. Zero and unreadable values are ignored.
func htmlDimension(value string) (string, bool) {
	value = strings.TrimLeft(value, " \t\r\n\f")

	end := 0
	for end < len(value) && (value[end] >= '0' && value[end] <= '9' || value[end] == '.') {
		end++
	}

	// Most cells have no such attribute, and the parse error would be allocated.
	if end == 0 {
		return "", false
	}

	number, err := strconv.ParseFloat(value[:end], 64)
	if err != nil || number <= 0 {
		return "", false
	}

	unit := "px"
	if strings.HasPrefix(value[end:], "%") {
		unit = "%"
	}

	return strconv.FormatFloat(number, 'f', -1, 64) + unit, true
}
