package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// usedMarginLeft is the used left margin of a block or table of the given
// border-box width. The containing block's direction decides which margin
// gives way when the box and its margins do not add up to availW: right in
// left-to-right, left in right-to-left (CSS 2.1 section 10.3.3).
func (e *engine) usedMarginLeft(
	node *html.Node, style *ResolvedStyle, definiteW bool, width, availW, margL, margR float64,
) float64 {
	if !e.inRTLBlockFlow(node, style, availW) {
		return resolveAutoMargins(style, definiteW, width, availW, margL, margR)
	}

	free := availW - width
	autoLeft := definiteW && style.geometry().MarginLeftAuto
	autoRight := definiteW && style.geometry().MarginRightAuto

	switch {
	case autoLeft && autoRight && free >= 0:
		return free / two
	case autoRight && !autoLeft && free >= margL:
		return margL
	case autoRight:
		return free
	default:
		return free - margR
	}
}

// inRTLBlockFlow reports an in-flow block-level box whose containing block is a
// right-to-left block container. Floats, positioned boxes, inline-level boxes,
// flex and grid items and intrinsic measurement passes are placed elsewhere.
func (e *engine) inRTLBlockFlow(node *html.Node, style *ResolvedStyle, availW float64) bool {
	if node == nil || node.Type != html.ElementNode || availW >= indefiniteContentCap ||
		isOutOfFlowNode(node, style) || isFlowFloat(node, style) && style.Float != "" {
		return false
	}

	switch style.Display {
	case displayBlock, displayTable, displayListItem, displayFlowRoot, displayFlex, displayGrid:
	default:
		return false
	}

	// The root element's containing block takes the root's own direction, and
	// as in browsers body's direction propagates to the root for body itself.
	parent := e.boxParent(node)
	if isDocumentRoot(parent) || node.Name == htmlBodyName && isDocumentRoot(parent.Parent) {
		return style.positioning().Direction == cssDirectionRTL
	}

	parentStyle := e.stylePtr(parent)

	switch parentStyle.Display {
	case displayFlex, displayInlineFlex, displayGrid, displayInlineGrid:
		return false
	}

	return parentStyle.positioning().Direction == cssDirectionRTL
}

// isDocumentRoot reports the parser's synthetic root, or no node at all.
func isDocumentRoot(node *html.Node) bool {
	return node == nil || node.Name == "#document"
}
