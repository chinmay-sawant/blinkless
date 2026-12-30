package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

// controlDisplay is the display a native control is laid out with. A control
// has no children to arrange, so in browsers a flex or grid value only decides
// whether its box is block-level or inline-level, and the face with the
// control's text stays. A button element is not one of these: it is a
// container and lays out its children.
func controlDisplay(node *html.Node, display string) string {
	switch display {
	case displayFlex, displayGrid, displayInlineFlex, displayInlineGrid:
	default:
		return display
	}

	switch node.Name {
	case htmlInput, htmlSelect, "textarea", htmlMeter, "progress":
	default:
		return display
	}

	if display == displayFlex || display == displayGrid {
		return displayBlock
	}

	return cssDisplayInlineBlock
}
