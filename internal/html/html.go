// Package html implements a tokenizer and tree builder for the HTML subset
// blinkless accepts: tags, attributes, text, comments, doctype, self-closing
// and void elements. The tokenizer follows the WHATWG tokenizer's recovery
// rules for unfinished comments, tags, declarations, and quoted attribute
// values. Script/style contents are kept as raw text and stripped at the
// layout stage.
//
// ponytail: custom Node tree (Parent/Attrs/void); migrate to x/net/html only if layout/css rewritten, not free delete.
package html

import (
	"errors"
	"strings"
	"sync"
	"unicode/utf8"
)

// NodeType classifies a DOM node.
type NodeType uint8

const (
	// NodeUnknown is the zero value of NodeType. Parsed trees never produce
	// it; a zero-constructed Node must not classify as an ElementNode.
	NodeUnknown NodeType = iota
	ElementNode
	TextNode
	CommentNode
	DoctypeNode
)

// Node is one DOM node.
type Node struct {
	Name     string // element name (adjusted case for foreign elements)
	Attrs    map[string]string
	AttrList []Attr
	Text     string // text/comment/doctype content
	Doctype  *Doctype
	Children []*Node
	// Contents holds a template element's content, mirroring the DOM's
	// separate DocumentFragment for template.content. It stays out of
	// Children, Walk, TextContent, and FindFirst so template content is
	// never rendered or collected as active style; consumers that need it
	// read Contents directly.
	Contents  []*Node
	Parent    *Node
	Type      NodeType
	Namespace Namespace
	Mode      DocumentMode // document mode; only meaningful on the root
	// ChildVersion changes whenever this node's Children slice is replaced or
	// spliced after parsing. Memoized sibling data keys on it, so a same-length
	// replacement (an element swapped for a text node) is not mistaken for an
	// unchanged child list. Code that edits Children must bump it.
	ChildVersion uint64
	// MutationVersion changes when the public HTML document edits this tree.
	// It is stored on the document root.
	MutationVersion uint64
	// NonSheetMutations counts public HTML edits on non-<style>/<link> nodes
	// that cannot add, remove, or alter collected stylesheets. SheetVersion
	// subtracts it from MutationVersion so css.Relayout can reuse collected
	// sheets across ordinary text/class/attribute patches while direct
	// MutationVersion bumps still force recollection.
	NonSheetMutations uint64
}

// SheetVersion returns the effective stylesheet-collection version for a
// document root. Direct MutationVersion bumps and mutations that can affect
// <style> or <link> elements advance it; non-sheet leaf mutations leave it
// unchanged.
func (n *Node) SheetVersion() uint64 {
	if n == nil {
		return 0
	}

	return n.MutationVersion - n.NonSheetMutations
}

// AttrKey returns the canonical lookup key for a stored Attr (Name for ordinary
// HTML attributes, "ns:name" for namespaced foreign attributes).
func (a Attr) Key() string {
	if a.Namespace == "" {
		return a.Name
	}

	return a.Namespace + ":" + a.Name
}

// AttrValue looks up an attribute by exact key name without allocating a map.
func (n *Node) AttrValue(name string) (string, bool) {
	if n == nil {
		return "", false
	}

	if n.Attrs != nil {
		v, ok := n.Attrs[name]

		return v, ok
	}

	for i := range n.AttrList {
		a := &n.AttrList[i]
		if a.Namespace == "" {
			if a.Name == name {
				return a.Value, true
			}
		} else if len(name) == len(a.Namespace)+1+len(a.Name) &&
			name[len(a.Namespace)] == ':' &&
			strings.HasPrefix(name, a.Namespace) &&
			strings.HasSuffix(name, a.Name) {
			return a.Value, true
		}
	}

	return "", false
}

// AttrExact returns the attribute value for an exact (already-lowercased) key,
// or "" if absent.
func (n *Node) AttrExact(name string) string {
	v, _ := n.AttrValue(name)

	return v
}

// HasAttr reports whether an attribute with the exact key name is present.
func (n *Node) HasAttr(name string) bool {
	_, ok := n.AttrValue(name)

	return ok
}

// HasAttrs reports whether the node carries at least one attribute without
// allocating a map.
func (n *Node) HasAttrs() bool {
	return n != nil && (len(n.Attrs) > 0 || len(n.AttrList) > 0)
}

// AttrCount returns the number of attributes on n without allocating a map.
func (n *Node) AttrCount() int {
	if n == nil {
		return 0
	}

	if n.Attrs != nil {
		return len(n.Attrs)
	}

	return len(n.AttrList)
}

// ForEachAttr calls fn for each (canonical key, value) attribute on n without
// mutating n or allocating a map. When n.Attrs is nil it iterates n.AttrList.
func (n *Node) ForEachAttr(fn func(key, value string)) {
	if n == nil {
		return
	}

	if n.Attrs != nil {
		for k, v := range n.Attrs {
			fn(k, v)
		}

		return
	}

	for i := range n.AttrList {
		a := &n.AttrList[i]
		fn(a.Key(), a.Value)
	}
}

// AttrMap returns the node's attributes as a map without mutating n. When the
// parser kept the list map-free it builds a fresh map each call, so it is safe
// for concurrent read-only passes over a shared tree; callers must not write
// to the result. Use EnsureAttrs only on mutation paths that own the tree.
func (n *Node) AttrMap() map[string]string {
	if n == nil {
		return nil
	}

	if n.Attrs != nil || len(n.AttrList) == 0 {
		return n.Attrs
	}

	m := make(map[string]string, len(n.AttrList))
	for _, a := range n.AttrList {
		m[a.Key()] = a.Value
	}

	return m
}

// EnsureAttrs returns n.Attrs, materializing it from n.AttrList on demand when
// the parser kept small attribute lists map-free. It writes n.Attrs, so it is
// NOT safe on a tree shared between goroutines; read-only passes use AttrMap.
func (n *Node) EnsureAttrs() map[string]string {
	if n == nil {
		return nil
	}

	if n.Attrs != nil || len(n.AttrList) == 0 {
		return n.Attrs
	}

	m := make(map[string]string, len(n.AttrList))
	for _, a := range n.AttrList {
		m[a.Key()] = a.Value
	}

	n.Attrs = m

	return m
}

// Attribute returns an attribute value, or "". Attribute keys are stored
// lowercased for HTML elements and adjusted for foreign elements, so lookups
// try the exact name first and fall back to the lowercased key for HTML-style
// callers.
func (n *Node) Attribute(name string) string {
	if value, ok := n.AttrValue(name); ok {
		return value
	}

	for i := range len(name) {
		if name[i] >= 'A' && name[i] <= 'Z' {
			v, _ := n.AttrValue(strings.ToLower(name))

			return v
		}
	}

	return ""
}

