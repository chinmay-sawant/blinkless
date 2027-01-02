package layout

import (
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// display: contents removes an element's own box and leaves its children and
// generated content where the box was (CSS Display 3, section 2.5). The DOM
// stays as it is, so selectors, counters and inheritance still see the element.
// Layout reads the tree through boxChildren and boxParent, which skip it.

const displayContents = "contents"

// boxTreeCache memoizes, for one run, the generated box of each pseudo-element
// and the box children of nodes that hold a display: contents element.
type boxTreeCache struct {
	pseudoBoxes  map[pseudoContentKey]*html.Node
	contentsKids map[*html.Node][]*html.Node

	// contentsKnown is set once hasContents has looked at the styles.
	contentsKnown, contentsUsed bool
}

// settleDisplayContents turns the used style of a display: contents element
// into what is left of it: the inherited properties, for its text and
// children. Its margins, colors behind the text, position and the rest belonged
// to the box. A replaced element or control has no contents to show, so it is
// not displayed, and the root and body stay blocks.
func settleDisplayContents(node *html.Node, sty *ResolvedStyle) {
	if sty.Display != displayContents {
		return
	}

	parent := *sty
	parent.groups = nil

	applyRawToUsed(nil, nil, &parent, sty, map[string]string{})

	// Counters belong to the element, not to its box.
	if from := parent.content(); from.CounterReset != "" || from.CounterIncrement != "" || from.CounterSet != "" {
		to := sty.editContent()
		to.CounterReset, to.CounterIncrement, to.CounterSet = from.CounterReset, from.CounterIncrement, from.CounterSet
	}

	switch node.Name {
	case htmlRootName, htmlBodyName:
		sty.Display = displayBlock
	case cssTagBR, wordSpaceTagWBR, cssTagImg, cssTagSVG, cssTagIframe, htmlInput, htmlSelect, htmlTextarea,
		htmlMeter, "progress", "video", "audio", "canvas", "object", "embed":
		sty.Display = cssDisplayNone
	default:
		sty.Display = displayContents
	}
}

// usesContents reports whether any element is display: contents. The walks
// below run for every node, so a document without one must not look up a style
// for each child.
func (e *engine) usesContents() bool {
	if !e.contentsKnown {
		e.contentsKnown = true

		for _, style := range e.styles {
			if style.Display == displayContents {
				e.contentsUsed = true

				break
			}
		}
	}

	return e.contentsUsed
}

// boxless reports an element that has no box of its own but whose children do.
func (e *engine) boxless(node *html.Node) bool {
	return node.Type == html.ElementNode && e.usesContents() && e.stylePtr(node).Display == displayContents
}

// boxChildren returns the DOM children of node, with every display: contents
// element replaced by its generated content and children.
func (e *engine) boxChildren(node *html.Node) []*html.Node {
	if !e.usesContents() || !slices.ContainsFunc(node.Children, e.boxless) {
		return node.Children
	}

	if cached, ok := e.contentsKids[node]; ok {
		return cached
	}

	kids := e.appendBoxChildren(make([]*html.Node, 0, len(node.Children)), node, node)

	if e.contentsKids == nil {
		e.contentsKids = make(map[*html.Node][]*html.Node)
	}

	e.contentsKids[node] = kids

	return kids
}

// appendBoxChildren adds the box children that node gives to container.
func (e *engine) appendBoxChildren(out []*html.Node, node, container *html.Node) []*html.Node {
	var text *ResolvedStyle

	for _, child := range node.Children {
		if !e.boxless(child) {
			if child.Type == html.TextNode && node != container {
				if text == nil {
					text = e.boxlessTextStyle(node, container)
				}

				e.setSyntheticStyle(child, text)
			}

			out = append(out, child)

			continue
		}

		pseudo := e.hasPseudoContent() && e.canHostPseudo(child)
		if pseudo {
			if before := e.pseudoBox(child, pseudoBefore); before != nil {
				out = append(out, before)
			}
		}

		out = e.appendBoxChildren(out, child, container)

		if pseudo {
			if after := e.pseudoBox(child, pseudoAfter); after != nil {
				out = append(out, after)
			}
		}
	}

	return out
}

// boxlessTextStyle is the style of text directly inside node, an element
// without a box. Text reads its line, background and alignment from the box
// around it, which is container's, and only inherited properties from node.
func (e *engine) boxlessTextStyle(node, container *html.Node) *ResolvedStyle {
	box, from := e.stylePtr(container), e.stylePtr(node)

	// contentsKids keeps the text, so its style has to outlive the measuring
	// scope this may run in.
	style := e.allocFlexOverrideStyle(box)
	style.groups = nil // edits below must not reach the box's own groups
	inheritProps(style, from, nil)
	style.CustomProps = from.CustomProps
	style.famHash = from.famHash

	if styleInternEqual(style, box) {
		return box
	}

	return style
}

// boxParent returns the nearest ancestor of node that has a box.
func (e *engine) boxParent(node *html.Node) *html.Node {
	parent := node.Parent
	for parent != nil && e.boxless(parent) {
		parent = parent.Parent
	}

	return parent
}

// linkBoxlessItems gives the inline items of node the address of a link around
// it that has no box. A link with a box marks its own items.
func (e *engine) linkBoxlessItems(node *html.Node, items []inlineItem) {
	for parent := node.Parent; parent != nil && e.boxless(parent); parent = parent.Parent {
		if parent.Name != cssTagA {
			continue
		}

		if href := parent.Attribute("href"); isLinkHref(href) {
			for i := range items {
				if items[i].href == "" {
					items[i].href = href
				}
			}
		}
	}
}
