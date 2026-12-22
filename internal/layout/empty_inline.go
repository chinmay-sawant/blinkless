package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// Empty inline elements make no line box (CSS 2.1 section 9.4.2): a line with
// no text and no inline box with a horizontal margin, padding or border is
// treated as absent.

// makesNoLine reports an inline run of only collapsible white space and empty
// inline elements.
func (e *engine) makesNoLine(run []*html.Node) bool {
	for _, node := range run {
		if !onlyCollapsibleWS([]*html.Node{node}) && !e.isEmptyInline(node) {
			return false
		}
	}

	return true
}

// isEmptyInline reports a phrasing element that takes no room on a line.
func (e *engine) isEmptyInline(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}

	switch node.Name {
	case "span", "a", "b", "i", "em", "strong", "small", "u", "s", "code", "font",
		"sup", "sub", "mark", "abbr", "cite", "label", "time":
	default:
		return false
	}

	sty := e.stylePtr(node)
	if sty.Display != cssDisplayInline || isFlowFloat(node, sty) || isOutOfFlowNode(node, sty) ||
		sty.MarginLeft != 0 || sty.MarginRight != 0 || sty.horizontalChrome(e) != 0 {
		return false
	}

	return e.makesNoLine(e.kids(node))
}
