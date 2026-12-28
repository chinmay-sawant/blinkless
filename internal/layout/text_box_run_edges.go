package layout

import (
	"slices"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// runEdges reports whether a block has other content before or after one of its
// inline runs. <br> is a block in the UA sheet, so it splits a block's lines
// into several runs, and text-box-trim must only touch the block's own first
// and last lines. The zero value is a run that is the whole block. trimStart
// and trimEnd carry an ancestor's trim that reaches this block's edge.
type runEdges struct {
	hasBefore, hasAfter bool
	trimStart, trimEnd  bool
}

func (e *engine) inlineRunEdges(parent *box, run []*html.Node) runEdges {
	if parent == nil || parent.node == nil || len(run) == 0 {
		return runEdges{}
	}

	children := e.boxChildren(parent.node)
	first := slices.Index(children, run[0])
	last := slices.Index(children, run[len(run)-1])

	if first < 0 || last < 0 {
		return runEdges{}
	}

	return runEdges{
		hasBefore: slices.ContainsFunc(children[:first], e.makesBlockContent),
		hasAfter:  slices.ContainsFunc(children[last+1:], e.makesBlockContent),
		trimStart: e.ancestorTrims(parent.node, true),
		trimEnd:   e.ancestorTrims(parent.node, false),
	}
}

// lineTrimFlags reports whether a line of the current run drops its over or
// under half-leading.
func (e *engine) lineTrimFlags(block *ResolvedStyle, firstLine, lastLine bool) (bool, bool) {
	edges := e.inlineAbs.edges
	firstLine = firstLine && !edges.hasBefore
	lastLine = lastLine && !edges.hasAfter
	trimStart, trimEnd := textBoxTrimFlags(block, firstLine, lastLine)

	return trimStart || edges.trimStart && firstLine, trimEnd || edges.trimEnd && lastLine
}

// ancestorTrims reports whether an ancestor's text-box-trim reaches node's
// start or end edge: node is the first or last content at every level up to
// that ancestor, with no padding or border between, as in Chrome.
func (e *engine) ancestorTrims(node *html.Node, start bool) bool {
	for parent := e.boxParent(node); parent != nil && e.passesTextBoxTrim(node, start); parent = e.boxParent(node) {
		siblings := e.boxChildren(parent)
		at := slices.Index(siblings, node)

		if at < 0 || e.hasContentBeside(siblings, at, start) {
			return false
		}

		trimStart, trimEnd := textBoxTrimFlags(e.stylePtr(parent), start, !start)
		if trimStart || trimEnd {
			return true
		}

		node = parent
	}

	return false
}

func (e *engine) hasContentBeside(siblings []*html.Node, at int, start bool) bool {
	if start {
		return slices.ContainsFunc(siblings[:at], e.makesBlockContent)
	}

	return slices.ContainsFunc(siblings[at+1:], e.makesBlockContent)
}

// passesTextBoxTrim reports whether node is an in-flow block that lets a
// parent's trim reach its lines. Flex, grid, table, fieldset, floated and
// positioned boxes do not, nor does padding or a border on that side.
func (e *engine) passesTextBoxTrim(node *html.Node, start bool) bool {
	style := e.stylePtr(node)
	if style == nil || node.Name == "fieldset" || isOutOfFlowNode(node, style) || isFlowFloat(node, style) {
		return false
	}

	switch style.Display {
	case "block", displayListItem, displayFlowRoot:
	default:
		return false
	}

	padding, border := style.PaddingTop, style.borders().BorderTop.Width
	if !start {
		padding, border = style.PaddingBottom, style.borders().BorderBottom.Width
	}

	return padding == 0 && border == 0
}

// makesBlockContent reports whether node puts in-flow content in its block. A
// bare <br> only ends a line, so it does not count.
func (e *engine) makesBlockContent(node *html.Node) bool {
	style := e.stylePtr(node)
	if node.Name == cssTagBR || isSkippableFlowNode(node, style) {
		return false
	}

	return !isOutOfFlowNode(node, style) && !isFlowFloat(node, style)
}