// FirstChild returns the first element child with name, or nil.
func (n *Node) FirstChild(name string) *Node {
	for _, c := range n.Children {
		if c.Type == ElementNode && c.Name == name {
			return c
		}
	}

	return nil
}

// tagAttrBuilderPool reuses the name/value scratch builders across tags so a
// document with many tagged elements does not allocate two builders per tag.
// A builder that grew past pooledBuilderMaxCap is dropped instead of pooled
// so one huge attribute cannot pin a large buffer in the pool.
const pooledBuilderMaxCap = 8192

// tagAttrPreSize is the initial capacity of a tag's interleaved attribute
// slice: room for four pairs without growth. The slice stays nil for tags
// with no attributes so bare tags allocate nothing.
const tagAttrPreSize = 8

var tagAttrBuilderPool = sync.Pool{
	New: func() any {
		return &strings.Builder{}
	},
}

func getTagAttrBuilder() *strings.Builder {
	b := tagAttrBuilderPool.Get().(*strings.Builder)
	b.Reset()

	return b
}

func putTagAttrBuilder(b *strings.Builder) {
	if b.Cap() > pooledBuilderMaxCap {
		return
	}

	tagAttrBuilderPool.Put(b)
}

func (n *Node) textStatsDepth(depth int) (total int, count int, single string) {
	if walkDepthExceeded(depth) {
		return 0, 0, ""
	}

	switch n.Type {
	case TextNode:
		if len(n.Text) == 0 {
			return 0, 0, ""
		}

		return len(n.Text), 1, n.Text
	case ElementNode:
		for _, c := range n.Children {
			t, cnt, s := c.textStatsDepth(depth + 1)
			if cnt == 0 {
				continue
			}

			total += t
			count += cnt
			if count == 1 {
				single = s
			} else {
				single = ""
			}
		}

		return total, count, single
	default:
		return 0, 0, ""
	}
}

// TextContent concatenates all descendant text. Template contents are a
// separate fragment and contribute nothing, matching DOM textContent.
func (n *Node) TextContent() string {
	if n == nil {
		return ""
	}
	if len(n.Children) == 0 {
		if n.Type == TextNode {
			return n.Text
		}
		return ""
	}
	if len(n.Children) == 1 {
		child := n.Children[0]
		if child.Type == TextNode {
			return child.Text
		}
		if child.Type == ElementNode && child.Name != "template" && len(child.Children) == 1 && child.Children[0].Type == TextNode {
			return child.Children[0].Text
		}
	}

	total, count, single := n.textStatsDepth(0)
	if count == 0 {
		return ""
	}
	if count == 1 {
		return single
	}

	var b strings.Builder
	b.Grow(total)
	n.appendText(&b)

	return b.String()
}

// Walk visits n and every descendant in pre-order (document order). Template
// contents are not visited: they live in Node.Contents, not Children, and are
// inert until a consumer instantiates them. Deep adversarial trees stop at
// maxElementDepth.
func (n *Node) Walk(f func(*Node)) {
	n.WalkUntil(func(node *Node) bool {
		f(node)

		return true
	})
}

// WalkUntil visits n and every descendant in pre-order, stopping when f returns false.
// It reports false only when f stopped it. Subtrees nested deeper than the
// parser accepts (only possible after mutation) are skipped, not fatal.
func (n *Node) WalkUntil(f func(*Node) bool) bool {
	return walkUntil(n, f, 0)
}

func walkUntil(n *Node, f func(*Node) bool, depth int) bool {
	if walkDepthExceeded(depth) {
		// Skip only this subtree. Returning false would abort the whole walk.
		return true
	}

	if !f(n) {
		return false
	}

	for _, child := range n.Children {
		if !walkUntil(child, f, depth+1) {
			return false
		}
	}

	return true
}

// FindFirst returns the first node in pre-order for which pred returns true, or nil.
// Template contents are not searched; see Walk.
func (n *Node) FindFirst(pred func(*Node) bool) *Node {
	var found *Node

	n.WalkUntil(func(node *Node) bool {
		if pred(node) {
			found = node

			return false
		}

		return true
	})

	return found
}

// TextContentOf returns the text content of the first element descendant
// named name, or "" when there is none.
func (n *Node) TextContentOf(name string) string {
	if found := n.FindFirst(func(c *Node) bool { return c.Type == ElementNode && c.Name == name }); found != nil {
		return found.TextContent()
	}

	return ""
}

func (n *Node) appendText(buf *strings.Builder) {
	n.appendTextDepth(buf, 0)
}

func (n *Node) appendTextDepth(buf *strings.Builder, depth int) {
	if walkDepthExceeded(depth) {
		return
	}

	switch n.Type {
	case TextNode:
		buf.WriteString(n.Text)
	case ElementNode:
		for _, c := range n.Children {
			c.appendTextDepth(buf, depth+1)
		}
	case CommentNode, DoctypeNode:
		// comments and doctypes contribute no text
		return
	}
}

// maxParseInputBytes is the default upper bound for a single Parse call's input.
// Parse itself does not enforce it: callers are expected to enforce
// MaxBodySize at the load seam (internal/load) before bytes reach ParseDocument.
// ParseWithLimit enforces it for callers that parse untrusted strings directly.
const maxParseInputBytes = 64 * 1024 * 1024

// Parse turns HTML source into a tree with a synthetic root. The source is
// preprocessed before tokenizing: CRLF and CR become LF, and invalid UTF-8
// bytes become U+FFFD. Charset detection happens at the load seam
// (internal/load), and input size is the caller's responsibility there. Use
// ParseDocument for the bytes-to-tree path (it strips the BOM), or
// ParseWithLimit when an explicit bound is needed.
func Parse(source string) (*Node, error) {
	return parsePreprocessed(preprocessInput(source))
}

func parsePreprocessed(source string) (*Node, error) {
	root := &Node{Type: ElementNode, Name: "#document"}
	builder := getTreeBuilder(root)

	scanPreprocessedTokens(source, builder.appendToken, builder.foreignCDATAAllowed)
	builder.finish()
	builder.applySelectedContentIfNeeded()

	res := builder.root
	putTreeBuilder(builder)

	return res, nil
}

// ParseWithLimit turns HTML source into a tree, rejecting input larger than
// maxBytes. A non-positive maxBytes uses maxParseInputBytes. The underlying
// Parse does not cap input size.
func ParseWithLimit(source string, maxBytes int) (*Node, error) {
	if maxBytes <= 0 {
		maxBytes = maxParseInputBytes
	}

	if len(source) > maxBytes {
		return nil, errors.New("html: source exceeds byte limit")
	}

	return Parse(source)
}

// tokenKind discriminates token types.
type tokenKind int

const (
	tokDoctype tokenKind = iota
	tokStart
	tokEnd
	tokText
	tokComment
)

