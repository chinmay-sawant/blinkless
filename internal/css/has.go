package css

import (
	"iter"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// matchingParen returns the index of the ')' that matches str[open]=='('.
// Quoted spans are skipped. ok is false if unbalanced or open is not '('.
// Shared by media features, container conditions, and :has()/:not() args.
func matchingParen(str string, open int) (int, bool) {
	if open >= len(str) || str[open] != '(' {
		return -1, false
	}

	depth := 0

	for idx := open; idx < len(str); {
		switch str[idx] {
		case '"', '\'':
			idx = skipQuoted(str, idx, str[idx])

			continue
		case '\\':
			idx += 2

			continue
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return idx, true
			}
		}

		idx++
	}

	return -1, false
}

// takeParenArg parses a (...) argument whose '(' sits at open. Returns the
// inner text, the index just past the matching ')', and ok.
func takeParenArg(str string, open int) (string, int, bool) {
	end, ok := matchingParen(str, open)
	if !ok {
		return "", open, false
	}

	return str[open+1 : end], end + 1, true
}

// takeParen parses a leading (...) from str (after trim). Returns inner text
// and the remainder after the matching ')'.
func takeParen(str string) (string, string, bool) {
	str = strings.TrimSpace(str)
	if !strings.HasPrefix(str, "(") {
		return "", str, false
	}

	inner, end, ok := takeParenArg(str, 0)
	if !ok {
		return "", str, false
	}

	return inner, str[end:], true
}

func parseSelectorListStrict(s string, insideHas bool) ([]Selector, bool) {
	parts := splitTopLevel(s, ',')

	out := make([]Selector, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, false
		}

		sel, ok := parseSelectorCtx(part, insideHas)
		if !ok {
			return nil, false
		}

		out = append(out, sel)
	}

	return out, len(out) > 0
}

func parseSelectorCtx(str string, insideHas bool) (Selector, bool) {
	var sel Selector

	str = strings.TrimSpace(str)
	if str == "" {
		return sel, false
	}
	// Each functional-pseudo recursion level consumes one paren pair, so the
	// scan bounds recursion before splitSelectorChain starts rescanning.
	if parenDepthExceedsMax(str) {
		return sel, false
	}

	// Most selectors have a handful of tokens, so a stack array avoids a heap
	// allocation for the token list.
	var scratch [8]string

	parts := splitSelectorChainInto(scratch[:0], str)

	// Size Parts once: SelectorPart is large, so growing it 1, 2, 4 copies a
	// lot of memory for the common two- and three-compound selector.
	compounds := 0

	for _, ch := range parts {
		if !isChainSeparator(ch) {
			compounds++
		}
	}

	sel.Parts = make([]SelectorPart, 0, compounds)

	for idx, ch := range parts {
		if isChainSeparator(ch) {
			continue
		}

		part, ok := parseCompoundCtx(ch, insideHas)
		if !ok {
			return sel, false
		}

		if len(sel.Parts) > 0 {
			part.Combinator = combinatorFor(parts[idx-1])
		}

		sel.Parts = append(sel.Parts, part)
	}

	if len(sel.Parts) == 0 {
		return sel, false
	}

	sel.cache()

	return sel, true
}

// cache stores what matching asks of a selector for every element.
func (sel *Selector) cache() {
	// Cache specificity at parse time so nested selectors (:has/:not/:is
	// arguments) do not recompute it on every match.
	a, b, c := computeSpecificity(*sel)
	sel.spec = [3]int{a, b, c}
	sel.specValid = true
	// Cache the :has() budget predicate too: Matches checks it per node,
	// and the result depends only on the selector. Nested arguments were
	// parsed (and cached) first, so this walk hits their caches.
	sel.hasValid = false
	sel.has = selectorContainsHas(*sel)
	sel.hasValid = true
}

// isChainSeparator reports whether a splitSelectorChain token is a combinator
// (>, +, ~) or the descendant-space separator instead of a compound selector.
func isChainSeparator(tok string) bool {
	switch tok {
	case ">", "+", "~", " ":
		return true
	default:
		return false
	}
}

// combinatorFor maps a chain separator to the combinator stored on the part
// that follows it.
func combinatorFor(sep string) string {
	switch sep {
	case ">", "+", "~":
		return sep
	default:
		return " "
	}
}

