package css

import (
	"strings"
)

// parseSelector parses one compound chain, e.g. "div.a#b > p.c" or
// "tr:nth-child(even)".
func parseSelector(s string) (Selector, bool) {
	return parseSelectorCtx(s, false)
}

// tokenBuf accumulates one selector token. Most tokens are an unbroken run of
// the selector text, so it records that run as a range and allocates nothing.
// Escapes stay as written; the identifier parsers decode them. Only when the
// token is not a plain run (a '*' is added) does it fall back to a byte
// buffer, which it keeps across Reset.
type tokenBuf struct {
	sel        string
	start, end int
	b          []byte
	buffered   bool
}

func (t *tokenBuf) Len() int {
	if t.buffered {
		return len(t.b)
	}

	return t.end - t.start
}

func (t *tokenBuf) Reset() {
	t.start, t.end = 0, 0
	t.b = t.b[:0]
	t.buffered = false
}

// addSrc appends sel[from:to] to the token.
func (t *tokenBuf) addSrc(from, to int) {
	switch {
	case t.buffered:
		t.b = append(t.b, t.sel[from:to]...)
	case t.end == t.start:
		t.start, t.end = from, to
	case from == t.end:
		t.end = to
	default:
		t.materialize()
		t.b = append(t.b, t.sel[from:to]...)
	}
}

// putByte appends a byte that is not taken from the selector text.
func (t *tokenBuf) putByte(c byte) {
	t.materialize()
	t.b = append(t.b, c)
}

func (t *tokenBuf) materialize() {
	if !t.buffered {
		t.b = append(t.b[:0], t.sel[t.start:t.end]...)
		t.buffered = true
	}
}

func (t *tokenBuf) token() string {
	if t.buffered {
		return string(t.b)
	}

	return t.sel[t.start:t.end]
}

// splitSelectorChainInto splits a selector into compounds and combinators,
// e.g. ["div.a", ">", "p", " ", "span"], appending to out. A caller with a
// short-lived scratch array passes it in to avoid a heap allocation.
func splitSelectorChainInto(out []string, sel string) []string {
	cur := tokenBuf{sel: sel}

	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.token())
			cur.Reset()
		}
	}

	for idx := 0; idx < len(sel); idx++ {
		cnt := sel[idx]

		switch cnt {
		case ' ', '\t', '\n', '\r':
			// skip whitespace; it becomes a descendant combinator only when
			// it sits between two compounds
			flush()

			idx = skipWhitespace(sel, idx)
			out = addDescendantCombinator(out, sel, idx)
		case '>', '+', '~':
			flush()

			out = append(out, string(cnt))
		case '[':
			idx = writeBracketLiteral(&cur, out, sel, idx)
		case ':':
			idx = writePseudoLiteral(&cur, out, sel, idx)
		case '\\':
			// An escaped character never separates compounds, and the white
			// space that ends a hex escape is not a combinator.
			end := escapeEnd(sel, idx)
			cur.addSrc(idx, end)
			idx = end - 1
		default:
			cur.addSrc(idx, idx+1)
		}
	}

	flush()

	return out
}

func isSelBreak(b byte) bool {
	switch b {
	case '.', '#', '[', ':', '>', '+', '~', ' ', '\t', '\n', '\r':
		return true
	}

	return false
}

func isWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// skipWhitespace advances idx to the end of a run of whitespace starting at
// idx (the character at idx is whitespace).
func skipWhitespace(s string, idx int) int {
	for idx+1 < len(s) && isWhitespace(s[idx+1]) {
		idx++
	}

	return idx
}

// addDescendantCombinator appends a " " token when the whitespace run ending
// at idx sits between two compounds (not after a combinator, not before '>').
func addDescendantCombinator(out []string, s string, idx int) []string {
	if len(out) > 0 && out[len(out)-1] != " " && out[len(out)-1] != ">" &&
		out[len(out)-1] != "+" && out[len(out)-1] != "~" && idx+1 < len(s) && s[idx+1] != '>' {
		return append(out, " ")
	}

	return out
}

