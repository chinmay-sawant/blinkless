// Package style holds the CSS style-resolution pieces that depend only on the
// css and html packages: today the selector rule index. The cascade proper still
// lives in internal/layout because it shares ResolvedStyle and the keyword
// tables with box layout (see plans/v0.1.6/go-review-hardening phase 04).
package style

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// RuleSel names one selector of one rule. The selector index places it in the
// bucket of its rightmost compound, so a node never sees the same selector
// twice and never walks a rule that cannot match. sheet keeps the candidate
// list sortable back into the source order the linear walk used, which keeps
// equal-specificity, equal-order ties (orders restart per sheet) unchanged.
type RuleSel struct {
	Sheet int
	Rule  *css.Rule
	Sel   int
	// above is the place of the selector's ancestor classes in the index, plus
	// one; 0 means it needs none.
	above int
}

// RuleIndex narrows the rules one style pass must test. host holds selectors
// that end on the element itself; pseudo holds selectors that end on
// ::before or ::after, keyed by that name. content records that a pseudo rule
// declares content, which lets the generated-content walk skip pseudo
// matching when no rule can generate content at all. contentPseudo records
// the same per pseudo-element name so a ::before lookup skips when only
// ::after rules declare content (and vice versa).
type RuleIndex struct {
	host          ruleBucket
	pseudo        map[string]*ruleBucket
	content       bool
	contentPseudo map[string]bool
	usedIDs       map[string]struct{}
	usedAttrs     map[string]struct{}
	idAttrs       []css.AttrSelector
	// sheetBase[i] is added to a rule's Order in sheet i, so orders count on
	// across sheets instead of restarting at zero in each one.
	sheetBase []int
	// layerRanks[i][r] is the document-wide rank of layer rank r in sheet i
	// (0 stays unlayered). A layer name has one rank in every sheet.
	layerRanks [][]int
	// above holds the classes selectors need on ancestors (see NeedsAbove).
	above []ClassSet
}

// ruleBucket groups selectors by the rightmost compound's strongest key: an
// id, else the first class, else the tag, else :root, else the keys of an :is()
// or :where() list, else the universal bucket. Grouping by one key is enough:
// every key a selector lists must be present for it to match, so the bucket of
// any one of them finds it. A list needs one of its selectors only, so it is
// filed under the key of each.
type ruleBucket struct {
	byID      map[string][]RuleSel
	byClass   map[string][]RuleSel
	byTag     map[string][]RuleSel
	root      []RuleSel
	universal []RuleSel
}

type keyCounts struct {
	byID      map[string]int
	byClass   map[string]int
	byTag     map[string]int
	root      int
	universal int
}

// ruleCounts holds the selector counts NewRuleIndex sizes its buckets from.
type ruleCounts struct {
	host          keyCounts
	pseudo        map[string]*keyCounts
	contentPseudo map[string]bool
	total         int
	content       bool
}

// NewRuleIndex walks every sheet once and buckets each selector.
func NewRuleIndex(sheets []*css.Stylesheet) *RuleIndex {
	counts := countRuleSelectors(sheets)
	if counts.total == 0 {
		return new(RuleIndex)
	}

	index := new(RuleIndex)
	index.sheetBase, index.layerRanks = crossSheetRanks(sheets)
	index.content = counts.content
	index.contentPseudo = counts.contentPseudo

	allSels := make([]RuleSel, counts.total)
	offset := 0

	initRuleBucket(&index.host, &counts.host, allSels, &offset)

	if len(counts.pseudo) > 0 {
		index.pseudo = make(map[string]*ruleBucket, len(counts.pseudo))

		for pseudo, pseudoCounts := range counts.pseudo {
			bucket := new(ruleBucket)
			initRuleBucket(bucket, pseudoCounts, allSels, &offset)
			index.pseudo[pseudo] = bucket
		}
	}

	populateRuleBuckets(index, sheets)

	return index
}

