package layout

import (
	"hash/maphash"
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// reuseNode is one DOM node of a laid out document, in document order.
type reuseNode struct {
	node *html.Node
	// style is the cascade result of an element, nil for other nodes.
	style *ResolvedStyle
	// hash covers the content of the subtree: names, text and attributes other
	// than class and style.
	hash uint64
	// end is one past the last node of the subtree and parent the parent index.
	end, parent int32
	// rec is one more than the index of the element's record, 0 for none.
	rec int32
	// cell is the same for the record of a table cell.
	cell int32
	// plain marks a subtree reuse can handle at all.
	plain bool
	// shadow marks a subtree with a box-shadow, whose layers sit on a grid of
	// the canvas (snapShadowCoord).
	shadow bool
}

// reuseClass orders how a subtree compares with its previous version.
type reuseClass uint8

const (
	reuseNone  reuseClass = iota // something that can change geometry differs
	reusePaint                   // only colors, backgrounds or shadows differ
	reuseSame
)

var reuseSeed = maphash.MakeSeed()

// collect lists the nodes of a document with their hashes and styles.
func (s *reuseState) collect(e *engine, root *html.Node) {
	s.nodes = slices.Grow(s.nodes, 2*len(e.styles)+1)
	plain := newReusePlain(e)
	s.add(e, root, -1, plain)
}

func (s *reuseState) add(e *engine, node *html.Node, parent int32, plain *reusePlain) int32 {
	idx := reuseIndex(len(s.nodes))
	entry := reuseNode{node: node, parent: parent, plain: true, hash: uint64(node.Type)}

	if node.Type == html.ElementNode {
		entry.style = e.styles[node]
		entry.plain = plain.element(node, entry.style)
		entry.shadow = entry.style != nil && entry.style.effects().BoxShadowSet
		entry.hash = blockFPMixUint(entry.hash, maphash.String(reuseSeed, node.Name))

		var attrs uint64

		// The sum does not depend on the order of the attributes.
		node.ForEachAttr(func(key, value string) {
			if !reuseCascadeAttr(key) {
				attrs += blockFPMixUint(maphash.String(reuseSeed, key), maphash.String(reuseSeed, value))
			}
		})

		entry.hash = blockFPMixUint(entry.hash, attrs)
	} else {
		entry.hash = blockFPMixUint(entry.hash, maphash.String(reuseSeed, node.Text))
	}

	s.nodes = append(s.nodes, entry)

	for _, child := range node.Children {
		if child == nil {
			continue
		}

		at := s.add(e, child, idx, plain)
		entry.hash = blockFPMixUint(entry.hash, s.nodes[at].hash)
		entry.plain = entry.plain && s.nodes[at].plain
		entry.shadow = entry.shadow || s.nodes[at].shadow
	}

	entry.hash = blockFPMixUint(entry.hash, uint64(len(node.Children)))
	entry.end = reuseIndex(len(s.nodes))
	s.nodes[idx] = entry

	return idx
}

// reuseCascadeAttr reports an attribute only the cascade reads on a plain
// element, so its effect is compared through the resolved style.
func reuseCascadeAttr(key string) bool {
	return key == classAttrName || key == "style"
}

// find returns the index of node, which is usually the next unbuilt node below
// the element being built, or -1 for a node the layout made up.
func (s *reuseState) find(node *html.Node) int32 {
	lo, hi := int32(0), reuseIndex(len(s.nodes))
	if s.at >= 0 {
		lo, hi = s.at+1, s.nodes[s.at].end
	}

	return s.seek(node, lo, hi, s.next)
}

// compare pairs the nodes with the previous document and classifies every
// paired subtree.
func (s *reuseState) compare() {
	s.match = resized(s.match, len(s.nodes))
	for idx := range s.match {
		s.match[idx] = -1
	}

	if len(s.nodes) == 0 || len(s.prev.nodes) == 0 {
		return
	}

	s.pair(0, 0)

	s.class = resized(s.class, len(s.nodes))
	for idx := range s.class {
		s.class[idx] = reuseSame
	}

	// Equal styles share one value, so a page has few distinct pairs.
	type stylePair struct{ old, now *ResolvedStyle }

	known := make(map[stylePair]reuseClass)

	var (
		last      stylePair
		lastClass reuseClass
	)

	// Children come after their parent, so one backward pass folds every
	// subtree into its root.
	for idx := len(s.nodes) - 1; idx >= 0; idx-- {
		node := &s.nodes[idx]

		switch from := s.match[idx]; {
		case from < 0:
			s.class[idx] = reuseNone
		case node.style != nil && s.class[idx] != reuseNone:
			old := &s.prev.nodes[from]
			pair := stylePair{old: old.style, now: node.style}

			if pair != last {
				class, ok := known[pair]
				if !ok {
					class = compareReuseStyle(old.style, node.style)
					known[pair] = class
				}

				last, lastClass = pair, class
			}

			s.class[idx] = min(s.class[idx], lastClass)
		}

		if node.parent >= 0 {
			s.class[node.parent] = min(s.class[node.parent], s.class[idx])
		}
	}
}

// pair matches two nodes that stand for the same place. Equal subtrees are
// matched as a whole; otherwise the children are matched in turn. A wrong guess
// costs reuse, never correctness: reuseSubtree compares what was matched.
func (s *reuseState) pair(oldIdx, newIdx int32) {
	old, now := &s.prev.nodes[oldIdx], &s.nodes[newIdx]

	if old.hash == now.hash && old.end-oldIdx == now.end-newIdx {
		for offset := range now.end - newIdx {
			s.match[newIdx+offset] = oldIdx + offset
		}

		return
	}

	if old.node.Type != now.node.Type || old.node.Name != now.node.Name {
		return
	}

	olds, news := reuseChildren(s.prev.nodes, oldIdx), reuseChildren(s.nodes, newIdx)

	// The unchanged start and end of the list.
	for len(olds) > 0 && len(news) > 0 && s.prev.nodes[olds[0]].hash == s.nodes[news[0]].hash {
		s.pair(olds[0], news[0])
		olds, news = olds[1:], news[1:]
	}

	for len(olds) > 0 && len(news) > 0 &&
		s.prev.nodes[olds[len(olds)-1]].hash == s.nodes[news[len(news)-1]].hash {
		s.pair(olds[len(olds)-1], news[len(news)-1])
		olds, news = olds[:len(olds)-1], news[:len(news)-1]
	}

	if len(olds) == 0 || len(news) == 0 {
		return
	}

	olds, news = s.pairByKey(olds, news, func(node *reuseNode) (uint64, bool) { return node.hash, true })
	olds, news = s.pairByKey(olds, news, func(node *reuseNode) (uint64, bool) {
		id := node.node.Attribute("id")

		return maphash.String(reuseSeed, id), id != ""
	})

	for idx := range min(len(olds), len(news)) {
		s.pair(olds[idx], news[idx])
	}
}

// pairByKey pairs the nodes with equal keys in order and returns the rest.
func (s *reuseState) pairByKey(olds, news []int32, key func(*reuseNode) (uint64, bool)) ([]int32, []int32) {
	byKey := make(map[uint64][]int32, len(olds))

	for _, idx := range olds {
		if value, ok := key(&s.prev.nodes[idx]); ok {
			byKey[value] = append(byKey[value], idx)
		}
	}

	taken := make(map[int32]bool, len(byKey))
	restNew := news[:0:0]

	for _, idx := range news {
		value, ok := key(&s.nodes[idx])
		if queue := byKey[value]; ok && len(queue) > 0 {
			byKey[value] = queue[1:]
			taken[queue[0]] = true
			s.pair(queue[0], idx)

			continue
		}

		restNew = append(restNew, idx)
	}

	restOld := olds[:0:0]

	for _, idx := range olds {
		if !taken[idx] {
			restOld = append(restOld, idx)
		}
	}

	return restOld, restNew
}

// reuseChildren lists the element and text children of a node that can matter.
// White space between elements shifts nothing when it is skipped: the lists are
// only used to guess pairs.
func reuseChildren(nodes []reuseNode, idx int32) []int32 {
	out := make([]int32, 0, len(nodes[idx].node.Children))

	for child := idx + 1; child < nodes[idx].end; child = nodes[child].end {
		if nodes[child].node.Type == html.ElementNode {
			out = append(out, child)
		}
	}

	return out
}

// sameReuseContent compares two subtrees the way the hash does.
func sameReuseContent(old, now *html.Node) bool {
	if old.Type != now.Type || old.Name != now.Name || old.Text != now.Text || old.Namespace != now.Namespace ||
		len(old.Children) != len(now.Children) || !sameReuseAttrs(old, now) {
		return false
	}

	for idx := range old.Children {
		if !sameReuseContent(old.Children[idx], now.Children[idx]) {
			return false
		}
	}

	return true
}

func sameReuseAttrs(old, now *html.Node) bool {
	counts, same := 0, true

	old.ForEachAttr(func(key, value string) {
		if reuseCascadeAttr(key) {
			return
		}

		counts++

		if other, ok := now.AttrValue(key); !ok || other != value {
			same = false
		}
	})

	now.ForEachAttr(func(key, _ string) {
		if !reuseCascadeAttr(key) {
			counts--
		}
	})

	return same && counts == 0
}

// compareReuseStyle compares two cascade results of one element.
func compareReuseStyle(old, now *ResolvedStyle) reuseClass {
	switch {
	case old == nil || now == nil:
		return reuseNone
	case old == now || styleInternEqual(old, now):
		return reuseSame
	case equalReuseGeometry(old, now):
		return reusePaint
	default:
		return reuseNone
	}
}

// equalReuseGeometry compares every field but the ones that only color what is
// painted. The comparison names what it drops, so a style field added later
// counts as geometry until someone decides otherwise. Whether the dropped
// fields changed the painted operations in color only is proven at the copy.
func equalReuseGeometry(old, now *ResolvedStyle) bool {
	if !sameReuseInternalProps(old.CustomProps, now.CustomProps) {
		return false
	}

	left, right := withoutReusePaint(old), withoutReusePaint(now)

	return styleInternEqual(&left, &right)
}

func withoutReusePaint(style *ResolvedStyle) ResolvedStyle {
	out := *style
	out.groups = nil
	out.Color, out.BGColor, out.CustomProps = [3]float64{}, [4]float64{}, nil
	out.backgroundGroup = &initialStyleBackground

	borders := *style.borders()
	for _, side := range []*border{&borders.BorderTop, &borders.BorderRight, &borders.BorderBottom, &borders.BorderLeft} {
		side.Color, side.Transparent, side.Explicit, side.Clear = [3]float64{}, false, false, 0
	}

	borders.OutlineColor, borders.OutlineColorSet = [3]float64{}, false
	out.bordersGroup = &borders

	// The background shorthand leaves its attachment in Declared, for export.
	if style.Declared != nil {
		declared := *style.Declared
		declared.BackgroundAttachment = ""
		out.Declared = &declared

		if declared == (declaredStyle{}) {
			out.Declared = nil
		}
	}

	// TextColorWins only says whether a fill-color loses to the color.
	if !paintsTextFill(style) && style.inlineText().TextColorWins {
		text := *style.inlineText()
		text.TextColorWins = false
		out.inlineTextGroup = &text
	}

	if style.effects().BoxShadowSet || style.effects().BoxShadowRaw != "" {
		effects := withoutReuseShadow(style.effects())
		out.effectsGroup = &effects
	}

	return out
}

func withoutReuseShadow(effects *styleEffects) styleEffects {
	out := *effects
	out.BoxShadowX, out.BoxShadowY, out.BoxShadowBlur, out.BoxShadowSpread = 0, 0, 0, 0
	out.BoxShadowColor, out.BoxShadowSet, out.BoxShadowInset, out.BoxShadowRaw = [3]float64{}, false, false, ""

	return out
}

// sameReuseInternalProps compares the entries the engine keeps in the custom
// property map for itself. Author properties reach a plain element only through
// var(), which the cascade has already resolved.
func sameReuseInternalProps(old, now map[string]string) bool {
	return hasReuseInternalProps(old, now) && hasReuseInternalProps(now, old)
}

func hasReuseInternalProps(have, want map[string]string) bool {
	for key, value := range want {
		if !strings.HasPrefix(key, "--") && have[key] != value {
			return false
		}
	}

	return true
}

// reusePlain decides whether an element is one reuse can handle.
type reusePlain struct {
	e              *engine
	before, after  bool
	lastStyle      *ResolvedStyle
	lastStylePlain bool
	// known holds the verdict per style, since equal styles share one value.
	known map[*ResolvedStyle]bool
}

func newReusePlain(e *engine) *reusePlain {
	index := e.styleRuleIndex()

	return &reusePlain{
		e: e, before: index.HasContentPseudo(pseudoBefore), after: index.HasContentPseudo(pseudoAfter),
		known: map[*ResolvedStyle]bool{},
	}
}

func (p *reusePlain) element(node *html.Node, style *ResolvedStyle) bool {
	if style == nil || node.Namespace != html.NamespaceHTML || !reusePlainElement(node.Name) {
		return false
	}

	if p.before && p.e.mayHavePseudoContent(node, pseudoBefore) || p.after && p.e.mayHavePseudoContent(node, pseudoAfter) {
		return false
	}

	if style != p.lastStyle {
		plain, ok := p.known[style]
		if !ok {
			plain = reusePlainStyle(style)
			p.known[style] = plain
		}

		p.lastStyle, p.lastStylePlain = style, plain
	}

	return p.lastStylePlain
}

// reusePlainElement lists the elements whose layout is their children and their
// style. Everything else, known or not, is laid out normally.
func reusePlainElement(name string) bool {
	switch name {
	case "div", "span", "p", "a", "b", "i", "u", "s", "em", "strong", "small", "code", "kbd", "samp", "var", "time",
		"label", "section", "article", "aside", "header", "footer", "main", "nav", "address", "h1", "h2", "h3", "h4",
		"h5", "h6", "pre", "blockquote", "ul", "ol", "dl", "dt", "dd", "form", "br", "mark", "sub", "sup", "abbr",
		"cite", "ins", "del", "table", "thead", "tbody", "tfoot", "tr", "td", "th":
		return true
	}

	return false
}

func reusePlainStyle(style *ResolvedStyle) bool {
	switch style.Display {
	case displayBlock, displayFlowRoot, displayFlex, displayGrid, cssDisplayInline, cssDisplayInlineBlock, displayInlineFlex,
		displayInlineGrid, displayTable, displayTableRow, displayRowGroup, displayHeaderGroup, displayFooterGroup,
		displayTableCell, cssDisplayNone:
	default:
		return false
	}

	if style.Position != positionStatic || style.Float != cssDisplayNone || style.Opacity != 1 || style.IsReplaced ||
		style.Triggers != nil || style.inlineText().TextCombineUpright != "" && style.inlineText().TextCombineUpright != cssDisplayNone {
		return false
	}

	content := *style.content()
	content.ListStyleType, content.ListStylePosition = initialStyleContent.ListStyleType, ""

	if !styleInternEqualContent(&content, &initialStyleContent) ||
		!styleInternEqualColumns(style.columns(), &initialStyleColumns) ||
		!styleInternEqualContainment(style.containment(), &initialStyleContainment) {
		return false
	}

	effects := withoutReuseShadow(style.effects())
	positioning := *style.positioning()
	positioning.Direction = initialStylePositioning.Direction

	return styleInternEqualEffects(&effects, &initialStyleEffects) &&
		styleInternEqualPositioning(&positioning, &initialStylePositioning) &&
		style.declared().BorderBoundary == "" && style.fragmentation().FlowInto == "" && style.fragmentation().FlowFrom == "" &&
		!strings.Contains(strings.ToLower(style.background().BackgroundImage), backgroundURLPrefix) &&
		style.borders().BorderImageSource == ""
}