type token struct {
	kind        tokenKind
	data        string
	attrs       []string // interleaved name, value
	selfClosing bool
	doctype     Doctype
}

// tokenSink consumes one scanned HTML token.
type tokenSink func(token)

// tokenize collects tokens for tokenizer-level tests. Parse uses scanTokens
// directly so a document does not retain a whole token slice before tree build.
//
//nolint:unparam // error return kept for tokenizer test callers
func tokenize(src string) ([]token, error) {
	toks := make([]token, 0, strings.Count(src, "<")+1)

	scanTokens(src, func(tok token) {
		if len(tok.attrs) != 0 {
			tok.attrs = append([]string(nil), tok.attrs...)
		}

		toks = append(toks, tok)
	}, nil)

	return toks, nil
}

// preprocessInput applies the input stream preprocessing rules: CRLF and CR
// become LF, and invalid UTF-8 byte sequences become U+FFFD. NUL bytes stay
// in the stream; the tokenizer handles them per state.
func preprocessInput(src string) string {
	if strings.IndexByte(src, '\r') < 0 && utf8.ValidString(src) {
		return src
	}

	var b strings.Builder

	b.Grow(len(src))

	for i := 0; i < len(src); {
		c := src[i]

		switch {
		case c == '\r':
			b.WriteByte('\n')

			i++
			if i < len(src) && src[i] == '\n' {
				i++
			}
		case c < utf8.RuneSelf:
			b.WriteByte(c)

			i++
		default:
			r, size := utf8.DecodeRuneInString(src[i:])
			if r == utf8.RuneError && size == 1 {
				b.WriteRune(utf8.RuneError)

				i++

				continue
			}

			b.WriteString(src[i : i+size])

			i += size
		}
	}

	return b.String()
}

// nulReplacement is U+FFFD, the substitute for a literal NUL byte in token
// states that replace it (comments, tag and attribute names and values, raw
// text).
const nulReplacement = "\uFFFD"

// replaceNUL maps every literal NUL byte in s to U+FFFD.
func replaceNUL(s string) string {
	if strings.IndexByte(s, 0) < 0 {
		return s
	}

	return strings.ReplaceAll(s, "\x00", nulReplacement)
}

// cdataPolicy reports whether the tokenizer may enter the CDATA section state
// at the current position. The tree builder answers from the adjusted current
// node: CDATA is allowed only when it is a non-HTML element. A nil policy
// disables CDATA handling, which is the tokenizer-level default.
type cdataPolicy func() bool

// scanTokens preprocesses raw HTML and emits each token as soon as it is
// recognized. Malformed input follows the spec's recovery rules: unfinished
// comments, tags, declarations, and quoted attribute values produce tokens
// or drop cleanly instead of failing the parse.
func scanTokens(src string, emit tokenSink, allowCDATA cdataPolicy) {
	scanPreprocessedTokens(preprocessInput(src), emit, allowCDATA)
}

func scanPreprocessedTokens(src string, emit tokenSink, allowCDATA cdataPolicy) {
	pos := 0
	srcLen := len(src)
	// attrScratch reuses the interleaved name/value slice between start tags.
	// parse sinks consume the token before the next tag, so only tokenize has
	// to copy the slice it keeps.
	var attrScratch []string

	for pos < srcLen {
		if src[pos] != '<' {
			span := strings.IndexByte(src[pos:], '<')
			if span < 0 {
				span = srcLen - pos
			}

			emit(token{kind: tokText, data: UnescapeEntities(src[pos : pos+span])})
			pos += span

			continue
		}

		if pos+1 >= srcLen {
			emit(token{kind: tokText, data: "<"})

			break
		}

		var next int

		switch {
		case src[pos+1] == '!':
			next = scanBang(src, pos, emit, allowCDATA)
		case src[pos+1] == '/':
			next = scanEndTag(src, pos, emit)
		case src[pos+1] == '?':
			next = scanBogusComment(src, pos+2, "?", emit)
		case isASCIILetter(src[pos+1]):
			next = scanStartTag(src, pos, emit, &attrScratch)
		default:
			emit(token{kind: tokText, data: "<"})

			next = pos + 1
		}

		pos = next
	}
}

// cdataOpen is the exact, case-sensitive opener of a CDATA section.
const cdataOpen = "<![CDATA["

// scanBang tokenizes a '!' construct at pos: comment, CDATA section in
// foreign content, doctype, or a bogus declaration that becomes a comment.
func scanBang(src string, pos int, emit tokenSink, allowCDATA cdataPolicy) int {
	if strings.HasPrefix(src[pos:], "<!--") {
		return scanComment(src, pos, emit)
	}

	if strings.HasPrefix(src[pos:], cdataOpen) && allowCDATA != nil && allowCDATA() {
		return scanCDATA(src, pos, emit)
	}

	if len(src)-pos >= len("<!doctype") && strings.EqualFold(src[pos:pos+len("<!doctype")], "<!doctype") {
		return scanDoctype(src, pos, emit)
	}

	return scanBogusComment(src, pos+2, "", emit)
}

// scanCDATA consumes a CDATA section starting at the '<![CDATA[' opener and
// emits its content as one text token. A run of ']' characters shorter than
// the ']]>' terminator stays in the content; at EOF the gathered content is
// emitted (eof-in-cdata recovery). NUL bytes stay in the stream; the tree
// builder substitutes U+FFFD in foreign text.
func scanCDATA(src string, pos int, emit tokenSink) int {
	start := pos + len(cdataOpen)

	for i := start; i < len(src); {
		if src[i] != ']' {
			i++

			continue
		}

		j := i
		for j < len(src) && src[j] == ']' {
			j++
		}

		if j < len(src) && src[j] == '>' && j-i >= 2 {
			if text := src[start : j-2]; text != "" {
				emit(token{kind: tokText, data: text})
			}

			return j + 1
		}

		i = j
	}

	if text := src[start:]; text != "" {
		emit(token{kind: tokText, data: text})
	}

	return len(src)
}

// scanBogusComment consumes a bogus comment from src[from:] up to '>' or EOF,
// prefixing the initial data that the caller already consumed.
func scanBogusComment(src string, from int, initial string, emit tokenSink) int {
	end := strings.IndexByte(src[from:], '>')
	if end < 0 {
		emit(token{kind: tokComment, data: replaceNUL(initial + src[from:])})

		return len(src)
	}

	emit(token{kind: tokComment, data: replaceNUL(initial + src[from:from+end])})

	return from + end + 1
}

// Comment states, in the order the WHATWG tokenizer defines them.
type commentState int

const (
	commentStartState commentState = iota
	commentStartDashState
	commentStateData
	commentEndDashState
	commentEndState
	commentEndBangState
)

