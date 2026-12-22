package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// The HTML width and height attributes of tables, rows and cells are
// presentational hints: they enter the cascade below every author rule.

// tableHintDecls returns the declarations node's size attributes stand for.
func tableHintDecls(node *html.Node) []css.Declaration {
	var decls []css.Declaration

	add := func(attr string) {
		if value, ok := htmlDimension(node.Attribute(attr)); ok {
			decls = append(decls, css.Declaration{Prop: attr, Value: value})
		}
	}

	switch node.Name {
	case "table", "td", "th":
		add("width")
		add("height")
	case "tr":
		add("height")
	}

	return decls
}

// tableHintKey tells the style memo apart elements that differ only in their
// size attributes.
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
