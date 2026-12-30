// Package css implements the CSS subset blinkless accepts: a
// declarations-and-rules parser, selector matching against the html tree,
// specificity ordering, and value helpers (lengths, colors, font families).
//
// Scope: `*`, type, `.class`, `#id`, attribute selectors (`[attr]`, `=`, `~=`,
// `*=`, `^=`, `$=`, `|=`, ASCII `i` flag),
// :first-child/:last-child/:nth-child/:first-of-type/:last-of-type/
// :nth-of-type/:nth-last-of-type/:has()/:not()/:is()/:where(),
// descendant/child/sibling combinators, `@media` type + size-feature matching
// (see MediaMatches),
// `@container` size queries (inline-size/width + and/or/not), `!important`,
// inline style attributes. Unsupported constructs degrade without panicking.
package css

import (
	"errors"
	"strings"
)

// Numeric constants used by the CSS parser and value helpers.
const (
	doubleColonOffset = 2 // bytes past ':' for "::pseudo"
	minQuotedLen      = 2 // opening + closing quote
	anPlusBSplitParts = 2 // SplitN(..., "n", 2)
	hexRGBLen         = 3
	hexRGBALen        = 4
	hexRRGGBBLen      = 6
	hexRRGGBBAALen    = 8
	maxRGBChannel     = 255
	percentScale      = 100
	rgbaChannelCount  = 4
	hexLetterBase     = 10 // 'a'/'A' -> 10 in hex
	roundHalfUp       = 0.5
	nonASCIIStart     = 0x80
	hslChannelCount   = 3
	hslCircleDeg      = 360
	hslSectorDeg      = 60
	hslEvenPeriod     = 2 // H' mod 2 in the second-largest HSL component
	hslChromaHalf     = 2 // m = L - C/2
	hslSectorYG       = 2 // yellow-green, H' in [1, 2)
	hslSectorGC       = 3 // green-cyan
	hslSectorCB       = 4 // cyan-blue
	hslSectorBM       = 5 // blue-magenta
)

// maxParsedRules stops a stylesheet from building more rules than any page
// needs. The count is checked as rules are built, so a 32 MiB sheet of empty
// rules is refused after a million, not after all of them are in memory.
const maxParsedRules = 1_000_000

var errTooManyRules = errors.New("css: stylesheet has too many rules")

// Pseudo-class and pseudo-element names shared across selector parsing.
const (
	pseudoClassHas          = "has"
	pseudoClassIs           = "is"
	pseudoClassWhere        = "where"
	pseudoClassLink         = "link"
	pseudoClassAnyLink      = "any-link"
	pseudoClassVisited      = "visited"
	pseudoClassChecked      = "checked"
	pseudoClassFocus        = "focus"
	pseudoClassFocusVisible = "focus-visible"
	pseudoClassHover        = "hover"
	pseudoClassActive       = "active"
	pseudoElemBefore        = "before"
	pseudoElemAfter         = "after"
	nthChildPseudo          = "nth-child"
	firstChildPseudo        = "first-child"
	lastChildPseudo         = "last-child"
	onlyChildPseudo         = "only-child"
	nthLastChildPseudo      = "nth-last-child"
	emptyPseudo             = "empty"
	nthOfTypePseudo         = "nth-of-type"
	nthLastOfTypePseudo     = "nth-last-of-type"
	firstOfTypePseudo       = "first-of-type"
	lastOfTypePseudo        = "last-of-type"
)

// Stylesheet is a parsed stylesheet. Rules keep their source order.
type Stylesheet struct {
	Rules     []Rule
	FontFaces []FontFace
	Keyframes []KeyframesRule
	Page      *PageStyle
	// Pages holds every @page rule in source order, including :first/:left/:right
	// and named pages. Page remains the last unnamed @page for older callers.
	Pages []PageRule
	// Imports are @import url/media pairs in source order. Parse fills this;
	// convert.prepare fetches each under the same ACL as <link rel=stylesheet>.
	Imports []ImportRule
	// Properties holds @property registrations in source order. Layout applies
	// initial values and the inherits flag when resolving custom properties.
	Properties []PropertyRule
	// PositionTries holds @position-try fallback blocks in source order.
	// Layout resolves dashed-ident fallbacks in position-try-fallbacks
	// against these rules; unknown idents are skipped.
	PositionTries []PositionTryRule
	// Layers lists named @layer names in declaration order (first use).
	Layers []string
	// layerRanks maps a layer name to its 1-based cascade rank; layerCount is
	// the highest rank assigned so far. Rules outside any layer keep Layer 0.
	layerRanks map[string]int `exhaustruct:"optional"`
	layerCount int            `exhaustruct:"optional"`
	// layerNames[rank-1] is the name of that rank, "" for an anonymous layer.
	// A rule index uses it to give layers one rank across sheets.
	layerNames []string `exhaustruct:"optional"`
	// layerPrefix and layerAnon track the enclosing @layer during parsing so
	// nested @layer blocks qualify their names under the outer layer.
	layerPrefix string `exhaustruct:"optional"`
	layerAnon   bool   `exhaustruct:"optional"`
	// parsedItems counts selectors and declarations parsed into this sheet so a
	// single huge rule cannot bypass maxParsedRules.
	parsedItems int `exhaustruct:"optional"`
	// nest is the style rule being parsed, nil outside of one.
	nest *nestParent `exhaustruct:"optional"`
}