// findClosingBracket returns the index in sel of the first unquoted ']' after
// idx (which points at '['), or -1 if none is found.
func findClosingBracket(sel string, idx int) int {
	for i := idx + 1; i < len(sel); {
		switch sel[i] {
		case '"', '\'':
			next, ok := scanQuoted(sel, i, sel[i])
			if !ok {
				return -1
			}

			i = next
		case '\\':
			i = escapeEnd(sel, i)
		case ']':
			return i
		default:
			i++
		}
	}

	return -1
}

// writeBracketLiteral keeps [attr] / [attr=value] inside the compound,
// prefixed with '*' when the compound starts with the bracket. Returns the
// index of the ']' (or the current idx when unterminated).
func writeBracketLiteral(cur *tokenBuf, out []string, sel string, idx int) int {
	end := findClosingBracket(sel, idx)
	if end < 0 {
		cur.addSrc(idx, idx+1)

		return idx
	}

	writeStarPrefix(cur, out)
	cur.addSrc(idx, end+1)

	return end
}

// writeStarPrefix prefixes the current compound with '*' when it starts at a
// compound boundary (fresh compound after a combinator or list start).
func writeStarPrefix(cur *tokenBuf, out []string) {
	if cur.Len() == 0 && (len(out) == 0 || out[len(out)-1] == " " ||
		out[len(out)-1] == ">" || out[len(out)-1] == "+" || out[len(out)-1] == "~") {
		cur.putByte('*')
	}
}

// writePseudoLiteral keeps :pseudo / :nth-child(n) / :has(...) and
// ::pseudo-elements inside the compound so parseCompound can reject
// unsupported pseudo-elements. Never strip ::before/::after - that used to
// leave a bare host selector (Vector print `p::before{width:120pt}` became
// `p{width:120pt}` and crushed wiki body columns). Returns the index of the
// character after the pseudo (the caller's loop applies the final -1/+1).
func writePseudoLiteral(cur *tokenBuf, out []string, sel string, idx int) int {
	writeStarPrefix(cur, out)

	start := idx

	if idx+1 < len(sel) && sel[idx+1] == ':' {
		idx += 2 // ::pseudo-element
	} else {
		idx++ // :pseudo-class or CSS2 :before/:after
	}

	for idx < len(sel) && !isSelBreak(sel[idx]) {
		if sel[idx] == '(' {
			_, end, ok := takeParenArg(sel, idx)
			if ok {
				cur.addSrc(start, end)

				return end - 1
			}

			cur.addSrc(start, len(sel))

			return len(sel) - 1
		}

		if sel[idx] == '\\' {
			idx = escapeEnd(sel, idx)
		} else {
			idx++
		}
	}

	cur.addSrc(start, idx)

	return idx - 1
}

// parseCompoundCtx parses a compound ("tag#id.class[attr]:nth-child(even)").
// A tag of "*" or "" means universal. When insideHas is true, nested :has()
// and pseudo-elements are rejected as invalid.
func parseCompoundCtx(sel string, insideHas bool) (SelectorPart, bool) {
	sel = strings.TrimSpace(sel)
	if sel == "" {
		return SelectorPart{Tag: "*"}, true
	}

	tag, idx, valid := parseCompoundTag(sel)
	if !valid {
		return SelectorPart{}, false
	}

	part := SelectorPart{Tag: tag}

	for idx < len(sel) {
		switch sel[idx] {
		case '#':
			idx, valid = parseCompoundID(sel, &part, idx)
		case '.':
			idx, valid = parseCompoundClass(sel, &part, idx)
		case '[':
			idx, valid = parseCompoundAttr(sel, &part, idx)
		case ':':
			idx, valid = parseCompoundPseudo(sel, &part, insideHas, idx)
		default:
			return SelectorPart{}, false
		}

		if !valid {
			return SelectorPart{}, false
		}
	}

	return part, true
}

// parseCompoundTag reads the tag name at the start of sel. An empty tag
// ("*.cls", ".cls") means universal. Returns the tag and the scan index.
func parseCompoundTag(sel string) (string, int, bool) {
	idx := scanIdent(sel, 0, isCompoundBreak)

	switch raw := sel[:idx]; raw {
	case "":
		return "*", 0, true
	case "*":
		return raw, idx, true
	default:
		tag, ok := parseIdent(raw)

		return tag, idx, ok
	}
}