// scanComment tokenizes a comment starting at '<!--', including the spec's
// unfinished-comment recovery: at EOF the comment token is emitted with the
// data gathered so far.
func scanComment(src string, pos int, emit tokenSink) int {
	var b strings.Builder

	i := pos + len("<!--")
	state := commentStartState

	for i < len(src) {
		c := src[i]

		switch state {
		case commentStartState:
			switch c {
			case '-':
				state = commentStartDashState

				i++
			case '>':
				emit(token{kind: tokComment, data: b.String()})

				return i + 1
			default:
				state = commentStateData
			}
		case commentStartDashState:
			switch c {
			case '-':
				state = commentEndState

				i++
			case '>':
				emit(token{kind: tokComment, data: b.String()})

				return i + 1
			default:
				b.WriteByte('-')

				state = commentStateData
			}
		case commentStateData:
			switch c {
			case '-':
				state = commentEndDashState

				i++
			case 0:
				b.WriteString(nulReplacement)

				i++
			default:
				b.WriteByte(c)

				i++
			}
		case commentEndDashState:
			if c == '-' {
				state = commentEndState

				i++
			} else {
				b.WriteByte('-')

				state = commentStateData
			}
		case commentEndState:
			switch c {
			case '>':
				emit(token{kind: tokComment, data: b.String()})

				return i + 1
			case '!':
				state = commentEndBangState

				i++
			case '-':
				b.WriteByte('-')

				i++
			default:
				b.WriteString("--")

				state = commentStateData
			}
		case commentEndBangState:
			switch c {
			case '-':
				b.WriteString("--!")

				state = commentEndDashState

				i++
			case '>':
				emit(token{kind: tokComment, data: b.String()})

				return i + 1
			default:
				b.WriteString("--!")

				state = commentStateData
			}
		}
	}

	emit(token{kind: tokComment, data: b.String()})

	return len(src)
}

func internLowerAttrName(s string) string {
	switch s {
	case "class", "CLASS", "Class":
		return "class"
	case "id", "ID", "Id":
		return "id"
	case "style", "STYLE", "Style":
		return "style"
	case "type", "TYPE", "Type":
		return "type"
	case "name", "NAME", "Name":
		return "name"
	case "value", "VALUE", "Value":
		return "value"
	case "href", "HREF", "Href":
		return "href"
	case "src", "SRC", "Src":
		return "src"
	case "width", "WIDTH", "Width":
		return "width"
	case "height", "HEIGHT", "Height":
		return "height"
	case "role", "ROLE", "Role":
		return "role"
	case "tabindex", "TABINDEX", "TabIndex":
		return "tabindex"
	case "placeholder", "PLACEHOLDER", "Placeholder":
		return "placeholder"
	case "disabled", "DISABLED", "Disabled":
		return "disabled"
	case "checked", "CHECKED", "Checked":
		return "checked"
	case "selected", "SELECTED", "Selected":
		return "selected"
	case "data-action":
		return "data-action"
	case "aria-label", "ARIA-LABEL", "Aria-Label":
		return "aria-label"
	case "aria-hidden", "ARIA-HIDDEN", "Aria-Hidden":
		return "aria-hidden"
	default:
		return strings.ToLower(s)
	}
}

func internTagName(s string) string {
	switch s {
	case "div", "DIV", "Div":
		return "div"
	case "span", "SPAN", "Span":
		return "span"
	case "p", "P":
		return "p"
	case "table", "TABLE", "Table":
		return "table"
	case "tr", "TR", "Tr":
		return "tr"
	case "td", "TD", "Td":
		return "td"
	case "th", "TH", "Th":
		return "th"
	case "tbody", "TBODY", "Tbody":
		return "tbody"
	case "thead", "THEAD", "Thead":
		return "thead"
	case "tfoot", "TFOOT", "Tfoot":
		return "tfoot"
	case "button", "BUTTON", "Button":
		return "button"
	case "input", "INPUT", "Input":
		return "input"
	case "label", "LABEL", "Label":
		return "label"
	case "form", "FORM", "Form":
		return "form"
	case "svg", "SVG", "Svg":
		return "svg"
	case "path", "PATH", "Path":
		return "path"
	case "header", "HEADER", "Header":
		return "header"
	case "footer", "FOOTER", "Footer":
		return "footer"
	case "nav", "NAV", "Nav":
		return "nav"
	case "section", "SECTION", "Section":
		return "section"
	case "main", "MAIN", "Main":
		return "main"
	case "ul", "UL", "Ul":
		return "ul"
	case "ol", "OL", "Ol":
		return "ol"
	case "li", "LI", "Li":
		return "li"
	case "a", "A":
		return "a"
	case "h1", "H1":
		return "h1"
	case "h2", "H2":
		return "h2"
	case "h3", "H3":
		return "h3"
	case "h4", "H4":
		return "h4"
	case "h5", "H5":
		return "h5"
	case "h6", "H6":
		return "h6"
	case "img", "IMG", "Img":
		return "img"
	case "head", "HEAD", "Head":
		return "head"
	case "body", "BODY", "Body":
		return "body"
	case "html", "HTML", "Html":
		return "html"
	case "style", "STYLE", "Style":
		return "style"
	case "script", "SCRIPT", "Script":
		return "script"
	default:
		return strings.ToLower(s)
	}
}

// scanEndTag tokenizes a closing tag at pos. Malformed input follows the
// spec's recovery: a non-letter name becomes a bogus comment, EOF inside the
// tag drops the token, and a stray "</" stays text.
func scanEndTag(src string, pos int, emit tokenSink) int {
	i := pos + 2
	if i >= len(src) {
		emit(token{kind: tokText, data: "</"})

		return len(src)
	}

	if !isASCIILetter(src[i]) {
		if src[i] == '>' {
			return i + 1 // missing end tag name: no token
		}

		return scanBogusComment(src, i, "", emit)
	}

	j := i

	for j < len(src) && !isWhitespace(src[j]) && src[j] != '/' && src[j] != '>' {
		j++
	}

	name := internTagName(replaceNUL(src[i:j]))
	if j >= len(src) {
		return len(src) // EOF in tag name: drop the token
	}

	w := j
	for w < len(src) && isWhitespace(src[w]) {
		w++
	}

	if w < len(src) && src[w] == '>' {
		emit(token{kind: tokEnd, data: name})

		return w + 1
	}

	if w+1 < len(src) && src[w] == '/' && src[w+1] == '>' {
		emit(token{kind: tokEnd, data: name})

		return w + 2 // end tag with trailing solidus
	}

	// Attributes on end tags are parsed and ignored.
	_, _, next, ok := scanTagAttributes(src, j)
	if !ok {
		return len(src)
	}

	emit(token{kind: tokEnd, data: name})

	return next
}

// Tag attribute states, in the order the WHATWG tokenizer defines them.
type tagState int