// ImportRule is one @import. URL is the raw url("...") or unquoted path.
// Media is the optional prelude after the URL (empty means the sheet's media).
type ImportRule struct {
	URL   string
	Media string
	// HasLayer is set by a layer or layer(name) prelude. The imported rules
	// then join the layer Layer names; an empty Layer is an anonymous one.
	HasLayer bool
	Layer    string
}

// PageStyle stores the unnamed @page declarations parsed from a sheet.
// Margin and Size keep the raw declaration strings; nothing in the layout
// path consumes them today.
type PageStyle struct {
	Margin string
	Size   string
}

// PageRule is one @page block. Sel is "" (unnamed), ":first", ":left",
// ":right", or a page name ident. Boxes holds lite margin-box content
// strings (@top-center and friends); empty slots were not declared.
type PageRule struct {
	Sel    string
	Margin string
	Size   string
	Boxes  PageMarginBoxes
}

// FontFace is one @font-face rule (local src subset).
// Family and Src are consumed by convert.MergeFontFaces; weight/style are ignored.
type FontFace struct {
	Family string
	Src    string // raw src value (may contain url(...) or local(...))
}

// Rule is one rule set: selectors plus a declaration block.
type Rule struct {
	Selectors []Selector
	Decls     []Declaration
	Media     string // raw @media prelude ("all", "print", "screen and (…)", …)
	Order     int    // source order within the sheet; callers rebase across sheets
	// Container is non-nil for rules nested under @container. The rule applies
	// only when the query matches the nearest eligible ancestor container.
	Container *ContainerQuery
	// Supports is non-nil for rules nested under @supports. The rule applies
	// only when the condition matches (layout supplies the engine's property
	// support predicate).
	Supports *SupportsCondition
	// Layer is the rule's cascade layer rank: 0 for unlayered rules (highest
	// priority), 1..N for the Nth declared layer (later layers win).
	Layer int
}

// Selector is a chain of compound parts linked by combinators.
type Selector struct {
	Parts []SelectorPart
	// spec caches the specificity of parsed selectors (see Specificity).
	// The zero value means "not yet computed": Specificity falls back to a
	// walk so hand-built selectors keep working unchanged.
	spec [3]int `exhaustruct:"optional"`
	// has caches whether the selector needs a :has() visit budget (see
	// selectorContainsHas). hasValid false means "not yet computed": the
	// predicate falls back to a walk so hand-built selectors keep working.
	specValid bool `exhaustruct:"optional"`
	has       bool `exhaustruct:"optional"`
	hasValid  bool `exhaustruct:"optional"`
	// chain is how many nesting levels an :is() made from '&' leads through.
	// maxParseDepth keeps it small.
	chain uint8 `exhaustruct:"optional"`
}

// SelectorPart is one compound selector. Combinator describes how it links to
// the following part: "" for the first part, ">" child, "+" next-sibling,
// "~" subsequent-sibling, " " descendant.
type SelectorPart struct {
	Tag           string
	Classes       []string
	ID            string
	Attrs         []AttrSelector
	Pseudos       []PseudoClass
	PseudoElement string // "before" | "after" | "placeholder" | "" - never matches the host element
	Combinator    string
}

// AttrSelector is [name], [name=value] (exact), [name~=word] (space-separated
// word), [name*=substr] (substring), [name^=prefix], [name$=suffix], or
// [name|=ident] (exact or prefix-plus-hyphen). IgnoreCase is the Selectors 4
// ASCII i flag on valued selectors ([attr=value i]).
type AttrSelector struct {
	Name       string
	Op         string // "", "=", "~=", "*=", "^=", "$=", "|="
	Value      string
	IgnoreCase bool
	// valueLower caches the ASCII-lowercased Value for IgnoreCase selectors so
	// per-element matching does not re-lower the selector constant on every
	// call. Empty when IgnoreCase is false.
	valueLower string `exhaustruct:"optional"`
}

// RelativeSelector is a complex selector interpreted relative to a subject
// element (Selectors 4). Leading is " " (descendant), ">", "+", or "~".
type RelativeSelector struct {
	Leading string
	Parts   []SelectorPart
}

// PseudoClass is :first-child, :last-child, :nth-child(...), :nth-of-type(...),
// :has(...), :not(...), :is(...), or :where(...).
type PseudoClass struct {
	Name string // lower-case, without leading ':'
	Arg  string // nth-child / nth-of-type argument, lower-case, trimmed
	Has  []RelativeSelector
	Not  []Selector
	Is   []Selector // :is() / :where() argument list
	// nth caches the parsed :nth-child / :nth-of-type argument (see nthForm)
	// so matching is pure integer arithmetic; kind zero (unparseable) never matches.
	nth nthForm `exhaustruct:"optional"`
}