func parseCompoundID(sel string, part *SelectorPart, idx int) (int, bool) {
	jdx := scanIdent(sel, idx+1, isCompoundBreak)

	id, ok := parseIdent(sel[idx+1 : jdx])
	if !ok {
		return idx, false
	}

	part.ID = id

	return jdx, true
}

func parseCompoundClass(sel string, part *SelectorPart, idx int) (int, bool) {
	jdx := scanIdent(sel, idx+1, isCompoundBreak)

	if jdx > idx+1 {
		cls, ok := parseIdent(sel[idx+1 : jdx])
		if !ok {
			return idx, false
		}

		part.Classes = append(part.Classes, cls)
	}

	return jdx, true
}

func parseCompoundAttr(sel string, part *SelectorPart, idx int) (int, bool) {
	end := findClosingBracket(sel, idx)
	if end < 0 {
		return idx, false
	}

	attr, ok := parseAttrSelector(sel[idx : end+1])
	if !ok {
		return idx, false
	}

	part.Attrs = append(part.Attrs, attr)

	return end + 1, true
}

// parseCompoundPseudo parses one :pseudo or ::pseudo-element starting at idx
// in sel and returns the updated part and the index of the next compound
// break.
func parseCompoundPseudo(sel string, part *SelectorPart, insideHas bool, idx int) (int, bool) {
	if idx+1 < len(sel) && sel[idx+1] == ':' {
		return parsePseudoElement(sel, part, idx)
	}

	return parsePseudoClass(sel, part, insideHas, idx)
}

// parsePseudoElement handles the ::pseudo-element form. Only ::before, ::after
// and ::placeholder (with its WebKit alias) are supported; others reject the selector so declarations do not apply to
// the host.
func parsePseudoElement(sel string, part *SelectorPart, idx int) (int, bool) {
	jdx := idx + doubleColonOffset
	for jdx < len(sel) && sel[jdx] != '(' && !isCompoundBreak(sel[jdx]) {
		jdx++
	}

	peVal := strings.ToLower(sel[idx+doubleColonOffset : jdx])
	switch peVal {
	case pseudoElemBefore, pseudoElemAfter, "placeholder":
	case "-webkit-input-placeholder":
		peVal = "placeholder"
	default:
		return idx, false
	}

	if jdx < len(sel) && sel[jdx] == '(' {
		return idx, false
	}

	part.PseudoElement = peVal

	return jdx, true
}

// parsePseudoClass handles the :pseudo-class form (including CSS2
// single-colon :before/:after).
func parsePseudoClass(sel string, part *SelectorPart, insideHas bool, idx int) (int, bool) {
	jdx := idx + 1
	for jdx < len(sel) && sel[jdx] != '(' && !isCompoundBreak(sel[jdx]) {
		jdx++
	}

	name := strings.ToLower(sel[idx+1 : jdx])
	arg := ""

	var argRaw string

	hasParen := jdx < len(sel) && sel[jdx] == '('
	if hasParen {
		raw, end, ok := takeParenArg(sel, jdx)
		if !ok {
			return idx, false
		}

		argRaw = raw
		arg = strings.ToLower(strings.TrimSpace(raw))
		jdx = end
	}

	ok := appendCompoundPseudo(part, name, arg, argRaw, hasParen, insideHas)

	return jdx, ok
}

// appendCompoundPseudo records the parsed pseudo on the part. When insideHas
// is true, nested :has() and pseudo-elements are rejected as invalid.
func appendCompoundPseudo(part *SelectorPart, name, arg, argRaw string, hasParen, insideHas bool) bool {
	if insideHas {
		switch name {
		case pseudoClassHas, pseudoElemBefore, pseudoElemAfter, "first-line", "first-letter":
			return false
		}
	}

	switch name {
	case pseudoClassHas, condKindNot, pseudoClassIs, pseudoClassWhere:
		return appendFunctionalPseudo(part, name, argRaw, hasParen, insideHas)
	default:
		return appendSimplePseudo(part, name, arg)
	}
}

// appendFunctionalPseudo handles :has(...), :not(...), :is(...), and :where(...).
func appendFunctionalPseudo(part *SelectorPart, name, argRaw string, hasParen, insideHas bool) bool {
	if !hasParen || strings.TrimSpace(argRaw) == "" {
		return false
	}

	switch name {
	case pseudoClassHas:
		return appendHasPseudo(part, argRaw)
	case condKindNot:
		return appendNotPseudo(part, argRaw, insideHas)
	case pseudoClassIs, pseudoClassWhere:
		return appendIsWherePseudo(part, name, argRaw, insideHas)
	default:
		return false
	}
}