func (idx *RuleIndex) recordSelectorIDUsage(parts []css.SelectorPart) {
	for i := range parts {
		part := &parts[i]
		if part.ID != "" {
			if idx.usedIDs == nil {
				idx.usedIDs = make(map[string]struct{})
			}
			idx.usedIDs[part.ID] = struct{}{}
		}

		for j := range part.Attrs {
			attrName := strings.ToLower(part.Attrs[j].Name)
			if attrName == "id" {
				idx.recordIDAttr(part.Attrs[j])
			}
			if attrName != "" {
				if idx.usedAttrs == nil {
					idx.usedAttrs = make(map[string]struct{})
				}
				idx.usedAttrs[attrName] = struct{}{}
			}
		}

		for j := range part.Pseudos {
			pseudo := &part.Pseudos[j]
			for k := range pseudo.Has {
				idx.recordSelectorIDUsage(pseudo.Has[k].Parts)
			}
			for k := range pseudo.Not {
				idx.recordSelectorIDUsage(pseudo.Not[k].Parts)
			}
			for k := range pseudo.Is {
				idx.recordSelectorIDUsage(pseudo.Is[k].Parts)
			}
		}
	}
}

// UsesID reports whether any selector in the indexed sheets references #id
// anywhere in its compound or functional pseudo-class parts.
func (idx *RuleIndex) UsesID(id string) bool {
	if idx == nil || id == "" || len(idx.usedIDs) == 0 {
		return false
	}

	_, ok := idx.usedIDs[id]

	return ok
}

// recordIDAttr keeps one copy of each attribute selector on "id".
func (idx *RuleIndex) recordIDAttr(sel css.AttrSelector) {
	if !slices.Contains(idx.idAttrs, sel) {
		idx.idAttrs = append(idx.idAttrs, sel)
	}
}

// IDAttrUse reports how the attribute selectors on "id" in the indexed sheets
// (e.g. [id], [id^="row-"]) see id: whether one tests that an id is there at
// all, and whether one that tests the value matches this one.
func (idx *RuleIndex) IDAttrUse(id string) (presence, value bool) {
	if idx == nil {
		return false, false
	}

	for i := range idx.idAttrs {
		if idx.idAttrs[i].Op == "" {
			presence = true
		} else if idx.idAttrs[i].MatchesValue(id) {
			value = true
		}
	}

	return presence, value
}

// UsesAttr reports whether any selector in the indexed sheets tests the named
// attribute (lowercased) via an attribute selector.
func (idx *RuleIndex) UsesAttr(name string) bool {
	if idx == nil || name == "" || len(idx.usedAttrs) == 0 {
		return false
	}

	_, ok := idx.usedAttrs[name]

	return ok
}

// countRuleSelectors counts selectors per bucket and key, and records which
// pseudo rules declare content.
func countRuleSelectors(sheets []*css.Stylesheet) *ruleCounts {
	counts := new(ruleCounts)

	for _, sheet := range sheets {
		if sheet == nil {
			continue
		}

		for ruleNum := range sheet.Rules {
			rule := &sheet.Rules[ruleNum]

			for selectorIndex := range rule.Selectors {
				sel := rule.Selectors[selectorIndex]
				if len(sel.Parts) == 0 {
					continue
				}

				counts.total += len(ruleKeys(sel.Parts[len(sel.Parts)-1]))

				countSelector(counts, rule, sel.Parts[len(sel.Parts)-1])
			}
		}
	}

	return counts
}

// pseudoBucket returns the key counts for one pseudo-element, creating the
// bucket on first use.
func (counts *ruleCounts) pseudoBucket(name string) *keyCounts {
	if counts.pseudo == nil {
		counts.pseudo = map[string]*keyCounts{}
	}

	bucket := counts.pseudo[name]
	if bucket == nil {
		bucket = new(keyCounts)
		counts.pseudo[name] = bucket
	}

	return bucket
}

// markContentPseudo records generated content on one pseudo-element.
func (counts *ruleCounts) markContentPseudo(name string) {
	counts.content = true

	if counts.contentPseudo == nil {
		counts.contentPseudo = map[string]bool{}
	}

	counts.contentPseudo[name] = true
}

// countSelector adds one selector to its bucket key counts and records
// generated content on pseudo rules.
func countSelector(counts *ruleCounts, rule *css.Rule, last css.SelectorPart) {
	bucket := &counts.host

	if last.PseudoElement != "" {
		bucket = counts.pseudoBucket(last.PseudoElement)

		if declaresContent(rule) {
			counts.markContentPseudo(last.PseudoElement)
		}
	}

	bucket.count(last)
}