// Declaration is one property: value pair.
type Declaration struct {
	Prop      string
	Value     string
	Important bool
}

// Parse parses a stylesheet. Broken input never returns an error for recoverable
// garbage; only unbalanced blocks do. @media preambles are stored raw on
// Rule.Media and evaluated later via MediaMatches.
// maxStylesheetBytes is the parser input cap. The loader also bounds a
// document body, but Parse is public and must stop on its own.
const maxStylesheetBytes = 32 << 20

// ErrStylesheetTooLarge is returned when Parse or ParseBytes is given more
// than maxStylesheetBytes of source.
var ErrStylesheetTooLarge = errors.New("css: stylesheet exceeds byte limit")

func Parse(src string) (*Stylesheet, error) {
	return parse(src)
}

// ParseBytes parses a stylesheet from raw bytes, the entry point for
// resource bodies held as []byte (linked and imported stylesheets).
//
// The parser is string-based (strings.* helpers, comment stripping, and
// slicing), so src is copied into a string once per stylesheet. The copy is
// unavoidable without duplicating the parser for []byte; it replaces the
// previous per-call-site string(resource.Body) conversions and keeps the
// allocation to one per stylesheet. Callers should not retain src after the
// call if they want the copy to be GC'd promptly.
func ParseBytes(src []byte) (*Stylesheet, error) {
	return parse(string(src))
}

func parse(src string) (*Stylesheet, error) {
	if len(src) > maxStylesheetBytes {
		return nil, ErrStylesheetTooLarge
	}

	str := &Stylesheet{}
	src = stripComments(src)
	order := 0

	for src != "" {
		src = strings.TrimLeft(src, " \t\r\n")
		if src == "" {
			break
		}

		var err error

		if strings.HasPrefix(src, "@") {
			src, err = parseAtRule(src, str, &order)
		} else {
			src, err = parseTopLevelRule(src, str, &order)
		}

		if err != nil {
			return nil, err
		}

		if order > maxParsedRules {
			return nil, errTooManyRules
		}
	}

	return str, nil
}

// hasFoldPrefix reports whether text starts with prefix, comparing ASCII
// letters case-insensitively without allocating a lowered copy of text.
func hasFoldPrefix(text, prefix string) bool {
	if len(text) < len(prefix) {
		return false
	}

	return strings.EqualFold(text[:len(prefix)], prefix)
}

// parseAtRule consumes one at-rule at the start of src, appending any
// resulting rules or font faces to str, and returns the remaining source.
func parseAtRule(src string, str *Stylesheet, order *int) (string, error) {
	switch {
	case hasFoldPrefix(src, "@media"):
		return parseMediaRule(src, str, order)
	case hasFoldPrefix(src, "@container"):
		return parseContainerRule(src, str, order)
	case hasFoldPrefix(src, "@supports"):
		return parseSupportsRule(src, str, order)
	case hasFoldPrefix(src, "@layer"):
		return parseLayerRule(src, str, order)
	default:
		return parseNonConditionalAtRule(src, str)
	}
}

// parseNonConditionalAtRule handles the at-rules that do not open a nested
// rule list: @property, @page, @keyframes, @font-face, and @import.
func parseNonConditionalAtRule(src string, str *Stylesheet) (string, error) {
	switch {
	case hasFoldPrefix(src, "@position-try"):
		return parsePositionTryRule(src, str)
	case hasFoldPrefix(src, "@property"):
		return parsePropertyRule(src, str)
	case hasFoldPrefix(src, "@page"):
		return parsePageRule(src, str)
	case hasFoldPrefix(src, "@keyframes"), hasFoldPrefix(src, "@-webkit-keyframes"):
		return parseKeyframesRule(src, str)
	case hasFoldPrefix(src, "@font-face"):
		return parseFontFaceRule(src, str)
	case hasFoldPrefix(src, "@import"):
		return parseImportRule(src, str)
	default:
		return skipAtRule(src)
	}
}

func parsePageRule(src string, str *Stylesheet) (string, error) {
	open := strings.IndexByte(src, '{')
	if open < 0 {
		return skipAtRule(src)
	}

	block, rest, err := takeBlock(src, open)
	if err != nil {
		return "", err
	}

	prelude := src[len("@page"):open]

	sel := parsePageSelector(prelude)
	if strings.TrimSpace(prelude) != "" && sel == "" {
		return rest, nil
	}

	boxes, declarations := parsePageBlock(block, sel == "")
	margin, size := pageDescriptors(declarations)

	str.Pages = append(str.Pages, PageRule{
		Sel:    sel,
		Margin: margin,
		Size:   size,
		Boxes:  boxes,
	})

	if sel == "" {
		str.Page = applyPageDescriptors(str.Page, margin, size)
	}

	return rest, nil
}