const (
	tagStateBeforeAttrName tagState = iota
	tagStateAttrName
	tagStateAfterAttrName
	tagStateBeforeAttrValue
	tagStateAttrValueDouble
	tagStateAttrValueSingle
	tagStateAttrValueUnquoted
	tagStateAfterAttrValueQuoted
	tagStateSelfClosing
)

// scanTagAttributes parses the attribute part of a tag starting at i, which
// must point at whitespace, '/', or '>'. It returns the interleaved
// name/value pairs, the self-closing flag, and the index after the closing
// '>'. ok is false when the tag runs into EOF before closing.
func scanTagAttributes(src string, i int) (attrs []string, selfClosing bool, next int, ok bool) {
	return scanTagAttributesInto(src, i, nil)
}

// scanPlainAttributes reads name="value" pairs whose bytes stand for
// themselves, which is nearly every attribute a template writes. It stops in
// front of the first thing that is not one and returns the pairs, the index it
// stopped at, and their byte total for appendCappedAttr. done reports that the
// tag ended, and the index is then the one after its '>'.
func scanPlainAttributes(src string, pos int, attrs []string) (pairs []string, next, total int, done bool) {
	for {
		for pos < len(src) && isWhitespace(src[pos]) {
			pos++
		}

		if pos < len(src) && src[pos] == '>' {
			return attrs, pos + 1, total, true
		}

		end := pos
		for end < len(src) && isPlainAttrNameByte(src[end]) {
			end++
		}

		if end == pos || end-pos > maxAttributeNameBytes || end+1 >= len(src) || src[end] != '=' || src[end+1] != '"' {
			return attrs, pos, total, false
		}

		start := end + len(`="`)
		stop := start

		for stop < len(src) && src[stop] != '"' && src[stop] != '&' && src[stop] != 0 {
			stop++
		}

		if stop+1 >= len(src) || src[stop] != '"' || stop-start > maxAttributeValueBytes {
			return attrs, pos, total, false
		}

		// An attribute right behind the quote is a parse error the full scanner
		// handles.
		if after := src[stop+1]; !isWhitespace(after) && after != '>' && after != '/' {
			return attrs, pos, total, false
		}

		attrs, total = appendCappedAttr(attrs, total, internLowerAttrName(src[pos:end]), src[start:stop])
		pos = stop + 1
	}
}

func isPlainAttrNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b == '-' || b >= '0' && b <= '9'
}

// scanTagAttributesInto is scanTagAttributes with a reusable attribute slice.
// The parser passes a scratch buffer so consecutive start tags do not allocate
// a fresh slice; the emitted token is consumed before the next tag reuses it.
func scanTagAttributesInto(
	src string, i int, attrs []string,
) ([]string, bool, int, bool) {
	attrs, i, attrBytes, done := scanPlainAttributes(src, i, attrs[:0])
	if done {
		return attrs, false, i, true
	}

	return scanAnyAttributes(src, i, attrs, attrBytes)
}