// count adds one rightmost compound to the bucket key counts.
func (c *keyCounts) count(last css.SelectorPart) {
	for _, key := range ruleKeys(last) {
		switch key.kind {
		case keyID:
			if c.byID == nil {
				c.byID = map[string]int{}
			}

			c.byID[key.name]++
		case keyClass:
			if c.byClass == nil {
				c.byClass = map[string]int{}
			}

			c.byClass[key.name]++
		case keyTag:
			if c.byTag == nil {
				c.byTag = map[string]int{}
			}

			c.byTag[key.name]++
		case keyRoot:
			c.root++
		case keyUniversal:
			c.universal++
		}
	}
}

// initRuleBucket reserves one contiguous slice per key in allSels and points
// the bucket at them.
func initRuleBucket(bucket *ruleBucket, counts *keyCounts, allSels []RuleSel, offset *int) {
	if counts == nil {
		return
	}

	bucket.byID = reserveRuleSels(counts.byID, allSels, offset)
	bucket.byClass = reserveRuleSels(counts.byClass, allSels, offset)
	bucket.byTag = reserveRuleSels(counts.byTag, allSels, offset)

	if counts.root > 0 {
		bucket.root = allSels[*offset : *offset : *offset+counts.root]
		*offset += counts.root
	}

	if counts.universal > 0 {
		bucket.universal = allSels[*offset : *offset : *offset+counts.universal]
		*offset += counts.universal
	}
}

// reserveRuleSels hands each key a sub-slice with exactly its count reserved
// in the shared backing array.
func reserveRuleSels(counts map[string]int, allSels []RuleSel, offset *int) map[string][]RuleSel {
	if len(counts) == 0 {
		return nil
	}

	sels := make(map[string][]RuleSel, len(counts))

	for key, count := range counts {
		sels[key] = allSels[*offset : *offset : *offset+count]
		*offset += count
	}

	return sels
}

// populateRuleBuckets fills the preallocated selector slices in source order.
func populateRuleBuckets(index *RuleIndex, sheets []*css.Stylesheet) {
	for sheetIndex, sheet := range sheets {
		if sheet == nil {
			continue
		}

		for ruleNum := range sheet.Rules {
			rule := &sheet.Rules[ruleNum]

			for selectorIndex := range rule.Selectors {
				sel := rule.Selectors[selectorIndex]
				if len(sel.Parts) == 0 {
					continue
				}

				last := sel.Parts[len(sel.Parts)-1]
				bucket := index.bucket(last.PseudoElement)
				entry := RuleSel{Sheet: sheetIndex, Rule: rule, Sel: selectorIndex, above: index.placeAbove(sel)}
				bucket.add(entry, last)
				index.recordSelectorIDUsage(sel.Parts)
			}
		}
	}
}

// placeAbove records the classes sel needs on ancestors and returns their place.
func (idx *RuleIndex) placeAbove(sel css.Selector) int {
	set := classesAbove(sel)
	if set == (ClassSet{}) {
		return 0
	}

	idx.above = append(idx.above, set)

	return len(idx.above)
}

// NeedsAbove returns the classes that must be on ancestors of an element for
// the selector to match it, or nil when it needs none.
func (idx *RuleIndex) NeedsAbove(entry RuleSel) *ClassSet {
	if idx == nil || entry.above == 0 || entry.above > len(idx.above) {
		return nil
	}

	return &idx.above[entry.above-1]
}

// bucket returns the selector bucket for one pseudo-element name, creating
// the map on first use.
func (idx *RuleIndex) bucket(pseudo string) *ruleBucket {
	if pseudo == "" {
		return &idx.host
	}

	if idx.pseudo == nil {
		idx.pseudo = map[string]*ruleBucket{}
	}

	bucket := idx.pseudo[pseudo]
	if bucket == nil {
		bucket = new(ruleBucket)
		idx.pseudo[pseudo] = bucket
	}

	return bucket
}