func pageDescriptors(declarations string) (string, string) {
	var margin, size string

	for _, decl := range parseDeclarations(declarations) {
		switch strings.ToLower(decl.Prop) {
		case "margin":
			margin = decl.Value
		case "size":
			size = decl.Value
		}
	}

	return margin, size
}

func applyPageDescriptors(page *PageStyle, margin, size string) *PageStyle {
	if page == nil {
		page = &PageStyle{}
	}

	if margin != "" {
		page.Margin = margin
	}

	if size != "" {
		page.Size = size
	}

	return page
}

// parsePageSelector reads the @page prelude. Empty is unnamed; :first, :left,
// and :right are the page pseudos (any ASCII case); any other single ident is
// a named page. A compound, list, or unknown pseudo is invalid.
func parsePageSelector(prelude string) string {
	prelude = strings.TrimSpace(prelude)
	if prelude == "" {
		return ""
	}

	if prelude[0] == ':' {
		pseudo := strings.TrimSpace(prelude[1:])
		ident := strings.ToLower(pageIdent(pseudo))

		if ident == "" || ident != pseudo {
			return ""
		}

		switch ident {
		case "first", "left", "right":
			return ":" + ident
		}

		return ""
	}

	if !IsIdentToken(prelude) {
		return ""
	}

	return prelude
}

// IsIdentToken reports that s is a single CSS ident with no leftover tokens.
func IsIdentToken(s string) bool {
	s = strings.TrimSpace(s)

	return s != "" && pageIdent(s) == s
}

// pageIdent returns the leading CSS ident in src, or "" if src does not start with one.
func pageIdent(src string) string {
	if src == "" || !isIdentStart(src[0]) {
		return ""
	}

	end := 1
	for end < len(src) && isIdentChar(src[end]) {
		end++
	}

	return src[:end]
}

func parseMediaRule(src string, str *Stylesheet, order *int) (string, error) {
	open := strings.IndexByte(src, '{')
	if open < 0 {
		return "", errUnbalanced
	}

	media := strings.TrimSpace(src[len("@media"):open])
	if media == "" {
		media = "all"
	}

	block, rest, err := takeBlock(src, open)
	if err != nil {
		return "", err
	}

	rules, err := parseRuleList(str, media, nil, block, order, 0)
	if err != nil {
		return "", err
	}

	str.Rules = append(str.Rules, rules...)

	return rest, nil
}

func parseContainerRule(src string, str *Stylesheet, order *int) (string, error) {
	open := strings.IndexByte(src, '{')
	if open < 0 {
		return "", errUnbalanced
	}

	prelude := strings.TrimSpace(src[len("@container"):open])
	contQ, found := parseContainerPrelude(prelude)

	block, rest, err := takeBlock(src, open)
	if err != nil {
		return "", err
	}

	if !found {
		return rest, nil
	}

	rules, err := parseRuleList(str, "all", &contQ, block, order, 0)
	if err != nil {
		return "", err
	}

	str.Rules = append(str.Rules, rules...)

	return rest, nil
}

func parseFontFaceRule(src string, str *Stylesheet) (string, error) {
	open := strings.IndexByte(src, '{')
	if open < 0 {
		return skipAtRule(src)
	}

	block, rest, err := takeBlock(src, open)
	if err != nil {
		return "", err
	}

	if ff := parseFontFace(block); ff.Family != "" || ff.Src != "" {
		str.FontFaces = append(str.FontFaces, ff)
	}

	return rest, nil
}

// parseTopLevelRule consumes one rule set (or garbage prelude) at the start
// of src and returns the remaining source.
func parseTopLevelRule(src string, str *Stylesheet, order *int) (string, error) {
	selEnd, err := findBlock(src)
	if errors.Is(err, errNoBlock) {
		// garbage prelude without a block: discard up to ';'
		if end := strings.IndexByte(src, ';'); end >= 0 {
			return src[end+1:], nil
		}

		return "", nil
	}

	if err != nil {
		return "", err
	}

	selText := strings.TrimSpace(src[:selEnd])

	block, rest, err := takeBlock(src, selEnd)
	if err != nil {
		return "", err
	}

	if selText != "" {
		str.Rules, err = appendStyleRule(str.Rules, str, selText, block, "all", nil, order, 0)
		if err != nil {
			return "", err
		}
	}

	return rest, nil
}