func appendHasPseudo(part *SelectorPart, argRaw string) bool {
	lowArg := strings.ToLower(argRaw)
	if strings.Contains(lowArg, ":has(") || strings.Contains(argRaw, "::") {
		return false
	}

	rels, ok := parseRelativeSelectorList(argRaw)
	if !ok {
		return false
	}

	part.Pseudos = append(part.Pseudos, pseudoClass(pseudoClassHas, "", rels, nil))

	return true
}

func appendNotPseudo(part *SelectorPart, argRaw string, insideHas bool) bool {
	sels, ok := parseSelectorListStrict(argRaw, insideHas)
	if !ok {
		return false
	}

	part.Pseudos = append(part.Pseudos, pseudoClass(condKindNot, "", nil, sels))

	return true
}

func appendIsWherePseudo(part *SelectorPart, name, argRaw string, insideHas bool) bool {
	if strings.Contains(argRaw, "::") {
		return false
	}

	sels, ok := parseSelectorListStrict(argRaw, insideHas)
	if !ok {
		return false
	}

	part.Pseudos = append(part.Pseudos, isWherePseudo(name, sels))

	return true
}

// appendSimplePseudo handles the non-functional pseudo-classes and the
// CSS2 single-colon pseudo-elements.
func appendSimplePseudo(part *SelectorPart, name, arg string) bool {
	switch name {
	case firstChildPseudo, lastChildPseudo, onlyChildPseudo, nthChildPseudo, nthLastChildPseudo, emptyPseudo,
		firstOfTypePseudo, lastOfTypePseudo, nthOfTypePseudo, nthLastOfTypePseudo:
		part.Pseudos = append(part.Pseudos, pseudoClass(name, arg, nil, nil))
	case pseudoClassLink, pseudoClassAnyLink, pseudoClassVisited:
		// Print semantics: all mean "a[href]" (no browsing history).
		part.Pseudos = append(part.Pseudos, pseudoClass(name, "", nil, nil))
	case pseudoClassHover, pseudoClassActive, pseudoClassFocus, "target":
		// Accepted for parse/cascade structure but never match in print
		// (static PDF has no pointer/focus/:target fragment state).
		// Keeping them on the compound prevents li:target from
		// degrading to bare `li` (wiki reflist highlight blue).
		part.Pseudos = append(part.Pseudos, pseudoClass(name, "", nil, nil))
	case pseudoElemBefore, pseudoElemAfter:
		// CSS2 single-colon pseudo-elements.
		part.PseudoElement = name
	case "first-line", "first-letter":
		return false
	default:
		// Keep unknown pseudos so they do not degrade to the host
		// selector (same class of bug as stripping :target / ::before).
		part.Pseudos = append(part.Pseudos, pseudoClass(name, arg, nil, nil))
	}

	return true
}

// pseudoClass builds a PseudoClass with explicit zero Has/Not/Is slices so the
// literal stays exhaustive without per-use nolint comments.
func pseudoClass(name, arg string, has []RelativeSelector, not []Selector) PseudoClass {
	pseudo := PseudoClass{Name: name, Arg: arg, Has: has, Not: not, Is: nil}

	if isNthArgPseudo(name) {
		pseudo.nth = parseNthArg(arg)
	}

	return pseudo
}

func isWherePseudo(name string, sels []Selector) PseudoClass {
	pseudo := pseudoClass(name, "", nil, nil)
	pseudo.Is = sels

	return pseudo
}

func parseAttrSelector(sel string) (AttrSelector, bool) {
	// sel includes brackets: [href], [href="x"], [typeof~='mw:File/Thumb'], [class*="noprint"]
	if len(sel) < 3 || sel[0] != '[' || sel[len(sel)-1] != ']' {
		return AttrSelector{}, false
	}

	inner := strings.TrimSpace(sel[1 : len(sel)-1])
	if inner == "" {
		return AttrSelector{}, false
	}
	// Operator forms: ~= *= ^= $= |= =  (check multi-char before bare =)
	nameEnd, oper := findAttrOperator(inner)

	if nameEnd < 0 {
		name, ok := parseIdent(inner)
		if !ok {
			return AttrSelector{}, false
		}

		return AttrSelector{Name: strings.ToLower(name)}, true
	}

	name := strings.TrimSpace(inner[:nameEnd])
	rawVal := strings.TrimSpace(inner[nameEnd+len(oper):])

	return buildAttrSelector(name, oper, rawVal)
}

