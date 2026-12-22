package layout

import (
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// multicolKids returns the in-flow items of a multicol container. As in normal
// block layout, each run of text and inline-level content (generated content
// included) shares one anonymous block, so it flows on the same lines. Block,
// floated, out-of-flow and column-span:all children end the run and stay items
// of their own. A float followed by inline content is bundled with it into a
// flow-root item so the content wraps beside the float in column 0 and
// continues into later columns.
func multicolKids(n *html.Node, e *engine) []*html.Node {
	parentStyle := e.styleVal(n)
	children := e.kids(n)
	kids := make([]*html.Node, 0, len(children))

	var run []*html.Node

	inBundle := false
	flush := func() {
		switch {
		case !inBundle && e.multicolAtomicRun(run):
			for _, node := range run {
				if node.Type == html.ElementNode {
					kids = append(kids, node)
				}
			}
		case slices.ContainsFunc(run, func(node *html.Node) bool {
			return node.Type == html.ElementNode || !isAllWhitespace(node.Text)
		}):
			name, display := "span", ""
			if inBundle {
				name, display = "div", displayFlowRoot
			}

			kids = append(kids, e.anonymousMulticolItem(n, parentStyle, name, display, run))
		}

		run, inBundle = nil, false
	}

	for idx, child := range children {
		if child.Type != html.ElementNode {
			if child.Type == html.TextNode {
				run = append(run, child)
			}

			continue
		}

		style := e.stylePtr(child)

		switch {
		case style.Display == displayNone:
		case e.multicolBundleFloat(child) && (inBundle || e.multicolFloatHasFollowingInline(children[idx+1:])):
			if !inBundle {
				flush()
				inBundle = true
			}

			run = append(run, child)
		case e.multicolInlineLevel(child):
			run = append(run, child)
		default:
			flush()
			kids = append(kids, child)
		}
	}

	flush()

	return kids
}

func (e *engine) anonymousMulticolItem(
	parent *html.Node, parentStyle ResolvedStyle, name, display string, run []*html.Node,
) *html.Node {
	anonymous := &html.Node{
		Type: html.ElementNode, Name: name, Parent: parent, Children: run,
		Attrs: map[string]string{"data-gowk-anon": "multicol"},
	}
	style := anonymousMulticolItemStyle(parentStyle)

	if display != "" {
		style.Display = display
	}

	e.setSyntheticStyle(anonymous, &style)

	return anonymous
}

// multicolAtomicRun reports a run of nothing but inline-block, inline-flex or
// inline-grid boxes, with optional br and whitespace between them. Images are
// not in the list: an image renders only inside an inline run.
//
// shortcut: these stay separate items, so each card moves between columns
// whole, at the cost of small ones not sharing a line as they do in Chrome.
// Group them too once every column path keeps atomic boxes intact.
func (e *engine) multicolAtomicRun(run []*html.Node) bool {
	atomic := false

	for _, node := range run {
		switch {
		case node.Type != html.ElementNode:
			if !isAllWhitespace(node.Text) {
				return false
			}
		case node.Name == cssTagBR:
		case node.Name != cssTagImg && node.Name != cssTagSVG &&
			e.stylePtr(node).Display != cssDisplayInline:
			atomic = true
		default:
			return false
		}
	}

	return atomic
}

// multicolBundleFloat reports a float that stays in its column.
func (e *engine) multicolBundleFloat(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}

	style := e.stylePtr(node)

	return style.Display != displayNone &&
		style.Float != "" && style.Float != cssDisplayNone &&
		style.declared().FloatDefer == "" &&
		style.columns().ColumnSpan != columnSpanAll
}

// multicolInlineLevel reports an element that joins an inline run. A br breaks
// the line inside the run. An inline box holding a block is kept as an item of
// its own.
func (e *engine) multicolInlineLevel(node *html.Node) bool {
	if node.Name == cssTagBR {
		return true
	}

	return e.isInlineChild(node) && e.stylePtr(node).columns().ColumnSpan != columnSpanAll &&
		!e.multicolHoldsBlock(node)
}

func (e *engine) multicolHoldsBlock(node *html.Node) bool {
	if e.stylePtr(node).Display != cssDisplayInline {
		return false
	}

	return slices.ContainsFunc(e.kids(node), func(child *html.Node) bool {
		if child.Type != html.ElementNode {
			return false
		}

		style := e.stylePtr(child)
		if style.Display == displayNone || isFlowFloat(child, style) || isOutOfFlowNode(child, style) {
			return false
		}

		return child.Name != cssTagBR && (!e.isInlineChild(child) || e.multicolHoldsBlock(child))
	})
}

// multicolFloatHasFollowingInline reports inline content after a float, looking
// past further floats and collapsible whitespace.
func (e *engine) multicolFloatHasFollowingInline(rest []*html.Node) bool {
	for _, next := range rest {
		switch {
		case next.Type != html.ElementNode:
			if next.Type == html.TextNode && !isAllWhitespace(next.Text) {
				return true
			}
		case e.stylePtr(next).Display == displayNone || e.multicolBundleFloat(next):
		default:
			return e.multicolInlineLevel(next)
		}
	}

	return false
}