// scanAnyAttributes is the whole attribute state machine. attrs holds the pairs
// read before i, and attrBytes their running byte total; see appendCappedAttr.
func scanAnyAttributes(src string, i int, attrs []string, attrBytes int) ([]string, bool, int, bool) {
	selfClosing := false
	nameBuf := getTagAttrBuilder()
	defer putTagAttrBuilder(nameBuf)
	valueBuf := getTagAttrBuilder()
	defer putTagAttrBuilder(valueBuf)

	var nameStr, valStr string

	getAttrName := func() string {
		if nameBuf.Len() > 0 {
			s := internLowerAttrName(nameBuf.String())
			nameBuf.Reset()
			return s
		}
		s := internLowerAttrName(nameStr)
		nameStr = ""
		return s
	}

	getAttrVal := func() string {
		if valueBuf.Len() > 0 {
			s := valueBuf.String()
			valueBuf.Reset()
			return s
		}
		s := valStr
		valStr = ""
		return s
	}

	state := tagStateBeforeAttrName

	for i < len(src) {
		c := src[i]

		switch state {
		case tagStateBeforeAttrName:
			switch {
			case isWhitespace(c):
				i++
			case c == '/':
				state = tagStateSelfClosing

				i++
			case c == '>':
				return attrs, selfClosing, i + 1, true
			case c == '=':
				nameBuf.WriteByte('=')

				state = tagStateAttrName

				i++
			default:
				nameBuf.Reset()
				nameStr = ""

				state = tagStateAttrName
			}
		case tagStateAttrName:
			start := i
			for i < len(src) && !isWhitespace(src[i]) && src[i] != '/' && src[i] != '>' && src[i] != '=' && src[i] != 0 {
				i++
			}
			if i > start {
				run := src[start:i]
				if nameBuf.Len() == 0 && nameStr == "" {
					if len(run) > maxAttributeNameBytes {
						run = run[:maxAttributeNameBytes]
					}
					nameStr = run
				} else {
					if nameStr != "" {
						nameBuf.WriteString(nameStr)
						nameStr = ""
					}
					if nameBuf.Len()+len(run) <= maxAttributeNameBytes {
						nameBuf.WriteString(run)
					} else if nameBuf.Len() < maxAttributeNameBytes {
						nameBuf.WriteString(run[:maxAttributeNameBytes-nameBuf.Len()])
					}
				}
				continue
			}

			if i >= len(src) {
				break
			}
			c = src[i]

			switch {
			case isWhitespace(c):
				state = tagStateAfterAttrName

				i++
			case c == '/' || c == '>':
				state = tagStateAfterAttrName
			case c == '=':
				state = tagStateBeforeAttrValue

				i++
			case c == 0:
				if nameStr != "" {
					nameBuf.WriteString(nameStr)
					nameStr = ""
				}
				if nameBuf.Len()+len(nulReplacement) <= maxAttributeNameBytes {
					nameBuf.WriteString(nulReplacement)
				}

				i++
			}
		case tagStateAfterAttrName:
			switch {
			case isWhitespace(c):
				i++
			case c == '/':
				attrs, attrBytes = appendCappedAttr(attrs, attrBytes, getAttrName(), "")

				state = tagStateSelfClosing

				i++
			case c == '=':
				state = tagStateBeforeAttrValue

				i++
			case c == '>':
				attrs, _ = appendCappedAttr(attrs, attrBytes, getAttrName(), "")

				return attrs, selfClosing, i + 1, true
			default:
				attrs, attrBytes = appendCappedAttr(attrs, attrBytes, getAttrName(), "")

				state = tagStateAttrName
			}
		case tagStateBeforeAttrValue:
			switch {
			case isWhitespace(c):
				i++
			case c == '"':
				state = tagStateAttrValueDouble
				valStr = ""

				i++
			case c == '\'':
				state = tagStateAttrValueSingle
				valStr = ""

				i++
			case c == '>':
				attrs, _ = appendCappedAttr(attrs, attrBytes, getAttrName(), "")

				return attrs, selfClosing, i + 1, true
			default:
				state = tagStateAttrValueUnquoted
				valStr = ""
			}
		case tagStateAttrValueDouble, tagStateAttrValueSingle:
			quote := byte('"')
			if state == tagStateAttrValueSingle {
				quote = '\''
			}

			start := i
			for i < len(src) && src[i] != quote && src[i] != 0 && src[i] != '&' {
				i++
			}
			if i > start {
				run := src[start:i]
				if valueBuf.Len() == 0 && valStr == "" {
					if len(run) > maxAttributeValueBytes {
						run = run[:maxAttributeValueBytes]
					}
					valStr = run
				} else {
					if valStr != "" {
						valueBuf.WriteString(valStr)
						valStr = ""
					}
					if valueBuf.Len()+len(run) <= maxAttributeValueBytes {
						valueBuf.WriteString(run)
					} else if valueBuf.Len() < maxAttributeValueBytes {
						valueBuf.WriteString(run[:maxAttributeValueBytes-valueBuf.Len()])
					}
				}
				continue
			}

			if i >= len(src) {
				break
			}
			c = src[i]

			switch {
			case c == quote:
				state = tagStateAfterAttrValueQuoted

				i++
			case c == 0:
				if valStr != "" {
					valueBuf.WriteString(valStr)
					valStr = ""
				}
				if valueBuf.Len()+len(nulReplacement) <= maxAttributeValueBytes {
					valueBuf.WriteString(nulReplacement)
				}

				i++
			case c == '&':
				if valStr != "" {
					valueBuf.WriteString(valStr)
					valStr = ""
				}
				decoded, consumed := decodeAttributeReference(src, i)
				if valueBuf.Len()+len(decoded) <= maxAttributeValueBytes {
					valueBuf.WriteString(decoded)
				}

				i += consumed
			}
		case tagStateAttrValueUnquoted:
			start := i
			for i < len(src) && !isWhitespace(src[i]) && src[i] != '>' && src[i] != 0 && src[i] != '&' {
				i++
			}
			if i > start {
				run := src[start:i]
				if valueBuf.Len() == 0 && valStr == "" {
					if len(run) > maxAttributeValueBytes {
						run = run[:maxAttributeValueBytes]
					}
					valStr = run
				} else {
					if valStr != "" {
						valueBuf.WriteString(valStr)
						valStr = ""
					}
					if valueBuf.Len()+len(run) <= maxAttributeValueBytes {
						valueBuf.WriteString(run)
					} else if valueBuf.Len() < maxAttributeValueBytes {
						valueBuf.WriteString(run[:maxAttributeValueBytes-valueBuf.Len()])
					}
				}
				continue
			}

			if i >= len(src) {
				break
			}
			c = src[i]

			switch {
			case isWhitespace(c):
				attrs, attrBytes = appendCappedAttr(attrs, attrBytes, getAttrName(), getAttrVal())

				state = tagStateBeforeAttrName

				i++
			case c == '>':
				attrs, _ = appendCappedAttr(attrs, attrBytes, getAttrName(), getAttrVal())

				return attrs, selfClosing, i + 1, true
			case c == 0:
				if valStr != "" {
					valueBuf.WriteString(valStr)
					valStr = ""
				}
				if valueBuf.Len()+len(nulReplacement) <= maxAttributeValueBytes {
					valueBuf.WriteString(nulReplacement)
				}

				i++
			case c == '&':
				if valStr != "" {
					valueBuf.WriteString(valStr)
					valStr = ""
				}
				decoded, consumed := decodeAttributeReference(src, i)
				if valueBuf.Len()+len(decoded) <= maxAttributeValueBytes {
					valueBuf.WriteString(decoded)
				}

				i += consumed
			}
		case tagStateAfterAttrValueQuoted:
			switch {
			case isWhitespace(c):
				attrs, attrBytes = appendCappedAttr(attrs, attrBytes, getAttrName(), getAttrVal())

				state = tagStateBeforeAttrName

				i++
			case c == '/':
				attrs, attrBytes = appendCappedAttr(attrs, attrBytes, getAttrName(), getAttrVal())

				state = tagStateSelfClosing

				i++
			case c == '>':
				attrs, _ = appendCappedAttr(attrs, attrBytes, getAttrName(), getAttrVal())

				return attrs, selfClosing, i + 1, true
			default:
				attrs, attrBytes = appendCappedAttr(attrs, attrBytes, getAttrName(), getAttrVal())

				state = tagStateBeforeAttrName
			}
		case tagStateSelfClosing:
			if c == '>' {
				return attrs, true, i + 1, true
			}

			state = tagStateBeforeAttrName
		}
	}

	return nil, false, len(src), false
}

// decodeAttributeReference decodes the character reference at the '&' at
// src[i] with the attribute-context rules. It returns the decoded text and
// the number of source bytes consumed; an ambiguous or historically flushed
// reference decodes to a bare "&".
func decodeAttributeReference(src string, i int) (string, int) {
	if decoded, consumed, ok := decodeCharRefAt(src, i, true); ok {
		return decoded, consumed
	}

	return "&", 1
}

// scanStartTag tokenizes a start tag at pos, including the raw-text content
// of script/style/title/textarea and the other raw-text elements up to their
// closing tag.
func scanStartTag(src string, pos int, emit tokenSink, attrScratch *[]string) int {
	i := pos + 1
	nameStart := i

	for i < len(src) && !isWhitespace(src[i]) && src[i] != '/' && src[i] != '>' {
		i++
	}

	if i >= len(src) {
		return len(src) // EOF in tag name: drop the token
	}

	name := internTagName(replaceNUL(src[nameStart:i]))

	var (
		attrs       []string
		selfClosing bool
		next        int
	)

	w := i
	for w < len(src) && isWhitespace(src[w]) {
		w++
	}

	switch {
	case w < len(src) && src[w] == '>':
		next = w + 1
	case w+1 < len(src) && src[w] == '/' && src[w+1] == '>':
		selfClosing = true
		next = w + 2
	default:
		if attrScratch != nil {
			attrs = *attrScratch
		}

		var ok bool
		attrs, selfClosing, next, ok = scanTagAttributesInto(src, i, attrs)
		if !ok {
			return len(src) // EOF inside the tag: drop the token
		}

		if attrScratch != nil {
			*attrScratch = attrs
		}
	}

	emit(token{kind: tokStart, data: name, attrs: attrs, selfClosing: selfClosing})

	// A raw-text element starts its raw content even with a self-closing
	// flag: the flag is a parse error that the tree builder ignores for HTML
	// elements.
	if mode, raw := rawTextMode(name); raw {
		var (
			text   string
			after  int
			closed bool
		)

		if mode == textScript {
			text, after, closed = scanScriptData(src, next, name)
		} else {
			text, after, closed = scanRawText(src, next, name)
		}

		if mode == textRCDATA {
			text = UnescapeEntities(replaceNUL(text))
		} else {
			text = replaceNUL(text)
		}

		if text != "" {
			emit(token{kind: tokText, data: text})
		}

		if closed {
			emit(token{kind: tokEnd, data: name})

			return after
		}

		return len(src)
	}

	if name == "plaintext" {
		if rest := replaceNUL(src[next:]); rest != "" {
			emit(token{kind: tokText, data: rest})
		}

		return len(src)
	}

	return next
}