// parseOneRule builds a Rule from selector text + declaration block, owning
// the order counter. Shared by Parse and parseRuleList.
func parseOneRule(
	str *Stylesheet, selText, block, media string, contQ *ContainerQuery, order *int,
) (Rule, bool, error) {
	rem := maxParsedRules - str.parsedItems
	if rem < 1 {
		return Rule{}, false, errTooManyRules
	}

	sel, ok, exceeded := parseSelectorListCapped(selText, rem)
	if exceeded {
		return Rule{}, false, errTooManyRules
	}

	if !ok || len(sel) == 0 {
		return Rule{}, false, nil
	}

	str.parsedItems += len(sel)
	if str.parsedItems > maxParsedRules {
		return Rule{}, false, errTooManyRules
	}

	declRem := maxParsedRules - str.parsedItems
	if declRem < 1 {
		if strings.TrimSpace(block) != "" {
			return Rule{}, false, errTooManyRules
		}
	}

	decls, declOK := parseDeclarationsCapped(block, max(declRem, 1))
	if !declOK {
		return Rule{}, false, errTooManyRules
	}

	str.parsedItems += len(decls)
	if str.parsedItems > maxParsedRules {
		return Rule{}, false, errTooManyRules
	}

	rVal := Rule{
		Selectors: sel,
		Decls:     decls,
		Media:     media,
		Order:     *order,
	}

	if contQ != nil {
		cp := *contQ
		rVal.Container = &cp
	}

	*order++

	return rVal, true, nil
}

// skipAtRule consumes one at-rule from src. A ';' before the first '{' is a
// statement at-rule (@charset, malformed @import); otherwise a braced block
// is consumed. Returns the remaining source.
func skipAtRule(src string) (string, error) {
	semi := strings.IndexByte(src, ';')
	open := strings.IndexByte(src, '{')

	if open >= 0 && (semi < 0 || open < semi) {
		_, rest, err := takeBlock(src, open)
		if err != nil {
			return "", err
		}

		return rest, nil
	}

	if semi >= 0 {
		return src[semi+1:], nil
	}

	return "", nil
}

func parseFontFace(block string) FontFace {
	var fontFace FontFace

	for _, data := range parseDeclarations(block) {
		switch strings.ToLower(data.Prop) {
		case "font-family":
			fams := ParseFontFamily(data.Value)
			if len(fams) > 0 {
				fontFace.Family = fams[0]
			} else {
				fontFace.Family = strings.Trim(data.Value, " \"'")
			}
		case "src":
			fontFace.Src = data.Value
		}
	}

	return fontFace
}

// FontFaceURLs extracts url(...) references from an @font-face src value.
func FontFaceURLs(src string) []string {
	var out []string

	for _, found := range URLRefs(src) {
		if found.End >= len(src) {
			break
		}

		if raw := strings.Trim(strings.TrimSpace(found.Ref), `"'`); raw != "" {
			out = append(out, raw)
		}
	}

	return out
}

// parseRuleList parses the rules inside a @media or @container block body.
// When contQ is non-nil, every produced rule inherits that container query.
// depth is the block nesting level (0 for the outermost @media/@container
// body); at maxParseDepth the block is skipped so hostile nesting cannot
// recurse without bound.
func parseRuleList(
	str *Stylesheet, media string, contQ *ContainerQuery, block string, orderPtr *int, depth int,
) ([]Rule, error) {
	if depth >= maxParseDepth {
		return nil, nil
	}

	if str.nest != nil {
		return parseNestedBody(str, media, contQ, block, orderPtr, depth)
	}

	var rules []Rule

	for block != "" {
		block = strings.TrimLeft(block, " \t\r\n")
		if block == "" {
			break
		}
		// Nested @container/@supports/@layer inside @media (or another block):
		// flatten into this rule list.
		if strings.HasPrefix(block, "@") {
			rest, nested, err := parseNestedAtRule(str, block, media, contQ, orderPtr, depth)
			if err != nil {
				return nil, err
			}

			rules = append(rules, nested...)
			block = rest

			continue
		}

		selEnd, err := findBlock(block)
		if errors.Is(err, errNoBlock) {
			block = skipGarbagePrelude(block)

			continue
		}

		if err != nil {
			return nil, err
		}

		selText := strings.TrimSpace(block[:selEnd])

		declBlock, rem, err := takeBlock(block, selEnd)
		if err != nil {
			return nil, err
		}

		block = rem

		rules, err = appendStyleRule(rules, str, selText, declBlock, media, contQ, orderPtr, depth)
		if err != nil {
			return nil, err
		}

		if *orderPtr > maxParsedRules {
			return nil, errTooManyRules
		}
	}

	return rules, nil
}

// skipGarbagePrelude discards a media-block fragment with no '{' before the
// next ';' and returns the remaining source. Such a fragment carries no rules.
func skipGarbagePrelude(block string) string {
	if end := strings.IndexByte(block, ';'); end >= 0 {
		return block[end+1:]
	}

	return ""
}

// parseNestedAtRule consumes an at-rule inside a @media/@container body.
// Nested @container rules are flattened into the media context (the nested
// query replaces, not combines, the outer query); @supports gates the rules
// it contains and @layer stamps its rank; other at-rules are skipped.
func parseNestedAtRule(
	str *Stylesheet, block, media string, contQ *ContainerQuery, orderPtr *int, depth int,
) (string, []Rule, error) {
	switch {
	case hasFoldPrefix(block, "@position-try"):
		rest, err := parsePositionTryRule(block, str)
		if err != nil {
			return "", nil, err
		}

		return rest, nil, nil
	case hasFoldPrefix(block, "@container"):
		return parseNestedContainerRule(str, block, media, orderPtr, depth)
	case hasFoldPrefix(block, "@supports"):
		return parseNestedSupportsRule(str, block, media, contQ, orderPtr, depth)
	case hasFoldPrefix(block, "@layer"):
		return parseLayerBlockRules(block, str, orderPtr, media, contQ, depth+1)
	case hasFoldPrefix(block, "@media"):
		return parseNestedMediaRule(str, block, media, contQ, orderPtr, depth)
	default:
		rest, err := skipAtRule(block)
		if err != nil {
			return "", nil, err
		}

		return rest, nil, nil
	}
}

