package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// listTypeHint is the list-style-type a list's HTML type attribute stands for,
// or "". As in Chrome, the numbering letters are case-sensitive and the bullet
// names are not.
func listTypeHint(node *html.Node) string {
	value := node.Attribute("type")

	if node.Name == "ol" || node.Name == "li" {
		switch value {
		case "1":
			return listStyleDecimal
		case "a":
			return listStyleLowerAlpha
		case "A":
			return listStyleUpperAlpha
		case "i":
			return listStyleLowerRoman
		case "I":
			return listStyleUpperRoman
		}
	}

	if node.Name == "ul" || node.Name == "li" {
		switch bullet := strings.ToLower(value); bullet {
		case listStyleDisc, listStyleCircle, listStyleSquare, cssDisplayNone:
			return bullet
		}
	}

	return ""
}