// textMode distinguishes the tokenizer states an element's content is parsed
// in: RCDATA decodes character references, RAWTEXT and script data do not,
// and Data is the ordinary tokenizer.
type textMode int

const (
	textRCDATA textMode = iota
	textRAWTEXT
	textScript
	textData
)

// rawTextMode reports the raw-text content mode for name. noscript is
// deliberately absent: it is raw text only with scripting enabled, and this
// engine parses with scripting disabled. noembed is RAWTEXT, matching the
// corpus (upstream tests16 expects its content consumed as raw text).
func rawTextMode(name string) (textMode, bool) {
	switch name {
	case "title", "textarea":
		return textRCDATA, true
	case "style", "xmp", "iframe", "noframes", "noembed":
		return textRAWTEXT, true
	case "script":
		return textScript, true
	default:
		return 0, false
	}
}

// scanRawText consumes raw element content from src[from:] up to the
// appropriate end tag. It returns the raw text, the position after the
// closing tag, and whether the end tag was found. A partial end tag at EOF
// is dropped from the text (eof-in-tag), except when the name is still
// incomplete, which the spec re-emits as text.
func scanRawText(src string, from int, name string) (string, int, bool) {
	var text strings.Builder

	pos := from

	for pos < len(src) {
		lt := strings.IndexByte(src[pos:], '<')
		if lt < 0 {
			break
		}

		lt += pos
		text.WriteString(src[pos:lt])

		if lt+1 >= len(src) || src[lt+1] != '/' {
			text.WriteByte('<')

			pos = lt + 1

			continue
		}

		nameStart := lt + 2
		j := nameStart

		for j < len(src) && isASCIILetter(src[j]) {
			j++
		}

		candidate := src[nameStart:j]

		if candidate == "" || !strings.EqualFold(candidate, name) {
			text.WriteString("</")
			text.WriteString(candidate)

			pos = j

			continue
		}

		if j >= len(src) {
			// EOF in the end tag name: the partial tag becomes text.
			text.WriteString("</")
			text.WriteString(candidate)

			pos = j

			break
		}

		if src[j] == '>' {
			return text.String(), j + 1, true
		}

		if isWhitespace(src[j]) || src[j] == '/' {
			_, _, after, ok := scanTagAttributes(src, j)
			if !ok {
				return text.String(), len(src), false
			}

			return text.String(), after, true
		}

		// e.g. "</xmp<": not an end tag, reconsume at the terminator.
		text.WriteString("</")
		text.WriteString(candidate)

		pos = j
	}

	text.WriteString(src[pos:])

	return text.String(), len(src), false
}

// scriptDataState is one of the WHATWG tokenizer's script data states. The
// escaped and double-escaped states keep "<!--" comments and nested
// "<script>" wrappers inside the script text instead of ending the element
// at the first "</script>".
type scriptDataState int

const (
	scriptDataData scriptDataState = iota
	scriptDataLessThan
	scriptDataEndTagOpen
	scriptDataEndTagName
	scriptDataEscapeStart
	scriptDataEscapeStartDash
	scriptDataEscaped
	scriptDataEscapedDash
	scriptDataEscapedDashDash
	scriptDataEscapedLessThan
	scriptDataEscapedEndTagOpen
	scriptDataEscapedEndTagName
	scriptDataDoubleEscapeStart
	scriptDataDoubleEscaped
	scriptDataDoubleEscapedDash
	scriptDataDoubleEscapedDashDash
	scriptDataDoubleEscapedLessThan
	scriptDataDoubleEscapeEnd
)