// parseNestedMediaRule handles @media inside @layer, @supports, @container or
// another @media. The inner query is ANDed with the enclosing one, so the
// rules apply only when both hold. A query pair the media grammar cannot
// conjoin (a "not" query, or conflicting media types) drops the block, which
// matches the old skip behaviour for that pair only.
func parseNestedMediaRule(
	str *Stylesheet, block, media string, contQ *ContainerQuery, orderPtr *int, depth int,
) (string, []Rule, error) {
	open := strings.IndexByte(block, '{')
	if open < 0 {
		return "", nil, errUnbalanced
	}

	inner := strings.TrimSpace(block[len("@media"):open])

	innerBlock, rem, err := takeBlock(block, open)
	if err != nil {
		return "", nil, err
	}

	combined, ok := combineMediaQueries(media, inner)
	if !ok {
		return rem, nil, nil
	}

	nested, err := parseRuleList(str, combined, contQ, innerBlock, orderPtr, depth+1)
	if err != nil {
		return "", nil, err
	}

	return rem, nested, nil
}

const maxCombinedMediaQueries = 64

// combineMediaQueries returns the media query list matching exactly when both
// outer and inner match. Comma lists are OR lists, so the result is the cross
// product of their members joined with "and". ok is false when no member pair
// can be expressed.
func combineMediaQueries(outer, inner string) (string, bool) {
	outer, inner = strings.TrimSpace(outer), strings.TrimSpace(inner)

	switch {
	case outer == "" || strings.EqualFold(outer, "all"):
		if inner == "" {
			return "all", true
		}

		return inner, true
	case inner == "" || strings.EqualFold(inner, "all"):
		return outer, true
	}

	var out []string

	for _, left := range splitMediaList(outer) {
		for _, right := range splitMediaList(inner) {
			if joined, ok := joinMediaQuery(left, right); ok {
				out = append(out, joined)
				if len(out) >= maxCombinedMediaQueries {
					return strings.Join(out, ", "), true
				}
			}
		}
	}

	if len(out) == 0 {
		return "", false
	}

	return strings.Join(out, ", "), true
}

// joinMediaQuery conjoins two single media queries. A "not" query cannot be
// conjoined in this grammar; two different media types never both match, so
// that pair is omitted.
func joinMediaQuery(left, right string) (string, bool) {
	left, right = strings.TrimSpace(left), strings.TrimSpace(right)
	if hasFoldPrefix(left, "not ") || hasFoldPrefix(right, "not ") {
		return "", false
	}

	left = trimFoldPrefix(left, "only ")
	right = trimFoldPrefix(right, "only ")

	_, leftRest := extractMediaFeatures(left)
	_, rightRest := extractMediaFeatures(right)
	leftType := mediaTypeWord(strings.ToLower(strings.TrimSpace(leftRest)))
	rightType := mediaTypeWord(strings.ToLower(strings.TrimSpace(rightRest)))

	if leftType != "" && rightType != "" && leftType != "all" && rightType != "all" && leftType != rightType {
		return "", false
	}

	// The matcher reads the first non-"and" token as the media type, so a
	// specific typed query must lead the joined text (ahead of an untyped
	// feature or an "all" query).
	if (leftType == "" && rightType != "") || (leftType == "all" && rightType != "" && rightType != "all") {
		left, right = right, left
	}

	return left + " and " + right, true
}

// trimFoldPrefix removes prefix (any case) from s when present.
func trimFoldPrefix(s, prefix string) string {
	if hasFoldPrefix(s, prefix) {
		return strings.TrimSpace(s[len(prefix):])
	}

	return s
}

// parseNestedContainerRule handles @container inside @media/@container. The
// nested query replaces (does not combine) the outer query.
func parseNestedContainerRule(
	str *Stylesheet, block, media string, orderPtr *int, depth int,
) (string, []Rule, error) {
	open := strings.IndexByte(block, '{')
	if open < 0 {
		return "", nil, errUnbalanced
	}

	prelude := strings.TrimSpace(block[len("@container"):open])
	innerCQ, found := parseContainerPrelude(prelude)

	innerBlock, rem, err := takeBlock(block, open)
	if err != nil {
		return "", nil, err
	}

	if !found {
		return rem, nil, nil
	}

	use := &innerCQ

	nested, err := parseRuleList(str, media, use, innerBlock, orderPtr, depth+1)
	if err != nil {
		return "", nil, err
	}

	return rem, nested, nil
}