// add places one selector in the bucket its rightmost compound names.
func (b *ruleBucket) add(entry RuleSel, part css.SelectorPart) {
	for _, key := range ruleKeys(part) {
		switch key.kind {
		case keyID:
			if b.byID == nil {
				b.byID = map[string][]RuleSel{}
			}

			b.byID[key.name] = append(b.byID[key.name], entry)
		case keyClass:
			if b.byClass == nil {
				b.byClass = map[string][]RuleSel{}
			}

			b.byClass[key.name] = append(b.byClass[key.name], entry)
		case keyTag:
			if b.byTag == nil {
				b.byTag = map[string][]RuleSel{}
			}

			b.byTag[key.name] = append(b.byTag[key.name], entry)
		case keyRoot:
			b.root = append(b.root, entry)
		case keyUniversal:
			b.universal = append(b.universal, entry)
		}
	}
}

// declaresContent reports whether one rule can generate pseudo content.
func declaresContent(rule *css.Rule) bool {
	for _, d := range rule.Decls {
		if strings.EqualFold(d.Prop, "content") {
			return true
		}
	}

	return false
}

// Candidates appends the selectors that can match node with pseudo. The
// result may hold selectors whose other parts do not match; the caller still
// runs the full matcher. Order follows the id, class, tag, universal buckets,
// not source order; cascade priority comes from specificity and rule order
// fields, never from slice position. A selector filed under several keys of the
// node is there several times, until SortCandidates.
func (idx *RuleIndex) Candidates(dst []RuleSel, node *html.Node, pseudo string) []RuleSel {
	if idx == nil || node == nil {
		return dst
	}

	bucket := &idx.host
	if pseudo != "" {
		bucket = idx.pseudo[pseudo]
		if bucket == nil {
			return dst
		}
	}

	if id := node.Attribute("id"); id != "" {
		dst = append(dst, bucket.byID[id]...)
	}

	forEachClass(node.Attribute("class"), func(name string) {
		dst = append(dst, bucket.byClass[name]...)
	})

	if len(bucket.byTag) > 0 {
		dst = append(dst, bucket.byTag[strings.ToLower(node.Name)]...)
	}

	if len(bucket.root) > 0 && css.IsRootElement(node) {
		dst = append(dst, bucket.root...)
	}

	return append(dst, bucket.universal...)
}

// MayMatchPseudo reports whether any indexed ::before/::after selector for
// pseudo could match node. It mirrors the bucket lookups of Candidates
// without building, sorting, or matching the candidate list, so callers can
// skip the generated-content cascade when the walk would find no rule. A
// true result still needs the full matcher (gates and combinators may
// reject); a false result means matchedRules would return no hits.
func (idx *RuleIndex) MayMatchPseudo(node *html.Node, pseudo string) bool {
	if idx == nil || node == nil || pseudo == "" {
		return false
	}

	bucket := idx.pseudo[pseudo]
	if bucket == nil {
		return false
	}

	if id := node.Attribute("id"); id != "" && len(bucket.byID[id]) > 0 {
		return true
	}

	if pseudoBucketMatchesClass(bucket, node) {
		return true
	}

	if len(bucket.byTag) > 0 && len(bucket.byTag[strings.ToLower(node.Name)]) > 0 {
		return true
	}

	return len(bucket.universal) > 0 || len(bucket.root) > 0 && css.IsRootElement(node)
}

// pseudoBucketMatchesClass reports whether any class on node selects into
// the pseudo bucket. Split from MayMatchPseudo so the bucket probe stays a
// flat sequence of early returns.
func pseudoBucketMatchesClass(bucket *ruleBucket, node *html.Node) bool {
	matched := false

	forEachClass(node.Attribute("class"), func(name string) {
		if !matched && len(bucket.byClass[name]) > 0 {
			matched = true
		}
	})

	return matched
}

// SortCandidates restores the sheet, rule, and selector order the linear walk
// used. Rule orders restart in every sheet, so the sheet ordinal comes first;
// without it a cross-sheet equal-order tie could flip. It returns cands with
// each selector once.
func SortCandidates(cands []RuleSel) []RuleSel {
	slices.SortFunc(cands, func(left, right RuleSel) int {
		if left.Sheet != right.Sheet {
			return cmp.Compare(left.Sheet, right.Sheet)
		}

		if left.Rule.Order != right.Rule.Order {
			return cmp.Compare(left.Rule.Order, right.Rule.Order)
		}

		return cmp.Compare(left.Sel, right.Sel)
	})

	return slices.Compact(cands)
}