func parseRelativeSelectorList(s string) ([]RelativeSelector, bool) {
	parts := splitTopLevel(s, ',')

	out := make([]RelativeSelector, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, false
		}

		rs, ok := parseRelativeSelector(part)
		if !ok {
			return nil, false
		}

		out = append(out, rs)
	}

	return out, len(out) > 0
}

func parseRelativeSelector(str string) (RelativeSelector, bool) {
	str = strings.TrimSpace(str)
	if str == "" {
		return RelativeSelector{}, false
	}

	lead := " "

	switch {
	case strings.HasPrefix(str, ">"):
		lead = ">"
		str = strings.TrimSpace(str[1:])
	case strings.HasPrefix(str, "+"):
		lead = "+"
		str = strings.TrimSpace(str[1:])
	case strings.HasPrefix(str, "~"):
		lead = "~"
		str = strings.TrimSpace(str[1:])
	}

	if str == "" {
		return RelativeSelector{}, false
	}

	sel, ok := parseSelectorCtx(str, true)
	if !ok {
		return RelativeSelector{}, false
	}

	return RelativeSelector{Leading: lead, Parts: sel.Parts}, true
}

// matchRelative reports whether relative selector rel matches when anchored at subject.
func matchRelative(state MatchState, rel RelativeSelector, subject *html.Node) bool {
	if subject == nil || len(rel.Parts) == 0 {
		return false
	}

	return matchRelativeLeading(state, Selector{Parts: rel.Parts}, rel.Leading, subject)
}

func matchRelativeLeading(state MatchState, sel Selector, leading string, subject *html.Node) bool {
	switch leading {
	case "+":
		return matchNextRelative(state, sel, subject)
	case "~":
		return matchFollowingRelatives(state, sel, subject)
	case ">":
		return matchRelativeDescendant(state, sel, subject, true)
	default:
		return matchRelativeDescendant(state, sel, subject, false)
	}
}

func matchNextRelative(state MatchState, sel Selector, subject *html.Node) bool {
	sibling := nextElementSibling(subject)
	if sibling == nil || !chargeHasVisit(state) {
		return false
	}

	return matchRelativeFrom(state, sel, sibling)
}

func matchFollowingRelatives(state MatchState, sel Selector, subject *html.Node) bool {
	// Hoisted parent entry: the old nextElementSibling chain re-fetched the
	// memoized entry (RWMutex + map + atomic) per sibling. One fetch serves
	// the whole following-sibling run; order and charge count are unchanged.
	if subject == nil || subject.Parent == nil {
		return false
	}

	entry := siblingEntryFor(subject.Parent)
	if entry == nil {
		return false
	}

	info, ok := entry.infos[subject]
	if !ok {
		return false
	}

	for i := info.index; i < len(entry.elems); i++ {
		sibling := entry.elems[i]

		if !chargeHasVisit(state) {
			return false
		}

		if matchRelativeFrom(state, sel, sibling) {
			return true
		}
	}

	return false
}

// matchRelativeDescendant reports whether some descendant d of subject matches
// sel with its leftmost-match element anchored at subject (directly when
// direct is true, or anywhere beneath it otherwise).
func matchRelativeDescendant(state MatchState, sel Selector, subject *html.Node, direct bool) bool {
	// Single-walk fast path: sel under :has() never nests :has() (the parser
	// rejects it), so Matches(sel, d) == (leftmostMatch(sel, d) != nil) with
	// no budget side effect. The old Matches-then-leftmost ran the full
	// right-to-left walk twice per descendant; one walk suffices. The
	// selectorContainsHas guard preserves the two-walk budget accounting if
	// nesting is ever allowed.
	singleWalk := !selectorContainsHas(sel)

	// The chain walk backtracks until its leftmost element sits under the
	// subject, so a nearer leftmost match outside it cannot hide a valid one.
	underSubject := func(left *html.Node) bool {
		if direct {
			return left.Parent == subject
		}

		return isElementDescendant(left, subject)
	}

	for descendant := range elementDescendants(subject) {
		if !chargeHasVisit(state) {
			return false
		}

		if relativeLeftmost(state, sel, descendant, singleWalk, underSubject) != nil {
			return true
		}
	}

	return false
}

