package css

import (
	"errors"
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

const (
	// parentPseudo is the pseudo-class name that stands for '&' between the
	// selector parser and resolveParent. No source text can name it by
	// accident: '&' is not an identifier character.
	parentPseudo = "&"

	// maxNestedSelectorCost bounds the compounds one nested selector stands
	// for once every '&' is followed to its parent. "&&" doubles that number
	// at each level, so without a bound a few bytes ask for 2^n match steps.
	maxNestedSelectorCost = 4096

	// maxInlinedCompounds and maxInlinedSimples bound what resolveParent
	// copies out of a parent selector. A longer parent is shared through
	// :is(), so its size is not multiplied by the number of nested rules.
	maxInlinedCompounds = 8
	maxInlinedSimples   = 16

	// memoChain is the nesting depth from which a match keeps a listMemo.
	memoChain = 2
)

// nestParent is the style rule around the block being parsed.
type nestParent struct {
	// selectors is the whole list, for declarations that belong to the rule.
	selectors []Selector
	// target is what '&' matches: the list without its pseudo-elements,
	// which '&' cannot stand for.
	target []Selector
	cost   int
	hasHas bool
	// chain is the longest chain of target.
	chain uint8
	// shared counts the :is() that addTo has made of target.
	shared int
}

func newNestParent(selectors []Selector) *nestParent {
	parent := &nestParent{selectors: selectors, target: selectors, cost: 0, hasHas: false, chain: 0, shared: 0}

	hasPseudoElement := func(sel Selector) bool {
		return slices.ContainsFunc(sel.Parts, func(part SelectorPart) bool { return part.PseudoElement != "" })
	}
	if slices.ContainsFunc(selectors, hasPseudoElement) {
		parent.target = slices.DeleteFunc(slices.Clone(selectors), hasPseudoElement)
	}

	for _, sel := range parent.target {
		parent.cost += selectorCost(sel.Parts)
		parent.hasHas = parent.hasHas || selectorContainsHas(sel)
		parent.chain = max(parent.chain, sel.chain)
	}

	return parent
}

// appendStyleRule parses one style rule and the rules nested in it. It appends
// them to rules flat and in cascade order, each with the full selector it
// stands for.
func appendStyleRule(
	rules []Rule, str *Stylesheet, selText, block, media string, contQ *ContainerQuery, order *int, depth int,
) ([]Rule, error) {
	if str.nest == nil && strings.IndexByte(block, '{') < 0 {
		rule, ok, err := parseOneRule(str, selText, block, media, contQ, order)
		if err != nil || !ok {
			return rules, err
		}

		return append(rules, rule), nil
	}

	if depth >= maxParseDepth {
		return rules, nil
	}

	selectors, err := parseRuleSelectors(str, selText)
	if err != nil || len(selectors) == 0 {
		return rules, err
	}

	outer := str.nest
	str.nest = newNestParent(selectors)
	nested, err := parseNestedBody(str, media, contQ, block, order, depth)
	str.nest = outer

	return append(rules, nested...), err
}

// parseRuleSelectors parses the selector list of a style rule, resolving it
// against the enclosing rule if there is one.
func parseRuleSelectors(str *Stylesheet, selText string) ([]Selector, error) {
	room := maxParsedRules - str.parsedItems
	if room < 1 {
		return nil, errTooManyRules
	}

	if str.nest == nil {
		selectors, _, exceeded := parseSelectorListCapped(selText, room)
		if exceeded {
			return nil, errTooManyRules
		}

		str.parsedItems += len(selectors)

		return selectors, nil
	}

	if len(str.nest.target) == 0 {
		return nil, nil
	}

	texts, ok := splitTopLevelCapped(selText, ',', room)
	if !ok {
		return nil, errTooManyRules
	}

	selectors := make([]Selector, 0, len(texts))

	for _, text := range texts {
		if sel, ok := parseNestedSelector(text, str.nest); ok {
			selectors = append(selectors, sel)
			str.parsedItems += len(sel.Parts)
		}
	}

	return selectors, nil
}

// parseNestedBody parses the block of a style rule, or of an at-rule inside
// one. Each run of declarations becomes a rule with the selectors of the style
// rule, so declarations after a nested rule also win over it.
func parseNestedBody(
	str *Stylesheet, media string, contQ *ContainerQuery, block string, order *int, depth int,
) ([]Rule, error) {
	if depth >= maxParseDepth {
		return nil, nil
	}

	var rules []Rule

	for block != "" {
		size := declarationRun(block)

		rule, ok, err := parseDeclarationRun(str, block[:size], media, contQ, order)
		if err != nil {
			return nil, err
		}

		if ok {
			rules = append(rules, rule)
		}

		block = block[size:]
		if block == "" {
			break
		}

		rest, nested, err := parseNestedItem(str, block, media, contQ, order, depth)
		if errors.Is(err, errTooManyRules) {
			return nil, err
		}

		// After any other error the rest of this block is garbage and rest is
		// empty, but the sheet goes on.
		rules = append(rules, nested...)
		block = rest
	}

	return rules, nil
}

// parseNestedItem consumes the at-rule or style rule at the start of block.
func parseNestedItem(
	str *Stylesheet, block, media string, contQ *ContainerQuery, order *int, depth int,
) (string, []Rule, error) {
	open := nestedItemEnd(block)

	if block[0] != '@' {
		body, rest, err := takeBlock(block, open)
		if err != nil {
			return "", nil, err
		}

		rules, err := appendStyleRule(nil, str, strings.TrimSpace(block[:open]), body, media, contQ, order, depth+1)

		return rest, rules, err
	}

	isStatement := open == len(block) || block[open] == ';'

	switch {
	case isStatement && !hasFoldPrefix(block, "@layer"):
		return block[min(open+1, len(block)):], nil, nil
	case hasFoldPrefix(block, "@position-try"):
		rest, err := skipAtRule(block)

		return rest, nil, err
	default:
		return parseNestedAtRule(str, block, media, contQ, order, depth)
	}
}

// parseDeclarationRun builds the rule of consecutive declarations directly
// inside the enclosing style rule. It reports false when there are none.
func parseDeclarationRun(
	str *Stylesheet, run, media string, contQ *ContainerQuery, order *int,
) (Rule, bool, error) {
	if strings.TrimSpace(run) == "" {
		return Rule{}, false, nil
	}

	decls, ok := parseDeclarationsCapped(run, max(maxParsedRules-str.parsedItems, 1))
	if !ok {
		return Rule{}, false, errTooManyRules
	}

	if len(decls) == 0 {
		return Rule{}, false, nil
	}

	// The selectors are shared, but each rule makes the cascade index them.
	str.parsedItems += len(decls) + len(str.nest.selectors)
	if str.parsedItems > maxParsedRules {
		return Rule{}, false, errTooManyRules
	}

	rule := Rule{Selectors: str.nest.selectors, Decls: decls, Media: media, Order: *order}

	if contQ != nil {
		query := *contQ
		rule.Container = &query
	}

	*order++

	return rule, true, nil
}

// declarationRun returns the length of the declarations at the start of block,
// up to the first nested rule.
func declarationRun(block string) int {
	pos := 0

	for {
		for pos < len(block) && (isWhitespace(block[pos]) || block[pos] == '\f' || block[pos] == ';') {
			pos++
		}

		if pos == len(block) || block[pos] == '@' {
			return pos
		}

		end := pos + nestedItemEnd(block[pos:])
		if end < len(block) && block[end] == '{' {
			if !isCustomPropertyDeclaration(block[pos:end]) {
				return pos
			}

			// The value of a custom property may hold blocks.
			for end < len(block) && block[end] == '{' {
				_, rest, err := takeBlock(block, end)
				if err != nil {
					return len(block)
				}

				end = len(block) - len(rest)
				end += nestedItemEnd(rest)
			}
		}

		pos = end
	}
}

// isCustomPropertyDeclaration reports whether an item starts as "--name:".
func isCustomPropertyDeclaration(item string) bool {
	name, _, ok := strings.Cut(item, ":")

	return ok && strings.HasPrefix(name, "--") && !strings.ContainsAny(strings.TrimSpace(name), " \t\r\n\f")
}

// nestedItemEnd returns the index of the first '{' or ';' outside strings,
// escapes and brackets, or the length of src.
func nestedItemEnd(src string) int {
	depth := 0

	for idx := 0; idx < len(src); idx++ {
		switch src[idx] {
		case '\\':
			idx++
		case '"', '\'':
			end, closed := scanQuoted(src, idx, src[idx])
			if !closed {
				return len(src)
			}

			idx = end - 1
		case '(', '[':
			depth++
		case ')', ']':
			depth = decDepth(depth)
		case '{', ';':
			if depth == 0 {
				return idx
			}
		}
	}

	return len(src)
}

// parseNestedSelector parses one selector of a nested rule. A selector that
// starts with a combinator, or has no '&', is relative to the parent.
func parseNestedSelector(text string, parent *nestParent) (Selector, bool) {
	marked, found := markParent(text)
	if marked == "" {
		return Selector{}, false
	}

	if !found || strings.IndexByte(">+~", marked[0]) >= 0 {
		marked = ":" + parentPseudo + " " + marked
	}

	sel, ok := parseSelector(marked)
	if !ok {
		return Selector{}, false
	}

	sel, cost := parent.resolve(sel, false)

	return sel, cost <= maxNestedSelectorCost
}

// markParent writes each '&' outside strings and escapes as the pseudo-class
// the selector parser keeps, and reports whether there was one.
func markParent(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if strings.IndexByte(text, '&') < 0 {
		return text, false
	}

	var out strings.Builder

	start := 0

	for idx := 0; idx < len(text); idx++ {
		switch text[idx] {
		case '\\':
			idx++
		case '"', '\'':
			end, _ := scanQuoted(text, idx, text[idx])
			idx = max(end-1, idx)
		case '&':
			out.WriteString(text[start:idx])
			out.WriteByte(':')

			start = idx
		}
	}

	out.WriteString(text[start:])

	return out.String(), start > 0 || text[0] == '&'
}

// resolve replaces every parentPseudo in sel by the parent and returns the
// compounds the result stands for. A cost above maxNestedSelectorCost means
// that sel must be dropped.
func (parent *nestParent) resolve(sel Selector, insideHas bool) (Selector, int) {
	var lead []SelectorPart

	cost, shared := 0, parent.shared

	for index := len(sel.Parts) - 1; index >= 0; index-- {
		part := &sel.Parts[index]

		found, partCost := parent.resolveArguments(part, insideHas)
		if cost += partCost; cost > maxNestedSelectorCost {
			return sel, cost
		}

		written := false

		// ".a .b { & .c }" is ".a .b .c": a leading '&' needs no :is().
		if found > 0 && index == 0 && parent.inlinable() {
			last := len(parent.target[0].Parts) - 1

			if merged, ok := mergeCompounds(parent.target[0].Parts[last], *part); ok {
				merged.Combinator = parent.target[0].Parts[last].Combinator
				*part = merged
				lead = parent.target[0].Parts[:last]
				found--
				written = true
			}
		}

		parent.addTo(part, found, written)
	}

	resolved := Selector{Parts: sel.Parts}
	if len(lead) > 0 {
		resolved.Parts = slices.Concat(lead, sel.Parts)
	}

	resolved.cache()

	resolved.chain = parent.chain
	if parent.shared > shared {
		resolved.chain++
	}

	return resolved, cost
}

// resolveArguments takes parentPseudo out of part, returning how many there
// were, and resolves the arguments of its functional pseudo-classes.
func (parent *nestParent) resolveArguments(part *SelectorPart, insideHas bool) (int, int) {
	const dropped = maxNestedSelectorCost + 1

	found, cost := 0, 1
	kept := part.Pseudos[:0]

	for _, pseudo := range part.Pseudos {
		if pseudo.Name == parentPseudo {
			// The parser rejects :has() inside :has(), so '&' may not bring it.
			if insideHas && parent.hasHas {
				return 0, dropped
			}

			found++
			cost += parent.cost

			continue
		}

		if strings.HasPrefix(pseudo.Name, parentPseudo) {
			return 0, dropped // "&div": the type selector must come first
		}

		for _, list := range [][]Selector{pseudo.Is, pseudo.Not} {
			for index := range list {
				resolved, added := parent.resolve(list[index], insideHas)
				list[index] = resolved

				if cost += added; cost > maxNestedSelectorCost {
					return 0, dropped
				}
			}
		}

		for index := range pseudo.Has {
			// The parts stay relative to the subject of :has(), so nothing may
			// be put in front of them.
			for partIndex := range pseudo.Has[index].Parts {
				inner := &pseudo.Has[index].Parts[partIndex]

				count, added := parent.resolveArguments(inner, true)
				if cost += added; cost > maxNestedSelectorCost {
					return 0, dropped
				}

				parent.addTo(inner, count, false)
			}
		}

		kept = append(kept, pseudo)
	}

	part.Pseudos = kept

	return found, cost
}

// addTo adds count times '&' to one compound. Only one is written out, and
// none if written is set: the rest share the parent's list, so that "&&&&"
// cannot copy a long parent many times.
func (parent *nestParent) addTo(part *SelectorPart, count int, written bool) {
	for range count {
		if !written && parent.inlinable() && len(parent.target[0].Parts) == 1 {
			if merged, ok := mergeCompounds(parent.target[0].Parts[0], *part); ok {
				merged.Combinator = part.Combinator
				*part = merged
				written = true

				continue
			}
		}

		parent.shared++

		part.Pseudos = append(part.Pseudos, isWherePseudo(pseudoClassIs, parent.target))
	}
}

// inlinable reports whether '&' may be written out instead of using :is().
// The rule index finds ".a:hover" by its class and ":is(.a):hover" by nothing.
func (parent *nestParent) inlinable() bool {
	return len(parent.target) == 1 && len(parent.target[0].Parts) <= maxInlinedCompounds
}

// mergeCompounds returns the compound matching what both match. It reports
// false when one compound cannot hold both, or the parent's is long.
func mergeCompounds(parent, child SelectorPart) (SelectorPart, bool) {
	if len(parent.Classes)+len(parent.Attrs)+len(parent.Pseudos) > maxInlinedSimples {
		return child, false
	}

	switch {
	case child.Tag == "*":
		child.Tag = parent.Tag
	case parent.Tag != "*":
		return child, false
	}

	switch {
	case child.ID == "":
		child.ID = parent.ID
	case parent.ID != "":
		return child, false
	}

	child.Classes = slices.Concat(parent.Classes, child.Classes)
	child.Attrs = slices.Concat(parent.Attrs, child.Attrs)
	child.Pseudos = slices.Concat(parent.Pseudos, child.Pseudos)

	return child, true
}

// listMemo remembers which elements the :is() lists of a nested rule match, for
// one selector match. Each level of nesting tries the ancestors of an element
// again, so without it the time is the page depth to the power of the levels.
type listMemo map[listMemoKey]bool

// listMemoKey names a list by its first selector: '&' shares the parent's.
type listMemoKey struct {
	list *Selector
	node *html.Node
}

// match is matchAnySelector with the memo.
func (memo listMemo) match(state MatchState, list []Selector, node *html.Node) bool {
	if len(list) == 0 {
		return false
	}

	key := listMemoKey{list: &list[0], node: node}

	matched, known := memo[key]
	if !known {
		matched = matchAnySelector(state, list, node)
		memo[key] = matched
	}

	return matched
}

// selectorCost counts the compounds of parts, also those in the arguments of
// functional pseudo-classes. It stops soon after maxNestedSelectorCost.
func selectorCost(parts []SelectorPart) int {
	cost := len(parts)

	for index := range parts {
		for _, pseudo := range parts[index].Pseudos {
			for _, list := range [][]Selector{pseudo.Is, pseudo.Not} {
				for _, sel := range list {
					if cost += selectorCost(sel.Parts); cost > maxNestedSelectorCost {
						return cost
					}
				}
			}

			for _, relative := range pseudo.Has {
				if cost += selectorCost(relative.Parts); cost > maxNestedSelectorCost {
					return cost
				}
			}
		}
	}

	return cost
}
