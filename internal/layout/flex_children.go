package layout

import (
	"sync"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// flexChildren returns the element flex items plus anonymous flex items for
// direct text runs. CSS turns non-whitespace text directly under a flex
// container into anonymous block-level flex items; dropping those nodes makes
// prose after an inline marker disappear from the display list.
const (
	defaultFlexKidsCapacity   = 32
	maxPooledFlexKidsCapacity = 2048
)

// flexKidPool provides reusable slices of html.Node pointers for flex child layout.
var flexKidPool = sync.Pool{
	New: func() any {
		s := make([]*html.Node, 0, defaultFlexKidsCapacity)

		return &s
	},
}

func getFlexKids(capacity int) *[]*html.Node {
	kidsPtr := flexKidPool.Get().(*[]*html.Node)
	*kidsPtr = (*kidsPtr)[:0]

	if cap(*kidsPtr) < capacity {
		*kidsPtr = make([]*html.Node, 0, capacity)
	}

	return kidsPtr
}

func putFlexKids(kidsPtr *[]*html.Node) {
	if kidsPtr == nil || cap(*kidsPtr) > maxPooledFlexKidsCapacity {
		return
	}

	clear(*kidsPtr)
	*kidsPtr = (*kidsPtr)[:0]
	flexKidPool.Put(kidsPtr)
}

func (e *engine) flexChildren(node *html.Node, parentStyle *ResolvedStyle) []*html.Node {
	kids, _ := e.flexChildrenPooled(node, parentStyle)

	return kids
}

func (e *engine) flexChildrenPooled(node *html.Node, parentStyle *ResolvedStyle) ([]*html.Node, *[]*html.Node) {
	children := e.kids(node)
	allElements := true

	for _, child := range children {
		if child.Type != html.ElementNode {
			allElements = false

			break
		}

		if cs := e.stylePtr(child); cs.Display == cssDisplayNone {
			allElements = false

			break
		}
	}

	if allElements {
		return children, nil
	}

	kidPoolBuf := getFlexKids(len(children))
	kids := *kidPoolBuf

	for idx := 0; idx < len(children); idx++ {
		child := children[idx]
		if child.Type == html.ElementNode {
			if cs := e.stylePtr(child); cs.Display != cssDisplayNone {
				kids = append(kids, child)
			}

			continue
		}

		if child.Type != html.TextNode || isAllWhitespace(child.Text) {
			continue
		}

		textNodes := []*html.Node{child}

		for idx+1 < len(children) && children[idx+1].Type == html.TextNode {
			idx++
			if !isAllWhitespace(children[idx].Text) {
				textNodes = append(textNodes, children[idx])
			}
		}

		anonymous := &html.Node{
			Type: html.ElementNode, Name: "span", Parent: node, Children: textNodes,
		}
		anonymousStyle := e.allocAnonymousFlexItemStyle(parentStyle)
		e.setSyntheticStyle(anonymous, anonymousStyle)

		kids = append(kids, anonymous)
	}

	*kidPoolBuf = kids

	return kids, kidPoolBuf
}

// applyAnonymousFlexItemStyle turns style, a copy of the parent's, into the
// style of an anonymous block box inside that parent. CSS gives such a box the
// inherited properties and the initial value of every other one, exactly what an
// element without declarations gets, so it resolves the same way. The parent's
// own box, paint and layout properties (its shadow, opacity, mask and so on)
// stay with the parent.
func applyAnonymousFlexItemStyle(style *ResolvedStyle) {
	parent := *style
	parent.groups = nil

	applyRawToUsed(nil, nil, &parent, style, map[string]string{})

	style.Display = displayBlock
	style.editContent().ListStyleType = cssDisplayNone
}

const anonFlexStyleInitCap = 8

type anonFlexStyleKey struct {
	parent *ResolvedStyle
	limit  int
}

func (e *engine) allocAnonymousFlexItemStyle(parent *ResolvedStyle) *ResolvedStyle {
	limit := e.continueLimitFor(parent)
	if parent != nil && !e.noEmit {
		key := anonFlexStyleKey{parent: parent, limit: limit}
		if cached, ok := e.anonFlexStyles[key]; ok {
			return cached
		}

		if len(e.anonFlexStyles) < flexOverrideMaxEntries {
			style := e.allocFlexOverrideStyle(parent)
			applyAnonymousFlexItemStyle(style)
			style.editInlineText().Continue = ""
			style.editInlineText().ContinueLines = limit

			if e.anonFlexStyles == nil {
				e.anonFlexStyles = make(map[anonFlexStyleKey]*ResolvedStyle, anonFlexStyleInitCap)
			}

			e.anonFlexStyles[key] = style

			return style
		}
	}

	style := e.allocStyle(parent)
	applyAnonymousFlexItemStyle(style)
	style.editInlineText().Continue = ""
	style.editInlineText().ContinueLines = limit

	return style
}

func anonymousFlexItemStyle(parent *ResolvedStyle) ResolvedStyle {
	var style ResolvedStyle

	if parent != nil {
		style = *parent
	}

	applyAnonymousFlexItemStyle(&style)

	return style
}