// parseNestedSupportsRule handles @supports inside @media/@container. The
// media and container gates of the enclosing block stay on the rules; the
// supports condition combines with any nested @supports gate.
func parseNestedSupportsRule(
	str *Stylesheet, block, media string, contQ *ContainerQuery, orderPtr *int, depth int,
) (string, []Rule, error) {
	open := strings.IndexByte(block, '{')
	if open < 0 {
		return "", nil, errUnbalanced
	}

	prelude := strings.TrimSpace(block[len("@supports"):open])
	cond, parsed := parseSupportsPrelude(prelude)

	innerBlock, rem, err := takeBlock(block, open)
	if err != nil {
		return "", nil, err
	}

	if !parsed {
		return rem, nil, nil
	}

	nested, err := parseRuleList(str, media, contQ, innerBlock, orderPtr, depth+1)
	if err != nil {
		return "", nil, err
	}

	gateRulesSupports(nested, cond)

	return rem, nested, nil
}

var (
	errUnbalanced = &parseError{"unbalanced braces in stylesheet"}
	errNoBlock    = &parseError{"missing '{' before ';'"}
)

type parseError struct{ msg string }

func (e *parseError) Error() string { return "css: " + e.msg }

// stripComments removes /* ... */ comments, preserving newlines so line
// numbers stay roughly stable. A "/*" inside a quoted string is not a comment.
func stripComments(src string) string {
	if !strings.Contains(src, "/*") {
		return src
	}

	var buf strings.Builder

	// noClose[q] is set once a quote kind has no closing partner, so stray
	// quotes cannot each rescan to the end of the source.
	noClose := map[byte]bool{}
	start := 0

	for idx := 0; idx < len(src); idx++ {
		if !commentScanBytes[src[idx]] {
			continue
		}

		switch c := src[idx]; {
		case c == '/' && idx+1 < len(src) && src[idx+1] == '*':
			jdx := strings.Index(src[idx+2:], "*/")
			if jdx < 0 {
				buf.WriteString(src[start:idx])

				return buf.String()
			}

			buf.WriteString(src[start:idx])

			end := idx + 2 + jdx + 2
			for k := idx; k < end; k++ {
				if src[k] == '\n' {
					buf.WriteByte('\n')
				}
			}

			start = end
			idx = end - 1
		case c == '\\':
			idx++ // an escaped quote or slash opens nothing
		case (c == '"' || c == '\'') && !noClose[c]:
			end, closed := scanQuoted(src, idx, c)
			if !closed {
				noClose[c] = true

				continue
			}

			idx = end - 1
		}
	}

	buf.WriteString(src[start:])

	return buf.String()
}

// findBlock returns the index of the '{' ending the selector list, tracking
// quotes and parens so braces inside them are ignored.
func findBlock(src string) (int, error) {
	depth := 0

	for idx := 0; idx < len(src); idx++ {
		if !preludeScanBytes[src[idx]] {
			continue
		}

		switch src[idx] {
		case '"', '\'':
			end, closed := scanQuoted(src, idx, src[idx])
			if !closed {
				return -1, &parseError{"unterminated string in stylesheet"}
			}

			idx = end - 1
		case '\\':
			idx++
		case '(', '[':
			depth++
		case ')', ']':
			depth = decDepth(depth)
		case '{', ';':
			if depth == 0 {
				if src[idx] == '{' {
					return idx, nil
				}

				return -1, errNoBlock // garbage prelude: discard up to ';'
			}
		}
	}

	return -1, &parseError{"missing '{' in stylesheet"}
}

// decDepth decrements a bracket depth, ignoring stray closers (depth never
// goes below zero).
func decDepth(depth int) int {
	if depth > 0 {
		return depth - 1
	}

	return depth
}

// maxParseDepth bounds recursive parse nesting: functional pseudos, container
// conditions, and nested at-rules. Without a bound, hostile input such as 200k
// nested :not( makes every level rescan to its matching paren, which is
// quadratic in the input size. Real style sheets nest far shallower.
const maxParseDepth = 128

// parenDepthExceedsMax reports whether src nests parentheses deeper than
// maxParseDepth, skipping quoted strings and backslash escapes. Each recursion
// level of the selector parser consumes exactly one parenthesis pair
// (:not/:is/:where/:has arguments), so this pre-scan bounds selector parse
// depth without threading a counter through the parser.
func parenDepthExceedsMax(src string) bool {
	depth := 0

	for idx := 0; idx < len(src); {
		switch src[idx] {
		case '"', '\'':
			idx = skipQuoted(src, idx, src[idx])
		case '\\':
			idx += 2
		case '(':
			depth++
			if depth > maxParseDepth {
				return true
			}

			idx++
		case ')':
			depth = decDepth(depth)
			idx++
		default:
			idx++
		}
	}

	return false
}

// Byte sets for the hot scanners below. Each scanner only acts on a few
// bytes, so a table lookup lets it skip plain text without a switch.
var (
	blockScanBytes   = byteSet("{}\"'\\")
	preludeScanBytes = byteSet("\"'()[]{;\\")
	commentScanBytes = byteSet("/\"'\\")
)