// relativeLeftmost returns a match of sel at node whose leftmost element
// satisfies want, or nil when none exists or the two-walk path rejects node
// before the leftmost walk.
func relativeLeftmost(
	state MatchState, sel Selector, node *html.Node, singleWalk bool, want func(*html.Node) bool,
) *html.Node {
	if !singleWalk && !state.Matches(sel, node) {
		return nil
	}

	return leftmostMatchWhere(state, sel, node, want)
}

// matchRelativeFrom checks whether sel matches with its leftmost compound equal
// to anchor (the element reached via + / ~ from the subject).
func matchRelativeFrom(state MatchState, sel Selector, anchor *html.Node) bool {
	if len(sel.Parts) == 1 {
		return state.Matches(sel, anchor)
	}

	if !matchPart(state, sel.Parts[0], anchor) {
		return false
	}

	// Same single-walk rule as matchRelativeDescendant: sel under :has()
	// never nests :has(), so one leftmost walk decides both the match and
	// the leftmost==anchor test without changing budget accounting.
	singleWalk := !selectorContainsHas(sel)

	isAnchor := func(left *html.Node) bool { return left == anchor }

	// The anchor itself is a candidate before any of its descendants.
	if relativeLeftmost(state, sel, anchor, singleWalk, isAnchor) != nil {
		return true
	}

	for descendant := range elementDescendants(anchor) {
		if !chargeHasVisit(state) {
			return false
		}

		if relativeLeftmost(state, sel, descendant, singleWalk, isAnchor) != nil {
			return true
		}
	}

	return false
}

// elementDescendants yields every element descendant of count in depth-first
// pre-order. It is a lazy walk: callers stop as soon as they have a match
// instead of materializing the whole subtree per subject.
func elementDescendants(count *html.Node) iter.Seq[*html.Node] {
	return func(yield func(*html.Node) bool) {
		var walk func(*html.Node) bool

		walk = func(node *html.Node) bool {
			for _, cur := range node.Children {
				if cur.Type != html.ElementNode {
					continue
				}

				// Short-circuit keeps the walk lazy: a false yield or a
				// stopped subtree both end the sequence.
				if !yield(cur) || !walk(cur) {
					return false
				}
			}

			return true
		}
		if count != nil {
			walk(count)
		}
	}
}

func isElementDescendant(n, ancestor *html.Node) bool {
	if n == nil || ancestor == nil || n == ancestor {
		return false
	}

	for p := n.Parent; p != nil; p = p.Parent {
		if p == ancestor {
			return true
		}
	}

	return false
}

func maxRelativeSpecificity(rels []RelativeSelector) (int, int, int) {
	maxA, maxB, maxC := 0, 0, 0

	for i, rs := range rels {
		sa, sb, sc := Specificity(Selector{Parts: rs.Parts})
		if i == 0 || betterSpec(sa, sb, sc, maxA, maxB, maxC) {
			maxA, maxB, maxC = sa, sb, sc
		}
	}

	return maxA, maxB, maxC
}

func maxSelectorSpecificity(sels []Selector) (int, int, int) {
	maxA, maxB, maxC := 0, 0, 0

	for i, sel := range sels {
		sa, sb, sc := Specificity(sel)
		if i == 0 || betterSpec(sa, sb, sc, maxA, maxB, maxC) {
			maxA, maxB, maxC = sa, sb, sc
		}
	}

	return maxA, maxB, maxC
}

// pseudoSpecificityDelta is the (a, b, c) contribution of one pseudo-class.
// :has/:not/:is use the most specific argument; :where is 0; others count as a class.
func pseudoSpecificityDelta(pseudo PseudoClass) (int, int, int) {
	switch pseudo.Name {
	case pseudoClassHas:
		return maxRelativeSpecificity(pseudo.Has)
	case condKindNot:
		return maxSelectorSpecificity(pseudo.Not)
	case pseudoClassIs:
		return maxSelectorSpecificity(pseudo.Is)
	case pseudoClassWhere:
		return 0, 0, 0
	default:
		return 0, 1, 0
	}
}

// betterSpec reports whether (a1,b1,c1) is more specific than (a2,b2,c2).
func betterSpec(a1, b1, c1, a2, b2, c2 int) bool {
	return a1 > a2 || (a1 == a2 && b1 > b2) || (a1 == a2 && b1 == b2 && c1 > c2)
}
