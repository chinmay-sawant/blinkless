package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// A float is adjoining when no content, padding or border fixes a position
// between it and the cleared box. Chrome then gives the box clearance even if
// its top margin alone would reach past the float: the margin stays inside
// the parent and the box sits at the bottom of the float.

// floatAdjoins reports an adjoining float before node.
func (e *engine) floatAdjoins(node *html.Node) bool {
	for level := node; level.Parent != nil && level.Name != htmlBodyName; level = e.boxParent(level) {
		parent := e.boxParent(level)
		if !e.topPassesThrough(parent, e.stylePtr(parent)) {
			return false
		}

		floated, resolved := e.floatsBeforeSibling(parent, level)
		if floated && !resolved {
			return true
		}

		if resolved {
			return false
		}
	}

	return false
}

// floatsBeforeSibling scans parent's children up to node. resolved reports
// content that fixes a position: floats at or above that level then do not
// adjoin.
func (e *engine) floatsBeforeSibling(parent, node *html.Node) (bool, bool) {
	floated, resolved := false, false

	for _, child := range e.kids(parent) {
		if child == node {
			break
		}

		block, keepScanning := e.inFlowBlockChild(child)

		switch {
		case !keepScanning || (block != nil && !e.isSelfCollapsing(block, e.stylePtr(block))):
			resolved = true
		case child.Type == html.ElementNode && isFlowFloat(child, e.stylePtr(child)):
			floated = true
		}
	}

	return floated, resolved
}