func byteSet(chars string) (set [256]bool) {
	for i := range len(chars) {
		set[chars[i]] = true
	}

	return set
}

// takeBlock consumes the braced block whose '{' sits at open and returns the
// block body and the remaining source.
func takeBlock(src string, open int) (string, string, error) {
	depth := 0

	for idx := open; idx < len(src); idx++ {
		if !blockScanBytes[src[idx]] {
			continue
		}

		switch src[idx] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[open+1 : idx], src[idx+1:], nil
			}
		case '\\':
			idx++
		case '"', '\'':
			end, closed := scanQuoted(src, idx, src[idx])
			if !closed {
				return "", "", &parseError{"unterminated string in stylesheet"}
			}

			idx = end - 1
		}
	}

	return "", "", &parseError{"unbalanced braces in stylesheet"}
}

// ParseSelectors parses a comma-separated selector list; every part must
// parse (strict). Callers needing a standalone selector no longer fabricate
// a whole stylesheet.
func ParseSelectors(s string) ([]Selector, bool) { return parseSelectorListStrict(s, false) }

// parseSelectorListCapped splits a selector list on top-level commas, aborting
// early if the number of comma-separated parts exceeds limit.
func parseSelectorListCapped(s string, limit int) ([]Selector, bool, bool) {
	// A list without a comma is one selector: skip the split and its slice.
	var single [1]string

	var parts []string

	if strings.IndexByte(s, ',') < 0 {
		single[0] = strings.TrimSpace(s)
		parts = single[:]
	} else {
		var ok bool

		parts, ok = splitTopLevelCapped(s, ',', limit)
		if !ok {
			return nil, false, true
		}
	}

	out := make([]Selector, 0, len(parts))

	for _, part := range parts {
		sel, ok := parseSelector(part)
		if !ok {
			continue
		}

		// parseSelector already cached the specificity on sel.
		out = append(out, sel)
	}

	return out, len(out) > 0, false
}

// splitTopLevel splits on sep outside parens, brackets and quotes.
func splitTopLevel(str string, sep byte) []string {
	out, _ := splitTopLevelCapped(str, sep, 0)

	return out
}

// topLevelSpecial marks the bytes splitTopLevelCapped must look at besides sep.
var topLevelSpecial = [256]bool{
	'"': true, '\'': true, '(': true, ')': true, '[': true, ']': true, '{': true, '}': true, '\\': true,
}

// splitTopLevelCapped splits on sep outside parens, brackets and quotes. When
// limit > 0, returns ok=false as soon as more than limit parts are seen.
func splitTopLevelCapped(str string, sep byte, limit int) ([]string, bool) {
	// Count separators first (vectorized) so out is sized once. Separators
	// inside parens or quotes make this an over-estimate, never an under.
	size := strings.Count(str, string(sep)) + 1
	if limit > 0 && size > limit+1 {
		size = limit + 1
	}

	out := make([]string, 0, size)

	depth := 0
	start := 0

	for idx := 0; idx < len(str); idx++ {
		// Most bytes are plain text: one table load skips them without
		// walking the switch below.
		if c := str[idx]; c != sep && !topLevelSpecial[c] {
			continue
		}

		switch str[idx] {
		case '"', '\'':
			end, _ := scanQuoted(str, idx, str[idx])
			idx = end - 1
		case '\\':
			idx++
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, strings.TrimSpace(str[start:idx]))
				if limit > 0 && len(out) > limit {
					return nil, false
				}

				start = idx + 1
			}
		}
	}

	out = append(out, strings.TrimSpace(str[start:]))
	if limit > 0 && len(out) > limit {
		return nil, false
	}

	return out, true
}

// Specificity returns (a, b, c): ID count, class/attribute/pseudo count, type count.
// :has() / :not() / :is() contribute the specificity of their most specific
// argument (Selectors 4); :where() contributes 0. Parsed selectors return
// their cached triple; selectors built by hand (or by wrappers that recombine
// parts) compute it on the fly.
func Specificity(s Selector) (int, int, int) {
	if s.specValid {
		return s.spec[0], s.spec[1], s.spec[2]
	}

	return computeSpecificity(s)
}

// computeSpecificity walks the selector parts; see Specificity.
func computeSpecificity(s Selector) (int, int, int) {
	idCount, classCount, typeCount := 0, 0, 0

	for _, page := range s.Parts {
		if page.ID != "" {
			idCount++
		}

		classCount += len(page.Classes) + len(page.Attrs)

		if page.Tag != "*" {
			typeCount++
		}

		if page.PseudoElement != "" {
			typeCount++ // pseudo-elements count like type selectors
		}

		for _, pageSize := range page.Pseudos {
			aDelta, bDelta, cDelta := pseudoSpecificityDelta(pageSize)
			idCount += aDelta
			classCount += bDelta
			typeCount += cDelta
		}
	}

	return idCount, classCount, typeCount
}