// buildAttrSelector validates the name and builds the operator-form
// attribute selector, pre-lowering the comparison value for the i flag.
func buildAttrSelector(name, oper, rawVal string) (AttrSelector, bool) {
	rawVal, ignoreCase := splitAttrIFlag(rawVal)
	val := unescape(stripAttrQuotes(rawVal))

	name, ok := parseIdent(name)
	if !ok {
		return AttrSelector{}, false
	}

	switch oper {
	case "=", "~=", "*=", "^=", "$=", "|=":
		attr := AttrSelector{
			Name:       strings.ToLower(name),
			Op:         oper,
			Value:      val,
			IgnoreCase: ignoreCase,
		}
		if ignoreCase {
			attr.valueLower = strings.ToLower(val)
		}

		return attr, true
	default:
		return AttrSelector{}, false
	}
}

// findAttrOperator locates the first operator in an attribute selector's
// inner text and returns its index and operator ("" when absent).
func findAttrOperator(inner string) (int, string) {
	for _, cand := range []string{"~=", "*=", "^=", "$=", "|="} {
		if i := strings.Index(inner, cand); i > 0 {
			return i, cand
		}
	}

	if i := strings.IndexByte(inner, '='); i >= 0 {
		return i, "="
	}

	return -1, ""
}

// stripAttrQuotes removes surrounding matching quotes from an attribute value.
func stripAttrQuotes(val string) string {
	if len(val) >= minQuotedLen {
		if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
			return val[1 : len(val)-1]
		}
	}

	return val
}

// validIdent reports whether sel is a valid CSS identifier (letters, digits,
// '-', '_', and digits after the first character).
func validIdent(sel string) bool {
	if sel == "" {
		return false
	}

	for i := range len(sel) {
		if !isIdentChar(sel[i]) {
			return false
		}
	}

	if sel[0] >= '0' && sel[0] <= '9' {
		return false
	}

	return true
}

func isCompoundBreak(b byte) bool {
	return b == '#' || b == '.' || b == '[' || b == ':'
}

// splitAttrIFlag strips a trailing Selectors 4 ASCII i / I or s / S flag from
// the attribute-selector value. The s flag is the default exact comparison,
// so both flags return the same ignoreCase=false value.
func splitAttrIFlag(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw, false
	}

	if raw[0] == '"' || raw[0] == '\'' {
		return splitQuotedAttrIFlag(raw)
	}

	return splitIdentAttrIFlag(raw)
}

func splitQuotedAttrIFlag(raw string) (string, bool) {
	quote := raw[0]
	closeAt := strings.LastIndexByte(raw, quote)

	if closeAt <= 0 {
		return raw, false
	}

	rest := strings.TrimSpace(raw[closeAt+1:])
	if isAttrIgnoreCaseFlag(rest) {
		return raw[:closeAt+1], true
	}

	if !isAttrCaseSensitiveFlag(rest) {
		return raw, false
	}

	return raw[:closeAt+1], false
}

func splitIdentAttrIFlag(raw string) (string, bool) {
	end := len(raw) - 1
	for end >= 0 && !isClassSpace(raw[end]) {
		end--
	}

	if end < 0 {
		return raw, false
	}

	flag := raw[end+1:]
	val := strings.TrimSpace(raw[:end])

	if val == "" {
		return raw, false
	}

	if isAttrIgnoreCaseFlag(flag) {
		return val, true
	}

	if isAttrCaseSensitiveFlag(flag) {
		return val, false
	}

	return raw, false
}

func isAttrIgnoreCaseFlag(s string) bool {
	return len(s) == 1 && (s[0] == 'i' || s[0] == 'I')
}

func isAttrCaseSensitiveFlag(s string) bool {
	return len(s) == 1 && (s[0] == 's' || s[0] == 'S')
}