// forEachClass calls visit for every class token in an HTML class attribute.
// It splits on the same Unicode whitespace the selector matcher uses, so the
// index never skips a class the matcher would accept.
func forEachClass(value string, visit func(string)) {
	for value != "" {
		value = strings.TrimLeftFunc(value, unicode.IsSpace)

		if value == "" {
			return
		}

		end := strings.IndexFunc(value, unicode.IsSpace)
		if end < 0 {
			visit(value)

			return
		}

		visit(value[:end])

		value = value[end:]
	}
}

// HasContent reports whether any pseudo-element rule declares content.
func (idx *RuleIndex) HasContent() bool {
	return idx != nil && idx.content
}

// HasContentPseudo reports whether a rule for the named pseudo-element
// (::before or ::after) declares content.
func (idx *RuleIndex) HasContentPseudo(name string) bool {
	return idx != nil && idx.contentPseudo[name]
}

type layerTreeNode struct {
	children []*layerTreeNode
	childMap map[string]*layerTreeNode
	rank     int
}

func (n *layerTreeNode) getOrAdd(seg string) *layerTreeNode {
	if n.childMap == nil {
		n.childMap = make(map[string]*layerTreeNode)
	}

	if ch, ok := n.childMap[seg]; ok {
		return ch
	}

	ch := &layerTreeNode{}
	n.childMap[seg] = ch
	n.children = append(n.children, ch)

	return ch
}

// crossSheetRanks numbers rules and layers across the sheet list. Rule Order
// and layer rank restart in every sheet, but the cascade compares them across
// sheets: without this a later sheet could lose to an earlier one at equal
// specificity, and one layer name could hold two ranks. Orders continue where
// the previous sheet ended. Layers form a dot-separated tree in first-appearance
// order and are ranked post-order so sublayers always rank below their parent.
func crossSheetRanks(sheets []*css.Stylesheet) ([]int, [][]int) {
	base := make([]int, len(sheets))
	ranks := make([][]int, len(sheets))
	refs := make([][]*layerTreeNode, len(sheets))
	root := &layerTreeNode{}
	orderEnd := 0

	for i, sheet := range sheets {
		base[i] = orderEnd

		if sheet == nil {
			continue
		}

		highest := -1
		for r := range sheet.Rules {
			highest = max(highest, sheet.Rules[r].Order)
		}

		orderEnd += highest + 1

		names := sheet.LayerRankNames()
		ranks[i] = make([]int, len(names)+1)
		refs[i] = make([]*layerTreeNode, len(names)+1)

		for r, name := range names {
			if name == "" {
				anon := &layerTreeNode{}
				root.children = append(root.children, anon)
				refs[i][r+1] = anon

				continue
			}

			cur := root
			for _, seg := range strings.Split(name, ".") {
				cur = cur.getOrAdd(seg)
			}

			refs[i][r+1] = cur
		}
	}

	next := 0

	var assign func(n *layerTreeNode)
	assign = func(n *layerTreeNode) {
		for _, ch := range n.children {
			assign(ch)
		}

		if n != root {
			next++
			n.rank = next
		}
	}

	assign(root)

	for i, sheetRefs := range refs {
		for r := 1; r < len(sheetRefs); r++ {
			if sheetRefs[r] != nil {
				ranks[i][r] = sheetRefs[r].rank
			}
		}
	}

	return base, ranks
}

// Order returns the rule's source order counted across every sheet.
func (idx *RuleIndex) Order(cand RuleSel) int {
	if idx != nil && cand.Sheet >= 0 && cand.Sheet < len(idx.sheetBase) {
		return idx.sheetBase[cand.Sheet] + cand.Rule.Order
	}

	return cand.Rule.Order
}

// Layer returns the rule's layer rank counted across every sheet: 0 for an
// unlayered rule.
func (idx *RuleIndex) Layer(cand RuleSel) int {
	layer := cand.Rule.Layer

	if idx != nil && layer > 0 && cand.Sheet >= 0 && cand.Sheet < len(idx.layerRanks) &&
		layer < len(idx.layerRanks[cand.Sheet]) {
		return idx.layerRanks[cand.Sheet][layer]
	}

	return layer
}