// scanScriptData consumes script element content from src[from:] using the
// WHATWG script data states, including the escaped and double-escaped
// variants. It returns the script text, the position after the closing end
// tag, and whether that end tag was found. Only an appropriate end tag for
// name closes the element; every other "</" construct becomes text. NUL
// bytes become U+FFFD. At EOF a partially scanned end tag is flushed as text
// (eof-in-script-html-comment-like-text recovery).
func scanScriptData(src string, from int, name string) (string, int, bool) {
	var (
		text strings.Builder
		buf  strings.Builder // temporary buffer for double-escape detection
		tag  strings.Builder // end tag name being accumulated
	)

	pos := from
	state := scriptDataData

	// flushEndTag emits the withheld "</" and the end-tag name so far.
	flushEndTag := func() {
		text.WriteString("</")
		text.WriteString(tag.String())
	}

	// endTagHandled checks an appropriate end tag at pos: '>' completes it,
	// whitespace or '/' consumes the remaining attributes. It reports
	// whether the script element ends here.
	endTagHandled := func() (int, bool, bool) {
		if !strings.EqualFold(tag.String(), name) {
			return 0, false, false
		}

		switch {
		case src[pos] == '>':
			return pos + 1, true, true
		case isWhitespace(src[pos]) || src[pos] == '/':
			_, _, after, ok := scanTagAttributes(src, pos)
			if !ok {
				// EOF inside the end tag: the partial tag is dropped and the
				// script element stays open (eof-in-tag recovery).
				return len(src), false, true
			}

			return after, true, true
		default:
			return 0, false, false
		}
	}

	for pos < len(src) {
		c := src[pos]

		switch state {
		case scriptDataData:
			switch {
			case c == '<':
				state = scriptDataLessThan
				pos++
			case c == 0:
				text.WriteString(nulReplacement)

				pos++
			default:
				text.WriteByte(c)

				pos++
			}
		case scriptDataLessThan:
			switch c {
			case '/':
				tag.Reset()
				state = scriptDataEndTagOpen

				pos++
			case '!':
				text.WriteString("<!")
				state = scriptDataEscapeStart

				pos++
			default:
				text.WriteByte('<')
				state = scriptDataData // reconsume
			}
		case scriptDataEndTagOpen:
			if isASCIILetter(c) {
				tag.Reset()
				state = scriptDataEndTagName
			} else {
				text.WriteString("</")
				state = scriptDataData // reconsume
			}
		case scriptDataEndTagName:
			if isASCIILetter(c) {
				// The buffer keeps the source case: a rejected or unfinished
				// end tag is flushed back into the text verbatim. The
				// appropriate-end-tag check folds case.
				tag.WriteByte(c)

				pos++
			} else if next, closed, handled := endTagHandled(); handled {
				return text.String(), next, closed
			} else {
				flushEndTag()
				state = scriptDataData // reconsume
			}
		case scriptDataEscapeStart:
			if c == '-' {
				text.WriteByte('-')
				state = scriptDataEscapeStartDash

				pos++
			} else {
				state = scriptDataData // reconsume
			}
		case scriptDataEscapeStartDash:
			if c == '-' {
				text.WriteByte('-')
				state = scriptDataEscapedDashDash

				pos++
			} else {
				state = scriptDataData // reconsume
			}
		case scriptDataEscaped:
			switch {
			case c == '-':
				text.WriteByte('-')
				state = scriptDataEscapedDash

				pos++
			case c == '<':
				state = scriptDataEscapedLessThan

				pos++
			case c == 0:
				text.WriteString(nulReplacement)

				pos++
			default:
				text.WriteByte(c)

				pos++
			}
		case scriptDataEscapedDash:
			switch {
			case c == '-':
				text.WriteByte('-')
				state = scriptDataEscapedDashDash

				pos++
			case c == '<':
				state = scriptDataEscapedLessThan

				pos++
			case c == 0:
				text.WriteString(nulReplacement)

				state = scriptDataEscaped

				pos++
			default:
				text.WriteByte(c)
				state = scriptDataEscaped

				pos++
			}
		case scriptDataEscapedDashDash:
			switch {
			case c == '-':
				text.WriteByte('-')

				pos++
			case c == '<':
				state = scriptDataEscapedLessThan

				pos++
			case c == '>':
				text.WriteByte('>')
				state = scriptDataData

				pos++
			case c == 0:
				text.WriteString(nulReplacement)

				state = scriptDataEscaped

				pos++
			default:
				text.WriteByte(c)
				state = scriptDataEscaped

				pos++
			}
		case scriptDataEscapedLessThan:
			switch {
			case c == '/':
				tag.Reset()
				state = scriptDataEscapedEndTagOpen

				pos++
			case isASCIILetter(c):
				buf.Reset()

				text.WriteByte('<')
				state = scriptDataDoubleEscapeStart // reconsume
			default:
				text.WriteByte('<')
				state = scriptDataEscaped // reconsume
			}
		case scriptDataEscapedEndTagOpen:
			if isASCIILetter(c) {
				tag.Reset()
				state = scriptDataEscapedEndTagName
			} else {
				text.WriteString("</")
				state = scriptDataEscaped // reconsume
			}
		case scriptDataEscapedEndTagName:
			if isASCIILetter(c) {
				tag.WriteByte(c)

				pos++
			} else if next, closed, handled := endTagHandled(); handled {
				return text.String(), next, closed
			} else {
				flushEndTag()
				state = scriptDataEscaped // reconsume
			}
		case scriptDataDoubleEscapeStart:
			switch {
			case isWhitespace(c) || c == '/' || c == '>':
				if buf.String() == "script" {
					state = scriptDataDoubleEscaped
				} else {
					state = scriptDataEscaped
				}

				text.WriteByte(c)

				pos++
			case isASCIILetter(c):
				buf.WriteByte(lowerASCII(c))
				text.WriteByte(c)

				pos++
			default:
				state = scriptDataEscaped // reconsume
			}
		case scriptDataDoubleEscaped:
			switch {
			case c == '-':
				text.WriteByte('-')
				state = scriptDataDoubleEscapedDash

				pos++
			case c == '<':
				text.WriteByte('<')
				state = scriptDataDoubleEscapedLessThan

				pos++
			case c == 0:
				text.WriteString(nulReplacement)

				pos++
			default:
				text.WriteByte(c)

				pos++
			}
		case scriptDataDoubleEscapedDash:
			switch {
			case c == '-':
				text.WriteByte('-')
				state = scriptDataDoubleEscapedDashDash

				pos++
			case c == '<':
				text.WriteByte('<')
				state = scriptDataDoubleEscapedLessThan

				pos++
			case c == 0:
				text.WriteString(nulReplacement)

				state = scriptDataDoubleEscaped

				pos++
			default:
				text.WriteByte(c)
				state = scriptDataDoubleEscaped

				pos++
			}
		case scriptDataDoubleEscapedDashDash:
			switch {
			case c == '-':
				text.WriteByte('-')

				pos++
			case c == '<':
				text.WriteByte('<')
				state = scriptDataDoubleEscapedLessThan

				pos++
			case c == '>':
				text.WriteByte('>')
				state = scriptDataData

				pos++
			case c == 0:
				text.WriteString(nulReplacement)

				state = scriptDataDoubleEscaped

				pos++
			default:
				text.WriteByte(c)
				state = scriptDataDoubleEscaped

				pos++
			}
		case scriptDataDoubleEscapedLessThan:
			if c == '/' {
				buf.Reset()

				text.WriteByte('/')
				state = scriptDataDoubleEscapeEnd

				pos++
			} else {
				state = scriptDataDoubleEscaped // reconsume
			}
		case scriptDataDoubleEscapeEnd:
			switch {
			case isWhitespace(c) || c == '/' || c == '>':
				if buf.String() == "script" {
					state = scriptDataEscaped
				} else {
					state = scriptDataDoubleEscaped
				}

				text.WriteByte(c)

				pos++
			case isASCIILetter(c):
				buf.WriteByte(lowerASCII(c))
				text.WriteByte(c)

				pos++
			default:
				state = scriptDataDoubleEscaped // reconsume
			}
		}
	}

	// EOF recovery: a withheld "<" is emitted, and a partially scanned end
	// tag flushes its "<", "/", and name characters as text.
	switch state {
	case scriptDataLessThan, scriptDataEscapedLessThan:
		text.WriteByte('<')
	case scriptDataEndTagOpen, scriptDataEndTagName,
		scriptDataEscapedEndTagOpen, scriptDataEscapedEndTagName:
		flushEndTag()
	}

	return text.String(), len(src), false
}

// appendCappedAttr appends one attribute unless the per-element count or total
// byte cap has already been reached; otherwise it returns attrs unchanged.
// total is the running byte count of the pairs already stored, so the cap
// check stays O(1) instead of rescanning the slice on every attribute. The
// slice is allocated lazily on the first attribute and pre-sized for the
// common few-attribute tag, so bare tags allocate nothing.
func appendCappedAttr(attrs []string, total int, name, value string) ([]string, int) {
	if len(attrs)/2 >= maxAttributesPerElement {
		return attrs, total
	}

	if total+len(name)+len(value) > maxAttributeBytesPerElement {
		return attrs, total
	}

	if attrs == nil {
		attrs = make([]string, 0, tagAttrPreSize)
	}

	return append(attrs, name, value), total + len(name) + len(value)
}

// lowerASCII lowercases one ASCII letter byte.
func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}

	return c
}

func isWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
