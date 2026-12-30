package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// nodeHasSizedBox reports a descendant that takes up height without any text
// or image: a non-inline box in flow with a height, a min-height, or vertical
// padding or border. A row whose cells hold nothing else must not collapse.
func (e *engine) nodeHasSizedBox(node *html.Node) bool {
	for _, child := range e.boxChildren(node) {
		if child.Type != html.ElementNode {
			continue
		}

		sty := e.stylePtr(child)
		if sty.Display == cssDisplayNone || isOutOfFlowNode(child, sty) {
			continue
		}

		if sty.Display != cssDisplayInline && (sty.Height > 0 || sty.geometry().MinHeight > 0 ||
			sty.PaddingTop+sty.PaddingBottom > 0 ||
			sty.borders().BorderTop.Width+sty.borders().BorderBottom.Width > 0) {
			return true
		}

		if e.nodeHasSizedBox(child) {
			return true
		}
	}

	return false
}
