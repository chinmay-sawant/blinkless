package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// uaHidden reports whether the HTML rendering rules give node display: none
// because of its attributes: the hidden attribute, and a dialog that is not
// open. It is a user-agent declaration, so any author display wins over it.
//
// hidden="until-found" hides the content but keeps the box, which needs
// content-visibility, so it is left alone. The rule is for HTML elements: an
// svg or math root does not take it.
func uaHidden(node *html.Node) bool {
	if node.Name == "dialog" && !node.HasAttr("open") {
		return true
	}

	if !node.HasAttr("hidden") || node.Name == "svg" || node.Name == "math" {
		return false
	}

	return !strings.EqualFold(strings.TrimSpace(node.Attribute("hidden")), "until-found")
}
